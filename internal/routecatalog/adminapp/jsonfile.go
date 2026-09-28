package adminapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const maxJSONFileBytes = 1 << 20 // 1 MiB

var (
	errJSONFileRead     = errors.New("could not read JSON file")
	errJSONFileTooLarge = errors.New("JSON file exceeds maximum size of 1 MiB")
	errJSONMalformed    = errors.New("malformed JSON")
	errJSONTrailingData = errors.New("unexpected data after the JSON value")
	errJSONNotObject    = errors.New("must be a JSON object")
)

// readJSONFile strictly decodes the single JSON object in the local regular
// file at path into dst, which must be a pointer to a struct or a map.
// Struct targets reject unknown keys. Errors are safe to print: they name at
// most a JSON key, never the path, the file's contents or a decoder offset.
func readJSONFile(path string, dst any) error {
	data, err := readBoundedRegularFile(path)
	if err != nil {
		return err
	}
	return decodeStrictJSON(data, dst)
}

func readBoundedRegularFile(path string) ([]byte, error) {
	// A FIFO must not wait for a writer before its file type can be checked.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errJSONFileRead
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errJSONFileRead
	}
	data, err := io.ReadAll(io.LimitReader(f, maxJSONFileBytes+1))
	if err != nil {
		return nil, errJSONFileRead
	}
	if len(data) > maxJSONFileBytes {
		return nil, errJSONFileTooLarge
	}
	return data, nil
}

func decodeStrictJSON(data []byte, dst any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return errJSONMalformed
	}
	if trimmed[0] != '{' {
		return errJSONNotObject
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return safeJSONError(err)
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errJSONTrailingData
	}
	return nil
}

// safeJSONError reduces a decoder error to a message naming at most a key.
func safeJSONError(err error) error {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		if typeErr.Field == "" {
			return errJSONNotObject
		}
		return fmt.Errorf("field %s has the wrong type", strconv.Quote(keyPath(typeErr.Field)))
	}
	const unknownPrefix = "json: unknown field "
	if key, ok := strings.CutPrefix(err.Error(), unknownPrefix); ok {
		if unquoted, uerr := strconv.Unquote(key); uerr == nil {
			return fmt.Errorf("unknown field %s", strconv.Quote(unquoted))
		}
	}
	return errJSONMalformed
}

// keyPath drops array indexes from a decoder field path, which Go releases
// report differently, so messages name the same keys on every toolchain.
func keyPath(field string) string {
	segments := strings.Split(field, ".")
	keys := segments[:0]
	for _, segment := range segments {
		if _, err := strconv.Atoi(segment); err != nil {
			keys = append(keys, segment)
		}
	}
	return strings.Join(keys, ".")
}
