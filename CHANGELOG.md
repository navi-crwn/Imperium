# Changelog

All notable changes to Imperium are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [1.5.0] - 2026-12-29 - Actions from the apps, and backups that speak up

### Added
- **A person, PixelHop account.** The Content tab has an Actions menu next to PixelHop: send a warning, change the storage limit, lock, suspend, sign out, delete API keys, or delete the PixelHop account with all its files. The dialog says how much the person loses, and deleting asks you to type the name. Warnings, storage limits, locks and suspensions can be undone.
- **A person, NoteHop account.** The same menu next to NoteHop: sign out, delete all notes, reset the vault, or delete the NoteHop account. Reset vault destroys the encrypted notes for good, so use it only when the vault key is lost. The dialog says how many notes go and how many stay.
- **NoteHop, People.** A list of every NoteHop account, also the ones made in NoteHop itself without a HOP ID, which could not be reached from Imperium before. Each account has a page with its actions. The owner of a note or picture links to it. NoteHop has no way to suspend an account without a HOP ID yet, and the page says so.
- **Admins of one app.** Somebody who is admin of only PixelHop or NoteHop can open the accounts of that app and act on them, without e-mail addresses. People who hold a role stay with the owner.
- **Content, warnings.** Pictures, albums and notes can be marked adult or sensitive, one at a time or in bulk. PixelHop and NoteHop show your reason to visitors, and the dialog says so. Undo brings back the earlier warning with its text.
- **Content and reports, NoteHop takedown.** When the note was a fixed copy and the note it was made from is still online with another text, the result shows that address, so you can check it too. It needs a NoteHop newer than 1.7.0.
- **Content, PixelHop pictures.** "Delete and block the file" removes a picture and keeps the same file from being uploaded again.
- **Content, NoteHop inbox.** "Allow inbox again" lets an owner switch a note's inbox back on after an admin turned it off. It needs a NoteHop that offers it.
- **A person, API keys.** The Profile tab counts the person's API keys, and the Sessions tab lists them with what each may do, when it was last used and when it expires, as far as HOP ID sends it. Keys an app made for itself, such as BioHop's key for shortening links, have their own list and are not counted with the person's. An older key without chosen permissions says "All links and bio pages".
- **Today and Apps, stopped background jobs.** When an app answers but its queue has stopped, its tile says so and Today lists it. E-mail, messages between apps and account deletions wait in that queue. Telegram gets one message after two checks in a row and one when the jobs run again. Apps that do not report a queue are left out.
- **Error pages.** A page that could not reach an app has a Try again button.
- **Backup, all apps.** The nightly backup now also holds the hub's and BioHop's uploaded files and .env (profile photos, feedback pictures, page pictures, audio, PDFs) and Imperium's database and settings. hop-restore.sh puts them back; older archives without them still restore. Run step 1 of scripts/tahap0-sudo.sh once: it adds the permissions to read these parts, and until then the backup names them as missing. Backups get larger by the size of those uploads.
- **Backup, server settings.** The archive also holds the parts the nginx sites include, every service and timer of the apps with a note of what was running, the scripts and crontabs that belong to them, and the settings of the off-site copy. A part the server does not have is named.
- **Backup, Telegram message.** When the nightly backup stops, or finishes with something missing, one message goes to the Telegram chat that Imperium already uses. The same happens when a backup cannot start because the one before it still runs.
- **Activity log, search and pages.** Find a line by who, what, the item or the reason. The HOP ID tab finds the lines about one id. Previous and Next lead through the whole log.

