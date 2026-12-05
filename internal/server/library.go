package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/primodevstudio/lantern/internal/library"
	"github.com/primodevstudio/lantern/internal/playback"
	"github.com/primodevstudio/lantern/internal/store"
	"github.com/primodevstudio/lantern/internal/subtitles"
	"github.com/primodevstudio/lantern/internal/transcode"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	h, err := s.Store.Home(r.Context(), profile(r).ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range h.UpNext {
		decorate(&h.UpNext[i].Item)
	}
	for i := range h.RecentSeries {
		decorateSeries(&h.RecentSeries[i])
	}
	for i := range h.RecentFilms {
		decorate(&h.RecentFilms[i])
	}
	counts, _ := s.Store.Counts(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"upNext": h.UpNext, "recentSeries": h.RecentSeries, "recentFilms": h.RecentFilms,
		"counts": counts, "server": s.Name, "lastScan": s.Scanner.Status().LastScan,
	})
}

func (s *Server) listSeries(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.AllSeries(r.Context(), profile(r).ID, r.URL.Query().Get("sort"))
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range list {
		decorateSeries(&list[i])
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) getSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	sr, eps, err := s.Store.Series(r.Context(), profile(r).ID, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	decorateSeries(&sr)
	for i := range eps {
		decorate(&eps[i])
	}
	// Where the play button on the series page should go.
	var resume *store.Item
	next, _ := s.Store.UpNext(r.Context(), profile(r).ID, 50)
	for _, n := range next {
		if n.Item.SeriesID != nil && *n.Item.SeriesID == id {
			it := n.Item
			decorate(&it)
			resume = &it
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"series": sr, "episodes": eps, "upNext": resume})
}

func (s *Server) listFilms(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Films(r.Context(), profile(r).ID, r.URL.Query().Get("sort"))
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range list {
		decorate(&list[i])
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) item(w http.ResponseWriter, r *http.Request) (store.Item, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return store.Item{}, false
	}
	it, err := s.Store.Item(r.Context(), profile(r).ID, id)
	if err != nil {
		s.fail(w, err)
		return it, false
	}
	decorate(&it)
	return it, true
}

func (s *Server) getItem(w http.ResponseWriter, r *http.Request) {
	if it, ok := s.item(w, r); ok {
		writeJSON(w, http.StatusOK, it)
	}
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	res, err := s.Store.Search(r.Context(), profile(r).ID, r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range res.Series {
		decorateSeries(&res.Series[i])
	}
	for i := range res.Films {
		decorate(&res.Films[i])
	}
	for i := range res.Episodes {
		decorate(&res.Episodes[i])
	}
	writeJSON(w, http.StatusOK, res)
}

type subtitleTrack struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Forced   bool   `json:"forced,omitempty"`
	Default  bool   `json:"default,omitempty"`
	URL      string `json:"url"`
}

type audioTrack struct {
	Index    int    `json:"index"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
}

type playResponse struct {
	Mode       playback.Mode   `json:"mode"`
	Reason     string          `json:"reason"`
	URL        string          `json:"url"`
	Session    string          `json:"session,omitempty"`
	Offset     float64         `json:"offset"`
	Start      float64         `json:"start"`
	Duration   float64         `json:"duration"`
	AudioIndex int             `json:"audioIndex"`
	Audio      []audioTrack    `json:"audio"`
	Subtitles  []subtitleTrack `json:"subtitles"`
	Next       *store.Item     `json:"next,omitempty"`
}

// play works out how this client should get the file and, when needed,
// starts ffmpeg. Offset is the position to start from; leaving it out
// resumes where the profile stopped.
func (s *Server) play(w http.ResponseWriter, r *http.Request) {
	it, ok := s.item(w, r)
	if !ok {
		return
	}
	var in struct {
		Caps       playback.Caps `json:"caps"`
		AudioIndex *int          `json:"audioIndex"`
		Offset     *float64      `json:"offset"`
		Replace    string        `json:"replace"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	p := profile(r)
	if p.Prefs.MaxBitrate > 0 && (in.Caps.MaxBitrate == 0 || p.Prefs.MaxBitrate < in.Caps.MaxBitrate) {
		in.Caps.MaxBitrate = p.Prefs.MaxBitrate
	}

	audio := chooseAudio(it.Probe.Audio, in.AudioIndex, p.Prefs.AudioLang)
	media := playback.Media{
		Container: it.Probe.Container, VideoCodec: it.Probe.VideoCodec, PixFmt: it.Probe.PixFmt,
		Height: it.Probe.Height, HDR: it.Probe.HDR, Bitrate: it.Probe.Bitrate,
	}
	audioIndex := -1
	if audio != nil {
		media.AudioCodec, media.Channels, audioIndex = audio.Codec, audio.Channels, audio.Index
	}
	d := playback.Decide(media, in.Caps)
	// A browser plays the first audio track of a file. Picking another one
	// means repackaging.
	if d.Mode == playback.Direct && audio != nil && len(it.Probe.Audio) > 0 && audio.Index != it.Probe.Audio[0].Index {
		d.Mode = playback.Remux
		d.Reason = "Original picture, switching to the " + langName(audio.Language) + " soundtrack"
	}

	start := 0.0
	if in.Offset != nil {
		start = *in.Offset
	} else if it.Progress != nil && it.Progress.Position > 0 {
		start = it.Progress.Position
	}
	if start < 0 || (it.Probe.Duration > 0 && start >= it.Probe.Duration) {
		start = 0
	}

	res := playResponse{Mode: d.Mode, Reason: d.Reason, Duration: it.Probe.Duration, AudioIndex: audioIndex}
	if d.Mode == playback.Direct {
		res.URL = fmt.Sprintf("/stream/%d", it.ID)
		res.Start = start
	} else {
		if s.Sessions.FFmpeg == "" {
			writeError(w, http.StatusConflict, "This file needs converting for this device, and ffmpeg is not installed on the server.")
			return
		}
		sess, err := s.Sessions.Start(r.Context(), transcode.Request{
			ItemID: it.ID, Path: it.Path, VideoCodec: it.Probe.VideoCodec, Decision: d, AudioIndex: audioIndex, Offset: start,
		}, in.Replace)
		if err != nil {
			if errors.Is(err, transcode.ErrBusy) {
				writeError(w, http.StatusServiceUnavailable, "The server is busy converting other videos. Try again in a moment.")
				return
			}
			s.Log.Error("starting playback", "item", it.ID, "err", err)
			writeError(w, http.StatusInternalServerError, "This file could not be prepared for playback.")
			return
		}
		res.Session = sess.ID
		res.URL = fmt.Sprintf("/hls/%s/index.m3u8", sess.ID)
		res.Offset = sess.Offset
		res.Start = start - sess.Offset
	}

	for _, a := range it.Probe.Audio {
		res.Audio = append(res.Audio, audioTrack{Index: a.Index, Label: audioLabel(a), Language: a.Language, Codec: a.Codec, Channels: a.Channels})
	}
	res.Subtitles = subtitleTracks(it, res.Offset)
	if it.Kind == "episode" && it.SeriesID != nil {
		res.Next = s.nextAfter(r, it)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) nextAfter(r *http.Request, it store.Item) *store.Item {
	_, eps, err := s.Store.Series(r.Context(), profile(r).ID, *it.SeriesID)
	if err != nil {
		return nil
	}
	for i, e := range eps {
		if e.ID == it.ID && i+1 < len(eps) {
			n := eps[i+1]
			decorate(&n)
			return &n
		}
	}
	return nil
}

func chooseAudio(tracks []library.Stream, requested *int, lang string) *library.Stream {
	if len(tracks) == 0 {
		return nil
	}
	if requested != nil {
		for i := range tracks {
			if tracks[i].Index == *requested {
				return &tracks[i]
			}
		}
	}
	if lang != "" {
		for i := range tracks {
			if langMatch(tracks[i].Language, lang) {
				return &tracks[i]
			}
		}
	}
	for i := range tracks {
		if tracks[i].Default {
			return &tracks[i]
		}
	}
	return &tracks[0]
}

// langMatch treats two- and three-letter codes for the same language alike.
func langMatch(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b {
		return true
	}
	return iso2[a] == b || iso2[b] == a
}

var iso2 = map[string]string{
	"eng": "en", "fra": "fr", "fre": "fr", "deu": "de", "ger": "de", "spa": "es", "ita": "it", "por": "pt",
	"nld": "nl", "dut": "nl", "jpn": "ja", "kor": "ko", "zho": "zh", "chi": "zh", "rus": "ru", "swe": "sv",
	"nor": "no", "dan": "da", "fin": "fi", "pol": "pl", "tha": "th", "hin": "hi", "ara": "ar", "tur": "tr",
}

var langNames = map[string]string{
	"en": "English", "fr": "French", "de": "German", "es": "Spanish", "it": "Italian", "pt": "Portuguese",
	"nl": "Dutch", "ja": "Japanese", "ko": "Korean", "zh": "Chinese", "ru": "Russian", "sv": "Swedish",
	"no": "Norwegian", "da": "Danish", "fi": "Finnish", "pl": "Polish", "th": "Thai", "hi": "Hindi",
	"ar": "Arabic", "tr": "Turkish",
}

func langName(code string) string {
	code = strings.ToLower(code)
	if c, ok := iso2[code]; ok {
		code = c
	}
	if n, ok := langNames[code]; ok {
		return n
	}
	if code == "" || code == "und" {
		return "Unknown"
	}
	return strings.ToUpper(code)
}

func audioLabel(a library.Stream) string {
	parts := []string{langName(a.Language)}
	switch a.Channels {
	case 1:
		parts = append(parts, "mono")
	case 2:
		parts = append(parts, "stereo")
	case 6:
		parts = append(parts, "5.1")
	case 8:
		parts = append(parts, "7.1")
	}
	if a.Title != "" && !strings.EqualFold(a.Title, parts[0]) {
		parts = append(parts, a.Title)
	}
	return strings.Join(parts, ", ")
}

func subtitleTracks(it store.Item, offset float64) []subtitleTrack {
	out := []subtitleTrack{}
	q := ""
	if offset > 0 {
		q = "?offset=" + strconv.FormatFloat(offset, 'f', 3, 64)
	}
	for _, sub := range it.Probe.Subtitles {
		if !library.TextSubtitleCodecs[sub.Codec] {
			continue
		}
		label := langName(sub.Language)
		if sub.Forced {
			label += " (forced)"
		} else if sub.Title != "" && !strings.EqualFold(sub.Title, label) {
			label += ", " + sub.Title
		}
		id := fmt.Sprintf("e%d", sub.Index)
		out = append(out, subtitleTrack{ID: id, Label: label, Language: sub.Language, Forced: sub.Forced, Default: sub.Default,
			URL: fmt.Sprintf("/subs/%d/%s.vtt%s", it.ID, id, q)})
	}
	for i, sub := range it.ExternalSubs {
		label := langName(sub.Language)
		if sub.Forced {
			label += " (forced)"
		}
		id := fmt.Sprintf("x%d", i)
		out = append(out, subtitleTrack{ID: id, Label: label, Language: sub.Language, Forced: sub.Forced,
			URL: fmt.Sprintf("/subs/%d/%s.vtt%s", it.ID, id, q)})
	}
	return out
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	it, ok := s.item(w, r)
	if !ok {
		return
	}
	var in struct {
		Position float64 `json:"position"`
		Duration float64 `json:"duration"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if in.Duration <= 0 {
		in.Duration = it.Probe.Duration
	}
	p, err := s.Store.SaveProgress(r.Context(), profile(r).ID, it.ID, in.Position, in.Duration)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) watched(w http.ResponseWriter, r *http.Request) {
	it, ok := s.item(w, r)
	if !ok {
		return
	}
	var in struct {
		Watched bool `json:"watched"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := s.Store.SetWatched(r.Context(), profile(r).ID, it.ID, in.Watched, it.Probe.Duration); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) stopSession(w http.ResponseWriter, r *http.Request) {
	s.Sessions.Stop(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

var mimeTypes = map[string]string{
	"mp4": "video/mp4", "mkv": "video/x-matroska", "webm": "video/webm", "ts": "video/mp2t", "avi": "video/x-msvideo",
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	it, err := s.Store.Item(r.Context(), 0, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(it.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct, ok := mimeTypes[it.Probe.Container]; ok {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasSuffix(strings.ToLower(it.Path), ".webm") {
		w.Header().Set("Content-Type", "video/webm")
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (s *Server) hls(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	path, err := s.Sessions.File(r.Context(), r.PathValue("session"), name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "This playback session has ended.")
			return
		}
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	switch {
	case strings.HasSuffix(name, ".m3u8"):
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-store")
	case strings.HasSuffix(name, ".m4s"):
		w.Header().Set("Content-Type", "video/iso.segment")
	default:
		w.Header().Set("Content-Type", "video/mp4")
	}
	http.ServeFile(w, r, path)
}

func (s *Server) subtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	it, err := s.Store.Item(r.Context(), 0, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	track := strings.TrimSuffix(r.PathValue("track"), ".vtt")
	if len(track) < 2 {
		http.NotFound(w, r)
		return
	}
	n, err := strconv.Atoi(track[1:])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var vtt []byte
	switch track[0] {
	case 'e':
		found := false
		for _, sub := range it.Probe.Subtitles {
			if sub.Index == n && library.TextSubtitleCodecs[sub.Codec] {
				found = true
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		vtt, err = s.Subtitles.Embedded(r.Context(), it.Path, it.MTime, n)
	case 'x':
		if n < 0 || n >= len(it.ExternalSubs) {
			http.NotFound(w, r)
			return
		}
		vtt, err = s.Subtitles.External(r.Context(), it.ExternalSubs[n].File)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.Log.Error("subtitles", "item", id, "track", track, "err", err)
		writeError(w, http.StatusInternalServerError, "These subtitles could not be read.")
		return
	}
	offset, _ := strconv.ParseFloat(r.URL.Query().Get("offset"), 64)
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(subtitles.Shift(vtt, offset))
}
