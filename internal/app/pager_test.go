package app

import (
	"net/url"
	"testing"
)

// Next, Next, Previous, Previous walks back to the first page with the filters kept, and numbers the pages.
func TestPagerTrailGoesBackPageByPage(t *testing.T) {
	q := url.Values{"q": {"cat"}}
	if prevURL("/x", q) != "" || pageNumber(q) != 1 {
		t.Fatal("the first page has no previous page and is page 1")
	}
	p2, _ := url.Parse(cursorURL("/x", q, "c2"))
	v2 := p2.Query()
	if v2.Get("cursor") != "c2" || v2.Get("q") != "cat" || pageNumber(v2) != 2 {
		t.Fatalf("page 2: %s", p2)
	}
	p3, _ := url.Parse(cursorURL("/x", v2, "c3"))
	v3 := p3.Query()
	if pageNumber(v3) != 3 {
		t.Fatalf("page 3: %s", p3)
	}
	back2, _ := url.Parse(prevURL("/x", v3))
	if back2.Query().Get("cursor") != "c2" || pageNumber(back2.Query()) != 2 || back2.Query().Get("q") != "cat" {
		t.Fatalf("back from 3: %s", back2)
	}
	back1, _ := url.Parse(prevURL("/x", back2.Query()))
	if back1.Query().Get("cursor") != "" || back1.Query().Has("prev") || back1.Query().Get("q") != "cat" {
		t.Fatalf("back from 2 should be the first page: %s", back1)
	}
	// An old bookmark with a cursor but no trail goes back to the first page and has no number.
	old := url.Values{"cursor": {"c9"}}
	if prevURL("/x", old) != "/x" || pageNumber(old) != 0 {
		t.Fatalf("old bookmark: %q %d", prevURL("/x", old), pageNumber(old))
	}
}
