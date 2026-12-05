package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Watched rules. An item counts as finished when less than this share is
// left, or when only end credits remain on a longer item.
const (
	finishedShare   = 0.92
	creditsSeconds  = 150
	startedSeconds  = 60
	longItemSeconds = 20 * 60
)

type Prefs struct {
	SubtitleLang string `json:"subtitleLang"`
	SubtitlesOn  bool   `json:"subtitlesOn"`
	AudioLang    string `json:"audioLang"`
	MaxBitrate   int    `json:"maxBitrate"`
}

type Profile struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name"`
	Color   string    `json:"color"`
	HasPIN  bool      `json:"hasPin"`
	Admin   bool      `json:"admin"`
	Prefs   Prefs     `json:"prefs"`
	Created time.Time `json:"createdAt"`
}

var ErrPIN = errors.New("wrong PIN")

func (s *Store) CreateProfile(ctx context.Context, name, color, pin string, admin bool) (Profile, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Profile{}, errors.New("a profile needs a name")
	}
	hash := ""
	if pin != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
		if err != nil {
			return Profile{}, err
		}
		hash = string(h)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO profiles (name, color, pin_hash, admin, prefs, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		name, color, hash, admin, mustJSON(Prefs{SubtitleLang: "en", AudioLang: "en"}), s.now())
	if err != nil {
		return Profile{}, err
	}
	id, _ := res.LastInsertId()
	return s.Profile(ctx, id)
}

func scanProfile(row interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	var hash, prefs string
	var created int64
	if err := row.Scan(&p.ID, &p.Name, &p.Color, &hash, &p.Admin, &prefs, &created); err != nil {
		return p, err
	}
	p.HasPIN = hash != ""
	json.Unmarshal([]byte(prefs), &p.Prefs)
	p.Created = unix(created)
	return p, nil
}

func (s *Store) Profile(ctx context.Context, id int64) (Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `SELECT id, name, color, pin_hash, admin, prefs, created_at FROM profiles WHERE id = ?`, id))
	return p, notFound(err)
}

func (s *Store) Profiles(ctx context.Context) ([]Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, pin_hash, admin, prefs, created_at FROM profiles ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CheckPIN(ctx context.Context, id int64, pin string) error {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT pin_hash FROM profiles WHERE id = ?`, id).Scan(&hash); err != nil {
		return notFound(err)
	}
	if hash == "" {
		return nil
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) != nil {
		return ErrPIN
	}
	return nil
}

func (s *Store) SetPrefs(ctx context.Context, id int64, p Prefs) error {
	_, err := s.db.ExecContext(ctx, `UPDATE profiles SET prefs = ? WHERE id = ?`, mustJSON(p), id)
	return err
}

func (s *Store) DeleteProfile(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM profiles WHERE id = ?`, id)
	return err
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateSession(ctx context.Context, profileID int64, device string, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, profile_id, device, expires_at) VALUES (?, ?, ?, ?)`,
		hashToken(token), profileID, device, s.Now().Add(ttl).Unix())
	if err != nil {
		return "", err
	}
	s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, s.now())
	return token, nil
}

func (s *Store) SessionProfile(ctx context.Context, token string) (Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `
		SELECT p.id, p.name, p.color, p.pin_hash, p.admin, p.prefs, p.created_at
		FROM sessions s JOIN profiles p ON p.id = s.profile_id WHERE s.token_hash = ? AND s.expires_at > ?`,
		hashToken(token), s.now()))
	return p, notFound(err)
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

func finished(position, duration float64) bool {
	if duration <= 0 {
		return false
	}
	if position >= duration*finishedShare {
		return true
	}
	return duration >= longItemSeconds && duration-position <= creditsSeconds
}

// SaveProgress records where a profile is in an item. Reaching the end marks
// it watched and resets the position, so watching it again later starts at
// the beginning and shows up in Continue watching like anything else.
func (s *Store) SaveProgress(ctx context.Context, profileID, itemID int64, position, duration float64) (Progress, error) {
	if position < 0 {
		position = 0
	}
	done := finished(position, duration)
	pos := position
	if done {
		pos = 0
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO progress (profile_id, item_id, position, duration, completed, plays, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(profile_id, item_id) DO UPDATE SET
			position = excluded.position,
			duration = excluded.duration,
			plays = progress.plays + CASE WHEN excluded.completed = 1 AND (progress.position > 0 OR progress.completed = 0) THEN 1 ELSE 0 END,
			completed = MAX(progress.completed, excluded.completed),
			updated_at = excluded.updated_at`,
		profileID, itemID, pos, duration, done, map[bool]int{true: 1, false: 0}[done], s.now())
	if err != nil {
		return Progress{}, err
	}
	var p Progress
	var completed int
	var updated int64
	err = s.db.QueryRowContext(ctx, `SELECT position, duration, completed, plays, updated_at FROM progress WHERE profile_id = ? AND item_id = ?`,
		profileID, itemID).Scan(&p.Position, &p.Duration, &completed, &p.Plays, &updated)
	p.Completed, p.UpdatedAt = completed == 1, unix(updated)
	return p, err
}

