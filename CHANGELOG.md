# Changelog

All notable changes to Imperium are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Changed
- The search at the top looks through people at HOP ID and through the content of every app (links, bio pages, images, notes). Results come in groups, People first, then one group per kind of content with a "See all" link. Each row has its own buttons: Suspend or Activate for a person, Hide, Disable, Unpublish or Delete for an item, and Open, Visit and Copy link. Each button opens the usual dialog with quick reasons. Finding and suspending someone, or hiding a link, now takes five steps from Today instead of seven: Today starts with the cursor in the search box on a computer, and / jumps there from any page. ↑ and ↓ move between results.
- Content is one list across apps, newest first, with a Kind filter (links, bio pages, images, notes ...), an App filter, the order (newest or oldest first) and "Show more". Each row has Visit, Copy link and the app's own actions. The list of one app is still there, with its bulk actions, behind the app chips.
- An app's settings are in groups (Site and search engines, Accounts and sign-in, Visitors without an account, Limits, Abuse protection, Alerts, Storage and connected services, Other), each with a plain name in the reader's language instead of the key. A yes/no setting is a switch that says On or Off, also when it is set on the server. A bar says when there are unsaved changes. The key and the server variable behind a setting are only in a "Technical details" fold for the owner.
- The settings groups are sub-tabs under the app's tabs, one group at a time, so the page no longer scrolls on and on. The group is in the address (`?group=limits`), so reload and Back keep it. All fields stay in one form with one Save: switching tabs keeps what was typed, and a dot marks a tab with unsaved changes. An app with one group has no tab row. Without JavaScript every group is shown on the page. Each group ends with its own "Technical details" fold for the owner.
- An extension page with two or more lists (LinkHop's bans and watch list, NoteHop's held and reserved names) shows them as sub-tabs, one list at a time, picked with `?t=`. "Show more" stays on the same list.
- On a phone, the cards of a list put each column name to the left of its value, with the first cell as the card's title. A page of 25 people, links or reports is about a third shorter.
- "1 days ago" reads "1 day ago".
- Imperium looks like the rest of the HOP family: the menu is a rounded card on the left, the top bar is a card, the active row is a pill, and the hub's colour sets (Classic, Mist, Sand) can be picked at the foot of the menu (stored in the same `hop_palette` cookie as the hub). A rose admin accent marks it as the control room.
- The menu names the jobs instead of the apps: Today, People, Content, Reports, Announcements, Apps, Problems, Feedback, Activity log. The per-app list moved to Apps.
- Today greets you and starts with one "Needs attention" row (open reports, new feedback, app problems, apps offline), each a link to the list.
- Reports is one queue across all apps, newest first, with the subject as a link (a small picture for an image file) and the app's own actions; "Dismiss" reads "Keep it (close report)". After an action you are back on the queue.
- Statuses, kinds and roles are words in every language ("Suspended", "LinkHop admin"), never keys. The activity log reads as sentences ("Signed in", "Changed LinkHop settings — reason"); the raw key, IP and JSON are in a "Technical details" fold for the owner.
- Dialogs open with one sentence that says what will happen, offer quick reasons, and the button carries the action's name. A bulk action asks for its reason once.
- Extension pages: one button and one dialog per action, asking only for what that action needs (Release asks for the name; the sub-path field is gone).
- People: filters apply when they change, the pager is at the top and the bottom, dates are relative ("3 days ago"), IDs are hidden, and on a phone the list is a stack of cards.
- Every content list has a Status choice (LinkHop and NoteHop had a text box to guess "disabled" in), and content types ("Gambar", "Album") and statuses are in the reader's language.
- An app's pages say "Working · version · Open site ↗" instead of "Healthy" and the raw address; "More" has one arrow; extension tables hide the internal id and show dates instead of ISO times.
- The footer is one plain sentence; the version shows to the owner only.

