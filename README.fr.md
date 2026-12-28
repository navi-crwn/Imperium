# Imperium

[English](README.md) · [简体中文](README.zh-CN.md) · [Deutsch](README.de.md) · [Bahasa Indonesia](README.id.md) · [日本語](README.ja.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es.md) · **Français** · [Русский](README.ru.md)

Le panneau d'administration et la console d'exploitation de la famille d'apps HOP (LinkHop, BioHop, PixelHop, NoteHop, FileHop, PayHop). Il est open source comme le reste de la famille, et **facultatif** : chaque app fonctionne sans lui. Vous n'en avez besoin que si vous voulez un seul endroit pour gérer les utilisateurs, le contenu, les signalements d'abus, les réglages et l'état de santé de toutes vos apps.

Ce qu'il fait :

- Connecte les admins via HOP ID (le hub, [HEL.ink](https://github.com/navi-crwn/HEL.ink)) ; seuls les comptes avec un rôle admin peuvent entrer, avec une connexion à deux facteurs par défaut.
- Lit la liste des apps depuis le hub et communique avec chacune via son API d'administration signée (le HOP App Protocol dans `protocol/`).
- Affiche par app l'état de santé, les chiffres, les utilisateurs, le contenu, les signalements d'abus et les réglages, et regroupe les erreurs HTTP 500 signalées par les apps.
- Recherche des personnes et du contenu dans toutes les apps, avec tout le contenu dans une liste et tous les signalements dans une file. Les actions sur les personnes, le contenu et les signalements demandent un motif et sont inscrites au journal d'activité. Après avoir masqué ou désactivé quelque chose, ou suspendu quelqu'un, vous pouvez annuler pendant dix secondes.
- Agit sur les personnes et le contenu dans chaque app, dans la mesure où l'app le permet : comptes PixelHop (avertissement, limite de stockage, verrouillage, suspension, clés API, suppression), comptes NoteHop (supprimer les notes, réinitialiser le coffre, suppression), y compris les comptes NoteHop sans HOP ID, et avertissements de contenu.
- Publie des annonces, affiche les retours que les gens envoient depuis les apps, et gère les adresses IP bloquées (LinkHop, PixelHop), les domaines bloqués (LinkHop) et les noms retenus (NoteHop).
- Envoie des alertes Telegram si vous configurez un bot : une app tombe ou revient, ses tâches de fond s'arrêtent, quelqu'un se connecte ou est refusé, ou une nouvelle erreur apparaît.

Contenu de ce dépôt :

- `cmd/imperium/` : l'unique binaire serveur Go (interface web, client serveur à serveur signé)
- `internal/` : le code de l'application
- `protocol/` : le HOP App Protocol, le contrat de l'API d'administration et des webhooks que chaque app implémente
- `docs/` : notes d'architecture, idées de fonctionnalités de la phase de planification et inventaires d'administration par app (rédigés en indonésien)
- `deploy/` : une unité systemd renforcée, un exemple d'environnement, et les fichiers nginx et de tunnel Cloudflare de l'installation de production de hel.ink
- `scripts/` : sauvegarde et restauration de toute la famille (`hop-backup.sh`, `hop-restore.sh`, voir [Sauvegarde](#sauvegarde)) et les scripts d'installation de la production de hel.ink (`tahap*.sh`, `deploy-*.sh`)
- `install.sh`, `update.sh`, `uninstall.sh` : installent Imperium à côté de votre hub, le mettent à jour et le suppriment

## Lancer Imperium

L'installateur pose quelques questions, compile Imperium, l'enregistre sur votre hub (ou installe un nouveau hub avec lui) et teste le résultat. Il lui faut Go 1.27 ou plus récent.

```bash
curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
```

`./update.sh` copie d'abord la base de données, puis met à jour. `./uninstall.sh` supprime le programme et garde vos réglages et vos données ; avec `--purge`, il les supprime aussi. `--help` affiche les options de chaque script.

Pour le compiler à la main, il vous faut Go 1.27 ou plus récent, et un hub en fonctionnement avec au moins une app.

```bash
git clone https://github.com/navi-crwn/Imperium.git && cd Imperium
make build                       # writes bin/imperium
IMPERIUM_ADDR=127.0.0.1:8100 IMPERIUM_DB=imperium.db \
IMPERIUM_BASE_URL=http://127.0.0.1:8100 HOP_URL=http://localhost:8000 \
HOP_SSO_CLIENT=imperium HOP_SSO_SECRET=<32+ caractères> ./bin/imperium
```

Sur le hub, mettez l'adresse d'Imperium dans `HOP_CONTROL_URL` et le même secret dans `HOP_SSO_SECRET_IMPERIUM`, puis lancez-y `php artisan db:seed --class='Database\Seeders\HopAppsSeeder' --force` : cette commande enregistre Imperium comme une app cachée autorisée à appeler l'API d'administration. `make test` lance les tests.

Sur un serveur, utilisez `deploy/imperium.service` (systemd, avec son propre utilisateur et un système en lecture seule) et un fichier d'environnement comme `deploy/imperium.env.example`. Cet exemple contient les valeurs de production de hel.ink ; remplacez les adresses par les vôtres. Gardez Imperium hors de l'internet public : placez-le derrière un VPN (Tailscale, WireGuard) ou un proxy d'accès, et servez-le en HTTPS. Les scripts `tahap*.sh` et `deploy-*.sh` installent le serveur de production de hel.ink. Ce ne sont que des exemples ; pour votre propre serveur, utilisez `install.sh`.

## Auto-hébergement

<!-- self-hosting:start -->
Tout ce dont Imperium a besoin se trouve dans des dépôts publics : aucun dépôt privé, aucun jeton et aucun compte hel.ink. Les détails sont dans le guide de la famille : [docs/self-hosting.md](https://github.com/navi-crwn/HEL.ink/blob/main/docs/self-hosting.md) (en anglais).

| Élément | Pour Imperium | Rôle |
| --- | --- | --- |
| [HEL.ink](https://github.com/navi-crwn/HEL.ink) (hub, HOP ID) | **Obligatoire** : connexion et liste des apps | Comptes et connexion pour toutes les apps |
| [Imperium](https://github.com/navi-crwn/Imperium) | Ce dépôt | Panneau d'administration de toute la famille ; nécessite le hub |
| Polices et tuiles de la famille | Rien à installer : elles font partie d'Imperium | L'apparence de la famille ; rien n'est chargé depuis hel.ink |

- **Ordre d'installation** : le [hub](https://github.com/navi-crwn/HEL.ink), puis les apps, puis Imperium.
- **Réglages minimaux** : `IMPERIUM_BASE_URL`, `IMPERIUM_DB`, `HOP_URL`, `HOP_SSO_CLIENT=imperium`, `HOP_SSO_SECRET`; sur le hub: `HOP_CONTROL_URL`, `HOP_SSO_SECRET_IMPERIUM`.
- **Seul ou en famille** : Imperium seul ne fait rien : il gère un hub et les apps qui y sont enregistrées. Gardez-le hors de l'internet ouvert (VPN ou proxy d'accès).
<!-- self-hosting:end -->

## Sauvegarde

`scripts/hop-backup.sh` met toute la famille dans une archive. Sur hel.ink, il tourne chaque nuit. L'archive contient :

- les bases de données de toutes les apps : celle que partagent le hub, LinkHop et BioHop, et celles de PixelHop, NoteHop, FileHop, PayHop et d'Imperium lui-même
- les fichiers envoyés du hub (photos de profil, images des retours), de LinkHop et de BioHop, et les images de PixelHop
- le fichier `.env` de chaque app, chiffré avec GnuPG, et les réglages nginx, systemd et cron du serveur

Les archives restent 14 jours sur le serveur. Si vous configurez un dépôt [restic](https://restic.net), chaque archive part aussi hors du serveur, où sont gardées 14 copies quotidiennes, 8 hebdomadaires et 12 mensuelles. Quand une sauvegarde s'arrête, ne peut pas démarrer parce que la précédente tourne encore, ou qu'il y manque quelque chose, un message arrive dans le chat Telegram d'Imperium. L'envoi est limité à 4 heures : un stockage qui ne répond pas ne retient donc pas la sauvegarde suivante. `hop-restore.sh verify <dossier>` vérifie une archive sans rien changer, et `hop-restore.sh apply <dossier>` la restaure. Le code et les programmes des applications doivent déjà être sur le nouveau serveur ; `apply` le vérifie avant d'arrêter quoi que ce soit. Une partie qui échoue ne bloque pas les autres. À la fin, vous lisez ce qui est restauré, ce qui ne l'est pas, quels services sont arrêtés et quelle commande taper ensuite. Le code de sortie n'est 0 que si tout est restauré.

Les scripts utilisent les dossiers du serveur hel.ink ; remplacez les chemins par les vôtres. Les fichiers `.env` ne sont chiffrés que si `~/.config/hop/backup-passphrase` existe ; sinon, le script vous avertit. Les copies des bases de données ne sont pas chiffrées sur le serveur : gardez le dossier de sauvegarde privé.

## Langues

Chaque page existe dans les neuf langues de la famille HOP (`en`, `zh-CN`, `de`, `id`, `ja`, `pt-BR`, `es`, `fr`, `ru`). Chacun choisit la sienne dans le menu des langues de la barre du haut, et le navigateur s'en souvient. `IMPERIUM_LANG` (voir `deploy/imperium.env.example`) fixe la langue de ceux qui n'ont pas encore choisi et celle des messages Telegram ; la valeur par défaut est `en`. Les valeurs inconnues reviennent à l'anglais, et le `<html lang>` de la page correspond toujours à la langue utilisée.

Un test vérifie que chaque langue a tous les textes. Les noms de produits, HOP ID, 2FA, IP, JSON, slug et ISO ne sont pas traduits.

## Problèmes (rapports HTTP 500)

Les apps HOP signalent chaque HTTP 500 qu'elles servent à `POST /hop/notify` sur l'écouteur loopback d'Imperium, signé avec le secret de registre propre à l'app (détails, payload et limites : `protocol/PROTOCOL.md` section 10). Les erreurs identiques sont regroupées et affichées sur la page **Problèmes** (le badge compte les groupes encore nouveaux) ; un admin peut prendre en compte, résoudre, mettre en sourdine (avec un motif) ou rouvrir un groupe, et chaque action est inscrite au journal d'activité. Les occurrences sont conservées 30 jours, les groupes 90 jours et les groupes résolus 30 jours. Telegram reçoit au plus un message par groupe par période de `IMPERIUM_NOTIFY_COOLDOWN_MINUTES` (60 par défaut), avec l'app, l'erreur et la route, mais sans données d'utilisateur. La base de données se migre d'elle-même au démarrage (`schema_version`). Pour l'essayer en local : `scripts/fakehop` plus `NOTIFY_SECRET=... go run ./scripts/notifysend`.

## Famille HOP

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

## Sécurité et licence

Vous avez trouvé une vulnérabilité ? Signalez-la en privé via les avis de sécurité (security advisories) GitHub de ce dépôt : [github.com/navi-crwn/Imperium/security/advisories](https://github.com/navi-crwn/Imperium/security/advisories). Imperium est publié sous [licence MIT](LICENSE).
