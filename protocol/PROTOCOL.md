# HOP App Protocol v1

Kontrak antara **Imperium** (pusat kendali) dan setiap aplikasi keluarga HOP (LinkHop, BioHop, PixelHop, NoteHop, FileHop, PayHop). Aplikasi yang memenuhi kontrak ini muncul di Imperium lewat manifest-nya. Akun tetap dimiliki **HOP ID** (hel.ink); Imperium tidak pernah membuka database aplikasi lain.

Status: dipakai oleh HOP ID dan semua aplikasi di atas.

## 1. Pihak dan arah panggilan

```
HOP ID (hel.ink) ──tiket SSO v2──▶ Aplikasi      (login user, sudah ada)
HOP ID (hel.ink) ──webhook────────▶ Aplikasi      (profile.updated, account.*, session.revoked)
Imperium ──────────Admin API──────▶ Aplikasi      (baca, moderasi, setting)   ← dokumen ini
Aplikasi ──────────push───────────▶ Imperium      (error 500, alert)          POST /hop/notify, lihat bagian 10
Imperium ──────────registry───────▶ HOP ID        (daftar aplikasi + secret)
```

## 2. Tanda tangan permintaan

Semua panggilan server-ke-server memakai pola yang sudah ada di `PixelHopAccountController` dan `helink_api.go`, digeneralisasi:

```
X-HOP-App:       <slug aplikasi pemanggil>      (mis. "imperium", "helink")
X-HOP-Timestamp: <unix detik>
X-HOP-Nonce:     <16+ byte base64url acak>
X-HOP-Actor:     <"<hop user id>:<username>" admin yang memicu, "<hop user id>", atau "system">
X-HOP-Signature: base64url( HMAC-SHA256( secret, "hop1|" + app + "|" + ts + "|" + nonce + "|" + METHOD + "|" + PATH + "|" + sha256hex(body) ) )
```

- `PATH` = target permintaan **termasuk query string** (`/api/hop/profiles?ids=1,2`), tanpa host. Body kosong → sha256 dari string kosong.
- `secret` = secret milik **aplikasi yang terdaftar** di registry HOP ID (32+ karakter), yaitu pihak yang bukan HOP ID: aplikasi → HOP ID ditandatangani dengan secret aplikasi itu sendiri (`X-HOP-App` = slug-nya); HOP ID → aplikasi (webhook) dan Imperium → aplikasi dengan secret aplikasi tujuan (`X-HOP-App` = `helink` / `imperium`). Imperium menyimpan salinan secret itu di databasenya tanpa enkripsi, jadi berkas database dan salinannya harus dijaga seperti secret. LinkHop dan BioHop dipanggil di bawah `/api/hop` dan ditandatangani dengan secret Imperium sendiri, seperti HOP ID.
- Implementasi acuan: `app/Support/HopSignature.php` di repo HEL.ink dan LinkHop (sign + verify + nonce sekali pakai).
- Umur maksimum 120 detik; nonce disimpan sampai kedaluwarsa (anti-replay).
- Rotasi: registry menyimpan `secret` dan `secret_prev` + `prev_until`; penerima mencoba keduanya selama masa transisi.
- Jawaban error tanda tangan: `401 {"error":"bad_signature"|"stale_request"|"replay"}`; secret belum dikonfigurasi: `404 {"error":"not_configured"}`.

## 3. Bentuk jawaban

```json
{ "ok": true,  "data": …, "page": {"next": "<cursor>", "total": 123} }
{ "ok": false, "error": "code_snake_case", "message": "teks untuk manusia", "details": {} }
```

Semua waktu ISO-8601 UTC. Id user selalu **HOP ID** (string `sub` dari tiket), bukan id lokal aplikasi. Aplikasi boleh menyertakan `local_id`.

## 4. Endpoint (`/hop/*`, hanya bisa diakses dengan tanda tangan)

Wajib untuk setiap aplikasi: `health`, `manifest`, `stats`, `users/{hop_id}` dan aksinya, serta `POST /hop/events` (bagian 6). FileHop dan PayHop hanya punya itu. `content`, `reports` dan `settings` ada bila aplikasinya punya konten, laporan atau pengaturan; Imperium hanya menampilkan halaman yang disebut manifest. `search`, `metrics` dan `audit` boleh ada, tetapi Imperium tidak memanggilnya: pencarian memakai `content?q=`.