### Fixed
- An admin of one app (for example admin:pixelhop) no longer sees the owner of a link or image as a link to a person's page they are not allowed to open. The name is shown as plain text.
- Today opens within a few seconds when an app or HOP ID stops answering. It used to wait for each slow app in turn, which could take more than 40 seconds.
- Content and Settings say which app could not be reached when the apps are down, instead of "Nothing here".
- People › Role "owner" lists the owner again. HOP ID's own filter misses the owner set by `SUPERADMIN_EMAIL` (that account has no roles row); when it answers nothing, Imperium now looks through the unfiltered list and keeps the owners. The real fix belongs in HOP ID's users API.
- An item's page no longer repeats its creation time, no longer lists the raw list of actions, and leaves out empty values (`null`, `[]`). The uploader's IP address is shown to owners and admins only, as on Feedback. A local install on plain http can show the previews of apps on the same machine; an https server is unchanged.
- People list: "Email not confirmed" is shown in the Status column. It used to sit inside the email cell, which is cut to fit, so only "…" was left and the address looked cut off.
- The notice that tells a moderator or support person they cannot save an app's settings is a neutral information box, not the green banner used for "Done".
- Error pages answer with a real status (404 when something is not there, 502 when an app failed) and one plain sentence, for example "This item doesn't exist any more" or "PixelHop can't be reached right now. Try again in a minute." Raw codes such as `not_found`, `http_405` or a network error only appear in a "Technical details" fold, and only for the owner.
- Apps only links the pages an app really has. FileHop and PayHop no longer offer Content, Reports and Settings that ended in "http_405"; asking for such a page directly is a plain 404 that says the app doesn't offer it. The same goes for an extension page an app does not declare.
- An app without an admin connection (RemoteHop) has one page, reached from both its home tile and the side menu, that says it can't be managed here, whether it is up, with "Check again" and "Open site". Its tile says "Offline (can't be reached)" or "Can't be reached since 01:30 UTC" instead of a raw network error; working apps say "Working". The latency and the raw reason are in a tooltip for the owner.
- The first row of Apps is called "HOP ID (accounts)" and links to HOP ID's own page; LinkHop is listed once. The address and capability columns are gone (each app has an "Open site" link instead).
- Content lists: "Visit" and "Copy link" have a column of their own at the end of each row. They sat inside the title cell, which is cut to fit, so on a normal screen they could not be seen. The item's technical ID is no longer squeezed in next to its name (it stays on the item's own page). The number column now has a header ("Clicks", "Views" or "Size").
- Numbers use the separator of the reader's language: "1,532" in English, "1.532" in Indonesian or German. English used to show "1.532", which reads as one point five.
- The activity log no longer shows every successful sign-in, sign-out, app list refresh and "signed out by HOP ID" as a failure. Each row now has a Result column that says "Done" or "Failed" in words, so the colour is not the only sign. A refresh of the app list that HOP ID refused is written as failed, with the reason.
### Added
- Undo: after hiding, disabling or unpublishing an item, suspending or activating a person, or closing a LinkHop visitor report, a notice at the bottom of the page offers Undo for ten seconds. Undo sends the opposite action through the same checks and adds its own line to the activity log ("Undo: <reason>"). Nothing is offered where there is no way back (Delete, PixelHop and NoteHop reports). After a suspension the notice says that the API tokens taken away stay revoked.
- Settings in the menu foot, for the owner: it opens the settings of the first app, with a chip per app to switch.
- install.sh, update.sh and uninstall.sh: install Imperium next to a HOP hub (or with a new one). It registers itself at the hub as the hidden admin client (php artisan hop:app-add imperium), writes .env and start.sh, and runs a self-test. install-family.sh offers it as the admin panel.

## [1.3.0] - 2026-11-16

### Added
- **Feedback, in the menu.** A new page lists what people send from the feedback form on hel.ink, from every app, newest first. You can filter by app, type (problem, idea or other) and status (new, read, done). The menu shows how many reports are new. The list says clearly when HOP ID is unreachable or too old to have the inbox, and the other pages keep working.
- **One report, in full.** Each report shows the text exactly as written (no links are made from it), the screen and app version it came from, who sent it (or Guest), the browser and window size, and when it was read or finished. Opening a report marks it read. A screenshot is only fetched when you press "Show image".
- **Mark done, Reopen and Delete.** Owners, admins and moderators can mark a report done or open it again; owners and admins can also delete it, after confirming and giving a reason. Support can only look. An admin of one app sees only that app's reports. Done, reopen and delete are written to the audit trail with who did it and which report, never with the report text or the sender's address.
- **The sender's IP address is for owners and admins only.** Nobody else gets it in the page. After 30 days HOP ID removes it and the page says so.
- Nine languages for all of it. The notes for people who run HOP ID are in the protocol document, section 11.
- "Unpublish page" button for a visitor's report of a bio page (BioHop, Reports tab). Without this change the button would have shown the app's raw action name, "unpublish page", in every language. It now has a proper name in all nine languages. Pressing it asks for a reason, and from the bulk bar it also needs the confirmation tick, like the other buttons that hide content. BioHop then puts the page back to a draft and closes the report. Moderators, admins and owners (and the admin of that app) can press it; support only reads. Investigate and Close are unchanged.
- In the Reports list, a report of a bio page now shows which page it is about: its name (slug) and web address, or "page deleted" (in all nine languages) when the page is already gone. Before it read "bio_page 42", so a moderator could not tell which page "Unpublish page" would hide. Other reports read as before.

