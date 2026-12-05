// Package library finds video files under the configured folders, works out
// what they are from their names and folders, and reads their streams with
// ffprobe.
package library

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var VideoExtensions = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".mov": true, ".webm": true,
	".avi": true, ".ts": true, ".m2ts": true, ".wmv": true, ".mpg": true, ".mpeg": true,
}

type Parsed struct {
	Kind    string // "film" or "episode"
	Title   string // film title, or the series name for episodes
	Year    int
	Season  int
	Episode int
	// EpisodeEnd is set for double episodes such as S01E01-E02.
	EpisodeEnd   int
	EpisodeTitle string
}

var (
	// S01E02, s1e2, S01E01-E02, S01E01E02
	reSxE = regexp.MustCompile(`(?i)\bs(\d{1,2})[ ._-]?e(\d{1,3})(?:[ ._-]?-?e(\d{1,3}))?\b`)
	// 1x02
	reNxN = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{2,3})\b`)
	// "Season 2" / "Series 2" / "S02" folders
	reSeasonDir = regexp.MustCompile(`(?i)^(?:season|series|staffel|saison|temporada)[ ._-]*(\d{1,2})$|^s(\d{1,2})$`)
	// "Episode 4" or "Ep 4" or "E04" with no season, inside a season folder
	reEpisodeOnly = regexp.MustCompile(`(?i)^(?:episode|ep|e)[ ._-]*(\d{1,3})\b`)
	reYear        = regexp.MustCompile(`(?:^|[ ._(\[-])((?:19|20)\d{2})(?:$|[ ._)\]-])`)
	// Release noise that ends a title.
	reNoise  = regexp.MustCompile(`(?i)[ ._\[(-](?:2160p|1080p|720p|576p|480p|4k|uhd|hdr10?|dv|bluray|blu-ray|bdrip|brrip|web[ ._-]?dl|webrip|web|hdtv|dvdrip|remux|x264|x265|h[ ._]?264|h[ ._]?265|hevc|avc|aac|ac3|dts|ddp?5[ ._]1|10bit|proper|repack|extended|unrated|imax)\b.*$`)
	reSpaces = regexp.MustCompile(`\s+`)
)

// Parse works out what a file is from its path relative to a library folder.
func Parse(rel string) Parsed {
	rel = filepath.ToSlash(rel)
	dir, file := splitPath(rel)
	base := strings.TrimSuffix(file, filepath.Ext(file))

	if m := reSxE.FindStringSubmatchIndex(base); m != nil {
		return episode(base, dir, m, true)
	}
	if m := reNxN.FindStringSubmatchIndex(base); m != nil && !looksLikeResolution(base, m) {
		return episode(base, dir, m, false)
	}
	if len(dir) > 0 {
		if sm := reSeasonDir.FindStringSubmatch(dir[len(dir)-1]); sm != nil {
			if em := reEpisodeOnly.FindStringSubmatch(base); em != nil || leadingNumber(base) > 0 {
				p := Parsed{Kind: "episode", Season: atoi(firstNonEmpty(sm[1], sm[2]))}
				if em != nil {
					p.Episode = atoi(em[1])
					p.EpisodeTitle = cleanEpisodeTitle(base[len(em[0]):])
				} else {
					p.Episode = leadingNumber(base)
					p.EpisodeTitle = cleanEpisodeTitle(strings.TrimLeft(base, "0123456789 ._-"))
				}
				if len(dir) > 1 {
					p.Title, p.Year = titleAndYear(dir[len(dir)-2])
				}
				return p
			}
		}
	}
	return film(base, dir)
}

func episode(base string, dir []string, m []int, sxe bool) Parsed {
	p := Parsed{Kind: "episode"}
	p.Season = atoi(base[m[2]:m[3]])
	p.Episode = atoi(base[m[4]:m[5]])
	if sxe && m[6] >= 0 {
		p.EpisodeEnd = atoi(base[m[6]:m[7]])
	}
	p.Title, p.Year = titleAndYear(base[:m[0]])
	p.EpisodeTitle = cleanEpisodeTitle(base[m[1]:])

	// "Show/Season 1/S01E02.mkv" or "Show/S01E02 - Title.mkv": take the series
	// from the folders when the file name does not include it.
	if p.Title == "" {
		for i := len(dir) - 1; i >= 0; i-- {
			if reSeasonDir.MatchString(dir[i]) {
				continue
			}
			p.Title, p.Year = titleAndYear(dir[i])
			break
		}
	}
	return p
}

func film(base string, dir []string) Parsed {
	title, year := titleAndYear(base)
	// Generic file names such as "movie.mkv" in a "Title (2019)" folder.
	if len(dir) > 0 && (year == 0 || isGeneric(title)) {
		if t, y := titleAndYear(dir[len(dir)-1]); y > 0 || isGeneric(title) {
			title, year = t, y
		}
	}
	return Parsed{Kind: "film", Title: title, Year: year}
}

func titleAndYear(s string) (string, int) {
	s = reNoise.ReplaceAllString(" "+s, "")
	year := 0
	// The last plausible year wins, so "2001 A Space Odyssey (1968)" works.
	if all := reYear.FindAllStringSubmatchIndex(s, -1); len(all) > 0 {
		m := all[len(all)-1]
		if m[2] > 0 {
			year = atoi(s[m[2]:m[3]])
			s = s[:m[2]]
		}
	}
	return clean(s), year
}

func cleanEpisodeTitle(s string) string {
	return clean(reNoise.ReplaceAllString(" "+s, ""))
}

func clean(s string) string {
	s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	s = strings.Trim(s, " -([])")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func splitPath(rel string) ([]string, string) {
	parts := strings.Split(rel, "/")
	return parts[:len(parts)-1], parts[len(parts)-1]
}

func looksLikeResolution(base string, m []int) bool {
	// 1920x1080 is not season 1920 episode 1080; the pattern already limits
	// digits, but guard against "720x480"-style names.
	return m[3]-m[2] > 2
}

func isGeneric(title string) bool {
	switch strings.ToLower(title) {
	case "", "movie", "film", "video", "main", "feature":
		return true
	}
	return false
}

func leadingNumber(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i > 3 {
		return 0
	}
	return atoi(s[:i])
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// SubtitleLanguage reads the language from an external subtitle name, e.g.
// "Film (2019).en.srt" or "Film.eng.forced.srt".
func SubtitleLanguage(videoBase, subName string) (lang string, forced bool, ok bool) {
	stem := strings.TrimSuffix(subName, filepath.Ext(subName))
	if !strings.HasPrefix(strings.ToLower(stem), strings.ToLower(videoBase)) {
		return "", false, false
	}
	rest := strings.Trim(stem[len(videoBase):], ". _-")
	for _, part := range strings.FieldsFunc(rest, func(r rune) bool { return r == '.' || r == '_' || r == ' ' || r == '-' }) {
		p := strings.ToLower(part)
		switch {
		case p == "forced":
			forced = true
		case p == "sdh" || p == "cc" || p == "hi":
		case len(p) == 2 || len(p) == 3:
			if lang == "" {
				lang = p
			}
		}
	}
	if lang == "" {
		lang = "und"
	}
	return lang, forced, true
}
