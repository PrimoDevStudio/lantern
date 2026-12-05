package library

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		path string
		want Parsed
	}{
		{"Films/The Quiet Coast (2019).mkv", Parsed{Kind: "film", Title: "The Quiet Coast", Year: 2019}},
		{"Saltwater.Road.2021.1080p.WEB-DL.x264.mp4", Parsed{Kind: "film", Title: "Saltwater Road", Year: 2021}},
		{"Brass Valley (2017)/movie.mkv", Parsed{Kind: "film", Title: "Brass Valley", Year: 2017}},
		{"Orchard/Orchard.mkv", Parsed{Kind: "film", Title: "Orchard"}},
		{"2001 A Space Journey (1968).mkv", Parsed{Kind: "film", Title: "2001 A Space Journey", Year: 1968}},
		{"Paper Moons [2015] 2160p HDR.mkv", Parsed{Kind: "film", Title: "Paper Moons", Year: 2015}},

		{"Night Ferry/Season 1/Night.Ferry.S01E02.Fog.Bank.720p.mkv",
			Parsed{Kind: "episode", Title: "Night Ferry", Season: 1, Episode: 2, EpisodeTitle: "Fog Bank"}},
		{"Red Line/S03E01.mkv", Parsed{Kind: "episode", Title: "Red Line", Season: 3, Episode: 1}},
		{"Field Notes (2022)/Season 01/S01E10 - Long exposure.mp4",
			Parsed{Kind: "episode", Title: "Field Notes", Year: 2022, Season: 1, Episode: 10, EpisodeTitle: "Long exposure"}},
		{"Low Tide 1x04.avi", Parsed{Kind: "episode", Title: "Low Tide", Season: 1, Episode: 4}},
		{"Deep Water/Season 2/03 Undertow.mkv", Parsed{Kind: "episode", Title: "Deep Water", Season: 2, Episode: 3, EpisodeTitle: "Undertow"}},
		{"Deep Water/Season 2/Episode 5.mkv", Parsed{Kind: "episode", Title: "Deep Water", Season: 2, Episode: 5}},
		{"Ember Hill s02e05e06.mkv", Parsed{Kind: "episode", Title: "Ember Hill", Season: 2, Episode: 5, EpisodeEnd: 6}},
	}
	for _, c := range cases {
		if got := Parse(c.path); got != c.want {
			t.Errorf("Parse(%q)\n got  %+v\n want %+v", c.path, got, c.want)
		}
	}
}

func TestSubtitleLanguage(t *testing.T) {
	cases := []struct {
		video, sub string
		lang       string
		forced, ok bool
	}{
		{"The Quiet Coast (2019)", "The Quiet Coast (2019).en.srt", "en", false, true},
		{"The Quiet Coast (2019)", "The Quiet Coast (2019).eng.forced.srt", "eng", true, true},
		{"The Quiet Coast (2019)", "The Quiet Coast (2019).srt", "und", false, true},
		{"The Quiet Coast (2019)", "The Quiet Coast (2019).fr.sdh.vtt", "fr", false, true},
		{"The Quiet Coast (2019)", "Another Film.en.srt", "", false, false},
	}
	for _, c := range cases {
		lang, forced, ok := SubtitleLanguage(c.video, c.sub)
		if lang != c.lang || forced != c.forced || ok != c.ok {
			t.Errorf("SubtitleLanguage(%q) = %q %v %v", c.sub, lang, forced, ok)
		}
	}
}
