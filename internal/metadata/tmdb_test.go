package metadata

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/primodevstudio/lantern/internal/library"
	"github.com/primodevstudio/lantern/internal/store"
)

func fakeTMDB(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/img/") {
			w.Write([]byte("jpegdata"))
			return
		}
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer eyTEST" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/search/movie" && r.URL.Query().Get("query") == "The Long Coast":
			io.WriteString(w, `{"results":[
				{"id":9,"title":"The Long Coast","release_date":"1987-03-01","overview":"Wrong decade."},
				{"id":10,"title":"The Long Coast","release_date":"2019-05-01","overview":"A ferry pilot.","poster_path":"/p.jpg","backdrop_path":"/b.jpg"}]}`)
		case r.URL.Path == "/search/movie":
			io.WriteString(w, `{"results":[{"id":11,"title":"Something Else","release_date":"2004-01-01"}]}`)
		case r.URL.Path == "/search/tv":
			io.WriteString(w, `{"results":[{"id":20,"name":"Harbour Lights","first_air_date":"2021-01-01","overview":"A harbour town.","poster_path":"/sp.jpg"}]}`)
		case r.URL.Path == "/tv/20/season/1":
			io.WriteString(w, `{"episodes":[{"episode_number":1,"name":"Low Tide","overview":"It begins.","still_path":"/s1.jpg"},{"episode_number":2,"name":"Fog Bank"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func setup(t *testing.T, token string) (*Enricher, *store.Store, *atomic.Int32) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	calls := &atomic.Int32{}
	srv := fakeTMDB(t, calls)
	t.Cleanup(srv.Close)
	e := &Enricher{Store: st, Token: token, ArtDir: t.TempDir(), APIBase: srv.URL, ImageBase: srv.URL + "/img/", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return e, st, calls
}

func save(t *testing.T, st *store.Store, it store.Item) int64 {
	t.Helper()
	it.Size, it.MTime, it.Probe = 1, 1, library.Probe{Duration: 60}
	id, err := st.SaveItem(context.Background(), it)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEnrichesFilmsSeriesAndEpisodes(t *testing.T) {
	ctx := context.Background()
	e, st, calls := setup(t, "eyTEST")
	coast := save(t, st, store.Item{Path: "/m/coast.mkv", Kind: "film", Title: "The Long Coast", Year: 2019})
	ferry := save(t, st, store.Item{Path: "/m/ferry.avi", Kind: "film", Title: "Night Ferry", Year: 2004})
	ep1 := save(t, st, store.Item{Path: "/s/e1.mkv", Kind: "episode", SeriesTitle: "Harbour Lights", Title: "Episode 1", Season: 1, Episode: 1})
	ep2 := save(t, st, store.Item{Path: "/s/e2.mkv", Kind: "episode", SeriesTitle: "Harbour Lights", Title: "Own Name", EpisodeTitle: "Own Name", Season: 1, Episode: 2})

	if err := e.Run(ctx); err != nil {
		t.Fatal(err)
	}

	film, _ := st.Item(ctx, 0, coast)
	if film.Overview != "A ferry pilot." || film.Poster == "" || film.Backdrop == "" {
		t.Fatalf("film not enriched with the 2019 match: %+v", film)
	}
	if b, _ := os.ReadFile(film.Poster); string(b) != "jpegdata" {
		t.Fatalf("poster not saved at %s", film.Poster)
	}
	if other, _ := st.Item(ctx, 0, ferry); other.Overview != "" || other.Poster != "" {
		t.Fatalf("a different title must not be used: %+v", other)
	}

	first, _ := st.Item(ctx, 0, ep1)
	if first.Title != "Low Tide" || first.Overview != "It begins." || !strings.HasPrefix(first.Thumb, "tmdb"+string(filepath.Separator)) {
		t.Fatalf("episode 1 = %+v", first)
	}
	if second, _ := st.Item(ctx, 0, ep2); second.Title != "Own Name" {
		t.Fatalf("a title from the file name must win, got %q", second.Title)
	}
	sr, _, _ := st.Series(ctx, 0, *first.SeriesID)
	if sr.Overview != "A harbour town." || sr.Poster == "" {
		t.Fatalf("series = %+v", sr)
	}

	// A second pass has nothing left to look up.
	before := calls.Load()
	if err := e.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != before {
		t.Fatalf("second pass made %d more requests", calls.Load()-before)
	}
}

func TestBadTokenStopsWithoutMarkingAnything(t *testing.T) {
	ctx := context.Background()
	e, st, _ := setup(t, "eyWRONG")
	save(t, st, store.Item{Path: "/m/coast.mkv", Kind: "film", Title: "The Long Coast", Year: 2019})
	if err := e.Run(ctx); err == nil {
		t.Fatal("expected an error for a rejected token")
	}
	pending, _ := st.PendingFilms(ctx)
	if len(pending) != 1 {
		t.Fatalf("film was marked as checked after an auth failure")
	}
}

func TestPickNeedsTheSameTitle(t *testing.T) {
	r := []searchResult{{ID: 1, Title: "Coast"}, {ID: 2, Title: "The Long Coast!", Release: "2018-12-30"}}
	if got, ok := pick(r, "The Long Coast", 2019, false); !ok || got.ID != 2 {
		t.Fatalf("got %+v %v", got, ok)
	}
	if _, ok := pick(r, "Long Coast", 0, false); ok {
		t.Fatal("a partial title must not match")
	}
}
