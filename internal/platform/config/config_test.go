package config

import (
	"strings"
	"testing"
)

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
	if got, want := strings.Join(lookedUp, ","), "DATABASE_URL,HTTP_ADDR"; got != want {
		t.Fatalf("expected only declared environment lookups %q, got %q", want, got)
	}
}

func TestLoadUsesConfiguredHTTPAddress(t *testing.T) {
	configuration, err := load(func(name string) (string, bool) {
		switch name {
		case "DATABASE_URL":
			return "postgres://saefora:development-only@127.0.0.1:55432/saefora?sslmode=disable", true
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