| Endpoint | Jawaban |
|---|---|
| `GET /hop/health` | `{app, version, commit, uptime_s, db: "ok", storage: "ok", sso: "ok", checks: [{name, ok, detail}]}` |
| `GET /hop/manifest` | Deskripsi diri: `{app, name, icon, base_url, capabilities: [...], content_types: [...], settings_schema: [...], actions: {...}}`. Imperium merender UI dari sini. `actions.user` berisi aksi akun yang benar-benar didukung. Nama aksi yang tidak dikenal versi Imperium itu tidak ditampilkan, dan untuk konten dan akun juga ditolak server; namanya dicatat di log. |
| `GET /hop/stats?since=&until=&step=day` | `{kpi: {users, content, active_today, …}, series: {<kpi>: [[ts, n], …]}}` |
| `GET /hop/users/{hop_id}` | Ringkasan user di aplikasi ini: status lokal, kuota, jumlah konten, sesi aktif, api keys, webhooks, catatan admin, `last_seen` |
| `POST /hop/users/{hop_id}/actions` | `{action, reason, params}`. Aksi yang didukung disebut di `actions.user` pada manifest; FileHop misalnya hanya punya `revoke_sessions`. Nama yang dikenal: `suspend`, `lock`, `activate`, `revoke_sessions`, `revoke_keys`, `warn`, `set_quota`, `purge` (hapus semua data user di aplikasi ini), `delete_notes` dan `reset_vault` (NoteHop) |
| `GET /hop/users?q=&cursor=&limit=` | Opsional: daftar semua akun di aplikasi ini, termasuk yang tidak punya HOP ID. Baris sama dengan `GET /hop/users/{hop_id}` ditambah `id`: HOP ID, atau `local:<n>` untuk akun yang hanya ada di aplikasi ini (`sub` kosong). `local:<n>` juga berlaku di dua alamat di atas dan di `owner=`. Imperium menampilkan tab People bila manifest memuat kapabilitas `user_list` (NoteHop selalu). |
| `POST /hop/profile` | Terima profil terbaru `{hop_id, username, name, bio, website, avatar_url, locale, show_owner, roles, status, profile_version}`; idempoten; aplikasi menyimpan salinan |
| `GET /hop/content?type=&q=&owner=&status=&cursor=&limit=` | Daftar konten generik: `[{id, type, title, owner, status, created, size, url, flags, preview}]`. `type` dari manifest (mis. `link`, `bio`, `image`, `album`, `note`) |
| `GET /hop/content/{type}/{id}` | Detail + aksi yang tersedia |
| `POST /hop/content/{type}/{id}/actions` | `{action, reason, params}`; action umum: `hide`, `unhide`, `disable`, `enable`, `delete`, `takedown`, `transfer` (ke hop_id lain), `mark_nsfw`, `mark_sensitive`, `unmark_nsfw` (peringatan konten; PixelHop dan NoteHop menampilkan `reason` ke pengunjung), `disable_inbox` dan `allow_inbox` (NoteHop) |
| `GET /hop/reports?status=&cursor=` | Laporan abuse di aplikasi ini (atau `[]` kalau aplikasi push ke Imperium) |
| `POST /hop/reports/{id}/actions` | `dismiss`, `resolve`, `escalate` |
| `GET /hop/settings` | `[{key, type, value, default, description, restart_required}]` (nilai rahasia dimask) |
| `PUT /hop/settings` | `{key: value, …}` → jawab nilai efektif + `restart_required` |
| `GET /hop/search?q=` | `[{kind: "user"|"content"|"ip", id, label, url}]` |
| `GET /hop/metrics` | Teks Prometheus |
| `GET /hop/audit?since=&cursor=` | Aksi admin yang dicatat aplikasi (hasil panggilan Imperium + aksi lokal) |

## 5. Ekstensi opsional

Dideklarasikan di `manifest.capabilities`, dengan endpoint di bawah `/hop/x/<nama>/…`. Contoh: `storage` (PixelHop), `ai_tools` (PixelHop), `names` (NoteHop: reserved, blocked, slug holds), `files` (NoteHop), `realtime`, `integrations`, `queue` (LinkHop), `guest_digest` (LinkHop: ringkasan harian link tamu per domain, disajikan di `/hop/x/guest-digest`; Imperium memetakan nama manifest ke path itu dan menampilkannya di dashboard LinkHop di samping `queue`), `abuse_rules` (LinkHop), `kill_switch` (semua: `guest_create`, `registration`, `explore`, `captcha_force`).

