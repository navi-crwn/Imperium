package app

import (
	"fmt"
	"strings"
	"testing"
)

// A list that stops says where it stops and where the rest is.
func TestListsSayWhereTheyEnd(t *testing.T) {
	e := newAnnEnv(t, "owner")
	var items, reports []string
	for i := range 200 {
		items = append(items, fmt.Sprintf(`{"id":"i%03d","type":"image","title":"pic-%03d.jpg","status":"visible","created":"2026-%02d-%02dT00:00:00Z"}`, i, i, 12-i/28, 28-i%28))
	}
	for i := range 100 {
		reports = append(reports, fmt.Sprintf(`{"id":%d,"reason":"spam","status":"open","created":"2026-12-01T00:00:00Z"}`, i+1))
	}
	pixelAnswers(t, e, map[string]string{
		"/hop/manifest": `{"app":"pixelhop","capabilities":["admin_api","reports"],"content_types":[{"type":"image","label":"Images","actions":["hide"]}],"actions":{"report":["dismiss"]}}`,
		"/hop/health":   `{"app":"pixelhop","db":"ok"}`, "/hop/content": "[" + strings.Join(items, ",") + "]", "/hop/reports": "[" + strings.Join(reports, ",") + "]",
	})
	_, first := e.get(t, "/content?app=pixelhop")
	if strings.Contains(first, "This list ends") || !strings.Contains(first, "n=50") {
		t.Error("the first page of the list says it ends")
	}
	_, last := e.get(t, "/content?app=pixelhop&n=200")
	if !strings.Contains(last, "This list ends after 200 items.") || !strings.Contains(last, `<a href="/apps/pixelhop/content">PixelHop</a>`) {
		t.Error("the list stops at 200 items without saying so")
	}
	// "Oldest first" is the same 25 items turned around, not the oldest of all, and it says so.
	_, old := e.get(t, "/content?app=pixelhop&sort=old")
	if !strings.Contains(old, "These are the newest 25 items, oldest first.") || !strings.Contains(old, "pic-000.jpg") || strings.Contains(old, "pic-025.jpg") || strings.Index(old, "pic-000.jpg") < strings.Index(old, "pic-024.jpg") {
		t.Error("oldest first: another list, or no word about what it holds")
	}
	for path, want := range map[string]string{
		"/reports":                             "Only 100 open reports of an app are shown at once. There may be more in: PixelHop.",
		"/apps/pixelhop/reports":               "Only 100 open reports of an app are shown at once. There may be more in: PixelHop.",
		"/apps/pixelhop/reports?status=closed": "This list ends after 100 reports. PixelHop may have more.",
		"/reports?app=pixelhop":                `<span class="count">100&#43;</span>`,
		"/":                                    `<span class="todo-n">100+</span>`,
	} {
		if _, page := e.get(t, path); !strings.Contains(page, want) {
			t.Errorf("%s does not say %q", path, want)
		}
	}
}
