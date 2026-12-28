# Imperium

**English** · [简体中文](README.zh-CN.md) · [Deutsch](README.de.md) · [Bahasa Indonesia](README.id.md) · [日本語](README.ja.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es.md) · [Français](README.fr.md) · [Русский](README.ru.md)

The admin panel and operations console for the HOP app family (LinkHop, BioHop, PixelHop, NoteHop, FileHop, PayHop). It is open source like the rest of the family, and **optional**: every app runs without it. You need it only if you want one place to manage the users, content, abuse reports, settings and health of all your apps.

What it does:

- Signs admins in through HOP ID (the hub, [HEL.ink](https://github.com/navi-crwn/HEL.ink)); only accounts with an admin role get in, with two-factor sign-in by default.
- Reads the list of apps from the hub and talks to each one through its signed admin API (the HOP App Protocol in `protocol/`).
- Shows health, numbers, users, content, abuse reports and settings per app, and groups the HTTP 500 errors the apps report.
- Searches people and content across all apps, with all content in one list and all reports in one queue. Actions on people, content and reports ask for a reason and are written to the activity log. After you hide or disable something or suspend somebody, you can undo it for ten seconds.
- Acts on people and content inside each app, as far as the app supports it: PixelHop accounts (warning, storage limit, lock, suspend, API keys, delete), NoteHop accounts (delete notes, reset the vault, delete), also accounts without a HOP ID in NoteHop, and content warnings.
- Publishes announcements, shows the feedback people send from the apps, and manages blocked IP addresses (LinkHop, PixelHop), blocked domains (LinkHop) and held names (NoteHop).
- Sends Telegram alerts if you set up a bot: an app goes down or comes back, its background jobs stop, somebody signs in or is refused, or a new error turns up.

What is in this repository:

- `cmd/imperium/`: the single Go server binary (web UI, signed server-to-server client)
- `internal/`: the application code
- `protocol/`: the HOP App Protocol, the admin API and webhook contract every app implements
- `docs/`: architecture notes, feature ideas from the planning stage and per-app admin inventories (written in Indonesian)
- `deploy/`: a hardened systemd unit, an environment example, and the nginx and Cloudflare tunnel files of the hel.ink production setup
- `scripts/`: backup and restore for the whole family (`hop-backup.sh`, `hop-restore.sh`, see [Backup](#backup)) and the hel.ink production setup scripts (`tahap*.sh`, `deploy-*.sh`)
- `install.sh`, `update.sh`, `uninstall.sh`: install Imperium next to your hub, update it and remove it

## Run it

The installer asks a few questions, builds Imperium, registers it at your hub (or installs a new hub with it) and tests the result. It needs Go 1.27 or newer.

```bash
curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
```

`./update.sh` copies the database first and then updates. `./uninstall.sh` removes the program and keeps your settings and data; with `--purge` it deletes those too. `--help` lists the options of each script.

To build it by hand you need Go 1.27 or newer, and a running hub with at least one app.

```bash
git clone https://github.com/navi-crwn/Imperium.git && cd Imperium
make build                       # writes bin/imperium
IMPERIUM_ADDR=127.0.0.1:8100 IMPERIUM_DB=imperium.db \
IMPERIUM_BASE_URL=http://127.0.0.1:8100 HOP_URL=http://localhost:8000 \
HOP_SSO_CLIENT=imperium HOP_SSO_SECRET=<32+ characters> ./bin/imperium
```

At the hub, set `HOP_CONTROL_URL` to Imperium's address and `HOP_SSO_SECRET_IMPERIUM` to the same secret, then run `php artisan db:seed --class='Database\Seeders\HopAppsSeeder' --force` there: it registers Imperium as a hidden app that may call the admin API. `make test` runs the tests.

On a server, use `deploy/imperium.service` (systemd, with its own user and a read-only system) and an environment file like `deploy/imperium.env.example`. That example carries the hel.ink production values; replace the addresses with yours. Keep Imperium off the open internet: put it behind a VPN (Tailscale, WireGuard) or an access proxy, and serve it over HTTPS. The `tahap*.sh` and `deploy-*.sh` scripts set up the hel.ink production server and are only examples; use `install.sh` for your own server.

## Self-hosting

<!-- self-hosting:start -->
Everything Imperium needs is in public repositories: no private repository, no token and no hel.ink account. The family guide has the details: [docs/self-hosting.md](https://github.com/navi-crwn/HEL.ink/blob/main/docs/self-hosting.md).

| Piece | For Imperium | What it does |
| --- | --- | --- |
| [HEL.ink](https://github.com/navi-crwn/HEL.ink) (hub, HOP ID) | **Required**: sign-in and the list of apps | Accounts and sign-in for every app |
| [Imperium](https://github.com/navi-crwn/Imperium) | This repository | Admin panel for the whole family; needs the hub |
| Family fonts and tiles | Nothing to install: they are part of Imperium | The look of the family; nothing is loaded from hel.ink |

- **Install order**: the [hub](https://github.com/navi-crwn/HEL.ink), then the apps, then Imperium.
- **Minimum settings**: `IMPERIUM_BASE_URL`, `IMPERIUM_DB`, `HOP_URL`, `HOP_SSO_CLIENT=imperium`, `HOP_SSO_SECRET`; at the hub: `HOP_CONTROL_URL`, `HOP_SSO_SECRET_IMPERIUM`.
- **Alone or in the family**: Imperium alone does nothing: it manages a hub and the apps registered there. Keep it off the open internet (VPN or access proxy).
<!-- self-hosting:end -->

## Backup

`scripts/hop-backup.sh` puts the whole family into one archive. On hel.ink it runs every night. The archive holds:

- the databases of all apps: the one the hub, LinkHop and BioHop share, and those of PixelHop, NoteHop, FileHop, PayHop and Imperium itself
- the uploaded files of the hub (profile photos, feedback pictures), LinkHop and BioHop, and PixelHop's pictures
- the `.env` file of every app, encrypted with GnuPG, and the server's nginx, systemd and cron settings

Archives stay on the server for 14 days. If you set up a [restic](https://restic.net) repository, each archive also goes off-site, where 14 daily, 8 weekly and 12 monthly copies are kept. When a backup stops, cannot start because the one before it still runs, or has something missing, a message goes to Imperium's Telegram chat. Uploading has a time limit of 4 hours, so off-site storage that does not answer cannot hold up the next backup. `hop-restore.sh verify <folder>` checks an archive without changing anything, and `hop-restore.sh apply <folder>` puts it back. The code and the programs of the apps have to be on the new server first; `apply` checks that before it stops anything. A part that fails does not hold up the others. At the end you read what is back, what is not, which services are stopped and what to type next. The exit code is 0 only when everything is back.

The scripts use the folders of the hel.ink server, so change the paths to yours. The `.env` files are only encrypted when `~/.config/hop/backup-passphrase` exists; without it the script warns you. The database copies are not encrypted on the server, so keep the backup folder private.

## Languages

Every page is available in all nine languages of the HOP family (`en`, `zh-CN`, `de`, `id`, `ja`, `pt-BR`, `es`, `fr`, `ru`). Each reader picks one in the language menu of the top bar, and the browser remembers it. `IMPERIUM_LANG` (see `deploy/imperium.env.example`) sets the language for readers who have not picked one, and of the Telegram messages; the default is `en`. Unknown values fall back to English, and the page's `<html lang>` always matches the language in use.

A test checks that each language has every text. Product names, HOP ID, 2FA, IP, JSON, slug and ISO are not translated.

## Problems (HTTP 500 reports)

HOP apps report every HTTP 500 they serve to `POST /hop/notify` on Imperium's loopback listener, signed with the app's own registry secret (details, payload and limits: `protocol/PROTOCOL.md` section 10). Identical errors are grouped and shown on the **Problems** page (the badge counts groups that are still new); an admin can acknowledge, resolve, mute (with a reason) or reopen a group, and every action is written to the activity log. Occurrences are kept 30 days, groups 90 days and resolved groups 30 days. Telegram gets at most one message per group per `IMPERIUM_NOTIFY_COOLDOWN_MINUTES` (default 60), with the app, the error and the route but no user data. The database migrates itself on start (`schema_version`). To try it locally: `scripts/fakehop` plus `NOTIFY_SECRET=... go run ./scripts/notifysend`.

## HOP family

<!-- hop-family:start -->
<!-- Generated from HEL.ink resources/hop-assets/apps.source.json; edit there, then run scripts/hop_assets.py build. -->
| App | Address | Repository | What it does |
| --- | --- | --- | --- |
| **HOP ID** | [hel.ink](https://hel.ink) · accounts at `hub.hel.ink` | [navi-crwn/HEL.ink](https://github.com/navi-crwn/HEL.ink) | One account for every HOP app. |
| **LinkHop** | [link.hel.ink](https://link.hel.ink) · `hel.ink/l/…` | [navi-crwn/LinkHop](https://github.com/navi-crwn/LinkHop) | Short links, QR codes and click analytics. |
| **BioHop** | [bio.hel.ink](https://bio.hel.ink) · `hel.ink/b/…` | [navi-crwn/BioHop](https://github.com/navi-crwn/BioHop) | One link-in-bio page for everything you do. |
| **PixelHop** | [pixel.hel.ink](https://pixel.hel.ink) · `p.hel.ink/…` | [navi-crwn/PixelHop](https://github.com/navi-crwn/PixelHop) | Image hosting with albums and direct links. |
| **NoteHop** | [note.hel.ink](https://note.hel.ink) · `n.hel.ink/…` | [navi-crwn/NoteHop](https://github.com/navi-crwn/NoteHop) | Encrypted notes you share with a link. |
| **FileHop** | [file.hel.ink](https://file.hel.ink) | [navi-crwn/FileHop](https://github.com/navi-crwn/FileHop) | Convert files in your browser; nothing is uploaded. |
| **PayHop** | [pay.hel.ink](https://pay.hel.ink) | [navi-crwn/PayHop](https://github.com/navi-crwn/PayHop) | Make a payment QR and split a bill; nothing leaves your browser. |
| **Imperium** | not public-facing: optional, for admins | [navi-crwn/Imperium](https://github.com/navi-crwn/Imperium) | The HOP control panel. |
<!-- hop-family:end -->

## Security and license

Found a vulnerability? Report it privately through GitHub's security advisories for this repository: [github.com/navi-crwn/Imperium/security/advisories](https://github.com/navi-crwn/Imperium/security/advisories). Imperium is released under the [MIT license](LICENSE).