## [1.2.0] - 2026-11-12

### Added
- Announcements, in the HOP ID section: a list (state, level, app, paging, filters), a page for each, create and edit forms (title, text, level, app, publish and expiry time in UTC, "publish now"), publish, unpublish and delete (destructive) from the Actions menu. Every change asks for a reason, is refused on the server without one, and is written to the audit trail. Owners and admins may change announcements; moderators and support read them. Nine languages. This is what HOP ID's old `/admin/announcements` page did, so that page can be retired once HOP ID serves the new API.
- `docs/announcements-contract.md`: the admin API HOP ID has to offer for announcements (list, show, create, update, publish/unpublish/delete), in the style of its user API, and the role-parity gaps that need a change in HOP ID. `scripts/fakehop` serves it (from `internal/fakehub`, which the tests use too).

### Changed
- Announcement forms follow HOP ID's order: "publish now" is applied first, so "publish now, ends next week" no longer needs a publish date. The acting person is sent to HOP ID in the shape it requires (a number without leading zeros, `:<username>` only when the name has no space or hyphen).
- Aligned with what HOP ID really does (announcements API, role rules): the API's time formats, the expiry check against the submitted publish time, 409 on a draft whose end is past. The user's Sessions tab lists the account's API tokens (name, last use, created). The extra token revocation after a suspension is no longer shown as a failure if HOP ID refuses it. The "not yourself" checks compare ids as numbers (`026` is `26`), one at a time and in bulk. The state and level filters of the announcements list show translated labels.
- Changing a person's roles is for owners only, as on HOP ID's own admin page (it was any admin). The roles form asks for a reason; ownership is shown but cannot be given here (set `SUPERADMIN_EMAIL` on HOP ID).
- Suspending a person (one at a time or in bulk) also revokes their API tokens, as HOP ID's own page does (HOP ID now also ends their sessions in the same step); the token call is a second, audited step that is harmless when HOP ID has already done it.
- Suspending or deleting the account you are signed in with is refused.

## [1.1.0] - 2026-11-11

### Added
- PayHop joins the family: its mark, dashboard numbers (accounts and sessions; saved payment methods and bills are never shown), the PayHop card on a user, `fakehop` and the protocol note. The backup and restore scripts now cover the FileHop and PayHop databases and env files, and `tahap3-registry.sh` knows `payhop`.
- One admin frame for every app and for Users: a header (name, status, link), the same five tabs (Dashboard, Content, Reports, Settings, More), and three shared pages for lists, details and settings. The dashboard has fixed slots (up to five numbers, one chart, latest, open reports).
- Components: four button variants (primary, secondary, ghost, destructive), an Actions menu, a confirmation dialog that also works without JavaScript, a themed checkbox with a select-all that shows a partial state and a bar that counts the selection, a switch for on/off settings, and tabs.
- A user has tabs (Profile, Content, Sessions, Activity) and an Actions menu; paired actions (Suspend and Activate, Hide and Show) are one entry that fits the current state; each role has a one-line description.
- Long lists are paged (25 rows, Next at the top), Audit has one tab per source, and a list of an extension page can be searched and extended.
- `fakehop -bulk` serves long generated lists for layout checks.
- The sync script reads the hop-assets version from the manifest.
- Topbar: a compact language menu (globe + code, native names, Escape, click-outside and arrow keys), a one-button theme cycle (light, dark, system) and an account menu (profile, sign out), following the family chrome. Standard controls (8 px radius, 36 px high, 44 px on touch). They work without JavaScript through plain forms posting to `/prefs`.
- The language is now per reader: the `hop_lang` cookie, set by `POST /prefs`, picks one of the nine catalogue languages; `IMPERIUM_LANG` is only the default when there is no cookie (Telegram digests keep using it). The theme (`hop_theme`: light, dark, or system) is applied as `data-theme` on the page.
- Test that `appMark`, `kpiOrder` and the mark list in `scripts/sync-hop-assets.sh` match the embedded hop-assets manifest.