Aksi sebuah ekstensi boleh disebut di `manifest.actions` dengan nama ekstensinya, misalnya `"ip": ["ban", "unban", "ban_until"]`; Imperium lalu hanya menawarkan yang disebut di sana. `ban_until` berarti `ban` menghormati `params.expires_at`. Tanpa daftar itu Imperium menawarkan semua aksi yang dikenalnya, kecuali di PixelHop: di sana hanya `ban` dan `unban`, tanpa tanggal akhir.


## 6. Webhook dari HOP ID ke aplikasi

`POST <base_url>/hop/events`, ditandatangani sama (app = `helink`). Body `{id, type, at, data}`. Tipe: `profile.updated`, `account.status` (`active|locked|suspended|banned`), `account.deleted` (aplikasi wajib purge dan menjawab `{purged: true, counts: {...}}` secepatnya atau lewat job), `session.revoked`, `api_tokens.revoked` (HOP ID yang lebih baru dari 1.7.0), `app.secret_rotated` (disediakan, HOP ID belum mengirimnya). HOP ID mencoba delapan kali dalam waktu sekitar delapan jam dengan jeda yang makin panjang. Penghapusan, penangguhan dan pencabutan kunci API yang tetap gagal dikirim ulang setiap hari (juga di HOP ID yang lebih baru dari 1.7.0). Aplikasi harus idempoten berdasarkan `id`.

## 7. Tiket SSO v2 (perubahan dari v1)

Tambahan klaim: `username`, `roles` (`["owner"]`, `["admin"]`, `["moderator"]`, `["admin:pixelhop"]`), `profile_version`, `verified`, `mfa` (bool), `v: 2`. `aud` wajib dan harus sama dengan slug aplikasi. Aplikasi memakai `roles` untuk promosi **dan** demosi admin lokal; `admin` lama tetap dikirim selama transisi.

## 8. Aturan untuk aplikasi zero-knowledge

Endpoint konten hanya mengembalikan metadata; `preview` kosong untuk konten terenkripsi. Aksi `delete`/`takedown` tetap tersedia. Imperium menandai konten `encrypted: true` dan tidak pernah meminta isi.

## 9. Implementasi

- Go: `internal/hopproto` di repo ini (tanda tangan, verifikasi, tiket SSO, klien). PixelHop, NoteHop, FileHop dan PayHop punya implementasi sendiri di `internal/hop`.
- PHP: `app/Support/HopSignature.php` di repo HEL.ink, LinkHop dan BioHop.

## 10. Aplikasi → Imperium: `POST /hop/notify`

Satu-satunya panggilan yang arahnya dari aplikasi ke Imperium. Dipakai aplikasi untuk melaporkan HTTP 500 yang baru saja ia sajikan, dan oleh LinkHop untuk mengirim ringkasan harian link tamu; Imperium mengelompokkan laporan yang sama dan menampilkannya di halaman **Problems** (badge jumlah kelompok baru). Tipe lain (backup gagal, disk penuh) memakai amplop yang sama nanti; saat ini yang diterima adalah `error.500` dan `guest.digest`.

### Alamat dan pembatasan

- `POST http://127.0.0.1:8100/hop/notify`, langsung ke loopback (alamat `IMPERIUM_ADDR`). **Bukan** lewat nginx, Tailscale atau Cloudflare: permintaan yang membawa `X-Forwarded-For`, `X-Forwarded-Host/Proto`, `X-Real-IP`, `Forwarded`, `Via`, `CF-*`, `True-Client-IP`, `X-HOP-Door`, `Cookie` atau `Authorization` ditolak `403 forbidden_door`, begitu juga sumber koneksi yang bukan loopback.
- `Content-Type: application/json` (`415` jika lain). Tanpa query string (`400`). Isi maksimum **8 KB** (`413`). Imperium memberi batas baca 5 detik untuk route ini.
- Pengirim sebaiknya memakai timeout total 2 detik (connect 1 detik), tanpa retry, mengirim **setelah** respons 500 keluar, dan menelan semua error.

### Tanda tangan

Tanda tangan `hop1` biasa (bagian 2), dibuat oleh **aplikasi pengirim** dengan **secret-nya sendiri di registry HOP ID** (secret yang sama dengan secret SSO-nya):

```
X-HOP-App:       <slug pengirim>        biohop | linkhop | pixelhop | notehop | filehop | payhop | hub
X-HOP-Timestamp: <unix detik>           selisih maksimum 120 detik
X-HOP-Nonce:     <16-128 karakter acak, sekali pakai>
X-HOP-Actor:     system                 (tidak ikut ditandatangani, tidak dipakai)
X-HOP-Signature: base64url( HMAC-SHA256( secret, "hop1|<slug>|<ts>|<nonce>|POST|/hop/notify|<sha256hex(body)>" ) )
```

