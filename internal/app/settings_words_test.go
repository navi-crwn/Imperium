package app

import (
	"strings"
	"testing"
)

// The settings the HOP apps send, read from their code: PixelHop hopSettingSchema and hopSettings, NoteHop
// settingsList, BioHop HopBioController, LinkHop HopContentController. "+" marks the ones whose name does not say
// everything and that carry an explanation.
var appSettings = map[string]string{
	"pixelhop": "guest_uploads guest_album_max+ guest_daily_max+ guest_ttl_days+ registration share_storage+ read_only+ announcement+ seo_title seo_description " +
		"max_upload_mb max_media_mb guest_max_mb max_batch default_quota_mb+ inactive_days+ uploads_per_minute storage google_sign_in turnstile ai_tools",
	"notehop": "registration announcement+ file_mb+ files_total_mb file_ttl_hours files_account_mb+ files_ip_mb guest_notes_ip+ ssh telegram private_hooks ai+ " +
		"rate_create_per_min+ rate_write_per_min+ rate_upload_per_min+ rate_report_per_hour",
	"biohop": "bio.slug_min_length bio.max_pages_per_user bio.max_blocks_per_page bio.allow_custom_css bio.upload_total_mb+ bio.sweep_uploads+ session_lifetime_min",
	"linkhop": "alerts.server_error_email+ guest_link_max_days guest_link_idle_days retired_slug_days bio_slug_min_length abuse.threshold_disable " +
		"abuse.threshold_suspend_user abuse.register_per_ip_per_hour turnstile safe_browsing urlhaus google_login session_lifetime_min",
}

// An app sends its description in one language. For the settings the HOP apps have, Imperium says it in the reader's.
func TestSettingsSpeakTheReadersLanguage(t *testing.T) {
	const said = "Kata aplikasi itu sendiri (SOME_VARIABLE)"
	for app, keys := range appSettings {
		for _, key := range strings.Fields(keys) {
			key, help := strings.TrimSuffix(key, "+"), strings.HasSuffix(key, "+")
			label, words := map[string]bool{}, map[string]bool{}
			for _, l := range langOrder {
				g := settingGroups(l, app, []SettingDef{{Key: key, Description: said}})
				if len(g) != 1 || g[0].Key == "" || g[0].Key == "bio" {
					t.Fatalf("%s %s is in no group with a name", app, key)
				}
				r := g[0].Rows[0]
				if setText(l, "setkey", app, key) == "" {
					t.Errorf("%s: %s %s has no name", l, app, key)
				}
				if (r.Help != "") != help || strings.Contains(r.Help, "Kata") {
					t.Errorf("%s: %s %s: help %q", l, app, key, r.Help)
				}
				if r.Said != "Kata aplikasi itu sendiri" || r.Env != "SOME_VARIABLE" {
					t.Errorf("%s: %s %s: the owner's details lost the app's own words: %q %q", l, app, key, r.Said, r.Env)
				}
				label[r.Label], words[r.Help] = true, true
			}
			if len(label) < 5 && key != "turnstile" && key != "urlhaus" && key != "ssh" && key != "telegram" && key != "safe_browsing" {
				t.Errorf("%s %s: the name is the same in most languages: %v", app, key, label)
			}
			if help && len(words) != len(langOrder) {
				t.Errorf("%s %s: %d different explanations in %d languages", app, key, len(words), len(langOrder))
			}
		}
	}
	// A setting Imperium does not know keeps the app's own words.
	if r := settingGroups("de", "pixelhop", []SettingDef{{Key: "brand_new", Description: said}})[0].Rows[0]; r.Help != "Kata aplikasi itu sendiri" || r.Label != "Brand new" {
		t.Errorf("an unknown setting: %+v", r)
	}
}
