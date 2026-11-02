package ngbeclassification

import "testing"

func TestClassifyPermitsDocumentedFamilies(t *testing.T) {
	for _, code := range []string{"2.1.1", "2.1.8", "4.1", "4.1.1", "5.2", "5.10.3", "6.1", "6.9.9"} {
		t.Run(code, func(t *testing.T) {
			if got := Classify(code); got != Permitted {
				t.Fatalf("Classify(%q) = %v; want Permitted", code, got)
			}
		})
	}
}

func TestClassifyExcludesDocumentedFamilies(t *testing.T) {
	for _, code := range []string{"1.1", "1.2.3", "2.2.1", "2.2.4", "2.3.1", "3.1", "3.3.2"} {
		t.Run(code, func(t *testing.T) {
			if got := Classify(code); got != Excluded {
				t.Fatalf("Classify(%q) = %v; want Excluded", code, got)
			}
		})
	}
}

// A code outside the documented families, or not of their dotted decimal
// shape, is unknown even when its leading digits look permitted.
func TestClassifyTreatsOtherCodesAsUnknown(t *testing.T) {
	codes := map[string]string{
		"empty":                    "",
		"family digit only":        "4",
		"bare parent family":       "2",
		"undivided family 2.1":     "2.1",
		"undocumented 2.x":         "2.4.1",
		"undocumented family":      "7.1",
		"zero level":               "0",
		"zero first level":         "0.1",
		"zero later level":         "4.0",
		"leading zero first level": "04.1",
		"leading zero later level": "4.01",
		"leading zero third level": "2.1.08",
		"multi-digit family":       "10.1",
		"trailing dot":             "4.",
		"empty middle level":       "4..1",
		"leading dot":              ".4.1",
		"trailing dot after level": "4.1.",
		"letter level":             "4.a",
		"trailing space":           "4.1 ",
		"leading space":            " 4.1",
		"comma separator":          "4,1",
		"sign":                     "+4.1",
		"non-ASCII digit":          "4.١",
		"name":                     "Monte",
		"four levels permitted":    "4.1.1.1",
		"four levels 2.1":          "2.1.8.1",
		"four levels excluded":     "3.1.1.1",
		"many levels":              "4.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1.1",
	}
	for name, code := range codes {
		t.Run(name, func(t *testing.T) {
			if got := Classify(code); got != Unknown {
				t.Fatalf("Classify(%q) = %v; want Unknown", code, got)
			}
		})
	}
}

func TestClassZeroValueIsUnknown(t *testing.T) {
	var class Class
	if class != Unknown {
		t.Fatalf("zero Class = %v; want Unknown", class)
	}
}