- Secret `hub` adalah secret baris `imperium` di registry (secret Imperium sendiri); aplikasi lain memakai secret miliknya. Imperium menyimpan secret milik aplikasi itu di kolom `apps.own_secret` saat sinkron registry (tiap 5 menit dan tiap login). Aplikasi yang belum tersinkron, atau secret-nya kurang dari 32 karakter, ditolak `401`.
- Kesalahan tanda tangan: `401 {"ok":false,"error":"bad_signature"|"stale_request"|"replay"}`. Cache nonce ada di memori; sesudah restart, idempotensi dijaga oleh `id` laporan.

### Isi `error.500` (hanya field ini, field lain ditolak `422`)

```json
{
  "id": "01JC8Z3K5Q9X7M2N4P6R8T0V1W",
  "type": "error.500",
  "at": "2026-11-02T14:03:22Z",
  "app": "linkhop",
  "env": "production",
  "data": {
    "class": "Illuminate\\Database\\QueryException",
    "message": "SQLSTATE[HY000]: General error",
    "origin": "app/Http/Controllers/LinkController.php:88",
    "route": "GET /l/{code}",
    "method": "GET",
    "ref": "7f3a9c1e2b4d",
    "version": "abc1234"
  }
}
```

| Field | Aturan |
|---|---|
| `id` | wajib, 8-64 karakter `A-Za-z0-9_-`, acak per laporan. Kunci idempotensi per aplikasi: kirim ulang `id` yang sama tidak menambah hitungan. |
| `type` | wajib, `error.500` (bagian ini) atau `guest.digest` (bagian berikutnya); `data` mengikuti tipenya |
| `at` | wajib, RFC 3339 **UTC berakhiran `Z`**, tidak lebih dari 24 jam lalu dan tidak lebih dari 5 menit ke depan |
| `app` | wajib, harus sama dengan `X-HOP-App` |
| `env` | wajib, 1-24 karakter `a-z0-9_-` |
| `data.class` | wajib, 1-160 karakter `A-Za-z0-9_.\$/-`. Untuk Go: `panic` atau `http_500`. Potong kelas anonim Laravel mulai dari `@`. |
| `data.message` | opsional, **maksimum 200 karakter**, sudah di-scrub oleh aplikasi (lihat bawah). NoteHop tidak mengirim pesan. Imperium men-scrub sekali lagi sebelum menyimpan. |
| `data.origin` | wajib: `file:baris` pertama dari kode aplikasi, **relatif**, tanpa argumen; atau `unknown`. Path absolut, `..` dan alamat IP ditolak. |
| `data.route` | wajib: **template** route, bukan URL asli (`GET /l/{code}`, `l/{code}`, `users/{id?}`; `unmatched` bila tidak ada yang cocok). Boleh diawali `METHOD `. Query string, `%`, `#`, `@`, alamat IP, dan segmen yang menyerupai token/hex panjang ditolak karena itu tanda URL asli. |
| `data.method` | wajib, `GET POST PUT PATCH DELETE HEAD OPTIONS` |
| `data.ref` | wajib, 8-32 hex huruf kecil; kode yang tampil di halaman 500 dan tertulis di log aplikasi |
| `data.version` | opsional, maksimum 40 karakter `A-Za-z0-9._+-` |

**Jangan pernah dikirim**: isi permintaan/respons, header, cookie, id sesi, token, query string, alamat IP, user agent, username, email, id pengguna, URL asli, stack trace selain `origin`. Field semacam itu membuat seluruh laporan ditolak (`422 bad_payload`, pesan menyebut nama field, tidak pernah nilainya).

Scrub `message` di sisi aplikasi: untuk `QueryException`/`PDOException` kirim hanya kode `SQLSTATE` (SQL berisi nilai ikatan, mis. email dan token); untuk pesan lain: ganti email, URL berquery, `Bearer ...`, alamat IP dan deretan 20+ karakter hex/base64 dengan `[redacted]`.

### Isi `guest.digest` (ringkasan harian link tamu, LinkHop)

Dikirim sekali sehari oleh `links:guest-digest` (06:00) bila `HOP_NOTIFY_URL` diisi; amplop (`id`, `at`, `app`, `env`) dan tanda tangannya sama seperti di atas. Isinya hanya angka dan domain terdaftar (registrable domain) tujuan link: **tanpa alamat, tanpa URL, tanpa slug, tanpa IP, tanpa pembuat**. Field lain di `data` ditolak `422`.

