package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// demoApp keeps the accounts and items of the fake PixelHop and NoteHop in memory, so an admin action on them shows
// on the next page and Undo has something to undo. The JSON is what the two apps send.
type demoApp struct {
	mu       sync.Mutex
	accounts []map[string]any
	items    []map[string]any
}

func fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": code})
}

func find(rows []map[string]any, id string, keys ...string) map[string]any {
	for _, row := range rows {
		for _, k := range keys {
			if row[k] == id && id != "" {
				return row
			}
		}
	}
	return nil
}

func hopAction(r *http.Request) (action, reason string, params map[string]any) {
	var q struct {
		Action, Reason string
		Params         map[string]any
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	return q.Action, q.Reason, q.Params
}

// list answers GET /hop/content for one type, narrowed by q and owner.
func (d *demoApp) list(w http.ResponseWriter, r *http.Request, total int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	typ, owner := r.URL.Query().Get("type"), r.URL.Query().Get("owner")
	rows := []map[string]any{}
	for _, it := range d.items {
		o, _ := it["owner"].(map[string]any)
		if (typ == "" || it["type"] == typ) && (owner == "" || o["sub"] == owner || o["id"] == owner) {
			rows = append(rows, maps.Clone(it))
		}
	}
	if owner != "" {
		total = len(rows)
	}
	pageQ(w, r, rows, total)
}

func (d *demoApp) item(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if it := find(d.items, r.PathValue("id"), "id"); it != nil {
		ok(w, it)
		return
	}
	fail(w, http.StatusNotFound, "not_found")
}

func (d *demoApp) itemAction(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	action, reason, _ := hopAction(r)
	it := find(d.items, r.PathValue("id"), "id")
	if it == nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	switch action {
	case "mark_nsfw":
		it["flags"], it["content_warning"], it["warning_reason"] = []string{"adult", "nsfw"}, "adult", reason
	case "mark_sensitive":
		it["flags"], it["content_warning"], it["warning_reason"] = []string{"sensitive"}, "sensitive", reason
	case "unmark_nsfw":
		it["flags"], it["content_warning"], it["warning_reason"] = []string{}, "none", ""
	case "hide":
		it["status"] = "hidden"
	case "unhide":
		it["status"] = "live"
	case "disable_inbox":
		it["inbox"] = false
	case "disable_watch":
		it["watch"] = false
	case "delete", "takedown", "ban_ip":
		d.items = slices.DeleteFunc(d.items, func(x map[string]any) bool { return x["id"] == it["id"] })
	}
	ok(w, map[string]any{"id": it["id"]})
}

func (d *demoApp) people(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	pageQ(w, r, d.accounts, len(d.accounts))
}

func (d *demoApp) person(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if u := find(d.accounts, r.PathValue("id"), "sub", "id"); u != nil {
		ok(w, u)
		return
	}
	fail(w, http.StatusNotFound, "not_found")
}

func (d *demoApp) personAction(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	action, reason, params := hopAction(r)
	u := find(d.accounts, r.PathValue("id"), "sub", "id")
	if u == nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	switch action {
	case "suspend", "lock", "activate":
		u["status"] = map[string]string{"suspend": "suspended", "lock": "locked", "activate": "active"}[action]
		u["status_note"], u["sessions"] = reason, 0
	case "set_quota":
		u["quota_bytes"] = params["quota_bytes"]
	case "warn":
		u["warning"] = params["text"]
	case "revoke_keys":
		u["api_keys"] = 0
	case "revoke_sessions":
		u["sessions"] = 0
	case "set_role":
		u["role"] = params["role"]
	case "delete_notes":
		u["notes"], u["notes_public"] = 0, 0
	case "reset_vault":
		if !strings.HasPrefix(u["id"].(string), "local:") {
			u["vault_set"], u["notes"], u["sessions"] = false, u["notes_public"], 0
		}
	case "purge":
		d.accounts = slices.DeleteFunc(d.accounts, func(x map[string]any) bool { return x["id"] == u["id"] && x["sub"] == u["sub"] })
	}
	ok(w, map[string]any{"action": action})
}

func pixelDemo() *demoApp {
	person := func(sub, username, name string, images, used int) map[string]any {
		return map[string]any{"sub": sub, "local_id": images, "email": username + "@example.test", "name": name, "username": username, "status": "active", "status_note": "", "role": "user", "warning": "",
			"quota_bytes": 1 << 30, "storage_bytes": used, "images": images, "albums": 3, "api_keys": 2, "webhooks": 0, "sessions": 2, "created_at": day(50) + "T09:00:00Z"}
	}
	return &demoApp{
		accounts: []map[string]any{person("26", "rani", "Rani Dewi", 148, 412_000_000), person("31", "budi", "Budi Santoso", 9, 61_000_000), person("40", "sari", "Sari", 31, 88_000_000), person("1", "helena", "Helena", 5, 9_000_000)},
		items: []map[string]any{
			{"id": "k3f9a", "type": "image", "title": "sunset.jpg", "owner": map[string]any{"sub": "26", "username": "rani", "name": "Rani Dewi"}, "status": "live", "size": 2_480_000, "views": 310, "created_at": day(0) + "T07:10:00Z", "url": "http://" + *pxAddr + "/i/k3f9a", "preview": "http://" + *pxAddr + "/t/k3f9a", "flags": []string{"listed"}, "content_warning": "none",
				"kind": "image", "mime": "image/jpeg", "width": 4032, "height": 3024, "expires": "2027-01-31T08:00:00Z", "album_id": "a1", "direct_url": "http://" + *pxAddr + "/d/k3f9a.jpg", "content_warning_locked": false},
			{"id": "p0q2z", "type": "image", "title": "IMG_2231.png", "owner": nil, "preview": "http://" + *pxAddr + "/t/p0q2z", "status": "hidden", "size": 5_100_000, "views": 12, "created_at": day(0) + "T05:42:00Z", "flags": []string{"adult", "nsfw"}, "content_warning": "adult", "warning_reason": "Nudity"},
			{"id": "m7x1c", "type": "image", "title": "menu.pdf", "owner": map[string]any{"sub": "40", "username": "sari", "name": "Sari"}, "status": "live", "size": 880_000, "views": 1_920, "created_at": day(1) + "T19:00:00Z", "flags": []string{}},
			{"id": "d4r8t", "type": "image", "title": "clip.mp4", "owner": map[string]any{"sub": "", "username": "", "name": "Studio Kecil"}, "status": "live", "size": 48_000_000, "views": 77, "created_at": day(2) + "T12:00:00Z", "flags": []string{"sensitive"}, "content_warning": "sensitive", "warning_reason": "Surgery footage"},
			{"id": "a1", "type": "album", "title": "Liburan Bali", "owner": map[string]any{"sub": "26", "username": "rani", "name": "Rani Dewi"}, "status": "public", "size": 420_000_000, "created_at": day(4) + "T10:00:00Z", "flags": []string{}},
		}}
}

func noteDemo() *demoApp {
	person := func(sub, id, username, name string, notes, public int, vault bool) map[string]any {
		return map[string]any{"sub": sub, "id": id, "username": username, "email": username + "@example.test", "display_name": name, "role": "user", "status": "active", "sso": sub != "", "vault_set": vault,
			"notes": notes, "notes_public": public, "sessions": 1, "created_at": day(44) + "T09:00:00Z"}
	}
	return &demoApp{
		accounts: []map[string]any{person("26", "26", "rani", "Rani Dewi", 64, 12, true), person("", "local:7", "tukang.spam", "Promo Kilat", 412, 412, false), person("40", "40", "sari", "Sari", 8, 0, true), person("", "local:9", "arsip", "Arsip Desa", 23, 20, false)},
		items: []map[string]any{
			{"id": "3120", "type": "note", "title": "(terenkripsi)", "owner": map[string]any{"sub": "26", "id": "26", "username": "rani"}, "status": "encrypted", "size": 2_048, "views": 3, "created_at": day(0) + "T08:00:00Z", "flags": []string{"lock_at", "watermark"}, "inbox": true, "watch": true,
				"encrypted": true, "password": false, "max_views": 5, "expires": "2027-01-31T08:00:00Z", "updated": day(0) + "T08:05:00Z", "last_open": day(0) + "T08:09:00Z",
				"links": []map[string]any{{"token": "rapat", "mode": "read"}, {"token": "rapat-tim", "mode": "edit"}}, "features": []string{"lock_at", "watermark"}},
			{"id": "3119", "type": "note", "title": "Daftar belanja", "owner": nil, "status": "public", "size": 512, "views": 41, "created_at": day(0) + "T06:30:00Z", "url": "http://" + *nhAddr + "/n/3119", "flags": []string{}, "inbox": false, "watch": false},
			{"id": "3118", "type": "note", "title": "Promo pinjaman kilat", "owner": map[string]any{"sub": "", "id": "local:7", "username": "tukang.spam"}, "status": "public", "size": 90_000, "views": 2_310, "created_at": day(1) + "T21:00:00Z", "flags": []string{}, "inbox": false, "watch": false},
			{"id": "f1", "type": "file", "title": "backup.zip", "owner": nil, "status": "encrypted", "size": 240_000_000, "created_at": day(2) + "T10:00:00Z"},
		}}
}
