package app

import (
	"strings"
	"testing"
)

func TestVisitButtonsOnlyForWebAddresses(t *testing.T) {
	if got := visitButtons("en", "javascript:alert(1)"); got != "" {
		t.Fatalf("a javascript: address got buttons: %s", got)
	}
	if got := visitButtons("en", ""); got != "" {
		t.Fatalf("an empty address got buttons: %s", got)
	}
	got := string(visitButtons("id", `https://hel.ink/x?a=1&b="2"`))
	for _, want := range []string{`target="_blank"`, `rel="noopener noreferrer"`, `&amp;b=&#34;2&#34;`, `Kunjungi`, `Salin tautan`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, `"2"`) {
		t.Errorf("quotes not escaped: %s", got)
	}
}
