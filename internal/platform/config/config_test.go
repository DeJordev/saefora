package config

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

const testDatabaseURL = "postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable"

// testKeyBytes is synthetic test material: bytes 0x00 through 0x1f.
func testKeyBytes() []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return key
}

var testKey = base64.StdEncoding.EncodeToString(testKeyBytes())

// environment returns a lookup over values; a name absent from values is unset.
func environment(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	_, err := load(func(string) (string, bool) {
		return "", false
	})
	if err == nil {
		t.Fatal("expected missing DATABASE_URL to return an error")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected DATABASE_URL error, got %q", err)
	}
}

func TestLoadRejectsBlankDatabaseURL(t *testing.T) {
	_, err := load(func(name string) (string, bool) {
		if name == "DATABASE_URL" {
			return " \t", true
		}
		return "", false
	})
	if err == nil {
		t.Fatal("expected blank DATABASE_URL to return an error")
	}
}

func TestLoadUsesOnlyDeclaredEnvironmentVariables(t *testing.T) {
	var lookedUp []string
	configuration, err := load(func(name string) (string, bool) {
		lookedUp = append(lookedUp, name)
		switch name {
		case "DATABASE_URL":
			return "postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable", true
		case "ROUTE_PUBLICATION_TOKEN_KEY":
			return testKey, true
		case "HTTP_ADDR":
			return "", false
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("expected valid configuration, got %v", err)
	}
	if configuration.DatabaseURL != "postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable" {
		t.Fatalf("unexpected database URL %q", configuration.DatabaseURL)
	}
	if configuration.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("expected default HTTP address, got %q", configuration.HTTPAddr)
	}
	if got, want := strings.Join(lookedUp, ","), "DATABASE_URL,ROUTE_PUBLICATION_TOKEN_KEY,HTTP_ADDR"; got != want {
		t.Fatalf("expected only declared environment lookups %q, got %q", want, got)
	}
}

func TestLoadUsesConfiguredHTTPAddress(t *testing.T) {
	configuration, err := load(func(name string) (string, bool) {
		switch name {
		case "DATABASE_URL":
			return "postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable", true
		case "ROUTE_PUBLICATION_TOKEN_KEY":
			return testKey, true
		case "HTTP_ADDR":
			return "127.0.0.1:9090", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("expected valid configuration, got %v", err)
	}
	if configuration.HTTPAddr != "127.0.0.1:9090" {
		t.Fatalf("expected configured HTTP address, got %q", configuration.HTTPAddr)
	}
}

func TestLoadDecodesRoutePublicationTokenKey(t *testing.T) {
	configuration, err := load(environment(map[string]string{
		"DATABASE_URL":                testDatabaseURL,
		"ROUTE_PUBLICATION_TOKEN_KEY": testKey,
	}))
	if err != nil {
		t.Fatalf("expected valid configuration, got %v", err)
	}
	if !bytes.Equal(configuration.RoutePublicationTokenKey[:], testKeyBytes()) {
		t.Fatalf("decoded key differs from the configured bytes")
	}
}

func TestLoadRejectsInvalidRoutePublicationTokenKey(t *testing.T) {
	encode := func(size int) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xab}, size)) }
	tests := map[string]struct {
		value string
		set   bool
	}{
		"absent":               {set: false},
		"empty":                {value: "", set: true},
		"blank":                {value: " \t", set: true},
		"not base64":           {value: "not a base64 signing key value!!!!!!!!!!!!!", set: true},
		"31 bytes":             {value: encode(31), set: true},
		"33 bytes":             {value: encode(33), set: true},
		"unpadded":             {value: strings.TrimRight(encode(32), "="), set: true},
		"URL alphabet":         {value: base64.URLEncoding.EncodeToString(bytes.Repeat([]byte{0xfb}, 32)), set: true},
		"surrounding space":    {value: " " + testKey + " ", set: true},
		"embedded newline":     {value: testKey[:20] + "\n" + testKey[20:], set: true},
		"nonzero padding bits": {value: testKey[:42] + "B=", set: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{"DATABASE_URL": testDatabaseURL}
			if test.set {
				values["ROUTE_PUBLICATION_TOKEN_KEY"] = test.value
			}
			configuration, err := load(environment(values))
			if err == nil {
				t.Fatalf("expected an error, got configuration %v", configuration)
			}
			if !strings.Contains(err.Error(), "ROUTE_PUBLICATION_TOKEN_KEY") {
				t.Fatalf("expected the error to name the variable, got %q", err)
			}
			if trimmed := strings.TrimSpace(test.value); trimmed != "" && strings.Contains(err.Error(), trimmed) {
				t.Fatalf("error %q reveals the configured value", err)
			}
		})
	}
}

func TestConfigurationNeverFormatsRoutePublicationTokenKey(t *testing.T) {
	configuration, err := load(environment(map[string]string{
		"DATABASE_URL":                testDatabaseURL,
		"ROUTE_PUBLICATION_TOKEN_KEY": testKey,
	}))
	if err != nil {
		t.Fatalf("expected valid configuration, got %v", err)
	}
	keyBytes := fmt.Sprint(testKeyBytes())
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		for _, value := range []any{configuration, configuration.RoutePublicationTokenKey} {
			got := fmt.Sprintf(verb, value)
			if strings.Contains(got, testKey) || strings.Contains(got, keyBytes) ||
				strings.Contains(got, "1c1d1e1f") || strings.Contains(got, "28 29 30 31") {
				t.Fatalf("%s formatting exposes the key: %q", verb, got)
			}
		}
	}
}
