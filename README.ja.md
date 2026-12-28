# Imperium

[English](README.md) · [简体中文](README.zh-CN.md) · [Deutsch](README.de.md) · [Bahasa Indonesia](README.id.md) · **日本語** · [Português (Brasil)](README.pt-BR.md) · [Español](README.es.md) · [Français](README.fr.md) · [Русский](README.ru.md)

HOP アプリファミリー（LinkHop、BioHop、PixelHop、NoteHop、FileHop、PayHop）のための管理パネル兼運用コンソールです。ファミリーのほかのアプリと同じくオープンソースで、**任意**です。どのアプリも Imperium なしで動きます。すべてのアプリのユーザー、コンテンツ、不正利用の報告、設定、稼働状況を一か所で管理したい場合にだけ必要です。

できること:

- HOP ID（ハブ、[HEL.ink](https://github.com/navi-crwn/HEL.ink)）で管理者をサインインさせます。管理者ロールを持つアカウントだけが入れ、二要素サインインが既定で有効です。
- ハブからアプリの一覧を読み込み、各アプリの署名付き管理 API（`protocol/` にある HOP App Protocol）を通じて各アプリと通信します。
- アプリごとに稼働状況、数値、ユーザー、コンテンツ、不正利用の報告、設定を表示し、アプリが報告する HTTP 500 エラーをグループにまとめます。
- すべてのアプリのユーザーとコンテンツを検索できます。コンテンツは 1 つの一覧に、報告は 1 つのキューにまとまります。ユーザー、コンテンツ、報告への操作では理由の入力が必要で、操作はアクティビティログに残ります。非表示、無効化、利用停止は 10 秒間取り消せます。
- 各アプリが対応している範囲で、アプリ内のユーザーとコンテンツを操作します。PixelHop のアカウント（警告、保存容量の上限、ロック、停止、API キー、削除）、NoteHop のアカウント（ノートの削除、ボールトのリセット、アカウントの削除。HOP ID のないアカウントも対象）、コンテンツ警告です。
- お知らせを公開し、アプリから届いたフィードバックを表示し、ブロックした IP アドレス（LinkHop、PixelHop）、ブロックしたドメイン（LinkHop）、保留中の名前（NoteHop）を管理します。
- ボットを設定すると Telegram で通知します。アプリの停止と復旧、バックグラウンド処理の停止、サインインとその拒否、新しいエラーが対象です。

このリポジトリの内容:

- `cmd/imperium/`: 単一の Go サーバーバイナリ（Web UI、署名付きのサーバー間クライアント）
- `internal/`: アプリケーションのコード
- `protocol/`: HOP App Protocol。すべてのアプリが実装する管理 API と webhook の取り決め
- `docs/`: アーキテクチャのメモ、計画段階の機能案、アプリごとの管理項目一覧（インドネシア語）
- `deploy/`: 強化した systemd ユニット、環境設定の例、hel.ink 本番環境の nginx と Cloudflare トンネルのファイル
- `scripts/`: ファミリー全体のバックアップと復元（`hop-backup.sh`、`hop-restore.sh`。[バックアップ](#バックアップ)を参照）、hel.ink 本番環境のセットアップスクリプト（`tahap*.sh`、`deploy-*.sh`）
- `install.sh`、`update.sh`、`uninstall.sh`: ハブと並べて Imperium をインストール、更新、削除するスクリプト

## 実行する

インストーラーはいくつか質問をし、Imperium をビルドしてハブに登録し（新しいハブを一緒にインストールすることもできます）、結果をテストします。Go 1.27 以降が必要です。

```bash
curl -fsSL https://raw.githubusercontent.com/navi-crwn/Imperium/main/install.sh | bash
```

`./update.sh` は先にデータベースをコピーしてから更新します。`./uninstall.sh` はプログラムを削除し、設定とデータは残します。`--purge` を付けるとそれらも削除します。各スクリプトのオプションは `--help` で確認できます。

手動でビルドするには、Go 1.27 以降と、少なくとも 1 つのアプリを持つ稼働中のハブが必要です。

```bash
git clone https://github.com/navi-crwn/Imperium.git && cd Imperium
make build                       # writes bin/imperium
IMPERIUM_ADDR=127.0.0.1:8100 IMPERIUM_DB=imperium.db \
IMPERIUM_BASE_URL=http://127.0.0.1:8100 HOP_URL=http://localhost:8000 \
HOP_SSO_CLIENT=imperium HOP_SSO_SECRET=<32 文字以上> ./bin/imperium
```

ハブ側で `HOP_CONTROL_URL` に Imperium のアドレスを、`HOP_SSO_SECRET_IMPERIUM` に同じシークレットを設定し、そこで `php artisan db:seed --class='Database\Seeders\HopAppsSeeder' --force` を実行します。これで Imperium が、管理 API を呼び出せる非表示のアプリとして登録されます。`make test` でテストを実行します。

サーバーでは `deploy/imperium.service`（systemd、専用ユーザーと読み取り専用のシステム）と、`deploy/imperium.env.example` のような環境ファイルを使います。この例には hel.ink 本番環境の値が入っているので、アドレスを自分のものに置き換えてください。Imperium はインターネットに公開しないでください。VPN（Tailscale、WireGuard）やアクセスプロキシの背後に置き、HTTPS で提供します。`tahap*.sh` と `deploy-*.sh` のスクリプトは hel.ink の本番サーバーを構築するためのもので、あくまで例です。自分のサーバーには `install.sh` を使ってください。

## セルフホスティング

<!-- self-hosting:start -->
Imperium に必要なものはすべて公開リポジトリにあります。非公開リポジトリ、トークン、hel.ink のアカウントは不要です。詳しくはファミリーガイド [docs/self-hosting.md](https://github.com/navi-crwn/HEL.ink/blob/main/docs/self-hosting.md)（英語）を参照してください。

| 構成要素 | Imperium にとって | 役割 |
| --- | --- | --- |
| [HEL.ink](https://github.com/navi-crwn/HEL.ink) (ハブ、HOP ID) | **必須**：サインインとアプリ一覧 | すべてのアプリのアカウントとサインイン |
| [Imperium](https://github.com/navi-crwn/Imperium) | このリポジトリ | ファミリー全体の管理パネル。ハブが必要 |
| ファミリーのフォントとタイル | インストール不要：Imperium に含まれています | ファミリー共通の見た目。hel.ink からは何も読み込みません |

- **インストール順**：[ハブ](https://github.com/navi-crwn/HEL.ink)、次にアプリ、最後に Imperium。
- **最小限の設定**：`IMPERIUM_BASE_URL`, `IMPERIUM_DB`, `HOP_URL`, `HOP_SSO_CLIENT=imperium`, `HOP_SSO_SECRET`; ハブ側: `HOP_CONTROL_URL`, `HOP_SSO_SECRET_IMPERIUM`。
- **単体かファミリーか**：Imperium 単体では何もしません。ハブとそこに登録されたアプリを管理します。インターネットに直接公開しないでください（VPN かアクセスプロキシ）。
<!-- self-hosting:end -->

## バックアップ

`scripts/hop-backup.sh` はファミリー全体を 1 つのアーカイブにまとめます。hel.ink では毎晩実行しています。アーカイブの内容:

- すべてのアプリのデータベース: ハブ、LinkHop、BioHop が共有するものと、PixelHop、NoteHop、FileHop、PayHop、そして Imperium 自身のもの
- ハブ（プロフィール写真、フィードバックの画像）、LinkHop、BioHop にアップロードされたファイルと、PixelHop の画像
- 各アプリの `.env` ファイル（GnuPG で暗号化）と、サーバーの nginx、systemd、cron の設定

アーカイブはサーバーに 14 日間残ります。[restic](https://restic.net) のリポジトリを設定すると、各アーカイブはサーバーの外にも送られ、そこには日次 14 個、週次 8 個、月次 12 個のコピーが残ります。バックアップが途中で止まったとき、前のバックアップがまだ動いていて始められないとき、または何かが欠けているときは、Imperium の Telegram チャットにメッセージが届きます。アップロードは 4 時間で打ち切られるので、応答しない保存先が次のバックアップを止めることはありません。`hop-restore.sh verify <フォルダー>` は何も変更せずにアーカイブを確認し、`hop-restore.sh apply <フォルダー>` は復元します。アプリのコードとプログラムは先に新しいサーバーに置いてください。`apply` は何かを止める前にそれを確認します。一部が失敗しても、ほかの部分は続きます。最後に、復元できたもの、できなかったもの、止まっているサービス、次に入力するコマンドが表示されます。終了コードが 0 になるのは、すべて復元できたときだけです。

スクリプトは hel.ink サーバーのフォルダーを使うので、パスは自分の環境に合わせて変えてください。`.env` ファイルが暗号化されるのは `~/.config/hop/backup-passphrase` があるときだけで、ない場合はスクリプトが警告します。データベースのコピーはサーバー上では暗号化されないので、バックアップのフォルダーは他人に見られないようにしてください。

## 言語

すべてのページが HOP ファミリーの 9 言語（`en`、`zh-CN`、`de`、`id`、`ja`、`pt-BR`、`es`、`fr`、`ru`）に対応しています。言語は上部バーの言語メニューで各自が選び、ブラウザーがそれを記憶します。`IMPERIUM_LANG`（`deploy/imperium.env.example` を参照）は、まだ選んでいない人と Telegram のメッセージに使う言語です。既定値は `en` です。不明な値は英語になり、ページの `<html lang>` は常に使用中の言語と一致します。

どの言語にもすべての文言があることをテストで確認しています。製品名、HOP ID、2FA、IP、JSON、slug、ISO は翻訳しません。

## 問題（HTTP 500 レポート）

HOP アプリは、返したすべての HTTP 500 を Imperium のループバックリスナー上の `POST /hop/notify` に報告します。報告にはそのアプリ自身のレジストリシークレットで署名します（詳細、ペイロード、制限: `protocol/PROTOCOL.md` の 10 節）。同一のエラーはグループにまとめられ、**問題**ページに表示されます（バッジはまだ新しいグループの数を示します）。管理者はグループを確認済み、解決済み、ミュート（理由付き）にしたり、再オープンしたりでき、すべての操作がアクティビティログに記録されます。個々の発生は 30 日、グループは 90 日、解決済みのグループは 30 日保存されます。Telegram へ送るメッセージは、グループごとに `IMPERIUM_NOTIFY_COOLDOWN_MINUTES`（既定 60）あたり最大 1 通です。内容はアプリ、エラー、ルートで、ユーザーデータは含みません。データベースは起動時に自動でマイグレーションされます（`schema_version`）。ローカルで試すには: `scripts/fakehop` と `NOTIFY_SECRET=... go run ./scripts/notifysend`。

## HOP ファミリー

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

## セキュリティとライセンス

脆弱性を見つけたら、このリポジトリの GitHub セキュリティアドバイザリから非公開で報告してください: [github.com/navi-crwn/Imperium/security/advisories](https://github.com/navi-crwn/Imperium/security/advisories)。Imperium は [MIT ライセンス](LICENSE)で公開されています。
