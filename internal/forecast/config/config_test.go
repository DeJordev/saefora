package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// adversarialKeys are credential values whose redaction must not depend on
// their shape, length or character set.
//
// Every literal here is an obvious placeholder. Redaction is a property of the
// type and never inspects the value, so shape variety documents that
// independence without putting a credential-shaped literal in tracked content.
var adversarialKeys = []struct {
	name  string
	value string
}{
	{"unbroken token shape", strings.Repeat("example", 5)},
	{"password bearing connection string", "postgres://user:example-password@host:5432/db"},
	{"very long", strings.Repeat("example-key-", 500)},
	{"non ascii", "example-key-ñ-Ω-日本"},
}

// verbsRenderingPlaceholder consult a formatting method and emit the
// placeholder literally.
var verbsRenderingPlaceholder = []string{"%v", "%s", "%q", "%+v", "%#v"}

// logHandlers are the structured handlers a consumer may install. They render
// an attribute that is not itself a LogValuer differently: the text handler
// formats it with fmt, which consults String, while the JSON handler
// serializes it with encoding/json, which consults no formatting method.
// Redaction must not depend on which one is installed.
var logHandlers = []struct {
	name       string
	newHandler func(io.Writer) slog.Handler
}{
	{"text", func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) }},
	{"json", func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) }},
}

func TestAPIKeyNeverRevealsItselfWhenFormatted(t *testing.T) {
	for _, adversarial := range adversarialKeys {
		t.Run(adversarial.name, func(t *testing.T) {
			key := APIKey(adversarial.value)

			for _, verb := range verbsRenderingPlaceholder {
				rendered := fmt.Sprintf(verb, key)
				if strings.Contains(rendered, adversarial.value) {
					t.Errorf("verb %s revealed the credential: %s", verb, rendered)
				}
				if !strings.Contains(rendered, redactedPlaceholder) {
					t.Errorf("verb %s did not render %s, got: %s", verb, redactedPlaceholder, rendered)
				}
			}

			// %x hex-encodes the placeholder rather than emitting it literally,
			// so it is checked for absence of the credential only.
			if hexed := fmt.Sprintf("%x", key); strings.Contains(hexed, adversarial.value) {
				t.Errorf("verb %%x revealed the credential: %s", hexed)
			}
		})
	}
}

func TestAPIKeyNeverRevealsItselfWhenLogged(t *testing.T) {
	for _, handler := range logHandlers {
		t.Run(handler.name, func(t *testing.T) {
			for _, adversarial := range adversarialKeys {
				t.Run(adversarial.name, func(t *testing.T) {
					var buffer bytes.Buffer
					logger := slog.New(handler.newHandler(&buffer))

					logger.Info("configuration loaded", "api_key", APIKey(adversarial.value))

					record := buffer.String()
					if strings.Contains(record, adversarial.value) {
						t.Errorf("log record revealed the credential: %s", record)
					}
					if !strings.Contains(record, redactedPlaceholder) {
						t.Errorf("log record did not contain %s, got: %s", redactedPlaceholder, record)
					}
				})
			}
		})
	}
}

func TestAPIKeyRevealReturnsTheClearTextCredential(t *testing.T) {
	for _, adversarial := range adversarialKeys {
		t.Run(adversarial.name, func(t *testing.T) {
			if revealed := APIKey(adversarial.value).Reveal(); revealed != adversarial.value {
				t.Errorf("expected Reveal to return the credential, got %q", revealed)
			}
		})
	}
}

func TestMissingVariableErrorNamesTheVariable(t *testing.T) {
	err := MissingVariableError{Variable: "METEOSIX_API_KEY"}

	const expected = "METEOSIX_API_KEY is required and must not be blank"
	if err.Error() != expected {
		t.Errorf("expected %q, got %q", expected, err.Error())
	}
}

func TestMissingVariableErrorIsRecoverableByType(t *testing.T) {
	var err error = MissingVariableError{Variable: "DATABASE_URL"}

	var recovered MissingVariableError
	if !errors.As(err, &recovered) {
		t.Fatalf("expected errors.As to recover MissingVariableError, got %T", err)
	}
	if recovered.Variable != "DATABASE_URL" {
		t.Errorf("expected variable DATABASE_URL, got %q", recovered.Variable)
	}
}

// recordingLookup answers from values and records every key it is asked for,
// so a test can prove which variables a scope actually reads.
type recordingLookup struct {
	values    map[string]string
	requested []string
}

func (r *recordingLookup) lookup(key string) (string, bool) {
	r.requested = append(r.requested, key)
	value, present := r.values[key]
	return value, present
}

