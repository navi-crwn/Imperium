// Package db is Imperium's own small store: sessions, the local audit trail,
// a cached copy of the HOP app registry, and settings. SQLite, pure Go.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// DB wraps the SQLite handle. Limits bounds the notification inbox; Open sets
// the defaults and tests may lower them.
type DB struct {
	*sql.DB
	Limits NotifLimits
}

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	sub TEXT NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	avatar TEXT NOT NULL DEFAULT '',
	roles TEXT NOT NULL DEFAULT '[]',
	mfa INTEGER NOT NULL DEFAULT 0,
	ip TEXT NOT NULL DEFAULT '',
	ua TEXT NOT NULL DEFAULT '',
	created INTEGER NOT NULL,
	expires INTEGER NOT NULL,
	last_seen INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_sub ON sessions(sub);
CREATE TABLE IF NOT EXISTS audit (
	id INTEGER PRIMARY KEY,
	at INTEGER NOT NULL,
	actor_sub TEXT NOT NULL,
	actor_name TEXT NOT NULL,
	ip TEXT NOT NULL DEFAULT '',
	app TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '{}',
	ok INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS audit_at ON audit(at);
CREATE TABLE IF NOT EXISTS apps (
	slug TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	prefix TEXT NOT NULL DEFAULT '/hop',
	secret TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	icon TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '',
	menu_label TEXT NOT NULL DEFAULT '',
	capabilities TEXT NOT NULL DEFAULT '[]',
	hidden INTEGER NOT NULL DEFAULT 0,
	sort_order INTEGER NOT NULL DEFAULT 100,
	synced_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

func Open(path string) (*DB, error) {
	if err := keepPrivate(path); err != nil {
		return nil, err
	}
	d, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(schema); err != nil {
		d.Close()
		return nil, err
	}
	if err := migrate(context.Background(), d); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &DB{DB: d, Limits: DefaultNotifLimits}, nil
}

// keepPrivate makes the database readable for the account that runs Imperium and nobody else: it holds the secrets that
// sign every call to HOP ID and the apps. SQLite gives the -wal and -shm files the mode of the database. A file that
// belongs to somebody else is left as it is.
func keepPrivate(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err == nil {
		return f.Close()
	}
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		if st, err := os.Stat(name); err != nil || st.Mode().Perm()&0o077 == 0 {
			continue
		}
		if err := os.Chmod(name, 0o600); err != nil {
			log.Printf("db: %s can be read by other accounts on this computer: %v", name, err)
		}
	}
	return nil
}

// ---- sessions ----

type Session struct {
	TokenHash string
	Sub       string
	Username  string
	Name      string
	Email     string
	Avatar    string
	Roles     []string
	MFA       bool
	IP, UA    string
	Created   time.Time
	Expires   time.Time
	LastSeen  time.Time
}

func (d *DB) CreateSession(ctx context.Context, s *Session) error {
	roles, _ := json.Marshal(s.Roles)
	_, err := d.ExecContext(ctx, `INSERT INTO sessions (token_hash,sub,username,name,email,avatar,roles,mfa,ip,ua,created,expires,last_seen)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, s.TokenHash, s.Sub, s.Username, s.Name, s.Email, s.Avatar, string(roles), s.MFA, s.IP, s.UA,
		s.Created.Unix(), s.Expires.Unix(), s.LastSeen.Unix())
	return err
}

func (d *DB) Session(ctx context.Context, tokenHash string) (*Session, error) {
	var s Session
	var roles string
	var created, expires, last int64
	err := d.QueryRowContext(ctx, `SELECT token_hash,sub,username,name,email,avatar,roles,mfa,ip,ua,created,expires,last_seen FROM sessions WHERE token_hash=? AND expires>?`,
		tokenHash, time.Now().Unix()).Scan(&s.TokenHash, &s.Sub, &s.Username, &s.Name, &s.Email, &s.Avatar, &roles, &s.MFA, &s.IP, &s.UA, &created, &expires, &last)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(roles), &s.Roles)
	s.Created, s.Expires, s.LastSeen = time.Unix(created, 0), time.Unix(expires, 0), time.Unix(last, 0)
	return &s, nil
}

func (d *DB) TouchSession(ctx context.Context, tokenHash string) {
	_, _ = d.ExecContext(ctx, `UPDATE sessions SET last_seen=? WHERE token_hash=?`, time.Now().Unix(), tokenHash)
}

// SetSessionRoles replaces the roles a live session carries.
func (d *DB) SetSessionRoles(ctx context.Context, tokenHash string, roles []string) {
	js, _ := json.Marshal(roles)
	_, _ = d.ExecContext(ctx, `UPDATE sessions SET roles=? WHERE token_hash=?`, string(js), tokenHash)
}

func (d *DB) DeleteSession(ctx context.Context, tokenHash string) {
	_, _ = d.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, tokenHash)
}

func (d *DB) DeleteSessionsOf(ctx context.Context, sub string) {
	_, _ = d.ExecContext(ctx, `DELETE FROM sessions WHERE sub=?`, sub)
}

func (d *DB) Sweep(ctx context.Context) {
	_, _ = d.ExecContext(ctx, `DELETE FROM sessions WHERE expires<?`, time.Now().Unix())
}

// ---- audit ----

type Audit struct {
	ID        int64
	At        time.Time
	ActorSub  string
	ActorName string
	IP        string
	App       string
	Action    string
	Target    string
	Detail    map[string]any
	OK        bool
}

// execer is what both *sql.DB and *sql.Tx offer for writing.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertAudit(ctx context.Context, e execer, a *Audit) error {
	detail, _ := json.Marshal(a.Detail)
	if a.Detail == nil {
		detail = []byte("{}")
	}
	_, err := e.ExecContext(ctx, `INSERT INTO audit (at,actor_sub,actor_name,ip,app,action,target,detail,ok) VALUES (?,?,?,?,?,?,?,?,?)`,
		time.Now().Unix(), a.ActorSub, a.ActorName, a.IP, a.App, a.Action, a.Target, string(detail), a.OK)
	return err
}

// AddAudit records an action. It has already happened, so the line is written even when the browser has gone away. A
// write that fails goes to the server's log with who did what, so that the record is not lost with it.
func (d *DB) AddAudit(ctx context.Context, a *Audit) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := insertAudit(ctx, d, a); err != nil {
		log.Printf("audit: not written (%v): actor=%q app=%q action=%q target=%q ok=%t", err, a.ActorSub, a.App, a.Action, a.Target, a.OK)
	}
}

// AuditQuery picks lines of the activity log, newest first.
type AuditQuery struct {
	Before  int64    // only lines older than this one; 0 is from the newest
	Limit   int      // how many lines at most
	Text    string   // found in who, the app, the action, what it was done to, its name or the reason
	Actions []string // actions that match Text by the words the reader sees for them
	HideIP  bool     // a search says nothing about network addresses: not the lines about one, nor one inside a reason
}

func (d *DB) Audits(ctx context.Context, before int64, limit int) ([]Audit, error) {
	return d.AuditSearch(ctx, AuditQuery{Before: before, Limit: limit})
}

// AuditActions are the different actions in the log.
func (d *DB) AuditActions(ctx context.Context) ([]string, error) {
	rows, err := d.QueryContext(ctx, `SELECT DISTINCT action FROM audit`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// LastAudit is the newest action of these that was logged for an app, "" when there is none.
func (d *DB) LastAudit(ctx context.Context, app string, actions ...string) string {
	args := []any{app}
	for _, act := range actions {
		args = append(args, act)
	}
	var out string
	_ = d.QueryRowContext(ctx, `SELECT action FROM audit WHERE app=? AND action IN (?`+strings.Repeat(",?", len(actions)-1)+`) ORDER BY id DESC LIMIT 1`, args...).Scan(&out)
	return out
}

// partOfAddress is a search for (the start of) a network address: 203.0, 2001:db8.
var partOfAddress = regexp.MustCompile(`^[0-9A-Fa-f]*[0-9A-Fa-f][.:][0-9A-Fa-f.:/]*$`)

func (d *DB) AuditSearch(ctx context.Context, q AuditQuery) ([]Audit, error) {
	if q.Before <= 0 {
		q.Before = 1 << 62
	}
	where, args := `id<?`, []any{q.Before}
	if q.Text != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q.Text) + "%"
		cols := []string{"actor_name", "app", "action", "target", "CASE WHEN json_valid(detail) THEN json_extract(detail,'$.reason') END", "CASE WHEN json_valid(detail) THEN json_extract(detail,'$.name') END"}
		if q.HideIP && partOfAddress.MatchString(q.Text) {
			cols = []string{"actor_name", "app", "action"}
		}
		var or []string
		for _, c := range cols {
			or = append(or, c+` LIKE ? ESCAPE '\'`)
			args = append(args, like)
		}
		for _, act := range q.Actions {
			or = append(or, `action=?`)
			args = append(args, act)
		}
		where += ` AND (` + strings.Join(or, ` OR `) + `)`
		if q.HideIP {
			where += ` AND action NOT LIKE 'ip.%'`
		}
	}
	rows, err := d.QueryContext(ctx, `SELECT id,at,actor_sub,actor_name,ip,app,action,target,detail,ok FROM audit WHERE `+where+` ORDER BY id DESC LIMIT ?`, append(args, q.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Audit
	for rows.Next() {
		var a Audit
		var at int64
		var detail string
		if err := rows.Scan(&a.ID, &at, &a.ActorSub, &a.ActorName, &a.IP, &a.App, &a.Action, &a.Target, &detail, &a.OK); err != nil {
			return nil, err
		}
		a.At = time.Unix(at, 0)
		_ = json.Unmarshal([]byte(detail), &a.Detail)
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---- apps (cached registry) ----

type App struct {
	Slug, Name, URL, Prefix, Secret, Status, Icon, Color, MenuLabel string
	// OwnSecret is the secret the app itself holds in the HOP ID registry. It
	// only verifies what the app sends to Imperium (POST /hop/notify); calls
	// from Imperium use Secret (for some apps a different, Imperium-side secret).
	OwnSecret    string
	Capabilities []string
	Hidden       bool
	SortOrder    int
	SyncedAt     time.Time
}

func (a App) Can(c string) bool {
	for _, x := range a.Capabilities {
		if x == c {
			return true
		}
	}
	return false
}

func (d *DB) UpsertApp(ctx context.Context, a *App) error {
	caps, _ := json.Marshal(a.Capabilities)
	_, err := d.ExecContext(ctx, `INSERT INTO apps (slug,name,url,prefix,secret,own_secret,status,icon,color,menu_label,capabilities,hidden,sort_order,synced_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(slug) DO UPDATE SET name=excluded.name,url=excluded.url,prefix=excluded.prefix,
		  secret=CASE WHEN excluded.secret='' THEN apps.secret ELSE excluded.secret END,
		  own_secret=CASE WHEN excluded.own_secret='' THEN apps.own_secret ELSE excluded.own_secret END,
		  status=excluded.status,icon=excluded.icon,color=excluded.color,menu_label=excluded.menu_label,
		  capabilities=excluded.capabilities,hidden=excluded.hidden,sort_order=excluded.sort_order,synced_at=excluded.synced_at`,
		a.Slug, a.Name, a.URL, a.Prefix, a.Secret, a.OwnSecret, a.Status, a.Icon, a.Color, a.MenuLabel, string(caps), a.Hidden, a.SortOrder, time.Now().Unix())
	return err
}

func (d *DB) Apps(ctx context.Context) ([]App, error) {
	rows, err := d.QueryContext(ctx, `SELECT slug,name,url,prefix,secret,own_secret,status,icon,color,menu_label,capabilities,hidden,sort_order,synced_at FROM apps ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []App
	for rows.Next() {
		var a App
		var caps string
		var synced int64
		if err := rows.Scan(&a.Slug, &a.Name, &a.URL, &a.Prefix, &a.Secret, &a.OwnSecret, &a.Status, &a.Icon, &a.Color, &a.MenuLabel, &caps, &a.Hidden, &a.SortOrder, &synced); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(caps), &a.Capabilities)
		a.SyncedAt = time.Unix(synced, 0)
		out = append(out, a)
	}
	return out, rows.Err()
}

// OwnSecret is the secret a registry app holds for itself ("" when unknown).
func (d *DB) OwnSecret(ctx context.Context, slug string) (string, error) {
	var s string
	err := d.QueryRowContext(ctx, `SELECT own_secret FROM apps WHERE slug=?`, slug).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return s, err
}

func (d *DB) App(ctx context.Context, slug string) (*App, error) {
	apps, err := d.Apps(ctx)
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].Slug == slug {
			return &apps[i], nil
		}
	}
	return nil, sql.ErrNoRows
}

// ---- settings ----

func (d *DB) Setting(ctx context.Context, key, def string) string {
	var v string
	if err := d.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (d *DB) SetSetting(ctx context.Context, key, value string) {
	_, _ = d.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
}
