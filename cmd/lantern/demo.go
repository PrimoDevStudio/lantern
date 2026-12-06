package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/primodevstudio/lantern/internal/store"
)

// The sample library is generated, not downloaded: abstract moving colour
// fields with a title card. It covers the cases that matter for playback:
// files a browser plays as they are, files that only need repackaging, and
// files that have to be converted, plus embedded and external subtitles.

type sample struct {
	path     string
	title    string
	sub      string
	colors   [2]string
	seconds  int
	codec    string // h264 or hevc
	audio    string // aac or ac3
	subs     bool   // embed an English subtitle track
	external bool   // write an .en.srt next to the file
}

var films = []sample{
	{path: "Films/Saltwater Road (2021)/Saltwater Road (2021).mp4", title: "Saltwater Road", sub: "2021", colors: [2]string{"0x5b4636", "0xd9a066"}, seconds: 150, codec: "h264", audio: "aac", external: true},
	{path: "Films/Brass Valley (2017)/Brass Valley (2017).mkv", title: "Brass Valley", sub: "2017", colors: [2]string{"0x8a7a3f", "0x2b2a1c"}, seconds: 120, codec: "h264", audio: "ac3", subs: true},
	{path: "Films/Orchard (2020)/Orchard (2020).mkv", title: "Orchard", sub: "2020", colors: [2]string{"0x4d5a3a", "0xc9d6a3"}, seconds: 120, codec: "hevc", audio: "aac"},
	{path: "Films/Paper Moons (2015)/Paper Moons (2015).mp4", title: "Paper Moons", sub: "2015", colors: [2]string{"0x5c3d58", "0xe8c9d8"}, seconds: 90, codec: "h264", audio: "aac"},
	{path: "Films/Ember Hill (2019)/Ember Hill (2019).mkv", title: "Ember Hill", sub: "2019", colors: [2]string{"0x6b3a3a", "0xe8664a"}, seconds: 90, codec: "h264", audio: "aac"},
}

type show struct {
	folder string
	title  string
	colors [2]string
	eps    [][]string // per season, episode titles
}

var shows = []show{
	{"The Quiet Coast", "The Quiet Coast", [2]string{"0x24343a", "0xe9dcc4"}, [][]string{
		{"Arrival", "The keeper's son", "Supply boat"},
		{"Weather turning", "Signal fires", "Storm warning", "The lighthouse keeper", "Low water", "Harbour lights"},
	}},
	{"Night Ferry", "Night Ferry", [2]string{"0x463a52", "0x9aa7d6"}, [][]string{{"Last crossing", "Fog bank", "Passenger list", "Morning port"}}},
	{"Field Notes", "Field Notes", [2]string{"0x2f3d33", "0xa3c4a0"}, [][]string{{"Wetlands", "Birdsong", "Long exposure"}}},
	{"Red Line", "Red Line", [2]string{"0x56392f", "0xe07a5f"}, [][]string{{"Terminus", "Night shift"}, {"Signal failure", "Rush hour"}, {"New timetable"}}},
	{"Low Tide", "Low Tide", [2]string{"0x35505a", "0xbfd8dc"}, [][]string{{"Rock pools", "Sandbar", "Spring tide"}}},
}

func demo(dir string) error {
	ffmpeg := tool("ffmpeg")
	if ffmpeg == "" {
		return errors.New("the sample library is generated with ffmpeg, which is not installed")
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", dir)
	}
	text := supportsText(ffmpeg)

	var all []sample
	all = append(all, films...)
	for _, s := range shows {
		for si, season := range s.eps {
			for ei, name := range season {
				all = append(all, sample{
					path:    fmt.Sprintf("Series/%s/Season %d/%s S%02dE%02d %s.mkv", s.folder, si+1, s.title, si+1, ei+1, name),
					title:   s.title,
					sub:     fmt.Sprintf("S%d E%d. %s", si+1, ei+1, name),
					colors:  s.colors,
					seconds: 75,
					codec:   "h264",
					audio:   map[bool]string{true: "ac3", false: "aac"}[si%2 == 1],
					subs:    ei == 0,
				})
			}
		}
	}

	for i, s := range all {
		fmt.Printf("[%d/%d] %s\n", i+1, len(all), s.path)
		if err := render(ffmpeg, filepath.Join(dir, s.path), s, text); err != nil {
			return fmt.Errorf("%s: %w", s.path, err)
		}
	}

	for _, f := range films {
		if err := poster(ffmpeg, filepath.Join(dir, filepath.Dir(f.path), "poster.jpg"), f.title, f.sub, f.colors, text); err != nil {
			return err
		}
	}
	for _, s := range shows {
		if err := poster(ffmpeg, filepath.Join(dir, "Series", s.folder, "poster.jpg"), s.title, fmt.Sprintf("%d seasons", len(s.eps)), s.colors, text); err != nil {
			return err
		}
	}
	return nil
}

func supportsText(ffmpeg string) bool {
	err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=s=64x64:d=0.1",
		"-vf", "drawtext=text=x:fontsize=10", "-f", "null", "-").Run()
	return err == nil
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `:`, `\:`, `'`, `\'`, `,`, `\,`, `%`, `\%`).Replace(s)
}

