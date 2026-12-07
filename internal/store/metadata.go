package store

import "context"

// Metadata is what an online lookup added to a film, series or episode.
type Metadata struct {
	Kind     string // film, series or episode
	Ref      int64  // item id, or series id for a series
	TMDBID   int64
	Title    string
	Overview string
	Poster   string // absolute path
	Backdrop string // absolute path
	Thumb    string // relative to the art folder, like generated stills
}

// Lookup is a title waiting to be matched.
type Lookup struct {
	ID    int64
	Title string
	Year  int
}

// EpisodeLookup is an episode of a matched series that has no details yet.
type EpisodeLookup struct {
	ItemID       int64
	SeriesTMDBID int64
	Season       int
	Episode      int
}

func (s *Store) PutMetadata(ctx context.Context, m Metadata) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO metadata (kind, ref, tmdb_id, title, overview, poster, backdrop, thumb, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(kind, ref) DO UPDATE SET tmdb_id = excluded.tmdb_id, title = excluded.title, overview = excluded.overview,
			poster = excluded.poster, backdrop = excluded.backdrop, thumb = excluded.thumb, checked_at = excluded.checked_at`,
		m.Kind, m.Ref, m.TMDBID, m.Title, m.Overview, m.Poster, m.Backdrop, m.Thumb, s.now())
	return err
}

// PendingFilms lists films that have never been looked up.
func (s *Store) PendingFilms(ctx context.Context) ([]Lookup, error) {
	return s.lookups(ctx, `SELECT i.id, i.title, i.year FROM items i
		LEFT JOIN metadata m ON m.kind = 'film' AND m.ref = i.id
		WHERE i.kind = 'film' AND i.missing = 0 AND m.ref IS NULL ORDER BY i.id`)
}

// PendingSeries lists series that have never been looked up.
func (s *Store) PendingSeries(ctx context.Context) ([]Lookup, error) {
	return s.lookups(ctx, `SELECT sr.id, sr.title, sr.year FROM series sr
		LEFT JOIN metadata m ON m.kind = 'series' AND m.ref = sr.id
		WHERE m.ref IS NULL ORDER BY sr.id`)
}

func (s *Store) lookups(ctx context.Context, q string) ([]Lookup, error) {
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lookup
	for rows.Next() {
		var l Lookup
		if err := rows.Scan(&l.ID, &l.Title, &l.Year); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// PendingEpisodes lists episodes of matched series that have not had their
// own details fetched yet, ordered so a season can be fetched once.
func (s *Store) PendingEpisodes(ctx context.Context) ([]EpisodeLookup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, sm.tmdb_id, i.season, i.episode FROM items i
		JOIN metadata sm ON sm.kind = 'series' AND sm.ref = i.series_id AND sm.tmdb_id > 0
		LEFT JOIN metadata m ON m.kind = 'episode' AND m.ref = i.id
		WHERE i.kind = 'episode' AND i.missing = 0 AND m.ref IS NULL
		ORDER BY sm.tmdb_id, i.season, i.episode`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EpisodeLookup
	for rows.Next() {
		var e EpisodeLookup
		if err := rows.Scan(&e.ItemID, &e.SeriesTMDBID, &e.Season, &e.Episode); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ClearMetadata forgets every lookup, so the next pass matches again.
func (s *Store) ClearMetadata(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM metadata`)
	return err
}
