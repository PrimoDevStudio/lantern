package playback

import (
	"strings"
	"testing"
)

var chrome = Caps{
	Containers:  []string{"mp4", "webm"},
	VideoCodecs: []string{"h264", "vp9", "av1"},
	AudioCodecs: []string{"aac", "mp3", "opus", "flac"},
}

var appleTV = Caps{
	Containers:  []string{"mp4", "mov"},
	VideoCodecs: []string{"h264", "hevc"},
	AudioCodecs: []string{"aac", "ac3", "eac3"},
	HDR:         true,
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name   string
		media  Media
		caps   Caps
		mode   Mode
		copyA  bool
		height int
		reason string
	}{
		{"mp4 h264 aac plays as is", Media{Container: "mp4", VideoCodec: "h264", Height: 1080, AudioCodec: "aac"}, chrome,
			Direct, true, 1080, "original file"},
		{"mkv h264 aac is repackaged", Media{Container: "mkv", VideoCodec: "h264", Height: 1080, AudioCodec: "aac"}, chrome,
			Remux, true, 1080, "repackaged from MKV"},
		{"mkv h264 with AC-3 keeps the picture, converts sound", Media{Container: "mkv", VideoCodec: "h264", Height: 1080, AudioCodec: "ac3"}, chrome,
			Remux, false, 1080, "AC-3 audio converted"},
		{"hevc on chrome is converted", Media{Container: "mkv", VideoCodec: "hevc", Height: 2160, AudioCodec: "eac3"}, chrome,
			Transcode, false, 2160, "Converting HEVC video"},
		{"hevc on apple tv is repackaged", Media{Container: "mkv", VideoCodec: "hevc", Height: 2160, AudioCodec: "eac3", HDR: true}, appleTV,
			Remux, true, 2160, "repackaged"},
		{"10-bit h264 is converted", Media{Container: "mp4", VideoCodec: "h264", PixFmt: "yuv420p10le", Height: 1080, AudioCodec: "aac"}, chrome,
			Transcode, true, 1080, "10-bit"},
		{"hdr on an sdr screen is tone mapped", Media{Container: "mp4", VideoCodec: "hevc", Height: 2160, AudioCodec: "aac", HDR: true},
			Caps{Containers: []string{"mp4"}, VideoCodecs: []string{"h264", "hevc"}, AudioCodecs: []string{"aac"}},
			Transcode, true, 2160, "HDR to SDR"},
		{"device height limit", Media{Container: "mp4", VideoCodec: "h264", Height: 2160, AudioCodec: "aac"},
			Caps{Containers: []string{"mp4"}, VideoCodecs: []string{"h264"}, AudioCodecs: []string{"aac"}, MaxHeight: 1080},
			Transcode, true, 1080, "1080p"},
		{"slow connection", Media{Container: "mp4", VideoCodec: "h264", Height: 1080, Bitrate: 12_000_000, AudioCodec: "aac"},
			Caps{Containers: []string{"mp4"}, VideoCodecs: []string{"h264"}, AudioCodecs: []string{"aac"}, MaxBitrate: 3_000_000},
			Transcode, true, 480, "lower bitrate"},
		{"vp9 webm plays directly in chrome", Media{Container: "webm", VideoCodec: "vp9", Height: 1080, AudioCodec: "opus"}, chrome,
			Direct, true, 1080, "original"},
		{"avi mpeg4 is converted, mp3 becomes aac for hls", Media{Container: "avi", VideoCodec: "mpeg4", Height: 480, AudioCodec: "mp3"}, chrome,
			Transcode, false, 480, "MPEG4"},
		{"h264 with flac in mkv keeps the picture, converts the sound", Media{Container: "mkv", VideoCodec: "h264", Height: 1080, AudioCodec: "flac"}, chrome,
			Remux, false, 1080, "FLAC audio converted"},
		{"vp9 in mkv cannot go into hls, converted", Media{Container: "mkv", VideoCodec: "vp9", Height: 1080, AudioCodec: "opus"}, chrome,
			Transcode, false, 1080, "Converting for this device"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Decide(c.media, c.caps)
			if d.Mode != c.mode || d.CopyAudio != c.copyA || d.Height != c.height || !strings.Contains(d.Reason, c.reason) {
				t.Errorf("got %+v", d)
			}
			if d.Mode != Transcode && !d.CopyVideo {
				t.Error("non-transcode decision must copy video")
			}
		})
	}
}

func TestToneMapFlag(t *testing.T) {
	d := Decide(Media{Container: "mkv", VideoCodec: "hevc", Height: 2160, AudioCodec: "aac", HDR: true}, chrome)
	if !d.ToneMap {
		t.Error("expected tone mapping for HDR on a non-HDR client")
	}
}
