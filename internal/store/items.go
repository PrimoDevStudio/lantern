package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Known returns path, size and mtime for every indexed file, so a scan only
// probes files that are new or changed.
func (s *Store) Known(ctx context.Context) (map[string][2]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, size, mtime FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]int64{}
	for rows.Next() {
		var p string
		var size, mtime int64
		if err := rows.Scan(&p, &size, &mtime); err != nil {
			return nil, err
		}
		out[p] = [2]int64{size, mtime}
	}
	return out, rows.Err()
}

func (s *Store) seriesID(ctx context.Context, tx *sql.Tx, title string, year int) (int64, error) {
	key := SeriesKey(title)
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM series WHERE key = ?`, key).Scan(&id)
	if err == nil {
		if year > 0 {
			tx.ExecContext(ctx, `UPDATE series SET year = ? WHERE id = ? AND year = 0`, year, id)
		}
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO series (key, title, year, added_at) VALUES (?, ?, ?, ?)`, key, title, year, s.now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SaveItem inserts or updates a file. Files keep their id, and so their
// watch progress, when they are re-probed.
func (s *Store) SaveItem(ctx context.Context, it Item) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var seriesID *int64
	if it.Kind == "episode" {
		id, err := s.seriesID(ctx, tx, it.SeriesTitle, it.Year)
		if err != nil {
			return 0, err
		}
		seriesID = &id
	}
	if it.ExternalSubs == nil {
		it.ExternalSubs = []ExternalSub{}
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO items (path, kind, series_id, title, year, season, episode, episode_end, episode_title,
			size, mtime, probe, external_subs, poster, backdrop, thumb, added_at, missing)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT(path) DO UPDATE SET kind = excluded.kind, series_id = excluded.series_id, title = excluded.title,
			year = excluded.year, season = excluded.season, episode = excluded.episode, episode_end = excluded.episode_end,
			episode_title = excluded.episode_title, size = excluded.size, mtime = excluded.mtime, probe = excluded.probe,
			external_subs = excluded.external_subs, poster = excluded.poster, backdrop = excluded.backdrop,
			thumb = CASE WHEN excluded.thumb != '' THEN excluded.thumb ELSE items.thumb END, missing = 0
		RETURNING id`,
		it.Path, it.Kind, seriesID, it.Title, it.Year, it.Season, it.Episode, it.EpisodeEnd, it.EpisodeTitle,
		it.Size, it.MTime, mustJSON(it.Probe), mustJSON(it.ExternalSubs), it.Poster, it.Backdrop, it.Thumb, s.now()).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) SetThumb(ctx context.Context, id int64, thumb string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE items SET thumb = ? WHERE id = ?`, thumb, id)
	return err
}

