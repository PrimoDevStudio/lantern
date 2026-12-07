// Package scanner keeps the store in step with the library folders.
package scanner

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/primodevstudio/lantern/internal/library"
	"github.com/primodevstudio/lantern/internal/store"
)

type Scanner struct {
	Store   *store.Store
	Roots   []string
	FFmpeg  string
	FFprobe string
	ArtDir  string
	Log     *slog.Logger
	// AfterScan runs once a scan has finished, for work such as fetching
	// artwork that should not hold up indexing.
	AfterScan func(context.Context)

	mu       sync.Mutex
	running  bool
	lastScan time.Time
	lastErr  string
	found    int
}

type Status struct {
	Running  bool      `json:"running"`
	LastScan time.Time `json:"lastScan"`
	Files    int       `json:"files"`
	Error    string    `json:"error,omitempty"`
}

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Running: s.running, LastScan: s.lastScan, Files: s.found, Error: s.lastErr}
}

var posterNames = []string{"poster", "folder", "cover"}
var backdropNames = []string{"fanart", "backdrop", "background"}
var subtitleExt = map[string]bool{".srt": true, ".vtt": true}

// Scan walks every root once. Files that have not changed since the last
// scan are not probed again, so a rescan of a large library is quick.
func (s *Scanner) Scan(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = true
	s.mu.Unlock()

	n, err := s.scan(ctx)

	s.mu.Lock()
	s.running = false
	s.lastScan = time.Now()
	s.found = n
	s.lastErr = ""
	if err != nil {
		s.lastErr = err.Error()
	}
	s.mu.Unlock()
	if err == nil && s.AfterScan != nil {
		s.AfterScan(ctx)
	}
	return err
}

func (s *Scanner) scan(ctx context.Context) (int, error) {
	known, err := s.Store.Known(ctx)
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	added := 0
	for _, root := range s.Roots {
		root, err := filepath.Abs(root)
		if err != nil {
			return 0, err
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				s.Log.Warn("cannot read", "path", path, "err", walkErr)
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if strings.HasPrefix(name, ".") || strings.EqualFold(name, "extras") || strings.EqualFold(name, "featurettes") || strings.EqualFold(name, "samples") {
					return filepath.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(filepath.Ext(name))
			if !library.VideoExtensions[ext] || strings.HasPrefix(name, ".") || strings.Contains(strings.ToLower(name), "sample") {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			seen[path] = true
			if k, ok := known[path]; ok && k[0] == info.Size() && k[1] == info.ModTime().Unix() {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if err := s.index(ctx, path, rel, info); err != nil {
				s.Log.Warn("skipping", "file", rel, "err", err)
				return nil
			}
			added++
			return nil
		})
		if err != nil {
			return len(seen), err
		}
	}
	missing, err := s.Store.MarkMissing(ctx, seen)
	if err != nil {
		return len(seen), err
	}
	if added > 0 || missing > 0 {
		s.Log.Info("library updated", "files", len(seen), "new or changed", added, "missing", missing)
	}
	s.thumbnails(ctx)
	return len(seen), nil
}

func (s *Scanner) index(ctx context.Context, path, rel string, info fs.FileInfo) error {
	parsed := library.Parse(rel)
	it := store.Item{
		Path: path, Kind: parsed.Kind, Title: parsed.Title, Year: parsed.Year,
		Season: parsed.Season, Episode: parsed.Episode, EpisodeEnd: parsed.EpisodeEnd, EpisodeTitle: parsed.EpisodeTitle,
		Size: info.Size(), MTime: info.ModTime().Unix(),
	}
	if parsed.Kind == "episode" {
		it.SeriesTitle = parsed.Title
		it.Title = parsed.EpisodeTitle
		if it.Title == "" {
			it.Title = fmt.Sprintf("Episode %d", parsed.Episode)
		}
	}
	if it.Kind == "film" && it.Title == "" {
		it.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if s.FFprobe != "" {
		p, err := library.RunProbe(ctx, s.FFprobe, path)
		if err != nil {
			return err
		}
		it.Probe = p
	}
	it.ExternalSubs = externalSubs(path)

	dir := filepath.Dir(path)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if it.Kind == "film" {
		it.Poster = findArt(dir, append([]string{base + "-poster", base}, posterNames...))
		it.Backdrop = findArt(dir, append([]string{base + "-fanart"}, backdropNames...))
	}
	id, err := s.Store.SaveItem(ctx, it)
	if err != nil {
		return err
	}
	if it.Kind == "episode" {
		s.seriesArt(ctx, id, dir)
	}
	return nil
}

// seriesArt looks for poster.jpg and fanart.jpg in the series folder, which
// is the episode's folder or, for "Season 1" folders, its parent.
func (s *Scanner) seriesArt(ctx context.Context, itemID int64, dir string) {
	it, err := s.Store.Item(ctx, 0, itemID)
	if err != nil || it.SeriesID == nil {
		return
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		poster := findArt(d, posterNames)
		backdrop := findArt(d, backdropNames)
		if poster != "" || backdrop != "" {
			s.Store.SetSeriesArt(ctx, *it.SeriesID, poster, backdrop)
			return
		}
	}
}

func findArt(dir string, names []string) string {
	for _, n := range names {
		for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
			p := filepath.Join(dir, n+ext)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func externalSubs(video string) []store.ExternalSub {
	dir := filepath.Dir(video)
	base := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []store.ExternalSub
	for _, e := range entries {
		if e.IsDir() || !subtitleExt[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		if lang, forced, ok := library.SubtitleLanguage(base, e.Name()); ok {
			out = append(out, store.ExternalSub{File: filepath.Join(dir, e.Name()), Language: lang, Forced: forced})
		}
	}
	return out
}

// thumbnails grabs a still from each file that has none yet, a tenth of the
// way in to skip cold opens and studio logos.
func (s *Scanner) thumbnails(ctx context.Context) {
	if s.FFmpeg == "" || s.ArtDir == "" {
		return
	}
	os.MkdirAll(s.ArtDir, 0o755)
	for ctx.Err() == nil {
		items, err := s.Store.ItemsWithoutThumb(ctx, 20)
		if err != nil || len(items) == 0 {
			return
		}
		for _, it := range items {
			sum := sha1.Sum([]byte(it.Path))
			name := hex.EncodeToString(sum[:10]) + ".jpg"
			at := it.Probe.Duration * 0.1
			if at <= 0 {
				at = 5
			}
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := exec.CommandContext(cctx, s.FFmpeg, "-hide_banner", "-loglevel", "error", "-y", "-ss", fmt.Sprintf("%.2f", at),
				"-i", it.Path, "-frames:v", "1", "-vf", "scale=960:-2", "-q:v", "4", filepath.Join(s.ArtDir, name)).Run()
			cancel()
			if err != nil {
				// Mark it so a broken file is not retried on every scan.
				name = "-"
			}
			s.Store.SetThumb(ctx, it.ID, name)
		}
	}
}

// Watch rescans on an interval until ctx ends.
func (s *Scanner) Watch(ctx context.Context, every time.Duration) {
	if err := s.Scan(ctx); err != nil && ctx.Err() == nil {
		s.Log.Error("scan failed", "err", err)
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Scan(ctx); err != nil && ctx.Err() == nil {
				s.Log.Error("scan failed", "err", err)
			}
		}
	}
}
