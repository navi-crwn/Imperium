# Imperium

[English](README.md) · [简体中文](README.zh-CN.md) · [Deutsch](README.de.md) · [Bahasa Indonesia](README.id.md) · [日本語](README.ja.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es.md) · [Français](README.fr.md) · **Русский**

Панель администратора и консоль эксплуатации для семейства приложений HOP (LinkHop, BioHop, PixelHop, NoteHop, FileHop, PayHop). Как и остальные приложения семейства, Imperium открыт и **необязателен**: каждое приложение работает без него. Он нужен, только если вы хотите управлять пользователями, контентом, жалобами на нарушения, настройками и состоянием всех своих приложений из одного места.

Что он делает:

- Выполняет вход администраторов через HOP ID (хаб, [HEL.ink](https://github.com/navi-crwn/HEL.ink)); войти могут только учётные записи с ролью администратора, по умолчанию с двухфакторным входом.
- Получает список приложений из хаба и общается с каждым через его подписанный API администрирования (HOP App Protocol в `protocol/`).
- Показывает по каждому приложению состояние, показатели, пользователей, контент, жалобы на нарушения и настройки и группирует ошибки HTTP 500, о которых сообщают приложения.
- Ищет людей и контент во всех приложениях: весь контент в одном списке, все жалобы в одной очереди. Действия с людьми, контентом и жалобами требуют указать причину и попадают в журнал действий. Скрытие, отключение и приостановку можно отменить в течение десяти секунд.
- Управляет людьми и контентом внутри каждого приложения, насколько оно это поддерживает: аккаунты PixelHop (предупреждение, лимит хранилища, блокировка, приостановка, API-ключи, удаление), аккаунты NoteHop (удаление заметок, сброс хранилища, удаление), в том числе аккаунты NoteHop без HOP ID, и предупреждения о контенте.
- Публикует объявления, показывает отзывы, которые люди отправляют из приложений, и управляет заблокированными IP-адресами (LinkHop, PixelHop), заблокированными доменами (LinkHop) и удержанными именами (NoteHop).
- Отправляет оповещения в Telegram, если вы настроите бота: приложение упало или снова работает, его фоновые задачи остановились, кто-то вошёл или получил отказ, появилась новая ошибка.

Что есть в этом репозитории:

- `cmd/imperium/`: единый бинарный файл сервера на Go (веб-интерфейс, подписанный клиент для связи сервер–сервер)
- `internal/`: код приложения
- `protocol/`: HOP App Protocol — контракт API администрирования и webhook, который реализует каждое приложение
- `docs/`: заметки об архитектуре, идеи функций со стадии планирования и перечни админ-функций по приложениям (на индонезийском)
- `deploy/`: усиленный юнит systemd, пример окружения, а также файлы nginx и туннеля Cloudflare из продакшен-установки hel.ink
- `scripts/`: резервное копирование и восстановление всего семейства (`hop-backup.sh`, `hop-restore.sh`, см. [Резервное копирование](#резервное-копирование)) и скрипты настройки продакшена hel.ink (`tahap*.sh`, `deploy-*.sh`)
- `install.sh`, `update.sh`, `uninstall.sh`: устанавливают Imperium рядом с вашим хабом, обновляют и удаляют его

## Запуск

Установщик задаёт несколько вопросов, собирает Imperium, регистрирует его на вашем хабе (или заодно устанавливает новый хаб) и проверяет результат. Нужен Go 1.27 или новее.

```bash
curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
```

`./update.sh` сначала копирует базу данных, потом обновляет. `./uninstall.sh` удаляет программу и оставляет настройки и данные; с `--purge` удаляет и их. `--help` показывает параметры каждого скрипта.

Чтобы собрать его вручную, нужен Go 1.27 или новее и работающий хаб хотя бы с одним приложением.

```bash
git clone https://github.com/navi-crwn/Imperium.git && cd Imperium
make build                       # writes bin/imperium
IMPERIUM_ADDR=127.0.0.1:8100 IMPERIUM_DB=imperium.db \
IMPERIUM_BASE_URL=http://127.0.0.1:8100 HOP_URL=http://localhost:8000 \
HOP_SSO_CLIENT=imperium HOP_SSO_SECRET=<32+ символа> ./bin/imperium
```

На хабе укажите в `HOP_CONTROL_URL` адрес Imperium, а в `HOP_SSO_SECRET_IMPERIUM` тот же секрет, затем выполните там `php artisan db:seed --class='Database\Seeders\HopAppsSeeder' --force`: команда регистрирует Imperium как скрытое приложение, которому разрешено вызывать API администрирования. `make test` запускает тесты.

На сервере используйте `deploy/imperium.service` (systemd, с отдельным пользователем и системой только для чтения) и файл окружения по образцу `deploy/imperium.env.example`. В этом примере стоят продакшен-значения hel.ink; замените адреса своими. Не открывайте Imperium в интернет: разместите его за VPN (Tailscale, WireGuard) или прокси доступа и отдавайте по HTTPS. Скрипты `tahap*.sh` и `deploy-*.sh` настраивают продакшен-сервер hel.ink. Это только примеры; для своего сервера используйте `install.sh`.

## Собственный хостинг

<!-- self-hosting:start -->
Всё, что нужно Imperium, лежит в публичных репозиториях: не нужны ни приватный репозиторий, ни токен, ни учётная запись на hel.ink. Подробности — в руководстве по семейству: [docs/self-hosting.md](https://github.com/navi-crwn/HEL.ink/blob/main/docs/self-hosting.md) (на английском).

| Компонент | Для Imperium | Зачем |
| --- | --- | --- |
| [HEL.ink](https://github.com/navi-crwn/HEL.ink) (хаб, HOP ID) | **Обязательно**: вход и список приложений | Учётные записи и вход для всех приложений |
| [Imperium](https://github.com/navi-crwn/Imperium) | Этот репозиторий | Панель администратора для всего семейства; нужен хаб |
| Шрифты и плитки семейства | Ничего устанавливать не нужно: они входят в Imperium | Внешний вид семейства; с hel.ink ничего не загружается |

- **Порядок установки**: [хаб](https://github.com/navi-crwn/HEL.ink), затем приложения, затем Imperium.
- **Минимальные настройки**: `IMPERIUM_BASE_URL`, `IMPERIUM_DB`, `HOP_URL`, `HOP_SSO_CLIENT=imperium`, `HOP_SSO_SECRET`; на хабе: `HOP_CONTROL_URL`, `HOP_SSO_SECRET_IMPERIUM`.
- **Отдельно или в семействе**: Imperium сам по себе ничего не делает: он управляет хабом и зарегистрированными в нём приложениями. Не открывайте его в интернет (VPN или прокси доступа).
<!-- self-hosting:end -->

## Резервное копирование

`scripts/hop-backup.sh` складывает всё семейство в один архив. На hel.ink он запускается каждую ночь. В архиве:

- базы данных всех приложений: общая база хаба, LinkHop и BioHop, а также базы PixelHop, NoteHop, FileHop, PayHop и самого Imperium
- загруженные файлы хаба (фото профилей, картинки из отзывов), LinkHop и BioHop, а также изображения PixelHop
- файл `.env` каждого приложения, зашифрованный с помощью GnuPG, и настройки nginx, systemd и cron сервера

Архивы хранятся на сервере 14 дней. Если настроить репозиторий [restic](https://restic.net), каждый архив уходит и за пределы сервера; там хранятся 14 ежедневных, 8 еженедельных и 12 ежемесячных копий. Если копирование прервалось, не может начаться, потому что предыдущее ещё идёт, или в архиве чего-то не хватает, в чат Imperium в Telegram приходит сообщение. На загрузку отводится не больше 4 часов, поэтому хранилище, которое не отвечает, не задержит следующую копию. `hop-restore.sh verify <папка>` проверяет архив, ничего не меняя, а `hop-restore.sh apply <папка>` восстанавливает его. Код и программы приложений должны уже быть на новом сервере; `apply` проверяет это до того, как что-либо остановит. Если одна часть не удалась, остальные продолжаются. В конце видно, что восстановлено, что нет, какие службы остановлены и какую команду ввести дальше. Код выхода равен 0, только если восстановлено всё.

Скрипты используют папки сервера hel.ink, поэтому замените пути своими. Файлы `.env` шифруются, только если есть `~/.config/hop/backup-passphrase`; без него скрипт выдаёт предупреждение. Копии баз данных на сервере не зашифрованы, поэтому не давайте другим доступ к папке с копиями.

## Языки

Все страницы доступны на девяти языках семейства HOP (`en`, `zh-CN`, `de`, `id`, `ja`, `pt-BR`, `es`, `fr`, `ru`). Каждый выбирает язык в меню языков на верхней панели, и браузер запоминает выбор. `IMPERIUM_LANG` (см. `deploy/imperium.env.example`) задаёт язык для тех, кто ещё не выбрал, и для сообщений в Telegram; по умолчанию `en`. Неизвестные значения откатываются на английский, а `<html lang>` страницы всегда соответствует используемому языку.

Тест проверяет, что в каждом языке есть все тексты. Названия продуктов, HOP ID, 2FA, IP, JSON, slug и ISO не переводятся.

## Проблемы (отчёты о HTTP 500)

Приложения HOP сообщают о каждом отданном HTTP 500 на `POST /hop/notify` на loopback-адресе Imperium и подписывают отчёт собственным секретом приложения из реестра (подробности, формат данных и ограничения: `protocol/PROTOCOL.md`, раздел 10). Одинаковые ошибки группируются и показываются на странице **Проблемы** (значок считает группы, которые ещё новые); администратор может подтвердить, закрыть как решённую, заглушить (с указанием причины) или снова открыть группу, и каждое действие попадает в журнал действий. Отдельные случаи хранятся 30 дней, группы 90 дней, решённые группы 30 дней. Telegram получает не больше одного сообщения на группу за `IMPERIUM_NOTIFY_COOLDOWN_MINUTES` (по умолчанию 60): приложение, ошибка и маршрут, без данных пользователей. База данных сама выполняет миграции при запуске (`schema_version`). Чтобы попробовать локально: `scripts/fakehop` и `NOTIFY_SECRET=... go run ./scripts/notifysend`.

## Семейство HOP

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

## Безопасность и лицензия

Нашли уязвимость? Сообщите о ней приватно через security advisories GitHub для этого репозитория: [github.com/navi-crwn/Imperium/security/advisories](https://github.com/navi-crwn/Imperium/security/advisories). Imperium распространяется по [лицензии MIT](LICENSE).