// SetWatched marks an item watched or not without playing it.
func (s *Store) SetWatched(ctx context.Context, profileID, itemID int64, watched bool, duration float64) error {
	if !watched {
		_, err := s.db.ExecContext(ctx, `DELETE FROM progress WHERE profile_id = ? AND item_id = ?`, profileID, itemID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO progress (profile_id, item_id, position, duration, completed, plays, updated_at) VALUES (?, ?, 0, ?, 1, 1, ?)
		ON CONFLICT(profile_id, item_id) DO UPDATE SET position = 0, completed = 1, updated_at = excluded.updated_at`,
		profileID, itemID, duration, s.now())
	return err
}

type Next struct {
	Item   Item   `json:"item"`
	Reason string `json:"reason"` // "continue", "next", "new-season"
}

type Home struct {
	UpNext       []Next   `json:"upNext"`
	RecentSeries []Series `json:"recentSeries"`
	RecentFilms  []Item   `json:"recentFilms"`
}

// UpNext merges things a profile is part-way through with the next episode
// of series they are following, most recent activity first.
func (s *Store) UpNext(ctx context.Context, profileID int64, limit int) ([]Next, error) {
	type entry struct {
		next Next
		at   time.Time
	}
	var out []entry
	seenSeries := map[int64]bool{}

	// Started means a minute in, or 5% for short items.
	inProgress, err := s.items(ctx, profileID, `WHERE i.missing = 0 AND p.position > 0 AND p.position >= MIN(?, p.duration * 0.05)
		ORDER BY p.updated_at DESC LIMIT 40`, startedSeconds)
	if err != nil {
		return nil, err
	}
	for _, it := range inProgress {
		if it.SeriesID != nil {
			if seenSeries[*it.SeriesID] {
				continue
			}
			seenSeries[*it.SeriesID] = true
		}
		out = append(out, entry{Next{Item: it, Reason: "continue"}, it.Progress.UpdatedAt})
	}

	// For each series, the episode most recently finished.
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.series_id, i.id, p.updated_at FROM progress p JOIN items i ON i.id = p.item_id
		WHERE p.profile_id = ? AND p.completed = 1 AND p.position = 0 AND i.series_id IS NOT NULL AND i.missing = 0
		ORDER BY p.updated_at DESC`, profileID)
	if err != nil {
		return nil, err
	}
	type last struct {
		series, item int64
		at           int64
	}
	var lasts []last
	for rows.Next() {
		var l last
		rows.Scan(&l.series, &l.item, &l.at)
		lasts = append(lasts, l)
	}
	rows.Close()

	for _, l := range lasts {
		if seenSeries[l.series] {
			continue
		}
		seenSeries[l.series] = true
		next, reason, err := s.nextEpisode(ctx, profileID, l.series, l.item)
		if err != nil {
			return nil, err
		}
		if next != nil {
			out = append(out, entry{Next{Item: *next, Reason: reason}, unix(l.at)})
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	result := make([]Next, 0, min(len(out), limit))
	for i := 0; i < len(out) && i < limit; i++ {
		result = append(result, out[i].next)
	}
	return result, nil
}

// nextEpisode finds what to offer after finishing an episode. Normally that
// is the first unwatched episode after it. When the profile is rewatching
// (the finished episode has been played more than once), the very next
// episode is offered even if it was watched before, so a rewatch carries on
// in order instead of jumping ahead.
func (s *Store) nextEpisode(ctx context.Context, profileID, seriesID, finishedID int64) (*Item, string, error) {
	eps, err := s.items(ctx, profileID, `WHERE i.series_id = ? AND i.missing = 0 ORDER BY i.season, i.episode, i.path`, seriesID)
	if err != nil {
		return nil, "", err
	}
	at := -1
	for i, e := range eps {
		if e.ID == finishedID {
			at = i
			break
		}
	}
	if at < 0 || at == len(eps)-1 {
		return nil, "", nil
	}
	cur := eps[at]
	rewatching := cur.Progress != nil && cur.Progress.Plays > 1
	for _, e := range eps[at+1:] {
		if rewatching || e.Progress == nil || !e.Progress.Completed {
			e := e
			reason := "next"
			if e.Season > cur.Season && e.AddedAt.Unix() > s.newSince() {
				reason = "new-season"
			}
			return &e, reason, nil
		}
	}
	return nil, "", nil
}

func (s *Store) Home(ctx context.Context, profileID int64) (Home, error) {
	var h Home
	var err error
	if h.UpNext, err = s.UpNext(ctx, profileID, 12); err != nil {
		return h, err
	}
	if h.RecentSeries, err = s.seriesList(ctx, profileID, ``, `ORDER BY MAX(i.added_at) DESC LIMIT 14`); err != nil {
		return h, err
	}
	h.RecentFilms, err = s.items(ctx, profileID, `WHERE i.kind = 'film' AND i.missing = 0 ORDER BY i.added_at DESC LIMIT 14`)
	return h, err
}