### Removed
- `scripts/deploy-notehop.sh`, an old deploy helper for a single app that nothing else called.

### Changed
- Every action on a row runs from its own form in a menu on that row; the bulk form no longer contains the table, so a row action and the bulk action never share fields. Actions that cannot be undone (delete, purge, take down, block an IP, clear custom CSS, release a slug) open a dialog that asks for a reason and, for accounts, the username; the server refuses them without the dialog's confirmation.
- The bulk bar appears over the table once rows are ticked and asks for confirmation and a reason in a dialog (the "I am sure" tick stays only without JavaScript).
- Tables keep one row per line, nothing overflows its box, the content area uses the screen, raw JSON wraps and stays folded, text is at least 12 px, and the sidebar runs the height of the page.
- Keys that apps report are labelled in the nine languages instead of printed raw.
- hop-assets v9 (manifest, floating tiles, marks) and the family table of the README.


### Fixed
- Every action in a row or detail Actions menu now opens the confirmation dialog with a required reason (only the irreversible ones are red), and the server refuses an empty reason for user, content and report actions, single and bulk, before anything is sent or logged; the reason of the bulk bar is required too.
- The extension actions `release`, `ban` and `remove` open a dialog (reason required) and need `ack=yes` on the server, like the other irreversible actions.
- An item URL that is not `http://` or `https://` is shown as plain text, not as a link; an item whose status is not a known one offers both halves of every pair (Hide and Show, ...); dialog ids carry the row index so two rows never share one.
- The action labels exist in all nine languages (they were only en and id).
- `tahap0-sudo.sh` checks the new sudoers file before it replaces the installed one, and the backup reads the service databases as the service user, not as root; if the install itself fails it says so, removes the temporary file and stops.

## [1.0.0] - 2026-11-10

### Added
- The sign-in page footer starts with the HOP ID mark and "Part of Hop Easy Link", linking to hel.ink.
- Nine languages: every catalog key exists in `en`, `zh-CN`, `de`, `id`, `ja`, `pt-BR`, `es`, `fr` and `ru`, and `IMPERIUM_LANG` selects any of them. Headings and field names that were written inside the templates (When, Actor, Owner, Email, Joined, Name, Status, and so on) now come from the catalog. A test checks that every language has every key.
- The user page and the role filter list `admin:<app>` for every app in the registry, plus any role the person already holds, so saving never drops a role the form does not know. Only an owner or a global admin can submit the form.
- An optional Clean interface style (flat neutral surfaces, solid bordered cards, quiet type and tabs), chosen on the account page. The HOP look stays the default.

### Changed
- New LinkHop and BioHop marks from hop-assets v6 (the embedded manifest and, where the app carries them, the home art and floating-tile copies).
- Controls follow the HOP control standard: one radius and one height for buttons, fields and search.
- Times are printed in UTC with the label "UTC" and a `datetime` attribute; a small script shows them in the reader's zone and names it. Without JavaScript the UTC text stays.
- The Settings table has a fixed layout (a label column, a field column capped at 30rem, a narrow column for numbers and switches) and stacks under 720 px. Descriptions are no longer printed in capitals. Without the right to save, the page says so and shows the values read-only.
- The bulk panel on the user, content and report lists starts on an empty action, and Apply stays disabled until a row is ticked and then names the count. The handlers count rows before judging the confirmation, so an empty submit is told "No rows selected."
- nginx sends each security header once.

### Fixed
- Signing out goes through HOP ID with `return=` set to Imperium's sign-in page, so the person ends up back on Imperium's own login.
- An `admin:<app>` no longer sees the whole hub's numbers (accounts, sign-ups, suspended accounts); HOP ID's `/stats` is fetched only for the hub-wide roles. Sync, Search and Settings are limited to the right roles.
- An alias stands in for the owner's username as well as the name and email: in the user list, on the user page and its title, and as the owner of content rows.
