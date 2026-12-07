// Package metadata fills in posters, backdrops, descriptions and episode
// names from TMDB when the server has an API read access token. Everything
// is optional: without a token Lantern works from the files alone.
package metadata

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/primodevstudio/lantern/internal/store"
)

const (
	apiBase   = "https://api.themoviedb.org/3"
	imageBase = "https://image.tmdb.org/t/p/"
)

// Enricher matches the library against TMDB and saves what it finds.
type Enricher struct {
	Store    *store.Store
	Token    string // TMDB API read access token
	ArtDir   string // where images are saved; must be absolute
	Language string // e.g. en-US
	Log      *slog.Logger

	// APIBase and ImageBase can be pointed at a test server.
	APIBase   string
	ImageBase string
	HTTP      *http.Client
}

func (e *Enricher) Enabled() bool { return e != nil && e.Token != "" }

func (e *Enricher) client() *http.Client {
	if e.HTTP != nil {
		return e.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (e *Enricher) api() string {
	if e.APIBase != "" {
		return e.APIBase
	}
	return apiBase
}

func (e *Enricher) images() string {
	if e.ImageBase != "" {
		return e.ImageBase
	}
	return imageBase
}

func (e *Enricher) lang() string {
	if e.Language != "" {
		return e.Language
	}
	return "en-US"
}

// Run looks up everything that has not been looked up before. It stops at
// the first sign that the token is wrong, so a bad token does not mark the
// whole library as checked.
func (e *Enricher) Run(ctx context.Context) error {
	if !e.Enabled() {
		return nil
	}
	films, err := e.Store.PendingFilms(ctx)
	if err != nil {
		return err
	}
	for _, f := range films {
		if err := e.film(ctx, f); err != nil {
			return err
		}
	}
	series, err := e.Store.PendingSeries(ctx)
	if err != nil {
		return err
	}
	for _, s := range series {
		if err := e.series(ctx, s); err != nil {
			return err
		}
	}
	episodes, err := e.Store.PendingEpisodes(ctx)
	if err != nil {
		return err
	}
	return e.episodes(ctx, episodes)
}

var errAuth = errors.New("TMDB rejected the access token")

type searchResult struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Name         string `json:"name"`
	Original     string `json:"original_title"`
	OriginalName string `json:"original_name"`
	Release      string `json:"release_date"`
	FirstAir     string `json:"first_air_date"`
	Overview     string `json:"overview"`
	Poster       string `json:"poster_path"`
	Backdrop     string `json:"backdrop_path"`
	Popularity   float64
}

func (e *Enricher) film(ctx context.Context, f store.Lookup) error {
	params := url.Values{"query": {f.Title}, "include_adult": {"false"}}
	if f.Year > 0 {
		params.Set("year", strconv.Itoa(f.Year))
	}
	var res struct{ Results []searchResult }
	if err := e.get(ctx, "/search/movie", params, &res); err != nil {
		if errors.Is(err, errAuth) || ctx.Err() != nil {
			return err
		}
		e.Log.Warn("tmdb film lookup failed", "title", f.Title, "err", err)
		return nil
	}
	m := store.Metadata{Kind: "film", Ref: f.ID}
	if best, ok := pick(res.Results, f.Title, f.Year, false); ok {
		m.TMDBID = best.ID
		m.Overview = best.Overview
		m.Poster = e.save(ctx, "w500", best.Poster)
		m.Backdrop = e.save(ctx, "w1280", best.Backdrop)
	}
	return e.Store.PutMetadata(ctx, m)
}

func (e *Enricher) series(ctx context.Context, s store.Lookup) error {
	params := url.Values{"query": {s.Title}, "include_adult": {"false"}}
	if s.Year > 0 {
		params.Set("first_air_date_year", strconv.Itoa(s.Year))
	}
	var res struct{ Results []searchResult }
	if err := e.get(ctx, "/search/tv", params, &res); err != nil {
		if errors.Is(err, errAuth) || ctx.Err() != nil {
			return err
		}
		e.Log.Warn("tmdb series lookup failed", "title", s.Title, "err", err)
		return nil
	}
	m := store.Metadata{Kind: "series", Ref: s.ID}
	if best, ok := pick(res.Results, s.Title, s.Year, true); ok {
		m.TMDBID = best.ID
		m.Overview = best.Overview
		m.Poster = e.save(ctx, "w500", best.Poster)
		m.Backdrop = e.save(ctx, "w1280", best.Backdrop)
	}
	return e.Store.PutMetadata(ctx, m)
}

func (e *Enricher) episodes(ctx context.Context, list []store.EpisodeLookup) error {
	type seasonKey struct {
		show   int64
		season int
	}
	type episode struct {
		Number   int    `json:"episode_number"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Still    string `json:"still_path"`
	}
	cache := map[seasonKey]map[int]episode{}
	for _, ep := range list {
		key := seasonKey{ep.SeriesTMDBID, ep.Season}
		eps, ok := cache[key]
		if !ok {
			var res struct{ Episodes []episode }
			err := e.get(ctx, fmt.Sprintf("/tv/%d/season/%d", ep.SeriesTMDBID, ep.Season), url.Values{}, &res)
			if errors.Is(err, errAuth) || ctx.Err() != nil {
				return err
			}
			eps = map[int]episode{}
			if err != nil {
				e.Log.Warn("tmdb season lookup failed", "show", ep.SeriesTMDBID, "season", ep.Season, "err", err)
			}
			for _, x := range res.Episodes {
				eps[x.Number] = x
			}
			cache[key] = eps
		}
		m := store.Metadata{Kind: "episode", Ref: ep.ItemID}
		if x, ok := eps[ep.Episode]; ok {
			m.Title = x.Name
			m.Overview = x.Overview
			if p := e.save(ctx, "w780", x.Still); p != "" {
				if rel, err := filepath.Rel(e.ArtDir, p); err == nil {
					m.Thumb = rel
				}
			}
		}
		if err := e.Store.PutMetadata(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func (e *Enricher) get(ctx context.Context, path string, params url.Values, out any) error {
	params.Set("language", e.lang())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.api()+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if strings.HasPrefix(e.Token, "ey") {
		req.Header.Set("Authorization", "Bearer "+e.Token)
	} else {
		// A v3 API key rather than a read access token.
		q := req.URL.Query()
		q.Set("api_key", e.Token)
		req.URL.RawQuery = q.Encode()
	}
	res, err := e.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return errAuth
	case res.StatusCode == http.StatusTooManyRequests:
		select {
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
		return e.get(ctx, path, params, out)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("TMDB answered %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

// save downloads one image into the art folder and returns its path, or ""
// when there is no image or the download fails.
func (e *Enricher) save(ctx context.Context, size, path string) string {
	if path == "" || e.ArtDir == "" {
		return ""
	}
	sum := sha1.Sum([]byte(size + path))
	dir := filepath.Join(e.ArtDir, "tmdb")
	dest := filepath.Join(dir, hex.EncodeToString(sum[:10])+filepath.Ext(path))
	if _, err := os.Stat(dest); err == nil {
		return dest
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.images()+size+path, nil)
	if err != nil {
		return ""
	}
	res, err := e.client().Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return ""
	}
	_, err = io.Copy(f, io.LimitReader(res.Body, 20<<20))
	f.Close()
	if err != nil || os.Rename(tmp, dest) != nil {
		os.Remove(tmp)
		return ""
	}
	return dest
}

var nonWord = regexp.MustCompile(`[^\pL\pN]+`)

func normalise(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "&", "and"))
	return strings.TrimSpace(nonWord.ReplaceAllString(s, " "))
}

func yearOf(date string) int {
	if len(date) >= 4 {
		y, _ := strconv.Atoi(date[:4])
		return y
	}
	return 0
}

// pick chooses the result to trust. A wrong poster is worse than none, so a
// result needs a matching title, and a matching year when the file has one.
func pick(results []searchResult, title string, year int, tv bool) (searchResult, bool) {
	want := normalise(title)
	for _, r := range results {
		names := []string{r.Title, r.Original}
		date := r.Release
		if tv {
			names = []string{r.Name, r.OriginalName}
			date = r.FirstAir
		}
		same := false
		for _, n := range names {
			if n != "" && normalise(n) == want {
				same = true
			}
		}
		if !same {
			continue
		}
		if year > 0 {
			got := yearOf(date)
			if got != 0 && (got < year-1 || got > year+1) {
				continue
			}
		}
		return r, true
	}
	return searchResult{}, false
}
