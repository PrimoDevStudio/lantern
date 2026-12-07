// Package server exposes the library, playback and progress API used by the
// web app and the mobile app, and serves media files.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/primodevstudio/lantern/internal/scanner"
	"github.com/primodevstudio/lantern/internal/store"
	"github.com/primodevstudio/lantern/internal/subtitles"
	"github.com/primodevstudio/lantern/internal/transcode"
)

const (
	cookieName = "lantern_session"
	sessionTTL = 180 * 24 * time.Hour
)

type Server struct {
	Name      string
	Version   string
	Store     *store.Store
	Scanner   *scanner.Scanner
	Sessions  *transcode.Manager
	Subtitles *subtitles.Converter
	ArtDir    string
	Web       fs.FS
	Log       *slog.Logger
	Started   time.Time
	// Demo blocks changes that would lock other visitors out of a shared
	// public demo: adding PINs and removing profiles.
	Demo bool
	// TMDB is on when the server fetches artwork and descriptions online.
	TMDB bool
}

const demoLocked = "That is turned off in the public demo."

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/server", s.serverInfo)
	mux.HandleFunc("GET /api/profiles", s.listProfiles)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/profiles/{id}/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)

	auth := http.NewServeMux()
	auth.HandleFunc("GET /api/me", s.me)
	auth.HandleFunc("PUT /api/me/prefs", s.setPrefs)
	auth.HandleFunc("POST /api/profiles", s.createProfile)
	auth.HandleFunc("DELETE /api/profiles/{id}", s.deleteProfile)
	auth.HandleFunc("GET /api/home", s.home)
	auth.HandleFunc("GET /api/series", s.listSeries)
	auth.HandleFunc("GET /api/series/{id}", s.getSeries)
	auth.HandleFunc("GET /api/films", s.listFilms)
	auth.HandleFunc("GET /api/items/{id}", s.getItem)
	auth.HandleFunc("GET /api/search", s.search)
	auth.HandleFunc("POST /api/items/{id}/play", s.play)
	auth.HandleFunc("POST /api/items/{id}/progress", s.progress)
	auth.HandleFunc("POST /api/items/{id}/watched", s.watched)
	auth.HandleFunc("DELETE /api/sessions/{id}", s.stopSession)
	auth.HandleFunc("GET /api/status", s.status)
	auth.HandleFunc("POST /api/scan", s.scan)
	auth.HandleFunc("POST /api/metadata/refresh", s.refreshMetadata)
	auth.HandleFunc("GET /stream/{id}", s.stream)
	auth.HandleFunc("GET /hls/{session}/{file}", s.hls)
	auth.HandleFunc("GET /subs/{id}/{track}", s.subtitle)
	auth.HandleFunc("GET /art/{kind}/{id}/{which}", s.art)

	for _, p := range []string{"/api/", "/stream/", "/hls/", "/subs/", "/art/"} {
		mux.Handle(p, s.auth(auth))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	if s.Web != nil {
		mux.Handle("/", spa(s.Web))
	}
	return mux
}

type ctxKey struct{}

func profile(r *http.Request) store.Profile {
	return r.Context().Value(ctxKey{}).(store.Profile)
}

// auth accepts the session cookie (web), a bearer token (mobile app) or a
// token query parameter, for media URLs handed to native players that cannot
// set headers.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimPrefix(h, "Bearer ")
		} else if c, err := r.Cookie(cookieName); err == nil {
			token = c.Value
		} else {
			token = r.URL.Query().Get("token")
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, "Choose a profile first.")
			return
		}
		p, err := s.Store.SessionProfile(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Your session has ended. Choose a profile again.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
	})
}

func (s *Server) serverInfo(w http.ResponseWriter, r *http.Request) {
	profiles, _ := s.Store.Profiles(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"name": s.Name, "version": s.Version, "needsSetup": len(profiles) == 0, "product": "lantern", "demo": s.Demo,
	})
}

func (s *Server) listProfiles(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Profiles(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	type public struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Color  string `json:"color"`
		HasPIN bool   `json:"hasPin"`
	}
	out := make([]public, 0, len(list))
	for _, p := range list {
		out = append(out, public{p.ID, p.Name, p.Color, p.HasPIN})
	}
	writeJSON(w, http.StatusOK, out)
}

