package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/cmd/imperium/webfs"
)

// Imperium says "kamu" in Indonesian, "du" in German and "tú" in Spanish, in every text. The formal word beside the
// informal one reads as if two people wrote the page.
var formalWords = map[string]*regexp.Regexp{
	"id": regexp.MustCompile(`\bAnda\b`),
	// "Sie" also means they and she, so only the formal address: with a verb before it, or "Sie haben" at the start.
	"de": regexp.MustCompile(`\b(Ihr|Ihre|Ihren|Ihrem|Ihrer|Ihres|Ihnen)\b|[a-zäöüß,] Sie\b|^Sie (haben|sind|können|müssen|dürfen)\b`),
	"es": regexp.MustCompile(`(?i)\busted(es)?\b|^Su |^Ha |\b(ha iniciado|inicie|elija|escriba|marque|revise|consulte|seleccione|inténtelo|introduzca|y vuelva a|compruebe|confirme esta|pulse|haga|active primero)\b`),
}

func TestEveryTextUsesTheInformalAddress(t *testing.T) {
	for l, re := range formalWords {
		for k, v := range catalog[l] {
			if w := re.FindString(v); w != "" {
				t.Errorf("%s %s: %q in %q", l, k, w, v)
			}
		}
	}
	// Indonesian outside the catalog: scripts, deploy files, documents.
	root := filepath.Join("..", "..")
	for _, pattern := range []string{"*.sh", "README.id.md", "scripts/*.sh", "deploy/*", "docs/*.md"} {
		files, _ := filepath.Glob(filepath.Join(root, pattern))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue // a folder
			}
			for i, line := range strings.Split(string(b), "\n") {
				if formalWords["id"].MatchString(line) {
					t.Errorf("%s:%d says Anda", f, i+1)
				}
			}
		}
	}
	tpl, _ := fs.Glob(webfs.FS, "web/templates/*.html")
	for _, f := range tpl {
		if b, _ := fs.ReadFile(webfs.FS, f); formalWords["id"].Match(b) {
			t.Errorf("%s says Anda", f)
		}
	}
}