func (s *Store) SetSeriesArt(ctx context.Context, id int64, poster, backdrop string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE series SET poster = CASE WHEN ? != '' THEN ? ELSE poster END,
		backdrop = CASE WHEN ? != '' THEN ? ELSE backdrop END WHERE id = ?`, poster, poster, backdrop, backdrop, id)
	return err
}

// MarkMissing flags files that a scan did not see, and removes series with
// nothing left. Missing files keep their progress in case a drive was simply
// unplugged; they come back on the next scan that finds them.
func (s *Store) MarkMissing(ctx context.Context, seen map[string]bool) (int, error) {
	known, err := s.Known(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for p := range known {
		if !seen[p] {
			if _, err := s.db.ExecContext(ctx, `UPDATE items SET missing = 1 WHERE path = ? AND missing = 0`, p); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// Details from the file always come first; TMDB only fills what is missing.
const itemCols = `i.id, i.path, i.kind, i.series_id, COALESCE(sr.title, ''),
	CASE WHEN i.kind = 'episode' AND i.episode_title = '' AND COALESCE(m.title, '') != '' THEN m.title ELSE i.title END,
	i.year, i.season, i.episode, i.episode_end, i.episode_title,
	CASE WHEN i.overview != '' THEN i.overview ELSE COALESCE(m.overview, '') END,
	i.size, i.mtime, i.probe, i.external_subs,
	CASE WHEN i.poster != '' THEN i.poster ELSE COALESCE(m.poster, '') END,
	CASE WHEN i.backdrop != '' THEN i.backdrop ELSE COALESCE(m.backdrop, '') END,
	CASE WHEN COALESCE(m.thumb, '') != '' THEN m.thumb ELSE i.thumb END,
	i.added_at, p.position, p.duration, p.completed, p.plays, p.updated_at`

// itemFrom joins progress for one profile. The profile id is the first
// query argument.
const itemFrom = ` FROM items i
	LEFT JOIN series sr ON sr.id = i.series_id
	LEFT JOIN metadata m ON m.kind = i.kind AND m.ref = i.id
	LEFT JOIN progress p ON p.item_id = i.id AND p.profile_id = ? `

func scanItem(row interface{ Scan(...any) error }) (Item, error) {
	var it Item
	var seriesID sql.NullInt64
	var probe, subs string
	var added int64
	var pos, dur sql.NullFloat64
	var completed, plays, updated sql.NullInt64
	err := row.Scan(&it.ID, &it.Path, &it.Kind, &seriesID, &it.SeriesTitle, &it.Title, &it.Year, &it.Season, &it.Episode,
		&it.EpisodeEnd, &it.EpisodeTitle, &it.Overview, &it.Size, &it.MTime, &probe, &subs, &it.Poster, &it.Backdrop,
		&it.Thumb, &added, &pos, &dur, &completed, &plays, &updated)
	if err != nil {
		return it, err
	}
	if seriesID.Valid {
		it.SeriesID = &seriesID.Int64
	}
	json.Unmarshal([]byte(probe), &it.Probe)
	json.Unmarshal([]byte(subs), &it.ExternalSubs)
	if it.ExternalSubs == nil {
		it.ExternalSubs = []ExternalSub{}
	}
	it.AddedAt = unix(added)
	if pos.Valid {
		it.Progress = &Progress{Position: pos.Float64, Duration: dur.Float64, Completed: completed.Int64 == 1,
			Plays: int(plays.Int64), UpdatedAt: unix(updated.Int64)}
	}
	return it, nil
}

func (s *Store) items(ctx context.Context, profileID int64, where string, args ...any) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+itemCols+itemFrom+where, append([]any{profileID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) Item(ctx context.Context, profileID, id int64) (Item, error) {
	list, err := s.items(ctx, profileID, `WHERE i.id = ? AND i.missing = 0`, id)
	if err != nil {
		return Item{}, err
	}
	if len(list) == 0 {
		return Item{}, ErrNotFound
	}
	return list[0], nil
}

type Series struct {
	ID          int64             `json:"id"`
	Title       string            `json:"title"`
	Year        int               `json:"year,omitempty"`
	Overview    string            `json:"overview,omitempty"`
	Poster      string            `json:"-"`
	Backdrop    string            `json:"-"`
	Seasons     int               `json:"seasons"`
	Episodes    int               `json:"episodes"`
	Watched     int               `json:"watched"`
	NewEpisodes int               `json:"newEpisodes,omitempty"`
	LastAddedAt int64             `json:"lastAddedAt"`
	CoverItemID int64             `json:"coverItemId,omitempty"`
	CoverThumb  string            `json:"-"`
	Art         map[string]string `json:"art,omitempty"`
}

const seriesSelect = `SELECT sr.id, sr.title, sr.year,
	CASE WHEN sr.overview != '' THEN sr.overview ELSE COALESCE(sm.overview, '') END,
	CASE WHEN sr.poster != '' THEN sr.poster ELSE COALESCE(sm.poster, '') END,
	CASE WHEN sr.backdrop != '' THEN sr.backdrop ELSE COALESCE(sm.backdrop, '') END,
	COUNT(DISTINCT i.season), COUNT(i.id), COALESCE(SUM(p.completed), 0),
	COALESCE(SUM(CASE WHEN i.added_at > ? AND COALESCE(p.completed, 0) = 0 THEN 1 ELSE 0 END), 0),
	MAX(i.added_at), MIN(i.id), COALESCE(MIN(NULLIF(i.thumb, '')), '')
	FROM series sr JOIN items i ON i.series_id = sr.id AND i.missing = 0
	LEFT JOIN metadata sm ON sm.kind = 'series' AND sm.ref = sr.id
	LEFT JOIN progress p ON p.item_id = i.id AND p.profile_id = ? `

func scanSeries(row interface{ Scan(...any) error }) (Series, error) {
	var sr Series
	err := row.Scan(&sr.ID, &sr.Title, &sr.Year, &sr.Overview, &sr.Poster, &sr.Backdrop, &sr.Seasons, &sr.Episodes,
		&sr.Watched, &sr.NewEpisodes, &sr.LastAddedAt, &sr.CoverItemID, &sr.CoverThumb)
	// "New" only means something for a series the profile has started.
	if sr.Watched == 0 {
		sr.NewEpisodes = 0
	}
	return sr, err
}

// newSince is how far back an episode counts as new.
func (s *Store) newSince() int64 { return s.Now().AddDate(0, 0, -14).Unix() }

func (s *Store) seriesList(ctx context.Context, profileID int64, where, order string, args ...any) ([]Series, error) {
	q := seriesSelect + where + ` GROUP BY sr.id ` + order
	rows, err := s.db.QueryContext(ctx, q, append([]any{s.newSince(), profileID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Series{}
	for rows.Next() {
		sr, err := scanSeries(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sr)
	}
	return out, rows.Err()
}

func (s *Store) AllSeries(ctx context.Context, profileID int64, sort string) ([]Series, error) {
	return s.seriesList(ctx, profileID, ``, orderBy(sort, "sr"))
}

func (s *Store) Series(ctx context.Context, profileID, id int64) (Series, []Item, error) {
	list, err := s.seriesList(ctx, profileID, `WHERE sr.id = ?`, ``, id)
	if err != nil {
		return Series{}, nil, err
	}
	if len(list) == 0 {
		return Series{}, nil, ErrNotFound
	}
	eps, err := s.items(ctx, profileID, `WHERE i.series_id = ? AND i.missing = 0 ORDER BY i.season, i.episode, i.path`, id)
	return list[0], eps, err
}

func (s *Store) Films(ctx context.Context, profileID int64, sort string) ([]Item, error) {
	return s.items(ctx, profileID, `WHERE i.kind = 'film' AND i.missing = 0 `+orderBy(sort, "i"))
}

func orderBy(sort, t string) string {
	switch sort {
	case "added":
		if t == "sr" {
			return `ORDER BY MAX(i.added_at) DESC, sr.title`
		}
		return `ORDER BY i.added_at DESC, i.title`
	case "year":
		return `ORDER BY ` + t + `.year DESC, ` + t + `.title`
	}
	return `ORDER BY ` + t + `.title COLLATE NOCASE`
}

type SearchResult struct {
	Series   []Series `json:"series"`
	Films    []Item   `json:"films"`
	Episodes []Item   `json:"episodes"`
}

func (s *Store) Search(ctx context.Context, profileID int64, q string) (SearchResult, error) {
	var res SearchResult
	q = strings.TrimSpace(q)
	if q == "" {
		return SearchResult{Series: []Series{}, Films: []Item{}, Episodes: []Item{}}, nil
	}
	like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
	var err error
	if res.Series, err = s.seriesList(ctx, profileID, `WHERE sr.title LIKE ?`, `ORDER BY sr.title LIMIT 20`, like); err != nil {
		return res, err
	}
	if res.Films, err = s.items(ctx, profileID, `WHERE i.kind = 'film' AND i.missing = 0 AND i.title LIKE ? ORDER BY i.title LIMIT 20`, like); err != nil {
		return res, err
	}
	res.Episodes, err = s.items(ctx, profileID, `WHERE i.kind = 'episode' AND i.missing = 0 AND i.episode_title LIKE ? ORDER BY sr.title, i.season, i.episode LIMIT 20`, like)
	return res, err
}

type Counts struct {
	Series   int `json:"series"`
	Films    int `json:"films"`
	Episodes int `json:"episodes"`
}

func (s *Store) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(DISTINCT series_id) FROM items WHERE kind = 'episode' AND missing = 0),
		(SELECT COUNT(*) FROM items WHERE kind = 'film' AND missing = 0),
		(SELECT COUNT(*) FROM items WHERE kind = 'episode' AND missing = 0)`).Scan(&c.Series, &c.Films, &c.Episodes)
	return c, err
}

// ItemsWithoutThumb lists files that still need a still frame.
func (s *Store) ItemsWithoutThumb(ctx context.Context, limit int) ([]Item, error) {
	return s.items(ctx, 0, `WHERE i.thumb = '' AND i.missing = 0 ORDER BY i.added_at DESC LIMIT ?`, limit)
}
