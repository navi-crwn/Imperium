# Hub admin API for announcements: contract

Status: implemented in HOP ID (`navi-crwn/HEL.ink`, branch `fix/sign-in-and-sign-out-speed`, e10e368) and aligned with it later (see "As built in HOP ID" at the end). Imperium implements the client side; `scripts/fakehop` and `internal/fakehub` implement this contract so the
pages are tested without HOP ID. HOP ID (`navi-crwn/HEL.ink`) has to answer exactly like `internal/fakehub`.

It follows HOP ID's existing admin API for users (`app/Http/Controllers/Api/HopAdminController.php`): same prefix,
same signature, same middleware, same envelope, same paging, same audit.

## Common rules

- Prefix `/api/hop`, inside the existing group `Route::middleware('hop.signed', 'throttle:600,1,hop')` and
  `Route::middleware('hop.admin_client')`: signed with the HOP App Protocol, only for an app with the
  `admin_client` capability (Imperium). Not reachable from a browser session.
- Request bodies are JSON. The acting person is the `X-HOP-Actor` header (`<sub>:<username>`, or `system`), as for users.
- Success: `{"ok": true, "data": ...}`; lists add `"page": {"next": "<cursor>"|null, "total": <int>}`.
- Error: `{"ok": false, "error": "<code>", "message": "<text>"}` with the status below.
- Audit: every write is recorded in `hop_audits` like a user action: `actor`, `app_slug` (the calling app),
  `action` (`announcement.create`, `announcement.update`, `announcement.publish`, `announcement.unpublish`,
  `announcement.delete`), `target_type` = `announcement`, `target_id`, `reason` (first 500 characters), `params`
  (create/update: the validated fields; delete: `title`). They show in `GET /api/hop/audit` like the rest.
- The announcement model is unchanged: `title` (≤160), `body` (≤5000), `level` (`info`, `warning`, `critical`),
  `app_slug` (null = HOP as a whole, else a slug of `HopApps::all()`), `published_at`, `expires_at`, `author_id`.
  No new column or table.
- Times go in as ISO 8601 `YYYY-MM-DDTHH:MM[:SS[.fff]]` with an optional `Z` or `±HH:MM` offset (no offset = UTC) and come out as whole-second UTC (`2026-12-01T09:30:00Z`).

### The announcement object (`row`)

```json
{
  "id": "12",
  "title": "Planned maintenance on Saturday",
  "body": "PixelHop is read-only for about 20 minutes from 02:00 UTC.",
  "level": "info",
  "app_slug": "pixelhop",
  "state": "scheduled",
  "published_at": "2026-11-14T02:00:00Z",
  "expires_at": "2026-11-15T02:00:00Z",
  "author": "1:superadmin",
  "created_at": "2026-11-11T10:00:00Z",
  "updated_at": "2026-11-11T10:00:00Z"
}
```

