package locationexperience_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

func TestParseSearchTextAcceptsTrimmedText(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "two code points", raw: "Ou", want: "Ou"},
		{name: "hundred code points", raw: strings.Repeat("a", 100), want: strings.Repeat("a", 100)},
		{name: "hundred multibyte code points", raw: strings.Repeat("ñ", 100), want: strings.Repeat("ñ", 100)},
		{name: "surrounding whitespace is trimmed before counting", raw: " \t" + strings.Repeat("a", 100) + "\n ", want: strings.Repeat("a", 100)},
		{name: "accents and inner spaces", raw: "  San Martiño de Ourense ", want: "San Martiño de Ourense"},
		{name: "decomposed accent is preserved", raw: "Martiño", want: "Martiño"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, err := locationexperience.ParseSearchText(tt.raw)
			if err != nil {
				t.Fatalf("ParseSearchText() error = %v", err)
			}
			if got := text.Value(); got != tt.want {
				t.Fatalf("Value() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseSearchTextRejectsInvalidText(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "whitespace only", raw: " \t\n "},
		{name: "one code point after trimming", raw: "  ñ  "},
		{name: "hundred and one code points", raw: strings.Repeat("ñ", 101)},
		{name: "invalid UTF-8", raw: "Ou\xffrense"},
		{name: "inner tab", raw: "Our\tense"},
		{name: "inner newline", raw: "Our\nense"},
		{name: "NUL", raw: "Our\x00ense"},
		{name: "DEL", raw: "Our\x7fense"},
		{name: "C1 control", raw: "Our\u0085ense"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, err := locationexperience.ParseSearchText(tt.raw)
			if !errors.Is(err, locationexperience.ErrInvalidSearch) {
				t.Fatalf("ParseSearchText() error = %v, want ErrInvalidSearch", err)
			}
			if text.Value() != "" {
				t.Fatalf("Value() = %q, want empty on rejection", text.Value())
			}
		})
	}
}

func TestParseSearchTextErrorsNeverEchoInput(t *testing.T) {
	const sentinel = "Zzsentinelzz"
	for _, raw := range []string{
		sentinel + strings.Repeat("x", 100),
		sentinel + "\x00",
		sentinel + "\xff",
	} {
		_, err := locationexperience.ParseSearchText(raw)
		if err == nil {
			t.Fatalf("ParseSearchText(%q) error = nil", raw)
		}
		if strings.Contains(err.Error(), sentinel) {
			t.Fatalf("error %q echoes the search text", err)
		}
	}
}

func TestSearchTextFormattingIsRedacted(t *testing.T) {
	const sentinel = "Zzsentinelzz"
	text, err := locationexperience.ParseSearchText(sentinel)
	if err != nil {
		t.Fatalf("ParseSearchText() error = %v", err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		if got := fmt.Sprintf(verb, text); strings.Contains(got, sentinel) {
			t.Fatalf("Sprintf(%s) = %q, leaks the search text", verb, got)
		}
	}
	request := struct{ Text locationexperience.SearchText }{Text: text}
	if got := fmt.Sprintf("%+v", request); strings.Contains(got, sentinel) {
		t.Fatalf("Sprintf of an enclosing struct = %q, leaks the search text", got)
	}
}

func TestSearchProvincesFollowFixedOrder(t *testing.T) {
	want := [...]locationexperience.SearchProvince{
		locationexperience.ProvinceACoruna,
		locationexperience.ProvinceLugo,
		locationexperience.ProvinceOurense,
		locationexperience.ProvincePontevedra,
	}
	if got := locationexperience.SearchProvinces(); got != want {
		t.Fatalf("SearchProvinces() = %v, want %v", got, want)
	}
}