```json
{
  "id": "01JC8Z3K5Q9X7M2N4P6R8T0V1W",
  "type": "guest.digest",
  "at": "2026-11-06T06:00:00Z",
  "app": "linkhop",
  "env": "production",
  "data": {
    "guest_links": 42,
    "pending": 7,
    "disabled": 3,
    "flags": 2,
    "creators": 19,
    "spikes": ["evil-kit.icu"],
    "top_domains": [["evil-kit.icu", 15], ["example.com", 9], ["?", 1]]
  }
}
```

| Field | Aturan |
|---|---|
| `data.guest_links` | wajib, bilangan bulat ≥ 0: link yang dibuat tamu dalam 24 jam |
| `data.pending` | wajib, bilangan bulat ≥ 0: yang masih menunggu pemeriksaan (halaman peringatan) |
| `data.disabled` | wajib, bilangan bulat ≥ 0: yang dinonaktifkan pemindaian atau sweep |
| `data.flags` | wajib, bilangan bulat ≥ 0: temuan abuse pada link tamu |
| `data.creators` | wajib, bilangan bulat ≥ 0: jumlah pembuat berbeda (hash IP, hanya angkanya) |
| `data.spikes` | wajib (boleh kosong), maksimum **50** domain yang melonjak |
| `data.top_domains` | wajib (boleh kosong), maksimum **10** pasangan `[domain, jumlah]`, jumlah bilangan bulat ≥ 0 |

Domain: huruf kecil `a-z`, angka, titik dan tanda hubung saja, minimal satu titik, label maksimum 63 karakter, seluruhnya maksimum 253 (`xn--` boleh). Skema, path, port, `@`, huruf besar dan alamat IP ditolak. Nilai khusus `?` diterima: placeholder LinkHop untuk link yang alamatnya tidak punya host; di halaman tampil sebagai "tanpa domain". Angka pecahan atau string di field angka ditolak (`422 bad_payload`, pesan menyebut nama field, tidak pernah nilainya).

Pengelompokan: sidik jari = `sha256(app | env | type | tanggal)` dengan tanggal = hari UTC dari `at`. Jadi satu kelompok per aplikasi per hari: kirim ulang `id` yang sama = `duplicate:true`; `id` baru di hari yang sama menambah hitungan kelompok dan menggantikan sampelnya; hari baru = kelompok baru (`new`). Digest **tidak** memicu Telegram (bukan kegagalan); ia tampil di badge Problems, lalu di-ack/resolve/mute seperti kelompok lain. Halaman detail menampilkan angka-angkanya dan tabel domain dengan jumlah, lonjakan ditandai.

### Jawaban

- `202 {"ok":true,"data":{"group":"12","duplicate":false}}`: tersimpan (`duplicate:true` bila `id` sudah pernah diterima).
- `422 {"ok":false,"error":"bad_payload","message":"data.route: looks like a real path, send the template"}`
- `429` + `Retry-After`: batas laju terlampaui (per aplikasi 30 laporan/menit dengan burst 60; semua aplikasi 120/menit), atau inbox penuh (`inbox_full`). Laporan yang ditolak karena batas laju menambah penghitung `suppressed` pada kelompoknya, tanpa menyimpan kejadian.
- `401` / `403` / `413` / `415` seperti di atas; `500 internal` bila penyimpanan gagal (jangan di-retry).

### Pengelompokan, penyimpanan, retensi

- Sidik jari `error.500` = `sha256(app | env | class | origin | route)` (digest: lihat di atas); sidik jari sama = satu kelompok dengan jumlah, `first_seen`, `last_seen`, dan **20 kejadian terbaru** (`ref`, waktu, versi).

- Status kelompok: `new` → `seen` (ack) → `resolved` / `muted`. Laporan baru pada kelompok `resolved` membuka lagi kelompok itu (`new`, ditandai regresi). Kelompok `muted` dan `seen` tetap dihitung tetapi tidak memicu Telegram.
- Retensi: kejadian dihapus setelah 30 hari; kelompok dihapus bila `last_seen` lebih dari 90 hari (kelompok `resolved`: 30 hari). Dijalankan tiap 5 menit di `Sweep`. Batas ukuran: 5.000 kelompok, 1.000 per aplikasi; bila penuh, kelompok non-`new` paling lama dibuang, jika tidak ada maka `429 inbox_full`.
- Telegram (bila dikonfigurasi): satu pesan per kelompok per cooldown (`IMPERIUM_NOTIFY_COOLDOWN_MINUTES`, bawaan 60) untuk kelompok baru, regresi, atau hitungan melewati 10/100/1000. Isinya hanya aplikasi, kelas, template route dan hitungan.
- Semua aksi di halaman (ack, resolve, mute dengan alasan, reopen) ditulis ke audit lokal dalam transaksi yang sama dengan perubahan status.

