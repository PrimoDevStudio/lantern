package transcode

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/primodevstudio/lantern/internal/playback"
)

const segmentSeconds = 4

var ErrBusy = errors.New("the server is already converting as many videos as it is allowed to")

// Request describes one playback session.
type Request struct {
	ItemID     int64
	Path       string
	VideoCodec string
	Decision   playback.Decision
	AudioIndex int     // ffmpeg stream index of the audio track
	Offset     float64 // where playback starts, in seconds
}

// Session is one running ffmpeg. Clients play from Offset; to jump outside
// what has been produced they start a new session at the new position.
type Session struct {
	ID     string
	Req    Request
	Dir    string
	Offset float64

	cmd      *exec.Cmd
	cancel   context.CancelFunc
	done     chan struct{}
	err      error
	mu       sync.Mutex
	lastSeen time.Time
}

func (s *Session) touch() {
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

func (s *Session) idle() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastSeen)
}

type Manager struct {
	FFmpeg     string
	FFprobe    string
	Encoder    Encoder
	CanToneMap bool
	CacheDir   string
	// MaxTranscodes limits concurrent video conversions; remuxes are cheap
	// and only count against MaxSessions.
	MaxTranscodes int
	MaxSessions   int
	Log           *slog.Logger

	mu       sync.Mutex
	sessions map[string]*Session
}

func NewManager(ffmpeg, ffprobe, cache string, enc Encoder, log *slog.Logger) *Manager {
	os.RemoveAll(filepath.Join(cache, "hls"))
	return &Manager{
		FFmpeg: ffmpeg, FFprobe: ffprobe, Encoder: enc, CacheDir: cache, Log: log,
		MaxTranscodes: 2, MaxSessions: 12, sessions: map[string]*Session{},
	}
}

func newID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Start launches ffmpeg for a request and returns once the first segment is
// ready, so the player does not have to poll an empty playlist.
func (m *Manager) Start(ctx context.Context, req Request, replace string) (*Session, error) {
	if replace != "" {
		m.Stop(replace)
	}
	m.mu.Lock()
	transcodes := 0
	for _, s := range m.sessions {
		if s.Req.Decision.Mode == playback.Transcode {
			transcodes++
		}
	}
	if len(m.sessions) >= m.MaxSessions || (req.Decision.Mode == playback.Transcode && transcodes >= m.MaxTranscodes) {
		m.mu.Unlock()
		return nil, ErrBusy
	}
	id := newID()
	dir := filepath.Join(m.CacheDir, "hls", id)
	sess := &Session{ID: id, Req: req, Dir: dir, Offset: req.Offset, done: make(chan struct{}), lastSeen: time.Now()}
	m.sessions[id] = sess
	m.mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		m.Stop(id)
		return nil, err
	}
	if req.Decision.CopyVideo && req.Offset > 0 {
		// Copying video can only start on a keyframe. Start exactly on one
		// and tell the client, so the timeline stays accurate.
		if kf, ok := m.keyframeBefore(ctx, req.Path, req.Offset); ok {
			sess.Offset = kf
		}
	}

	args := m.args(sess)
	runCtx, cancel := context.WithCancel(context.Background())
	sess.cancel = cancel
	cmd := exec.CommandContext(runCtx, m.FFmpeg, args...)
	cmd.Dir = dir
	logFile, _ := os.Create(filepath.Join(dir, "ffmpeg.log"))
	cmd.Stderr = logFile
	sess.cmd = cmd
	if err := cmd.Start(); err != nil {
		m.Stop(id)
		return nil, fmt.Errorf("starting ffmpeg: %w", err)
	}
	go func() {
		sess.err = cmd.Wait()
		if logFile != nil {
			logFile.Close()
		}
		close(sess.done)
	}()

	if err := sess.waitFor(ctx, "index.m3u8", 30*time.Second); err != nil {
		tail := lastLines(filepath.Join(dir, "ffmpeg.log"), 3)
		m.Stop(id)
		return nil, fmt.Errorf("%w %s", err, tail)
	}
	return sess, nil
}