func TestLoadDatabaseAcceptsAValidURL(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{"DATABASE_URL": "postgres://saefora@127.0.0.1:55432/saefora"}}

	database, err := loadDatabase(lookup.lookup)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if database.URL != "postgres://saefora@127.0.0.1:55432/saefora" {
		t.Errorf("unexpected URL %q", database.URL)
	}
}

func TestLoadDatabaseTrimsSurroundingWhitespace(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{"DATABASE_URL": "  postgres://saefora@127.0.0.1:55432/saefora\n"}}

	database, err := loadDatabase(lookup.lookup)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if database.URL != "postgres://saefora@127.0.0.1:55432/saefora" {
		t.Errorf("expected the trimmed URL, got %q", database.URL)
	}
}

func TestLoadDatabaseRejectsABlankURL(t *testing.T) {
	blank := []struct {
		name   string
		values map[string]string
	}{
		{"unset", map[string]string{}},
		{"empty", map[string]string{"DATABASE_URL": ""}},
		{"spaces", map[string]string{"DATABASE_URL": "   "}},
		{"tabs and newlines", map[string]string{"DATABASE_URL": "\t\n"}},
	}

	for _, blankCase := range blank {
		t.Run(blankCase.name, func(t *testing.T) {
			lookup := &recordingLookup{values: blankCase.values}

			database, err := loadDatabase(lookup.lookup)

			var missing MissingVariableError
			if !errors.As(err, &missing) {
				t.Fatalf("expected MissingVariableError, got %v", err)
			}
			if missing.Variable != "DATABASE_URL" {
				t.Errorf("expected DATABASE_URL, got %q", missing.Variable)
			}
			if err.Error() != "DATABASE_URL is required and must not be blank" {
				t.Errorf("unexpected message %q", err.Error())
			}
			if database != (Database{}) {
				t.Errorf("expected the zero configuration on failure, got %+v", database)
			}
		})
	}
}

func TestLoadDatabaseNeverReadsTheProviderCredential(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{
		"DATABASE_URL":     "postgres://saefora@127.0.0.1:55432/saefora",
		"METEOSIX_API_KEY": "example-meteosix-key",
	}}

	if _, err := loadDatabase(lookup.lookup); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	for _, requested := range lookup.requested {
		if requested == "METEOSIX_API_KEY" {
			t.Fatalf("the database scope requested METEOSIX_API_KEY; requested keys: %v", lookup.requested)
		}
	}
}

func TestLoadDatabaseIgnoresWhetherTheProviderCredentialIsSet(t *testing.T) {
	withKey := &recordingLookup{values: map[string]string{
		"DATABASE_URL":     "postgres://saefora@127.0.0.1:55432/saefora",
		"METEOSIX_API_KEY": "example-meteosix-key",
	}}
	withoutKey := &recordingLookup{values: map[string]string{
		"DATABASE_URL": "postgres://saefora@127.0.0.1:55432/saefora",
	}}

	set, errWithKey := loadDatabase(withKey.lookup)
	unset, errWithoutKey := loadDatabase(withoutKey.lookup)

	if errWithKey != nil || errWithoutKey != nil {
		t.Fatalf("expected no error, got %v and %v", errWithKey, errWithoutKey)
	}
	if set != unset {
		t.Errorf("expected an identical configuration, got %+v and %+v", set, unset)
	}
}

func TestLoadProviderAcceptsValidConfiguration(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{
		"DATABASE_URL":     "postgres://saefora@127.0.0.1:55432/saefora",
		"METEOSIX_API_KEY": "example-meteosix-key",
	}}

	provider, err := loadProvider(lookup.lookup)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if provider.URL != "postgres://saefora@127.0.0.1:55432/saefora" {
		t.Errorf("unexpected URL %q", provider.URL)
	}
	if provider.APIKey.Reveal() != "example-meteosix-key" {
		t.Errorf("expected the credential to be recoverable through Reveal")
	}
}

func TestLoadProviderTrimsSurroundingWhitespace(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{
		"DATABASE_URL":     "postgres://saefora@127.0.0.1:55432/saefora",
		"METEOSIX_API_KEY": "  example-meteosix-key\t",
	}}

	provider, err := loadProvider(lookup.lookup)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if provider.APIKey.Reveal() != "example-meteosix-key" {
		t.Errorf("expected the trimmed credential, got %q", provider.APIKey.Reveal())
	}
}

