package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/primodevstudio/lantern/internal/library"
)

type fixture struct {
	s       *Store
	clock   time.Time
	profile int64
	ids     map[string]int64
}

func setup(t *testing.T) *fixture {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f := &fixture{s: s, clock: time.Date(2026, 6, 1, 20, 0, 0, 0, time.UTC), ids: map[string]int64{}}
	s.Now = func() time.Time { return f.clock }
	p, err := s.CreateProfile(context.Background(), "Alex", "#c9533c", "", true)
	if err != nil {
		t.Fatal(err)
	}
	f.profile = p.ID
	return f
}

func (f *fixture) tick(d time.Duration) { f.clock = f.clock.Add(d) }

func (f *fixture) episode(t *testing.T, series string, season, ep int) int64 {
	t.Helper()
	path := fmt.Sprintf("%s/S%02dE%02d.mkv", series, season, ep)
	id, err := f.s.SaveItem(context.Background(), Item{Path: path, Kind: "episode", SeriesTitle: series, Title: series,
		Season: season, Episode: ep, Size: 1, MTime: 1, Probe: library.Probe{Duration: 2700}})
	if err != nil {
		t.Fatal(err)
	}
	f.ids[fmt.Sprintf("%s %dx%d", series, season, ep)] = id
	return id
}