- `id` is a string, like `sub` for users. `app_slug`, `published_at`, `expires_at`, `author` are `null` when empty.
- `state` is computed on the hub at request time: `draft` (`published_at` null), `scheduled` (`published_at` in the
  future), `expired` (published, `expires_at` not in the future), else `live` (the model's `isLive()`).
- `author` is `author_id`'s `<id>:<username>` when the user still exists, else the actor string that created it, else null.

## Calls

### 1. List: `GET /api/hop/announcements?state=&level=&cursor=&limit=`

- `state` one of `draft`, `scheduled`, `live`, `expired` (anything else is ignored); `level` one of the three levels
  (anything else is ignored).
- Newest first by `id`. `cursor` is the last `id` of the previous page (rows with a lower id). `limit` 1–200, default 50.
- `page.next` is the last `id` of this page when the page is full (`count === limit`), else `null`; `page.total` is the
  number of rows matching the filters, ignoring the cursor. Same as `GET /api/hop/users`.
- 200 `{"ok": true, "data": [row, ...], "page": {"next": "6", "total": 30}}`.

### 2. Show: `GET /api/hop/announcements/{id}`

- 200 `{"ok": true, "data": row}`.
- 404 `{"ok": false, "error": "not_found", "message": "No such announcement."}` (as users do, via `->missing()`).

### 3. Create: `POST /api/hop/announcements`

Request:

```json
{
  "title": "Maintenance",
  "body": "Line one\nLine two",
  "level": "warning",
  "app_slug": "pixelhop",
  "published_at": "2026-12-01T09:30:00Z",
  "expires_at": "2026-12-02T09:30:00Z",
  "publish_now": false,
  "reason": "planned work"
}
```

- `title`, `body`, `level` are required. `app_slug`, `published_at`, `expires_at` may be `null` or missing. `published_at`
  null = draft.
- `publish_now: true` sets `published_at` to the current time and wins over `published_at` (as the hub's form does).
- `reason` is optional on the hub (stored as for users); Imperium always sends it (≤255 characters).
- 201 `{"ok": true, "data": row}`; `author_id` is the actor's id when the actor is an existing user (same rule as
  `set_roles`' `granted_by`).
- 422 `bad_params` with `message` naming the first problem, for: missing/blank or too long `title` or `body`; `level` not in
  `Announcement::LEVELS`; `app_slug` neither empty nor a slug of `HopApps::all()`; a time that is not ISO 8601;
  `expires_at` that is not after `published_at`. `publish_now: true` is applied first (`published_at` becomes now), then the end is checked against it: "publish now, ends next week" needs no `published_at`; an `expires_at` with neither `published_at` nor `publish_now` is refused, and so is one in the past with `publish_now`. The first problem in the order title, body, level, app_slug, published_at, expires_at (format), then the order check is the message.
  Messages: `title is required`, `title may not be longer than 160 characters`, `body is required`,
  `body may not be longer than 5000 characters`, `level must be one of info, warning, critical`,
  `app_slug must be empty or the slug of a registered app`, `published_at must be an ISO 8601 date and time`,
  `expires_at must be an ISO 8601 date and time`, `expires_at must be after published_at`.

### 4. Update: `PUT /api/hop/announcements/{id}`

- Same body, same rules, same 422s as create. It replaces every editable field: a missing or `null` `app_slug`,
  `published_at` or `expires_at` clears it (Imperium's edit form always sends the whole announcement).
- 200 `{"ok": true, "data": row}`; 404 `not_found`.

### 5. Publish state and delete: `POST /api/hop/announcements/{id}/actions`

Like `POST /api/hop/users/{user}/actions`: `{"action": "publish" | "unpublish" | "delete", "reason": "..."}`.

- `publish`: a `draft` or `scheduled` announcement gets `published_at` = now (409 `expired` if its `expires_at` is already past); a `live` one is left as it is (200, no
  change); an `expired` one answers 409 `expired` `This announcement has expired; change its expiry date first.`
- `unpublish`: sets `published_at` to null (back to a draft), whatever the state; a draft stays a draft (200).
- `delete`: removes the row. 200 `{"ok": true, "data": row + {"deleted": true}}` (the row as it was).
- 200 `{"ok": true, "data": row}` for the first two.
- 422 `unknown_action` `action must be one of publish, unpublish, delete`; 404 `not_found`.

### Errors and limits (all calls)

| Status | `error` | When |
|---|---|---|
| 401 or 404 | (signature errors, as today; 404 `not_configured` when no app is named) | bad, stale or missing signature, replayed nonce |
| 403 | `forbidden` | the calling app has no `admin_client` capability (middleware, as today) |
| 404 | `not_found` | no such announcement |
| 409 | `expired` | publish of an expired announcement |
| 422 | `bad_params`, `unknown_action` | validation, see above |
| 429 | (throttle, as today) | more than 600 requests a minute per app |

Limits: the list page size is at most 200; `title` 160, `body` 5000, `reason` 500 stored.

## As built in HOP ID (e10e368), and the role rules

Differences from the first draft of this contract, now reflected above, in `internal/fakehub` and in Imperium:

1. Unsigned requests answer 401 or 404 (`not_configured`).
2. `publish` of a draft whose `expires_at` is already past answers 409 `expired`.
3. No-op actions (`publish` on a live announcement, `unpublish` on a draft) answer 200 with the row and write no `hop_audit` row.
4. `author` is `<id>:<username>` (`<id>:` if the account has no username); with no `author_id` it is the actor string of the `announcement.create` audit row; `null` for notices made in the old `/admin` page whose author is gone.
5. Times: see Common rules. 6. Validation order: see create. 7. `reason` is stored only when it is a string (first 500 characters). 8. `state` filter: as defined for `state`.
9. Role rules (as of HEL.ink ed0ceea): `X-HOP-Actor` must have the strict shape `^[1-9]\d{0,17}(:[^ -]*)?$` (a number without leading zeros, optionally `:<username>` where the username holds no space and no hyphen) and name an existing account. `suspend`, `delete` and `set_roles` with any other actor (`system`, empty, malformed, unknown id) are refused: 403 `forbidden` "This action needs X-HOP-Actor to name an existing account (<id>:<username>)." `set_roles` also needs an owner actor (403 `forbidden` "Only an owner can change roles."); a list that grants `owner` is always refused (422). Announcement calls only use the actor to fill `author_id` (same shape).
10. Self rules: suspending or deleting yourself is 403 `forbidden` ("An account cannot suspend itself."); a permanent superadmin target still gets `owner_protected` first. Imperium sends the actor as `<sub without leading zeros>:<username>`, and the bare number when the username has a space or a hyphen, so the shape always holds.
11. `suspend` (HEL.ink 818731f) deletes the account's API keys, ends its sessions and tells the apps, in one transaction (audit params `{"tokens_deleted": n, "sessions_deleted": n}`). Imperium reads no part of the action answer and sends empty params, so it does not depend on that shape. Its extra `revoke_tokens` after `suspend`, and a separate `revoke_sessions`, still work when the hub has already done it (`deleted: 0` is a success); the outcome is audited and never shown as a failure.
12. `GET /api/hop/users/{user}` now carries `tokens` (`id`, `name`, `last_used_at`, `created_at`; never the value) and ten sign-ins. Imperium lists both on the user's Sessions tab. Optional, shown when present: `tokens[].service` (the slug of the app that made the key for itself, null for a person's key), `tokens[].scopes`, `tokens[].expires_at`, and `api_limits.max_keys` (how many active keys a person may have; expired and service keys do not count).

Imperium keeps its own checks (owner-only roles, no ownership grant, no self-suspend or self-delete, ids compared as numbers) so a refusal is shown before HOP ID is asked, and HOP ID's answer is the same.
