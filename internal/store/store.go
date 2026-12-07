// Package store keeps the library index, profiles and watch progress in
// SQLite.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/primodevstudio/lantern/internal/library"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db  *sql.DB
	Now func() time.Time
}

func Open(path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path
	}
	db, err := sql.Open("sqlite", dsn+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		db.SetMaxOpenConns(1)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, Now: time.Now}, nil
}

func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS series (
	id INTEGER PRIMARY KEY,
	key TEXT NOT NULL UNIQUE,
	title TEXT NOT NULL,
	year INTEGER NOT NULL DEFAULT 0,
	overview TEXT NOT NULL DEFAULT '',
	poster TEXT NOT NULL DEFAULT '',
	backdrop TEXT NOT NULL DEFAULT '',
	added_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS items (
	id INTEGER PRIMARY KEY,
	path TEXT NOT NULL UNIQUE,
	kind TEXT NOT NULL,
	series_id INTEGER REFERENCES series(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	year INTEGER NOT NULL DEFAULT 0,
	season INTEGER NOT NULL DEFAULT 0,
	episode INTEGER NOT NULL DEFAULT 0,
	episode_end INTEGER NOT NULL DEFAULT 0,
	episode_title TEXT NOT NULL DEFAULT '',
	overview TEXT NOT NULL DEFAULT '',
	size INTEGER NOT NULL,
	mtime INTEGER NOT NULL,
	probe TEXT NOT NULL DEFAULT '{}',
	external_subs TEXT NOT NULL DEFAULT '[]',
	poster TEXT NOT NULL DEFAULT '',
	backdrop TEXT NOT NULL DEFAULT '',
	thumb TEXT NOT NULL DEFAULT '',
	added_at INTEGER NOT NULL,
	missing INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS items_series ON items(series_id, season, episode);
CREATE INDEX IF NOT EXISTS items_added ON items(added_at);

-- Optional details from TMDB. Kept apart from items and series so a rescan
-- never wipes them and local poster.jpg files always win.
CREATE TABLE IF NOT EXISTS metadata (
	kind TEXT NOT NULL,
	ref INTEGER NOT NULL,
	tmdb_id INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT '',
	overview TEXT NOT NULL DEFAULT '',
	poster TEXT NOT NULL DEFAULT '',
	backdrop TEXT NOT NULL DEFAULT '',
	thumb TEXT NOT NULL DEFAULT '',
	checked_at INTEGER NOT NULL,
	PRIMARY KEY (kind, ref)
);

CREATE TABLE IF NOT EXISTS profiles (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	color TEXT NOT NULL,
	pin_hash TEXT NOT NULL DEFAULT '',
	admin INTEGER NOT NULL DEFAULT 0,
	prefs TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
	device TEXT NOT NULL DEFAULT '',
	expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS progress (
	profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
	item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
	position REAL NOT NULL,
	duration REAL NOT NULL,
	completed INTEGER NOT NULL DEFAULT 0,
	plays INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (profile_id, item_id)
);
CREATE INDEX IF NOT EXISTS progress_recent ON progress(profile_id, updated_at);

CREATE TABLE IF NOT EXISTS meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

type Item struct {
	ID           int64             `json:"id"`
	Path         string            `json:"-"`
	Kind         string            `json:"kind"`
	SeriesID     *int64            `json:"seriesId,omitempty"`
	SeriesTitle  string            `json:"seriesTitle,omitempty"`
	Title        string            `json:"title"`
	Year         int               `json:"year,omitempty"`
	Season       int               `json:"season,omitempty"`
	Episode      int               `json:"episode,omitempty"`
	EpisodeEnd   int               `json:"episodeEnd,omitempty"`
	EpisodeTitle string            `json:"episodeTitle,omitempty"`
	Overview     string            `json:"overview,omitempty"`
	Size         int64             `json:"size"`
	MTime        int64             `json:"-"`
	Probe        library.Probe     `json:"probe"`
	ExternalSubs []ExternalSub     `json:"externalSubs"`
	Poster       string            `json:"-"`
	Backdrop     string            `json:"-"`
	Thumb        string            `json:"-"`
	Art          map[string]string `json:"art,omitempty"`
	AddedAt      time.Time         `json:"addedAt"`
	Progress     *Progress         `json:"progress,omitempty"`
}

type ExternalSub struct {
	File     string `json:"file"`
	Language string `json:"language"`
	Forced   bool   `json:"forced,omitempty"`
}

type Progress struct {
	Position  float64   `json:"position"`
	Duration  float64   `json:"duration"`
	Completed bool      `json:"completed"`
	Plays     int       `json:"plays"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Remaining is the time left in seconds.
func (p *Progress) Remaining() float64 {
	if p == nil {
		return 0
	}
	return p.Duration - p.Position
}

func (s *Store) now() int64 { return s.Now().Unix() }

func unix(v int64) time.Time { return time.Unix(v, 0).UTC() }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func SeriesKey(title string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer("'", "", "’", "", ":", " ", "&", "and").Replace(title))), " ")
}

func (s *Store) Meta(ctx context.Context, key string) string {
	var v string
	s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