### Changed
- **Reports.** The queue of all apps shows 50 reports a page; with 400 open reports it was one page of 2 MB. An action the app does not offer for a report is refused instead of sent on.
- **An address that does not exist** gets a page in your language with a way back, not a bare "404 page not found".
- **IP addresses.** Only owners and admins see the address of an uploader, a reporter or somebody who signed in. Moderators, support and the admin of one app no longer find it in the technical details, the Sessions tab, the activity log or the list of blocked addresses. An address that somebody typed into a reason reads [IP] for them.
- **All pages, waiting time.** A page waits about 5 seconds for all apps together, then shows what it has and names the app that could not be read. This used to be up to 15 seconds for each app. An app that did not answer is not asked again for 30 seconds, so the next click does not wait too; Try again asks at once.
- **Actions, no answer.** When an app does not answer an action in time, the message says that it may have been carried out and links to the page where you can check. The activity log shows "No answer" for it. If nothing was sent, the message says that nothing was changed.
- **Bulk actions.** A bulk action stops at the first item without an answer and after one minute. The message says how many were done and how many were not sent, and the activity log lists the ones that were not sent.
- **Revoke API keys.** The dialog says what stops working: scripts, ShareX and other tools that use the keys. BioHop's own key goes too, and BioHop makes a new one when it needs it. The pages now say "API keys" instead of "API tokens".
- **Content, actions that fit.** A menu leaves out what would change nothing, such as a content warning the item already has, and "Release slug" for a note, which always failed. Reserved names are released under More, Names. An action Imperium does not know, for instance from a newer app, is not shown.
- **Content, dialogs.** Freeze, takedown, the inbox actions and "Delete and block the uploader's address" say what they do. The last one also deletes the picture and blocks the same file, which it did not mention.
- **scripts/tahap0-sudo.sh.** It asks for the e-mail address of the certificate, or takes it from CERT_EMAIL, and fills this server's Tailscale address into the nginx site. Both used to be written in the files of the repository.
- **install.sh.** Run over an Imperium that is already there, it copies the database before it touches the hub, and stops when that fails.
- **Sign-in page.** It says who can sign in: accounts with an admin, moderator or support role. It used to say owners and admins only. It asks for 2FA only when your install requires it, says "Tailscale" only on an install with two addresses, and no longer shows the version to people who are not signed in.
- **README and docs.** The README in all nine languages now covers the installer, the search, the announcements, the alerts and the backup, with how long copies are kept. It no longer says that the operator picks the language or that the fonts come from hel.ink: each reader picks a language in the top bar, and the fonts are part of Imperium. The feature list in docs is marked as ideas from the planning stage, and the LinkHop SEO settings it named do not exist. The protocol document matches what the apps do today.
- **update.sh.** The script stops before it changes anything when the database could not be copied. It used to go on and rebuild. Without sqlite3 the copy now includes the -wal file, which holds the newest changes. Run ./update.sh --no-backup to update without a copy.
- **Telegram messages.** They come in the language of IMPERIUM_LANG. Messages about apps and sign-ins were always in Indonesian; set IMPERIUM_LANG=id to keep that. An app is reported as down after two failed checks in a row, so one slow answer no longer sends two messages. After ten messages about errors within an hour the rest wait, and Problems lists them all.