func (f *fixture) film(t *testing.T, title string) int64 {
	t.Helper()
	id, err := f.s.SaveItem(context.Background(), Item{Path: title + ".mp4", Kind: "film", Title: title, Size: 1, MTime: 1,
		Probe: library.Probe{Duration: 6000}})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) watch(t *testing.T, id int64, position float64) {
	t.Helper()
	f.tick(time.Minute)
	if _, err := f.s.SaveProgress(context.Background(), f.profile, id, position, 2700); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) upNext(t *testing.T) []string {
	t.Helper()
	list, err := f.s.UpNext(context.Background(), f.profile, 10)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range list {
		name := n.Item.Title
		if n.Item.Kind == "episode" {
			name = fmt.Sprintf("%s %dx%d", n.Item.SeriesTitle, n.Item.Season, n.Item.Episode)
		}
		out = append(out, name+" "+n.Reason)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFinishedRules(t *testing.T) {
	cases := []struct {
		pos, dur float64
		want     bool
	}{
		{0, 2700, false},
		{2400, 2700, false},
		{2560, 2700, true}, // credits on a long episode
		{555, 600, true},   // 92% of a short clip
		{500, 600, false},
		{10, 0, false},
	}
	for _, c := range cases {
		if got := finished(c.pos, c.dur); got != c.want {
			t.Errorf("finished(%v, %v) = %v", c.pos, c.dur, got)
		}
	}
}

func TestContinueWatchingAndNextEpisode(t *testing.T) {
	f := setup(t)
	e1 := f.episode(t, "Night Ferry", 1, 1)
	e2 := f.episode(t, "Night Ferry", 1, 2)
	f.episode(t, "Night Ferry", 1, 3)
	film := f.film(t, "Saltwater Road")

	if got := f.upNext(t); len(got) != 0 {
		t.Fatalf("nothing watched yet, got %v", got)
	}

	f.watch(t, e1, 30) // too little to count as started
	if got := f.upNext(t); len(got) != 0 {
		t.Fatalf("30 seconds should not count: %v", got)
	}

	f.watch(t, e1, 1200)
	if got := f.upNext(t); !eq(got, []string{"Night Ferry 1x1 continue"}) {
		t.Fatalf("part-way: %v", got)
	}

	f.watch(t, e1, 2600) // credits
	if got := f.upNext(t); !eq(got, []string{"Night Ferry 1x2 next"}) {
		t.Fatalf("after finishing: %v", got)
	}

	f.watch(t, film, 900)
	if got := f.upNext(t); !eq(got, []string{"Saltwater Road continue", "Night Ferry 1x2 next"}) {
		t.Fatalf("most recent first: %v", got)
	}

	f.watch(t, e2, 600)
	if got := f.upNext(t); !eq(got, []string{"Night Ferry 1x2 continue", "Saltwater Road continue"}) {
		t.Fatalf("one entry per series: %v", got)
	}
}

func TestSkipsEpisodesAlreadyWatched(t *testing.T) {
	f := setup(t)
	e1 := f.episode(t, "Red Line", 1, 1)
	f.episode(t, "Red Line", 1, 2)
	e3 := f.episode(t, "Red Line", 1, 3)
	e4 := f.episode(t, "Red Line", 1, 4)

	f.watch(t, e3, 2700) // watched out of order
	f.watch(t, e1, 2700)
	if got := f.upNext(t); !eq(got, []string{"Red Line 1x2 next"}) {
		t.Fatalf("got %v", got)
	}
	_ = e4
}

func TestRewatchCarriesOnInOrder(t *testing.T) {
	f := setup(t)
	var eps []int64
	for i := 1; i <= 4; i++ {
		eps = append(eps, f.episode(t, "Field Notes", 1, i))
	}
	for _, id := range eps {
		f.watch(t, id, 2700)
	}
	if got := f.upNext(t); len(got) != 0 {
		t.Fatalf("series finished, got %v", got)
	}

	// Start again from episode one.
	f.watch(t, eps[0], 900)
	if got := f.upNext(t); !eq(got, []string{"Field Notes 1x1 continue"}) {
		t.Fatalf("rewatch in progress: %v", got)
	}
	f.watch(t, eps[0], 2700)
	if got := f.upNext(t); !eq(got, []string{"Field Notes 1x2 next"}) {
		t.Fatalf("rewatch should offer episode 2 even though it was watched: %v", got)
	}
	p, _ := f.s.SaveProgress(context.Background(), f.profile, eps[0], 0, 2700)
	if p.Plays != 2 {
		t.Errorf("plays = %d", p.Plays)
	}
}

func TestNewSeasonBadge(t *testing.T) {
	f := setup(t)
	e := f.episode(t, "Low Tide", 1, 1)
	f.watch(t, e, 2700)
	if got := f.upNext(t); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	f.tick(30 * 24 * time.Hour)
	f.episode(t, "Low Tide", 2, 1)
	if got := f.upNext(t); !eq(got, []string{"Low Tide 2x1 new-season"}) {
		t.Fatalf("got %v", got)
	}
}

func TestProgressIsPerProfile(t *testing.T) {
	f := setup(t)
	id := f.film(t, "Orchard")
	f.watch(t, id, 1000)
	other, _ := f.s.CreateProfile(context.Background(), "Sam", "#6fb3a8", "1234", false)
	list, _ := f.s.UpNext(context.Background(), other.ID, 10)
	if len(list) != 0 {
		t.Fatalf("other profile sees %v", list)
	}
	if err := f.s.CheckPIN(context.Background(), other.ID, "0000"); err != ErrPIN {
		t.Errorf("wrong pin err = %v", err)
	}
	if err := f.s.CheckPIN(context.Background(), other.ID, "1234"); err != nil {
		t.Errorf("right pin err = %v", err)
	}
}

func TestRescanKeepsIDsAndProgress(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.film(t, "Ember Hill")
	f.watch(t, id, 1000)
	again, err := f.s.SaveItem(ctx, Item{Path: "Ember Hill.mp4", Kind: "film", Title: "Ember Hill", Year: 2020, Size: 2, MTime: 2})
	if err != nil || again != id {
		t.Fatalf("id changed: %d vs %d (%v)", again, id, err)
	}
	it, _ := f.s.Item(ctx, f.profile, id)
	if it.Year != 2020 || it.Progress == nil || it.Progress.Position != 1000 {
		t.Fatalf("item = %+v", it)
	}

	f.s.MarkMissing(ctx, map[string]bool{})
	if _, err := f.s.Item(ctx, f.profile, id); err != ErrNotFound {
		t.Fatalf("missing file still listed: %v", err)
	}
	f.s.SaveItem(ctx, Item{Path: "Ember Hill.mp4", Kind: "film", Title: "Ember Hill", Size: 2, MTime: 2})
	it, _ = f.s.Item(ctx, f.profile, id)
	if it.Progress == nil {
		t.Fatal("progress lost when the file came back")
	}
}

func TestSeriesGrouping(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.s.SaveItem(ctx, Item{Path: "a/S01E01.mkv", Kind: "episode", SeriesTitle: "The Quiet Coast", Season: 1, Episode: 1, Size: 1, MTime: 1})
	f.s.SaveItem(ctx, Item{Path: "b/the.quiet.coast.s01e02.mkv", Kind: "episode", SeriesTitle: "the quiet coast", Season: 1, Episode: 2, Size: 1, MTime: 1})
	f.s.SaveItem(ctx, Item{Path: "c/S02E01.mkv", Kind: "episode", SeriesTitle: "The Quiet Coast", Season: 2, Episode: 1, Size: 1, MTime: 1})
	list, _ := f.s.AllSeries(ctx, f.profile, "")
	if len(list) != 1 || list[0].Episodes != 3 || list[0].Seasons != 2 {
		t.Fatalf("series = %+v", list)
	}
	c, _ := f.s.Counts(ctx)
	if c.Series != 1 || c.Episodes != 3 {
		t.Errorf("counts = %+v", c)
	}
}