func render(ffmpeg, out string, s sample, text bool) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	// Gradients are smooth, so render them small and scale up: far quicker.
	vf := fmt.Sprintf("gradients=s=320x180:c0=%s:c1=%s:x0=0:y0=0:x1=320:y1=180:speed=0.012:d=%d:r=24,scale=1280:720", s.colors[0], s.colors[1], s.seconds)
	if text {
		vf += fmt.Sprintf(",drawtext=text='%s':fontsize=64:fontcolor=white@0.92:x=80:y=h-210,drawtext=text='%s':fontsize=30:fontcolor=white@0.75:x=82:y=h-125",
			escape(s.title), escape(s.sub))
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", vf,
		"-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=color=brown:amplitude=0.03:d=%d", s.seconds)}
	var srt string
	if s.subs || s.external {
		srt = out + ".tmp.srt"
		os.WriteFile(srt, []byte(subtitleText(s.seconds)), 0o644)
		defer os.Remove(srt)
	}
	if s.subs {
		args = append(args, "-i", srt)
	}
	args = append(args, "-map", "0:v", "-map", "1:a")
	if s.subs {
		args = append(args, "-map", "2:s", "-c:s", "srt", "-metadata:s:s:0", "language=eng")
	}
	switch s.codec {
	case "hevc":
		args = append(args, "-c:v", "libx265", "-preset", "veryfast", "-crf", "30", "-x265-params", "log-level=error")
	default:
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "28", "-pix_fmt", "yuv420p")
	}
	if s.audio == "ac3" {
		args = append(args, "-c:a", "ac3", "-b:a", "192k")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "96k")
	}
	args = append(args, "-metadata:s:a:0", "language=eng", "-shortest")
	if strings.HasSuffix(out, ".mp4") {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, out)
	if b, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(b)))
	}
	if s.external {
		base := strings.TrimSuffix(out, filepath.Ext(out))
		return os.WriteFile(base+".en.srt", []byte(subtitleText(s.seconds)), 0o644)
	}
	return nil
}

var lines = []string{
	"The lamp has to be lit by six.",
	"Then we leave at first light.",
	"Did you hear that?",
	"It's only the wind on the water.",
	"Keep the log. Every night.",
}

func subtitleText(seconds int) string {
	var b strings.Builder
	n := 1
	for t := 4; t+3 < seconds; t += 9 {
		fmt.Fprintf(&b, "%d\n00:%02d:%02d,000 --> 00:%02d:%02d,500\n%s\n\n", n, t/60, t%60, (t+3)/60, (t+3)%60, lines[(n-1)%len(lines)])
		n++
	}
	return b.String()
}

func poster(ffmpeg, out, title, sub string, colors [2]string, text bool) error {
	vf := fmt.Sprintf("gradients=s=600x900:c0=%s:c1=%s:x0=0:y0=900:x1=600:y1=0:d=1", colors[0], colors[1])
	if text {
		vf += fmt.Sprintf(",drawtext=text='%s':fontsize=52:fontcolor=white:x=44:y=h-170,drawtext=text='%s':fontsize=26:fontcolor=white@0.8:x=46:y=h-96",
			escape(title), escape(sub))
	}
	if b, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", vf, "-frames:v", "1", "-q:v", "3", out).CombinedOutput(); err != nil {
		return fmt.Errorf("poster: %v %s", err, b)
	}
	return nil
}

// prepareDemo clears the database and caches, keeping generated sample
// files between resets. When there is no library yet it returns the folder
// the sample library should be generated into; serve does that in the
// background so the server is reachable straight away.
func prepareDemo(dataDir string) (generateInto string, err error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	if os.Getenv("LANTERN_LIBRARY") == "" {
		lib := filepath.Join(dataDir, "sample-library")
		entries, _ := os.ReadDir(lib)
		if len(entries) == 0 {
			if err := os.MkdirAll(lib, 0o755); err != nil {
				return "", err
			}
			generateInto = lib
		}
		os.Setenv("LANTERN_LIBRARY", lib)
	}
	for _, name := range []string{"lantern.db", "lantern.db-wal", "lantern.db-shm", "cache", "sample-library.tmp"} {
		if err := os.RemoveAll(filepath.Join(dataDir, name)); err != nil {
			return "", err
		}
	}
	return generateInto, nil
}

// generateSample writes the sample library next to lib and swaps it in,
// so a half-written library is never scanned.
func generateSample(lib string) error {
	tmp := lib + ".tmp"
	os.RemoveAll(tmp)
	if err := demo(tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.RemoveAll(lib); err != nil {
		return err
	}
	return os.Rename(tmp, lib)
}

// seedProfiles creates the two profiles visitors pick from.
func seedProfiles(st *store.Store) error {
	ctx := context.Background()
	if list, _ := st.Profiles(ctx); len(list) > 0 {
		return nil
	}
	if _, err := st.CreateProfile(ctx, "Alex", "#c9533c", "", true); err != nil {
		return err
	}
	_, err := st.CreateProfile(ctx, "Sam", "#3f7f74", "", false)
	return err
}

// nextReset is the next 03:00 UTC after now.
func nextReset(now time.Time) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}
