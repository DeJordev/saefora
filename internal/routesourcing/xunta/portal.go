package xunta

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
	"golang.org/x/net/html"
)

// portalReference is the paragraph that only links the dataset to its route
// page on caminodesantiago.gal; it carries no inventory.
var portalReference = regexp.MustCompile(`^Tamén pode consultar a información na páxina http://www\.caminodesantiago\.gal/gl/planifica/as-rutas/[a-z-]+$`)

// readPortal returns the verified metadata and the description paragraphs.
func readPortal(data []byte) (Dataset, []string, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return Dataset{}, nil, fmt.Errorf("parse HTML: %w", err)
	}
	description, info := uniqueSection(doc, "DS001"), uniqueSection(doc, "DS002")
	if description == nil || info == nil {
		return Dataset{}, nil, errors.New("missing or ambiguous Xunta portal sections")
	}
	paragraphs, err := readDescription(description)
	if err != nil {
		return Dataset{}, nil, err
	}
	if !touristRoute(paragraphs) {
		return Dataset{}, nil, errors.New("Xunta description does not classify the route as unofficial")
	}
	metadata, err := readMetadata(info)
	return metadata, paragraphs, err
}

func uniqueSection(doc *html.Node, id string) *html.Node {
	var section *html.Node
	for node := range doc.Descendants() {
		if attr(node, "id") != id {
			continue
		}
		if section != nil || node.Data != "div" {
			return nil
		}
		section = node
	}
	return section
}

// readDescription returns the non-empty description blocks other than
// the closing link to the route page.
func readDescription(section *html.Node) ([]string, error) {
	content := descriptionContent(section)
	if content == nil {
		return nil, errors.New("missing or ambiguous Xunta description container")
	}
	var paragraphs []string
	for node := range content.ChildNodes() {
		switch {
		case node.Type == html.CommentNode, node.Type == html.TextNode && strings.TrimSpace(node.Data) == "":
			continue
		case node.Type == html.ElementNode && (node.Data == "p" || node.Data == "ul"):
		default:
			return nil, errors.New("unrecognized Xunta description markup")
		}
		if text := nodeText(node); text != "" && !portalReference.MatchString(text) {
			paragraphs = append(paragraphs, text)
		}
	}
	return paragraphs, nil
}

func descriptionContent(section *html.Node) *html.Node {
	var content *html.Node
	for node := range section.ChildNodes() {
		if !slices.Contains(strings.Fields(attr(node, "class")), "contedor__ext__texto") {
			continue
		}
		if content != nil || node.Data != "div" {
			return nil
		}
		content = node
	}
	return content
}

// matchesInventory reports whether the stages carry exactly the listed codes.
func matchesInventory(stages []Stage, dataset string, codes []string) bool {
	if len(stages) != len(codes) {
		return false
	}
	expected := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		expected[dataset+"/"+code] = struct{}{}
	}
	for _, stage := range stages {
		if _, ok := expected[stage.Identity.Key]; !ok {
			return false
		}
		delete(expected, stage.Identity.Key)
	}
	return true
}

func readMetadata(section *html.Node) (Dataset, error) {
	fields, err := metadataFields(section)
	if err != nil {
		return Dataset{}, err
	}
	if !recognizedLicense(fields["Licenza"]) {
		return Dataset{}, errors.New("missing or unrecognized Xunta license")
	}
	author := fieldValue(fields["Fonte de datos"])
	if author != "Turismo de Galicia" {
		return Dataset{}, errors.New("missing or unrecognized Xunta author")
	}
	date, err := time.Parse("02-01-2006", fieldValue(fields["Data de actualización"]))
	if err != nil {
		return Dataset{}, errors.New("missing or invalid Xunta portal update date")
	}
	return Dataset{
		Author: author, License: "CC BY-SA 4.0",
		Character: syncedroute.CharacterTouristRoute, PortalUpdatedOn: date,
	}, nil
}

func metadataFields(section *html.Node) (map[string]*html.Node, error) {
	fields := make(map[string]*html.Node)
	for node := range section.Descendants() {
		if node.Type != html.ElementNode || node.Data != "li" {
			continue
		}
		label, _, _ := strings.Cut(nodeText(node), ":")
		label = strings.TrimSpace(label)
		switch label {
		case "Licenza", "Fonte de datos", "Data de actualización":
			if fields[label] != nil {
				return nil, errors.New("ambiguous Xunta portal metadata")
			}
			fields[label] = node
		}
	}
	return fields, nil
}

func recognizedLicense(node *html.Node) bool {
	if fieldValue(node) != "Creative Commons BY SA 4.0" {
		return false
	}
	var link *html.Node
	for child := range node.Descendants() {
		if child.Type != html.ElementNode || child.Data != "a" {
			continue
		}
		if link != nil {
			return false
		}
		link = child
	}
	if link == nil {
		return false
	}
	licenseURL := attr(link, "href")
	const canonical = "https://creativecommons.org/licenses/by-sa/4.0/"
	return licenseURL == canonical || licenseURL == canonical+"deed.gl"
}

func fieldValue(node *html.Node) string {
	if node == nil {
		return ""
	}
	_, value, _ := strings.Cut(nodeText(node), ":")
	return strings.TrimSpace(value)
}

func nodeText(node *html.Node) string {
	var text strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

func attr(node *html.Node, key string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}
