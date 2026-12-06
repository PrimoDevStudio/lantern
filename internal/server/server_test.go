package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/primodevstudio/lantern/internal/scanner"
	"github.com/primodevstudio/lantern/internal/store"
	"github.com/primodevstudio/lantern/internal/subtitles"
	"github.com/primodevstudio/lantern/internal/transcode"
)

type env struct {
	t      *testing.T
	srv    *Server
	http   *httptest.Server
	client *http.Client
}

// setup builds a server over a library folder. With ffmpeg available it
// creates two short real files so playback paths can be tested end to end.
func setup(t *testing.T) *env {
	t.Helper()
	ffmpeg, _ := exec.LookPath("ffmpeg")
	ffprobe, _ := exec.LookPath("ffprobe")
	if ffmpeg == "" || ffprobe == "" {
		t.Skip("ffmpeg and ffprobe are needed for server tests")
	}
	lib := t.TempDir()
	data := t.TempDir()
	mk := func(rel string, args ...string) {
		p := filepath.Join(lib, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		base := []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=320x240:d=12:r=24",
			"-f", "lavfi", "-i", "sine=d=12", "-shortest", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-g", "48"}
		if out, err := exec.Command(ffmpeg, append(append(base, args...), p)...).CombinedOutput(); err != nil {
			t.Fatalf("making %s: %v %s", rel, err, out)
		}
	}
	mk("Films/Orchard (2020).mp4", "-c:a", "aac")
	mk("Series/Low Tide/Season 1/Low Tide S01E01 Rock pools.mkv", "-c:a", "ac3")
	mk("Series/Low Tide/Season 1/Low Tide S01E02 Sandbar.mkv", "-c:a", "aac")
	os.WriteFile(filepath.Join(lib, "Films/Orchard (2020).en.srt"), []byte("1\n00:00:01,000 --> 00:00:03,000\nHello\n\n2\n00:00:08,000 --> 00:00:10,000\nAgain\n"), 0o644)

	st, err := store.Open(filepath.Join(data, "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sc := &scanner.Scanner{Store: st, Roots: []string{lib}, FFmpeg: ffmpeg, FFprobe: ffprobe, ArtDir: filepath.Join(data, "art"), Log: log}
	if err := sc.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	sessions := transcode.NewManager(ffmpeg, ffprobe, filepath.Join(data, "cache"), transcode.Encoder{Name: "libx264", Label: "Software"}, log)
	t.Cleanup(func() {
		for _, s := range sessions.List() {
			sessions.Stop(s.ID)
		}
	})
	srv := &Server{Name: "test", Version: "test", Store: st, Scanner: sc, Sessions: sessions,
		Subtitles: &subtitles.Converter{FFmpeg: ffmpeg, CacheDir: filepath.Join(data, "subs")}, ArtDir: filepath.Join(data, "art"),
		Log: log, Started: time.Now()}
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	jar, _ := cookiejar.New(nil)
	return &env{t: t, srv: srv, http: hs, client: &http.Client{Jar: jar}}
}

func (e *env) do(method, path string, body any, out any) int {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.http.URL+path, r)
	req.Header.Set("Content-Type", "application/json")
	res, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

var chrome = map[string]any{"containers": []string{"mp4", "webm"}, "videoCodecs": []string{"h264", "vp9"}, "audioCodecs": []string{"aac", "opus"}}

func TestProfilesAndAuth(t *testing.T) {
	e := setup(t)
	if code := e.do("GET", "/api/home", nil, nil); code != 401 {
		t.Fatalf("home without a profile = %d", code)
	}
	var info map[string]any
	e.do("GET", "/api/server", nil, &info)
	if info["needsSetup"] != true {
		t.Fatalf("server = %v", info)
	}
	if code := e.do("POST", "/api/setup", map[string]string{"name": "Alex", "pin": "12"}, nil); code != 422 {
		t.Fatalf("short pin = %d", code)
	}
	if code := e.do("POST", "/api/setup", map[string]string{"name": "Alex"}, nil); code != 200 {
		t.Fatalf("setup = %d", code)
	}
	if code := e.do("POST", "/api/setup", map[string]string{"name": "Eve"}, nil); code != 403 {
		t.Fatalf("second setup = %d", code)
	}
	var sam store.Profile
	e.do("POST", "/api/profiles", map[string]string{"name": "Sam", "pin": "4321"}, &sam)
	if !sam.HasPIN {
		t.Fatal("pin not stored")
	}

	e.do("POST", "/api/logout", nil, nil)
	if code := e.do("POST", "/api/profiles/2/login", map[string]string{"pin": "0000"}, nil); code != 401 {
		t.Fatalf("wrong pin = %d", code)
	}
	var login struct{ Token string }
	if code := e.do("POST", "/api/profiles/2/login", map[string]string{"pin": "4321"}, &login); code != 200 || login.Token == "" {
		t.Fatalf("login = %d", code)
	}
	// Sam is not the main profile.
	if code := e.do("POST", "/api/profiles", map[string]string{"name": "X"}, nil); code != 403 {
		t.Fatalf("non-admin create = %d", code)
	}

	// Bearer tokens work for the mobile app.
	req, _ := http.NewRequest("GET", e.http.URL+"/api/home", nil)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	res, _ := http.DefaultClient.Do(req)
	if res.StatusCode != 200 {
		t.Fatalf("bearer = %d", res.StatusCode)
	}
}

func TestLibraryAndPlayback(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/setup", map[string]string{"name": "Alex"}, nil)

	var films []store.Item
	e.do("GET", "/api/films", nil, &films)
	if len(films) != 1 || films[0].Title != "Orchard" || films[0].Year != 2020 {
		t.Fatalf("films = %+v", films)
	}
	var series []store.Series
	e.do("GET", "/api/series", nil, &series)
	if len(series) != 1 || series[0].Episodes != 2 {
		t.Fatalf("series = %+v", series)
	}

	film := films[0]
	var direct playResponse
	e.do("POST", "/api/items/"+itoa(film.ID)+"/play", map[string]any{"caps": chrome}, &direct)
	if direct.Mode != "direct" || direct.URL == "" || len(direct.Subtitles) != 1 {
		t.Fatalf("direct = %+v", direct)
	}

	req, _ := http.NewRequest("GET", e.http.URL+direct.URL, nil)
	req.Header.Set("Range", "bytes=0-99")
	res, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("range = %d", res.StatusCode)
	}

	res, _ = e.client.Get(e.http.URL + direct.Subtitles[0].URL)
	vtt, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.HasPrefix(vtt, []byte("WEBVTT")) || !bytes.Contains(vtt, []byte("Hello")) {
		t.Fatalf("subtitles = %s", vtt)
	}

	var sr struct{ Episodes []store.Item }
	e.do("GET", "/api/series/"+itoa(series[0].ID), nil, &sr)
	ep := sr.Episodes[0]
	var remux playResponse
	e.do("POST", "/api/items/"+itoa(ep.ID)+"/play", map[string]any{"caps": chrome, "offset": 5}, &remux)
	if remux.Mode != "remux" || remux.Session == "" || remux.Next == nil || remux.Next.Episode != 2 {
		t.Fatalf("remux = %+v", remux)
	}
	// Two-second keyframes: starting at 5 seconds snaps back to 4.
	if remux.Offset != 4 || remux.Start != 1 {
		t.Errorf("offset %v start %v", remux.Offset, remux.Start)
	}
	res, _ = e.client.Get(e.http.URL + remux.URL)
	playlist, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.Contains(playlist, []byte("#EXTM3U")) || !bytes.Contains(playlist, []byte(".m4s")) {
		t.Fatalf("playlist = %s", playlist)
	}
	if code := e.do("DELETE", "/api/sessions/"+remux.Session, nil, nil); code != 204 {
		t.Fatalf("stop = %d", code)
	}
	res, _ = e.client.Get(e.http.URL + remux.URL)
	if res.StatusCode != 404 {
		t.Fatalf("stopped session = %d", res.StatusCode)
	}
}

func TestProgressAndHome(t *testing.T) {
	e := setup(t)
	e.do("POST", "/api/setup", map[string]string{"name": "Alex"}, nil)
	var films []store.Item
	e.do("GET", "/api/films", nil, &films)
	id := itoa(films[0].ID)

	e.do("POST", "/api/items/"+id+"/progress", map[string]any{"position": 5}, nil)
	var home struct{ UpNext []store.Next }
	e.do("GET", "/api/home", nil, &home)
	if len(home.UpNext) != 1 || home.UpNext[0].Reason != "continue" {
		t.Fatalf("home = %+v", home.UpNext)
	}

	var p playResponse
	e.do("POST", "/api/items/"+id+"/play", map[string]any{"caps": chrome}, &p)
	if p.Start != 5 {
		t.Fatalf("resume start = %v", p.Start)
	}

	e.do("POST", "/api/items/"+id+"/watched", map[string]bool{"watched": true}, nil)
	e.do("GET", "/api/home", nil, &home)
	if len(home.UpNext) != 0 {
		t.Fatalf("after watched = %+v", home.UpNext)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestDemoModeKeepsProfilesOpen(t *testing.T) {
	e := setup(t)
	e.srv.Demo = true
	e.do("POST", "/api/setup", map[string]string{"name": "Alex"}, nil)

	var info map[string]any
	e.do("GET", "/api/server", nil, &info)
	if info["demo"] != true {
		t.Fatalf("server info = %v", info)
	}
	if code := e.do("POST", "/api/profiles", map[string]string{"name": "Locked", "pin": "1234"}, nil); code != 403 {
		t.Fatalf("profile with PIN in demo = %d", code)
	}
	var sam store.Profile
	if code := e.do("POST", "/api/profiles", map[string]string{"name": "Sam"}, &sam); code != 201 {
		t.Fatalf("profile without PIN in demo = %d", code)
	}
	if code := e.do("DELETE", "/api/profiles/"+itoa(sam.ID), nil, nil); code != 403 {
		t.Fatalf("delete profile in demo = %d", code)
	}
}