func (m *Manager) args(s *Session) []string {
	d := s.Req.Decision
	var pre, video []string
	if !d.CopyVideo {
		pre, video = m.Encoder.videoArgs(d.Height, playback.TargetBitrate(d.Height), d.ToneMap, m.CanToneMap)
		// Keyframes on segment boundaries so every segment starts cleanly.
		video = append(video, "-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", segmentSeconds), "-sc_threshold", "0")
	} else {
		video = []string{"-c:v", "copy"}
		if s.Req.VideoCodec == "hevc" {
			// Apple players only accept HEVC in fMP4 tagged hvc1.
			video = append(video, "-tag:v", "hvc1")
		}
	}
	args := []string{"-hide_banner", "-loglevel", "warning", "-nostdin"}
	args = append(args, pre...)
	if s.Offset > 0 {
		args = append(args, "-ss", strconv.FormatFloat(s.Offset, 'f', 3, 64))
	}
	args = append(args, "-i", s.Req.Path, "-map", "0:v:0")
	if s.Req.AudioIndex >= 0 {
		args = append(args, "-map", fmt.Sprintf("0:%d", s.Req.AudioIndex))
	} else {
		args = append(args, "-map", "0:a:0?")
	}
	args = append(args, video...)
	if d.CopyAudio {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2")
	}
	args = append(args, "-sn", "-dn", "-max_muxing_queue_size", "2048",
		"-f", "hls", "-hls_time", strconv.Itoa(segmentSeconds), "-hls_list_size", "0",
		"-hls_playlist_type", "event", "-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4",
		"-hls_flags", "independent_segments+temp_file", "-hls_segment_filename", "seg%05d.m4s", "index.m3u8")
	return args
}

func (m *Manager) keyframeBefore(ctx context.Context, path string, at float64) (float64, bool) {
	if m.FFprobe == "" {
		return 0, false
	}
	from := at - 15
	if from < 0 {
		from = 0
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, m.FFprobe, "-v", "error", "-select_streams", "v:0", "-skip_frame", "nokey",
		"-read_intervals", fmt.Sprintf("%.3f%%%.3f", from, at+0.5), "-show_entries", "frame=pts_time",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, false
	}
	best, found := 0.0, false
	for _, line := range strings.Fields(string(out)) {
		t, err := strconv.ParseFloat(strings.TrimSuffix(line, ","), 64)
		if err == nil && t <= at+0.01 && t >= best {
			best, found = t, true
		}
	}
	return best, found
}

func (s *Session) waitFor(ctx context.Context, name string, limit time.Duration) error {
	path := filepath.Join(s.Dir, name)
	deadline := time.After(limit)
	for {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			if name != "index.m3u8" || playlistHasSegment(path) {
				return nil
			}
		}
		select {
		case <-s.done:
			if st, err := os.Stat(path); err == nil && st.Size() > 0 {
				return nil
			}
			return errors.New("ffmpeg stopped before producing video")
		case <-deadline:
			return errors.New("timed out waiting for video")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func playlistHasSegment(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), ".m4s")
}

var fileName = regexp.MustCompile(`^(index\.m3u8|init\.mp4|seg\d{5}\.m4s)$`)

// File returns the path of a playlist or segment, waiting briefly for a
// segment that is still being written.
func (m *Manager) File(ctx context.Context, id, name string) (string, error) {
	s := m.Get(id)
	if s == nil {
		return "", os.ErrNotExist
	}
	if !fileName.MatchString(name) {
		return "", os.ErrNotExist
	}
	s.touch()
	if err := s.waitFor(ctx, name, 20*time.Second); err != nil {
		return "", err
	}
	return filepath.Join(s.Dir, name), nil
}

func (m *Manager) Get(id string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

func (m *Manager) Stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s == nil {
		return
	}
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	os.RemoveAll(s.Dir)
}

type Info struct {
	ID       string        `json:"id"`
	ItemID   int64         `json:"itemId"`
	Mode     playback.Mode `json:"mode"`
	Offset   float64       `json:"offset"`
	Idle     string        `json:"idle"`
	Finished bool          `json:"finished"`
}

func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Info{}
	for _, s := range m.sessions {
		finished := false
		select {
		case <-s.done:
			finished = true
		default:
		}
		out = append(out, Info{ID: s.ID, ItemID: s.Req.ItemID, Mode: s.Req.Decision.Mode, Offset: s.Offset,
			Idle: s.idle().Round(time.Second).String(), Finished: finished})
	}
	return out
}

// Reap stops sessions nobody has asked for in a while: closed tabs, apps
// sent to the background, phones that lost signal.
func (m *Manager) Reap(ctx context.Context, idle time.Duration) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			m.mu.Lock()
			ids := make([]string, 0, len(m.sessions))
			for id := range m.sessions {
				ids = append(ids, id)
			}
			m.mu.Unlock()
			for _, id := range ids {
				m.Stop(id)
			}
			return
		case <-t.C:
			m.mu.Lock()
			var stale []string
			for id, s := range m.sessions {
				if s.idle() > idle {
					stale = append(stale, id)
				}
			}
			m.mu.Unlock()
			for _, id := range stale {
				m.Log.Info("stopping idle playback session", "session", id)
				m.Stop(id)
			}
		}
	}
}

func lastLines(path string, n int) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
