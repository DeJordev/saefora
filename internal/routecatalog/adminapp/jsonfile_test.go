package adminapp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type jsonSample struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func writeJSONFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "PRIVATE-DIR", "input.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write json file: %v", err)
	}
	return path
}

func TestReadJSONFile_DecodesOneObject(t *testing.T) {
	var got jsonSample
	if err := readJSONFile(writeJSONFile(t, `{"name":"a","count":2}`+"\n"), &got); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != (jsonSample{Name: "a", Count: 2}) {
		t.Fatalf("unexpected value: %+v", got)
	}
}

func TestReadJSONFile_ExactlyOneMebibyteIsAccepted(t *testing.T) {
	prefix, suffix := `{"name":"`, `"}`
	body := prefix + strings.Repeat("a", maxJSONFileBytes-len(prefix)-len(suffix)) + suffix
	var got jsonSample
	if err := readJSONFile(writeJSONFile(t, body), &got); err != nil {
		t.Fatalf("a file of exactly 1 MiB must be accepted: %v", err)
	}
}

func TestReadJSONFile_RejectsFIFOWithoutWaitingForAWriter(t *testing.T) {
	const pathEnv = "SAEFORA_TEST_JSON_FIFO_PATH"
	if path := os.Getenv(pathEnv); path != "" {
		var got jsonSample
		if err := readJSONFile(path, &got); err != errJSONFileRead {
			t.Fatalf("got %v, want a safe file error", err)
		}
		return
	}
	path := filepath.Join(t.TempDir(), "input.fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("create FIFO: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestReadJSONFile_RejectsFIFOWithoutWaitingForAWriter$")
	cmd.Env = append(os.Environ(), pathEnv+"="+path)
	output, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatal("reading a FIFO blocked while waiting for a writer")
	}
	if err != nil {
		t.Fatalf("FIFO read subprocess: %v: %s", err, output)
	}
}

func TestReadJSONFile_RejectsUnsafeInputWithoutEchoingIt(t *testing.T) {
	directory := t.TempDir()
	unreadable := writeJSONFile(t, `{"name":"a"}`)
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	for _, tc := range []struct {
		name string
		path string
		want string
	}{
		{"missing", filepath.Join(directory, "PRIVATE-DIR", "absent.json"), "could not read JSON file"},
		{"directory", directory, "could not read JSON file"},
		{"unreadable", unreadable, "could not read JSON file"},
		{"oversized", writeJSONFile(t, `{"name":"`+strings.Repeat("a", maxJSONFileBytes)+`"}`), "JSON file exceeds maximum size of 1 MiB"},
		{"empty", writeJSONFile(t, ""), "malformed JSON"},
		{"malformed", writeJSONFile(t, `{"name":"PRIVATE-VALUE"`), "malformed JSON"},
		{"syntax", writeJSONFile(t, `{"name": PRIVATE-VALUE}`), "malformed JSON"},
		{"trailing", writeJSONFile(t, `{"name":"a"} {"name":"PRIVATE-VALUE"}`), "unexpected data after the JSON value"},
		{"trailing garbage", writeJSONFile(t, `{"name":"a"} PRIVATE-VALUE`), "unexpected data after the JSON value"},
		{"unknown key", writeJSONFile(t, `{"name":"a","extra\n":"PRIVATE-VALUE"}`), `unknown field "extra\n"`},
		{"type mismatch", writeJSONFile(t, `{"name":"a","count":"PRIVATE-VALUE"}`), `field "count" has the wrong type`},
		{"not an object", writeJSONFile(t, `["PRIVATE-VALUE"]`), "must be a JSON object"},
		{"null", writeJSONFile(t, `null`), "must be a JSON object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got jsonSample
			err := readJSONFile(tc.path, &got)
			if err == nil {
				t.Fatal("expected an error")
			}
			if err.Error() != tc.want {
				t.Fatalf("got %q, want %q", err.Error(), tc.want)
			}
			assertForbiddenSubstrings(t, err.Error(), []string{"PRIVATE-VALUE", "PRIVATE-DIR", directory})
		})
	}
}

func TestReadJSONFile_TypeErrorsNameTheKeyWithoutArrayIndexes(t *testing.T) {
	var got struct {
		Items []int `json:"items"`
	}
	err := readJSONFile(writeJSONFile(t, `{"items":[1,"PRIVATE-VALUE"]}`), &got)
	if err == nil || err.Error() != `field "items" has the wrong type` {
		t.Fatalf("got %v", err)
	}
}