## 11. Imperium → HOP ID: `/api/hop/feedback`

Kotak masukan pengguna. Laporan dikirim lewat formulir di HOP ID (`/feedback`) dan **disimpan di HOP ID**; Imperium tidak menyimpan apa pun dari laporan, hanya membaca dan mengubahnya lewat rute ini. Sama seperti `/api/hop/announcements`: bertanda tangan (bagian 2, rahasia Imperium sendiri), hanya untuk app berkemampuan `admin_client`, amplop bagian 3 (`{ok, data, page:{next,total}}`; galat `{ok:false, error, message}`).

| Rute | Jawaban |
|---|---|
| `GET /api/hop/feedback?app=&kind=&status=&cursor=&limit=` | Terbaru dulu. `limit` bawaan 25, paling besar 100. Tiap baris: `id` (string), `kind` (`problem`/`idea`/`other`), `status` (`new`/`read`/`done`), `app` (`hub`, `linkhop`, `biohop`, `pixelhop`, `notehop`, `filehop`, `payhop`), `page`, `excerpt` (≤ 160 huruf, satu baris), `has_screenshot`, `username` (atau `null` untuk tamu), `created_at`. `page.next` = kursor halaman berikutnya, `page.total` = jumlah yang cocok. Nilai saring yang tidak sah dijawab `422`, bukan daftar kosong. |
| `GET /api/hop/feedback/{id}` | `id, kind, status, app, page, app_version, message, user` (`{id, username}` atau `null`), `ip` (atau `null` bila sudah dihapus otomatis sesudah 30 hari), `user_agent, viewport, locale, has_screenshot, created_at, read_at, done_at`. Id yang tidak ada: `404 not_found`. |
| `GET /api/hop/feedback/{id}/screenshot` | `200 image/jpeg` dengan `Cache-Control: private, no-store` dan `X-Content-Type-Options: nosniff`; laporan tanpa gambar: `404`. Bukan JSON. |
| `POST /api/hop/feedback/{id}/actions` | Badan `{"action": "read"\|"done"\|"reopen"\|"delete"}`. `read` hanya mengubah `new` menjadi `read`; `done` menandai selesai; `reopen` mengembalikan ke `read`; `delete` menghapus baris dan berkas gambarnya (jawaban `{ok:true}`). Aksi lain `400 bad_action`; id tidak ada `404 not_found`. Jawaban lain = rincian terbaru. |

Angka "baru" untuk lencana menu = `page.total` dari `GET /api/hop/feedback?status=new&limit=1` (untuk `admin:<app>`: ditambah `&app=<app>`).

Sisi Imperium:

- Menu global **Feedback** dengan lencana jumlah `new` (disimpan 60 detik; hub mati atau lambat = tanpa lencana, halaman lain tidak menunggu).
- Hak: owner dan admin melihat semua, termasuk `ip`, dan boleh Delete; moderator melihat, Mark done, Reopen, **tanpa** `ip`; support hanya melihat, tanpa `ip`, dan membuka rincian tidak mengubah status; `admin:<app>` hanya laporan app itu (app lain `404`), Mark done/Reopen, tanpa `ip`. "Tanpa `ip`" = tidak ada di HTML.
- Isi laporan tampil sebagai teks ter-escape; alamat web di dalamnya tidak menjadi tautan.
- Gambar lewat rute Imperium `GET /feedback/{id}/screenshot` (wajib sesi, peran yang sama), diteruskan dari hub dengan `Content-Type: image/jpeg` tetap, paling besar 10 MB, dan baru diminta sesudah admin menekan "Show image".
- Mark done, Reopen dan Delete masuk audit Imperium (siapa, aksi, id laporan, app), tanpa isi laporan dan tanpa alamat IP pelapor; membuka laporan (aksi `read`) tidak dicatat.
- `scripts/fakehop` dan `internal/fakehub` menjawab rute ini persis seperti tabel di atas, supaya Imperium bisa dibangun dan diuji tanpa hub yang asli.