### Fixed
- **Activity log, old lines.** Lines older than the newest 200 could not be reached: Show more jumped back to the first 25. Long lists under More had the same fault past 1,000 rows.
- **Database file.** Only the account that runs Imperium can read it; it holds the secrets of all apps. On installs made with install.sh every account on the computer could. Existing files are closed at the next start.
- **install.sh, run again.** It keeps the hub, port, address, database and language of the Imperium that is there. Without a flag it used to install a second hub and tell it the default port. With --port, --url, --lang, --data or --hub it changes them in .env too, and it does not start an empty database next to the old one.
- **install.sh and update.sh, special characters.** A secret or path with a quote, a backslash, a dollar sign or an ampersand is written to .env and read back unchanged. It used to come back in another form.
- **install.sh and update.sh, comments in .env.** A comment that begins with the name of a setting stays as it is, and the setting itself is changed. The new value used to go in place of the comment, so the old one stayed in use.
- **install.sh, a database that is not there.** When .env names a database whose disk is not connected, the script stops and says so. It used to make an empty one in its place.
- **install.sh, options.** An option without its value, such as --port at the end of the line, is named in the message. The script used to end with an error of the shell.
- **install.sh, port in use.** It also sees a port that a program of another user has, such as Docker, and suggests the next free one.
- **uninstall.sh without .env.** It takes the program away. It used to end without a word.
- **Lists on a phone.** The checkbox of a row can be ticked again, so bulk actions work there. The first cell of the row was covering it.
- **Reports, NoteHop.** Each report names the note and links to it, and the takedown dialog says what is deleted with it. The column was empty before.
- **update.sh, database not found.** When the folder of the database could not be reached, or IMPERIUM_DB was missing from .env, the script said there was no database yet and went on without a copy. It now says so only when that is certain and stops otherwise. Without IMPERIUM_DB it copies imperium.db, which is what the program uses.
- **uninstall.sh --purge.** Without IMPERIUM_DB in .env it left the database behind. It now deletes imperium.db, and names the path when the database is not found there.
- **Reports, Announcements and Feedback, long texts.** A long reason, title or message now wraps, so the date and the action menu stay on the screen. An app's own Reports page shows the whole reason, and so does the activity log, where one long reason used to push the result off the screen for every line.
- **Phones.** Reports and pages of people or files with a long name are no longer wider than the screen, and lists such as blocked addresses, apps, problems and an app's newest items are shown as cards.
- **Keyboard and contrast.** Closing the window of an action puts you back on the Actions menu it came from. Chips and warning numbers have enough contrast in the light theme. A chart is one stop for screen readers, with its values in the table below it.
- **Keyboard focus and high contrast.** The button, field or menu item you are on has a solid line around it in every theme; it was a faint shadow. With the system's high contrast colours the current tab, switches, the menu button and the state of an app can be seen again.
- **App settings, Save.** Only the settings you changed are sent, and the activity log says what each one was and what it is now. A page opened earlier used to undo what another admin had changed in the meantime. If somebody changed the same setting, nothing is saved and you see their value.
- **App settings, explanations.** Names and explanations are in your language for every app. BioHop's settings had no proper name, and the explanations came in English or Indonesian. The owner finds the app's own text under Technical details.
- **Content and Reports, end of the list.** Content stops at 200 items and an app's reports at 100. The page now says so, leads to the lists that go on, and writes 100+ on Today and Reports.
- **Content, oldest first.** It turns the items on the page around, and says that these are the newest ones. It used to mix items of several apps so that some were missing.
- **Page of an item, lists under More.** Fields, states and options have a name in your language, such as "Can be opened at most", "Frozen" or "Scheduled". Dates, sizes and lists read like the rest of the page, and an album links to its page. Many of them were English code names with the date or list as raw data.
- **Previews that cannot be loaded.** A neutral placeholder says so, for example when PixelHop does not hand out the pictures of a suspended account. You used to see the browser's broken picture.
- **An app's dashboard, open reports.** The list names what was reported and links to it. For PixelHop and NoteHop the links were empty.
- **Settings, a save that does not go through.** The form keeps everything you typed when somebody else changed the same setting in the meantime, when the app refuses a value, or when it does not answer. Next to each field it says what the setting is now. The typed text used to be gone.
- **Lists on a small laptop.** The name of an item or person stays readable. With long columns next to it, it shrank to two letters. Long names, titles, column headings and status chips take a second line. A list that still does not fit is shown as cards with all values, so the action button is never cut off.
- **Browser tab and app names.** The tab names the item and the page in your language. Announcements and Problems write LinkHop where they used to say linkhop.
- **Screen readers.** Every column, link and page has a name of its own, and a page has one main heading.
- **Numbers of a million or more.** They are written in full in settings, reports and links. They used to read 1e+06, also when a setting was saved.
- **People, roles.** The last role of a person can be taken away. With no role ticked HOP ID refused the change.
- **App pages, unexpected answers.** When an app answers in a form Imperium does not know, the page still opens. If a page cannot be made at all, you see a message with the menu around it, where there used to be only the words "internal error".
- **Feedback, pages.** Previous goes back one page from any page, and the page number stays right. From the third page on it used to jump to the first.
- **Sign-in after the session has ended.** Saving a form after the session had ended led to an error page once you had signed in. You now return to the page with the form and are told that nothing was sent.
- **Telegram, an app that is already down.** An app that was down before Imperium started, for example after the server was restarted, was never reported. It is now reported after the second failed check, and once only.
- **IMPERIUM_ALIASES.** The alias also covers the author of an announcement, the HOP ID tab of the activity log, admin notes, a person's activity, and names inside reasons in Imperium's own log. An account with an alias can be deleted: the dialog asked for the alias and then refused it.
- **More, blocked addresses.** For PixelHop the page no longer offers an end date or "Stop watching": PixelHop blocks an address for good and has no watch list. Every action there now needs a reason, and an action the app does not have is not sent.
- **Content, NoteHop.** The first words of a public note were used as the address of a picture, which gave a broken picture and put those words in the server's log. A note no longer links to a page that is gone because it has expired or was read as often as allowed.
- **Reports, people and bio blocks.** A finding about a person links to that person. A finding about one block of a bio page has no link. Both used to lead to a page that was not found.
- **Content, owner without a HOP ID.** The owner's name is shown. It used to say "guest".
- **Content, after a takedown.** After a takedown, or after blocking an uploader's address, you return to the list. Imperium used to open the page of the deleted item, which was not found.
- **People, somebody with a role.** An admin no longer gets Suspend, Activate and Delete for a person who holds a role. HOP ID keeps those for the owner, so the buttons could only fail. Signing the person out and revoking API keys still work.
- **Menu for an admin of one app.** Content and Reports are left out of the menu when the app has neither, as with FileHop and PayHop. The links led to a page that was not found.
- **A person, on a phone.** Sign-ins and API keys show as cards with the full text. The names and dates used to be cut off. The latest links are cards too, and a long address no longer makes My account wider than the screen.
- **Foot of the page.** The version reads v1.4.0. It used to read vv1.4.0.
- **Pages an older app does not have.** Content, Reports, Settings and the pages under More say that the app does not offer them. They used to say that an item had been deleted.
- **Indonesian, German and Spanish texts.** Every text says kamu, du and tú. A few still used Anda, Sie and usted.
- **Failed actions.** The message says in your language what happened and names the app. It used to end in a code such as not_found or bad_value. When an app fails halfway, the message links to the page where you can check. The code stays in the activity log.
- **Error messages.** Pages say in your language what went wrong with an app. Announcements, Feedback, an app's page and a person's page used to show the raw error, and an app's page said "HOP ID could not be reached" when it was the app.
- **Backup, nginx sites.** The archive holds the contents of the nginx sites. It used to hold only links to them when sites-enabled contains links, so a new server got no sites and the check of the archive failed there.
- **hop-restore.sh, when something fails.** It checks the new server before it stops anything. A part that fails no longer ends the whole run with the services stopped, and the script never says it is finished when something is missing. At the end, also after Ctrl+C, it lists what is back, what is not, which services are stopped and what to type next.
- **hop-restore.sh, services.** It puts back the services and timers of the archive, starts the ones that ran on the old server, and checks that they stay up and that every app answers. The background jobs of the hub and BioHop, which send their e-mail, were missing on a new server.
- **hop-restore.sh, database.** Tables that the archive does not know are gone after a restore, so going back after a failed update works. A database user that already exists gets the password from the restored .env. What was there before is copied to a folder in /root first. If the import is refused, also a second time, the script names the last complete copy and the command that puts it back.
- **hop-restore.sh, last check.** Every app gets 3 minutes to answer, because LinkHop's queue reports itself only every two minutes. While it waits, the script says for what.
- **Backup, stopped by a signal.** A backup that is stopped by a restart of the server or by kill removes the readable copies of the .env files and tells you. After a hard stop the next run does both. A second backup does not start while one is running. This also covers a backup that is killed while it copies the archive off-site.
- **Backup, off-site storage that does not answer.** Each off-site step has a time limit, 4 hours for the upload. After it the backup goes on, clears old local folders and names the step in its message. HOP_BACKUP_REMOTE_LIMIT sets another limit.
- **Backup, passwords with special characters.** A database password with a quote, a dollar sign, a hash or a backslash works for the backup and the restore.
- **Activity log.** An action is written to the activity log also when the browser was closed before the app answered, and a bulk action goes on to its end. A line that cannot be written goes to the server's log.
- **Restarting Imperium.** A restart waits for the action that is being carried out, so its line reaches the activity log.
- **Telegram alerts.** An alert about an app going down or coming back is also sent when somebody opened Today just before the check.
- **Backup, off-site copies.** The nightly backup now removes old off-site snapshots by its own rule: 14 daily, 8 weekly and 12 monthly ones stay. Until now none was ever removed, because each night's folder has a new name and restic counted every folder on its own. The first run after this update deletes all snapshots outside that rule from the off-site storage for good. To see which ones, first run the restic forget line of scripts/hop-backup.sh with --dry-run in place of --prune.
- **Backup, local folders.** Local backup folders older than 14 days are also cleared when the off-site copy fails. The script used to stop at that point, so old folders piled up for as long as the off-site storage was out of reach. A failed off-site copy is now a warning in the log and the script still ends with code 3.