func TestLoadProviderRejectsABlankCredential(t *testing.T) {
	blank := []struct {
		name  string
		value string
		set   bool
	}{
		{name: "unset"},
		{name: "empty", value: "", set: true},
		{name: "spaces", value: "   ", set: true},
		{name: "tabs and newlines", value: "\t\n", set: true},
	}

	for _, blankCase := range blank {
		t.Run(blankCase.name, func(t *testing.T) {
			values := map[string]string{"DATABASE_URL": "postgres://saefora@127.0.0.1:55432/saefora"}
			if blankCase.set {
				values["METEOSIX_API_KEY"] = blankCase.value
			}
			lookup := &recordingLookup{values: values}

			provider, err := loadProvider(lookup.lookup)

			var missing MissingVariableError
			if !errors.As(err, &missing) {
				t.Fatalf("expected MissingVariableError, got %v", err)
			}
			if missing.Variable != "METEOSIX_API_KEY" {
				t.Errorf("expected METEOSIX_API_KEY, got %q", missing.Variable)
			}
			if err.Error() != "METEOSIX_API_KEY is required and must not be blank" {
				t.Errorf("unexpected message %q", err.Error())
			}
			if provider != (Provider{}) {
				t.Errorf("expected the zero configuration on failure, got %+v", provider)
			}
		})
	}
}

func TestLoadProviderReportsTheDatabaseFirstWhenBothAreBlank(t *testing.T) {
	lookup := &recordingLookup{values: map[string]string{}}

	_, err := loadProvider(lookup.lookup)

	var missing MissingVariableError
	if !errors.As(err, &missing) {
		t.Fatalf("expected MissingVariableError, got %v", err)
	}
	if missing.Variable != "DATABASE_URL" {
		t.Errorf("expected DATABASE_URL to be reported first, got %q", missing.Variable)
	}
}

func TestProviderNeverRevealsTheCredentialWhenFormatted(t *testing.T) {
	for _, adversarial := range adversarialKeys {
		t.Run(adversarial.name, func(t *testing.T) {
			provider := Provider{
				Database: Database{URL: "postgres://saefora@127.0.0.1:55432/saefora"},
				APIKey:   APIKey(adversarial.value),
			}

			for _, verb := range verbsRenderingPlaceholder {
				rendered := fmt.Sprintf(verb, provider)
				if strings.Contains(rendered, adversarial.value) {
					t.Errorf("verb %s revealed the credential: %s", verb, rendered)
				}
				if !strings.Contains(rendered, redactedPlaceholder) {
					t.Errorf("verb %s did not render %s, got: %s", verb, redactedPlaceholder, rendered)
				}
			}
		})
	}
}

func TestProviderNeverRevealsTheCredentialWhenLogged(t *testing.T) {
	for _, handler := range logHandlers {
		t.Run(handler.name, func(t *testing.T) {
			for _, adversarial := range adversarialKeys {
				t.Run(adversarial.name, func(t *testing.T) {
					var buffer bytes.Buffer
					logger := slog.New(handler.newHandler(&buffer))

					logger.Info("configuration loaded", "provider", Provider{
						Database: Database{URL: "postgres://saefora@127.0.0.1:55432/saefora"},
						APIKey:   APIKey(adversarial.value),
					})

					record := buffer.String()
					if strings.Contains(record, adversarial.value) {
						t.Errorf("log record revealed the credential: %s", record)
					}
					if !strings.Contains(record, redactedPlaceholder) {
						t.Errorf("log record did not contain %s, got: %s", redactedPlaceholder, record)
					}
				})
			}
		})
	}
}

// A structured handler that serializes with encoding/json reaches the
// credential through neither String nor LogValue, so JSON encoding is proven
// directly rather than inferred from the log record.
func TestAPIKeyNeverRevealsItselfWhenEncodedAsJSON(t *testing.T) {
	for _, adversarial := range adversarialKeys {
		t.Run(adversarial.name, func(t *testing.T) {
			subjects := []struct {
				name  string
				value any
			}{
				{"credential", APIKey(adversarial.value)},
				{"enclosing provider", Provider{
					Database: Database{URL: "postgres://saefora@127.0.0.1:55432/saefora"},
					APIKey:   APIKey(adversarial.value),
				}},
			}

			for _, subject := range subjects {
				t.Run(subject.name, func(t *testing.T) {
					encoded, err := json.Marshal(subject.value)

					if err != nil {
						t.Fatalf("expected no error, got %v", err)
					}
					if bytes.Contains(encoded, []byte(adversarial.value)) {
						t.Errorf("JSON encoding revealed the credential: %s", encoded)
					}
					if !bytes.Contains(encoded, []byte(redactedPlaceholder)) {
						t.Errorf("JSON encoding did not contain %s, got: %s", redactedPlaceholder, encoded)
					}
				})
			}
		})
	}
}
