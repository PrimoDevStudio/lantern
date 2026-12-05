// Package subtitles turns embedded and external text subtitles into WebVTT,
// which every browser and both mobile players understand.
package subtitles

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Converter struct {
	FFmpeg   string
	CacheDir string
}

// Embedded extracts one subtitle stream from a video file.
func (c *Converter) Embedded(ctx context.Context, video string, mtime int64, stream int) ([]byte, error) {
	return c.cached(ctx, fmt.Sprintf("%s|%d|%d", video, mtime, stream), video, "-map", fmt.Sprintf("0:%d", stream))
}

// External converts a .srt (or passes through a .vtt) next to the video.
func (c *Converter) External(ctx context.Context, file string) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(file), ".vtt") {
		return os.ReadFile(file)
	}
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	return c.cached(ctx, fmt.Sprintf("%s|%d", file, st.ModTime().Unix()), file)
}

func (c *Converter) cached(ctx context.Context, key, input string, extra ...string) ([]byte, error) {
	sum := sha1.Sum([]byte(key))
	path := filepath.Join(c.CacheDir, hex.EncodeToString(sum[:12])+".vtt")
	if b, err := os.ReadFile(path); err == nil {
		return b, nil
	}
	if c.FFmpeg == "" {
		return nil, fmt.Errorf("ffmpeg is needed to convert subtitles")
	}
	os.MkdirAll(c.CacheDir, 0o755)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := append([]string{"-hide_banner", "-loglevel", "error", "-y", "-i", input}, extra...)
	args = append(args, "-f", "webvtt", path)
	if out, err := exec.CommandContext(ctx, c.FFmpeg, args...).CombinedOutput(); err != nil {
		os.Remove(path)
		return nil, fmt.Errorf("converting subtitles: %v %s", err, strings.TrimSpace(string(out)))
	}
	return os.ReadFile(path)
}

var cueTime = regexp.MustCompile(`^((?:\d+:)?\d{2}:\d{2}\.\d{3}) --> ((?:\d+:)?\d{2}:\d{2}\.\d{3})(.*)$`)

// Shift moves every cue earlier by offset seconds and drops cues that end
// before zero. Playback sessions that start part-way through a file use a
// timeline that starts at zero, so the subtitles have to match.
func Shift(vtt []byte, offset float64) []byte {
	if offset <= 0 {
		return vtt
	}
	var out bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(vtt))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var cue []string
	inCue := false
	flush := func() {
		if len(cue) > 0 {
			out.WriteString(strings.Join(cue, "\n"))
			out.WriteString("\n\n")
		}
		cue = nil
	}
	for sc.Scan() {
		line := sc.Text()
		if m := cueTime.FindStringSubmatch(line); m != nil {
			start := parse(m[1]) - offset
			end := parse(m[2]) - offset
			if end <= 0 {
				inCue = false
				// Drop an identifier line collected for this cue.
				cue = nil
				continue
			}
			if start < 0 {
				start = 0
			}
			cue = append(cue, format(start)+" --> "+format(end)+m[3])
			inCue = true
			continue
		}
		if strings.TrimSpace(line) == "" {
			if inCue {
				flush()
			} else if len(cue) > 0 && !strings.HasPrefix(cue[0], "WEBVTT") {
				cue = nil
			} else {
				flush()
			}
			inCue = false
			continue
		}
		cue = append(cue, line)
	}
	flush()
	return out.Bytes()
}

func parse(ts string) float64 {
	parts := strings.Split(ts, ":")
	var total float64
	for _, p := range parts {
		v, _ := strconv.ParseFloat(p, 64)
		total = total*60 + v
	}
	return total
}

func format(sec float64) string {
	ms := int64(sec*1000 + 0.5)
	h := ms / 3600000
	m := ms / 60000 % 60
	s := ms / 1000 % 60
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms%1000)
}