## [1.4.0] - 2026-12-27 - One search, one content list and one report queue for every app

Imperium now looks like the rest of the HOP family, names its menu after the jobs you do, and lets you find and act on people and content across all apps from one place.

### Added
- **Undo.** After you hide, disable or unpublish an item, suspend or activate a person, or close a LinkHop visitor report, a notice at the bottom of the page offers Undo for ten seconds. Undo sends the opposite action through the same checks and adds its own line to the activity log ("Undo: <reason>"). Undo is not offered where there is no way back (Delete, and reports in PixelHop and NoteHop). After a suspension the notice says that the API tokens that were taken away stay revoked.
- **Settings in the menu foot.** The owner finds a Settings link at the foot of the menu. It opens the settings of the first app, with a chip for each app to switch between them.
- **Installing on your own server.** install.sh, update.sh and uninstall.sh install Imperium next to a HOP hub, or together with a new one. Imperium registers itself at the hub as the hidden admin client (php artisan hop:app-add imperium), writes .env and start.sh, and runs a self-test. install-family.sh offers it as the admin panel.

### Changed
- **Search.** The search box at the top looks through people at HOP ID and through the content of every app (links, bio pages, images, notes). Results come in groups: People first, then one group for each kind of content with a "See all" link. Each row has its own buttons: Suspend or Activate for a person; Hide, Disable, Unpublish or Delete for an item; and Open, Visit and Copy link. Each button opens the usual dialog with quick reasons. Finding and suspending someone, or hiding a link, now takes five steps from Today instead of seven. On a computer, Today opens with the cursor in the search box, and / jumps there from any page. The up and down arrow keys move between results.
- **Content.** Content is one list across all apps, newest first, with a Kind filter (links, bio pages, images, notes and more), an App filter, a choice of order (newest or oldest first) and "Show more". Each row has Visit, Copy link and the app's own actions. The list for a single app, with its bulk actions, is still there behind the app chips.
- **App settings, groups.** An app's settings are sorted into groups: Site and search engines, Accounts and sign-in, Visitors without an account, Limits, Abuse protection, Alerts, Storage and connected services, and Other. Each setting has a plain name in your language instead of its key. A yes/no setting is a switch that says On or Off, also when it is set on the server. A bar tells you when there are unsaved changes. The key and the server variable behind a setting are kept in a "Technical details" fold that only the owner sees.
- **App settings, tabs.** The settings groups are tabs under the app's tabs, and you see one group at a time, so the page no longer goes on and on. The group is part of the address (for example ?group=limits), so reloading the page or going back keeps it. All fields stay in one form with one Save button: switching tabs keeps what you typed, and a dot marks a tab with unsaved changes. An app with only one group has no tab row. Without JavaScript every group is shown on one page. Each group ends with its own "Technical details" fold for the owner.
- **Extension pages with several lists.** A page with two or more lists, such as LinkHop's bans and watch list or NoteHop's held and reserved names, shows each list in its own tab (picked with ?t= in the address). "Show more" stays on the same list.
- **Lists on a phone.** On a phone, each card in a list shows the column name to the left of its value, and the first cell becomes the card's title. A page of 25 people, links or reports is about a third shorter.
- **Dates.** "1 days ago" now reads "1 day ago".
- **Look.** Imperium now looks like the other HOP apps. The menu is a rounded card on the left, the top bar is a card, and the active row is a pill. You can pick the hub's colour sets (Classic, Mist, Sand) at the foot of the menu, and the choice is stored in the same hop_palette cookie the hub uses. A rose accent marks Imperium as the admin console.
- **Menu.** The menu is named after the jobs instead of the apps: Today, People, Content, Reports, Announcements, Apps, Problems, Feedback and Activity log. The list of apps moved to Apps.
- **Today.** Today greets you and starts with one "Needs attention" row (open reports, new feedback, app problems, apps offline). Each item links to its list.
- **Reports.** Reports is one queue across all apps, newest first. The subject is a link, with a small picture for an image file, and each report has the app's own actions. "Dismiss" now reads "Keep it (close report)". After an action you go back to the queue.
- **Words instead of keys.** Statuses, kinds and roles show as words in every language ("Suspended", "LinkHop admin"), never as keys. The activity log reads as sentences ("Signed in", "Changed LinkHop settings: reason"). The raw key, IP address and JSON are in a "Technical details" fold for the owner.
- **Dialogs.** Each dialog opens with one sentence saying what will happen and offers quick reasons, and its button carries the name of the action. A bulk action asks for the reason once.
- **Extension pages, actions.** Each action has one button and one dialog that asks only for what that action needs. Release asks for the name, and the sub-path field is gone.
- **People.** Filters apply as soon as you change them, the pager is at the top and at the bottom, dates are relative ("3 days ago"), IDs are hidden, and on a phone the list is a stack of cards.
- **Content status.** Every content list has a Status choice. LinkHop and NoteHop used to have a text box where you had to guess the word "disabled". Content types (such as "Gambar" and "Album") and statuses are shown in your language.
- **App pages.** An app's pages say "Working · version · Open site ↗" instead of "Healthy" and the raw address. "More" has one arrow. Extension tables hide the internal ID and show dates instead of ISO timestamps.
- **Footer.** The footer is one plain sentence, and only the owner sees the version.