var profileColors = []string{"#c9533c", "#3f7f74", "#b0893a", "#6a5aa8", "#3d6da8", "#a8476e"}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name   string `json:"name"`
		PIN    string `json:"pin"`
		Device string `json:"device"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if list, _ := s.Store.Profiles(r.Context()); len(list) > 0 {
		writeError(w, http.StatusForbidden, "This server is already set up.")
		return
	}
	if err := validPIN(in.PIN); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	p, err := s.Store.CreateProfile(r.Context(), in.Name, profileColors[0], in.PIN, true)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.startSession(w, r, p, in.Device)
}

func validPIN(pin string) error {
	if pin == "" {
		return nil
	}
	if len(pin) != 4 {
		return errors.New("A PIN is four digits.")
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return errors.New("A PIN is four digits.")
		}
	}
	return nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	var in struct {
		PIN    string `json:"pin"`
		Device string `json:"device"`
	}
	decode(r, &in)
	if err := s.Store.CheckPIN(r.Context(), id, in.PIN); err != nil {
		if errors.Is(err, store.ErrPIN) {
			time.Sleep(400 * time.Millisecond)
			writeError(w, http.StatusUnauthorized, "That PIN is not right.")
			return
		}
		s.fail(w, err)
		return
	}
	p, err := s.Store.Profile(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.startSession(w, r, p, in.Device)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, p store.Profile, device string) {
	token, err := s.Store.CreateSession(r.Context(), p.ID, device, sessionTTL)
	if err != nil {
		s.fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
	writeJSON(w, http.StatusOK, map[string]any{"profile": p, "token": token})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.Store.DeleteSession(r.Context(), c.Value)
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		s.Store.DeleteSession(r.Context(), strings.TrimPrefix(h, "Bearer "))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, profile(r))
}

func (s *Server) setPrefs(w http.ResponseWriter, r *http.Request) {
	var in store.Prefs
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	p := profile(r)
	if err := s.Store.SetPrefs(r.Context(), p.ID, in); err != nil {
		s.fail(w, err)
		return
	}
	p.Prefs = in
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) createProfile(w http.ResponseWriter, r *http.Request) {
	if !profile(r).Admin {
		writeError(w, http.StatusForbidden, "Only the main profile can add profiles.")
		return
	}
	var in struct {
		Name  string `json:"name"`
		PIN   string `json:"pin"`
		Admin bool   `json:"admin"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := validPIN(in.PIN); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if s.Demo && (in.PIN != "" || in.Admin) {
		writeError(w, http.StatusForbidden, demoLocked)
		return
	}
	list, _ := s.Store.Profiles(r.Context())
	p, err := s.Store.CreateProfile(r.Context(), in.Name, profileColors[len(list)%len(profileColors)], in.PIN, in.Admin)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) deleteProfile(w http.ResponseWriter, r *http.Request) {
	me := profile(r)
	id, _ := pathID(r, "id")
	if !me.Admin || id == me.ID {
		writeError(w, http.StatusForbidden, "You cannot remove this profile.")
		return
	}
	if s.Demo {
		writeError(w, http.StatusForbidden, demoLocked)
		return
	}
	if err := s.Store.DeleteProfile(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	counts, _ := s.Store.Counts(r.Context())
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	writeJSON(w, http.StatusOK, map[string]any{
		"name":     s.Name,
		"version":  s.Version,
		"counts":   counts,
		"scan":     s.Scanner.Status(),
		"encoder":  s.Sessions.Encoder,
		"sessions": s.Sessions.List(),
		"memoryMb": mem.Sys / (1 << 20),
		"uptime":   time.Since(s.Started).Round(time.Second).String(),
		"tmdb":     s.TMDB,
	})
}

func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	if !profile(r).Admin {
		writeError(w, http.StatusForbidden, "Only the main profile can start a scan.")
		return
	}
	go s.Scanner.Scan(context.Background())
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

// refreshMetadata forgets every online lookup and runs them again, for when
// a title was matched to the wrong film or new artwork is wanted.
func (s *Server) refreshMetadata(w http.ResponseWriter, r *http.Request) {
	if !profile(r).Admin {
		writeError(w, http.StatusForbidden, "Only the main profile can do that.")
		return
	}
	if !s.TMDB {
		writeError(w, http.StatusConflict, "Online artwork is not turned on. Set LANTERN_TMDB_TOKEN.")
		return
	}
	if err := s.Store.ClearMetadata(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not reset the artwork.")
		return
	}
	go s.Scanner.Scan(context.Background())
	writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, "Not found.")
		return
	}
	s.Log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "Something went wrong.")
}

func spa(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if st, err := fs.Stat(dist, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "_nuxt/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "The web app has not been built. Run `make web`.", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}

func artURL(kind string, id int64, which string) string {
	return fmt.Sprintf("/art/%s/%d/%s", kind, id, which)
}

// decorate fills in artwork URLs; the store only knows file paths.
func decorate(it *store.Item) {
	it.Art = map[string]string{}
	if it.Thumb != "" && it.Thumb != "-" {
		it.Art["thumb"] = artURL("item", it.ID, "thumb")
	}
	if it.Poster != "" {
		it.Art["poster"] = artURL("item", it.ID, "poster")
	}
	if it.Backdrop != "" {
		it.Art["backdrop"] = artURL("item", it.ID, "backdrop")
	} else if it.Art["thumb"] != "" {
		it.Art["backdrop"] = it.Art["thumb"]
	}
}

func decorateSeries(sr *store.Series) {
	sr.Art = map[string]string{}
	hasCover := sr.CoverThumb != "" && sr.CoverThumb != "-"
	if sr.Poster != "" {
		sr.Art["poster"] = artURL("series", sr.ID, "poster")
	} else if hasCover {
		// No poster.jpg in the folder: use a still from the first episode, as films do.
		sr.Art["poster"] = artURL("item", sr.CoverItemID, "thumb")
	}
	if sr.Backdrop != "" {
		sr.Art["backdrop"] = artURL("series", sr.ID, "backdrop")
	} else if hasCover {
		sr.Art["backdrop"] = artURL("item", sr.CoverItemID, "thumb")
	}
}

func (s *Server) art(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	var path string
	switch r.PathValue("kind") {
	case "item":
		it, err := s.Store.Item(r.Context(), 0, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch r.PathValue("which") {
		case "thumb":
			if it.Thumb != "" && it.Thumb != "-" {
				path = filepath.Join(s.ArtDir, it.Thumb)
			}
		case "poster":
			path = it.Poster
		case "backdrop":
			path = it.Backdrop
		}
	case "series":
		sr, _, err := s.Store.Series(r.Context(), 0, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch r.PathValue("which") {
		case "poster":
			path = sr.Poster
		case "backdrop":
			path = sr.Backdrop
		}
	}
	if path == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, path)
}
