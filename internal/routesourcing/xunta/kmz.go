// Package xunta reads stage inventories and tracks from Xunta open data.
package xunta

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"
)

const (
	maxKMZBytes = 2 << 20
	maxKMLBytes = 8 << 20
	maxKMLDepth = 64
)

var datasetCode = regexp.MustCompile(`^[0-9]{4}$`)

// ReadKMZ inventories the stage folders in the Xunta KMZ distribution for
// dataset. An archive error prevents using the inventory as evidence. Stage
// errors and repeated identities remain in the inventory so callers can
// distinguish an invalid or ambiguous entry from an absent one.
func ReadKMZ(data []byte, dataset string) ([]Stage, error) {
	if !datasetCode.MatchString(dataset) {
		return nil, errors.New("invalid Xunta dataset code")
	}
	file, err := archiveKML(data)
	if err != nil {
		return nil, err
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open Xunta KML: %w", err)
	}
	defer reader.Close()
	return decodeStages(reader, dataset)
}

func archiveKML(data []byte) (*zip.File, error) {
	if len(data) > maxKMZBytes {
		return nil, errors.New("Xunta KMZ exceeds the size limit")
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open Xunta KMZ: %w", err)
	}
	var kml *zip.File
	for _, file := range archive.File {
		if !strings.EqualFold(path.Ext(file.Name), ".kml") {
			continue
		}
		if kml != nil {
			return nil, errors.New("Xunta KMZ contains more than one KML file")
		}
		kml = file
	}
	if kml == nil || !kml.Mode().IsRegular() || kml.UncompressedSize64 > maxKMLBytes {
		return nil, errors.New("Xunta KMZ lacks a regular KML file within the size limit")
	}
	return kml, nil
}

func decodeStages(reader io.Reader, dataset string) ([]Stage, error) {
	limit := &io.LimitedReader{R: reader, N: maxKMLBytes + 1}
	decoder := xml.NewTokenDecoder(&kmlTokens{decoder: xml.NewDecoder(limit)})
	var doc kmlDocument
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode Xunta KML: %w", err)
	}
	if err := finishKML(decoder); err != nil {
		return nil, err
	}
	if limit.N == 0 || len(doc.Documents) != 1 {
		return nil, errors.New("Xunta KML must contain one document within the size limit")
	}
	return collectStages(nil, doc.Documents[0].Folders, dataset)
}

func finishKML(decoder *xml.Decoder) error {
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("finish Xunta KML: %w", err)
		}
		switch value := token.(type) {
		case xml.Comment, xml.ProcInst:
			continue
		case xml.CharData:
			if len(bytes.TrimSpace(value)) == 0 {
				continue
			}
		}
		return errors.New("unexpected data after the Xunta KML root")
	}
}

// The KMZ data contract uses UTF-8 KML without a DTD. Bounding depth also
// limits recursion in elements that the decoder skips.
type kmlTokens struct {
	decoder *xml.Decoder
	depth   int
}

func (d *kmlTokens) Token() (xml.Token, error) {
	token, err := d.decoder.RawToken()
	if err != nil {
		return nil, err
	}
	switch value := token.(type) {
	case xml.StartElement:
		d.depth++
		if d.depth > maxKMLDepth {
			return nil, errors.New("Xunta KML exceeds the nesting limit")
		}
	case xml.EndElement:
		d.depth--
	case xml.Directive:
		return nil, errors.New("XML directives are unsupported in Xunta KML")
	case xml.CharData:
		if d.depth == 0 && len(bytes.TrimSpace(value)) != 0 {
			return nil, errors.New("text outside the Xunta KML root")
		}
	}
	return token, nil
}