### Fixed
- **Owner names for an admin of one app.** An admin of one app (for example admin:pixelhop) no longer sees the owner of a link or image as a link to a person's page they are not allowed to open. The name is shown as plain text.
- **Today.** The page opens within a few seconds when an app or HOP ID stops answering. It used to wait for each slow app in turn, which could take more than 40 seconds.
- **Content and Settings.** Both pages say which app could not be reached when the apps are down, instead of "Nothing here".
- **People, Role "owner".** Filtering by the owner role lists the owner again. HOP ID's own filter misses the owner set by SUPERADMIN_EMAIL, because that account has no row in the roles table. When the filter returns nothing, Imperium now looks through the unfiltered list and keeps the owners. The lasting fix belongs in HOP ID's users API.
- **Item page.** An item's page no longer shows its creation time twice or the raw list of actions, and it leaves out empty values (null, []). Only owners and admins see the uploader's IP address, as on Feedback. A local install on plain http can show the previews of apps on the same machine. An https server works as before.
- **People list, unconfirmed e-mail.** "Email not confirmed" now shows in the Status column. It used to sit inside the e-mail cell, which is cut to fit, so only "…" was left and the address looked cut off.
- **Settings for moderators and support.** The notice that says a moderator or support person cannot save an app's settings is now a neutral information box. It used to be the green banner used for "Done".
- **Error pages.** Error pages answer with a real status (404 when something is not there, 502 when an app failed) and one plain sentence, for example "This item doesn't exist any more" or "PixelHop can't be reached right now. Try again in a minute." Raw codes such as not_found, http_405 or a network error appear only in a "Technical details" fold, and only for the owner.
- **Apps, missing pages.** Apps now links only the pages an app has. FileHop and PayHop no longer offer Content, Reports and Settings pages that ended in "http_405". Opening such a page directly gives a plain 404 that says the app doesn't offer it. The same goes for an extension page an app does not declare.
- **Apps without an admin connection.** An app without one, such as RemoteHop, has one page, reached from its home tile and from the side menu. It says the app can't be managed here and whether it is up, with "Check again" and "Open site". Its tile says "Offline (can't be reached)" or "Can't be reached since 01:30 UTC" instead of a raw network error, and working apps say "Working". The owner sees the response time and the raw reason in a tooltip.
- **Apps, first row.** The first row of Apps is called "HOP ID (accounts)" and links to HOP ID's own page, and LinkHop is listed once. The address and capability columns are gone; each app has an "Open site" link instead.
- **Content lists, Visit and Copy link.** "Visit" and "Copy link" have their own column at the end of each row. They used to sit inside the title cell, which is cut to fit, so on a normal screen you could not see them. The item's technical ID is no longer squeezed in next to its name; it stays on the item's own page. The number column now has a header ("Clicks", "Views" or "Size").
- **Numbers.** Numbers use the separator of your language: "1,532" in English, "1.532" in Indonesian or German. English used to show "1.532", which reads as one point five.
- **Activity log, results.** Successful sign-ins, sign-outs, app list refreshes and "signed out by HOP ID" no longer show as failures. Each row has a Result column that says "Done" or "Failed" in words, so colour is not the only sign. A refresh of the app list that HOP ID refused is logged as failed, with the reason.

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
