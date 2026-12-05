package library

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Stream struct {
	Index    int    `json:"index"`
	Codec    string `json:"codec"`
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Channels int    `json:"channels,omitempty"`
	Default  bool   `json:"default,omitempty"`
	Forced   bool   `json:"forced,omitempty"`
}

type Probe struct {
	Container  string   `json:"container"`
	Duration   float64  `json:"duration"`
	Bitrate    int      `json:"bitrate"`
	VideoCodec string   `json:"videoCodec"`
	Profile    string   `json:"profile,omitempty"`
	PixFmt     string   `json:"pixFmt,omitempty"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	HDR        bool     `json:"hdr,omitempty"`
	Audio      []Stream `json:"audio"`
	Subtitles  []Stream `json:"subtitles"`
}

type ffprobeOutput struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		BitRate    string `json:"bit_rate"`
	} `json:"format"`
	Streams []struct {
		Index         int    `json:"index"`
		CodecType     string `json:"codec_type"`
		CodecName     string `json:"codec_name"`
		Profile       string `json:"profile"`
		PixFmt        string `json:"pix_fmt"`
		Width         int    `json:"width"`
		Height        int    `json:"height"`
		Channels      int    `json:"channels"`
		ColorTransfer string `json:"color_transfer"`
		Disposition   struct {
			Default     int `json:"default"`
			Forced      int `json:"forced"`
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
		Tags struct {
			Language string `json:"language"`
			Title    string `json:"title"`
		} `json:"tags"`
	} `json:"streams"`
}

// TextSubtitleCodecs can be converted to WebVTT. Image subtitles (PGS,
// VobSub) would need burning in, which v1 does not do.
var TextSubtitleCodecs = map[string]bool{"subrip": true, "ass": true, "ssa": true, "mov_text": true, "webvtt": true, "text": true}

func RunProbe(ctx context.Context, ffprobe, path string) (Probe, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-show_format", "-show_streams", "-of", "json", path).Output()
	if err != nil {
		return Probe{}, fmt.Errorf("ffprobe: %w", err)
	}
	return parseProbe(out)
}

func parseProbe(raw []byte) (Probe, error) {
	var o ffprobeOutput
	if err := json.Unmarshal(raw, &o); err != nil {
		return Probe{}, err
	}
	p := Probe{Container: containerName(o.Format.FormatName), Audio: []Stream{}, Subtitles: []Stream{}}
	p.Duration, _ = strconv.ParseFloat(o.Format.Duration, 64)
	p.Bitrate, _ = strconv.Atoi(o.Format.BitRate)
	for _, s := range o.Streams {
		switch s.CodecType {
		case "video":
			if p.VideoCodec != "" || s.Disposition.AttachedPic == 1 {
				continue
			}
			p.VideoCodec, p.Profile, p.PixFmt, p.Width, p.Height = s.CodecName, s.Profile, s.PixFmt, s.Width, s.Height
			p.HDR = s.ColorTransfer == "smpte2084" || s.ColorTransfer == "arib-std-b67"
		case "audio":
			p.Audio = append(p.Audio, Stream{Index: s.Index, Codec: s.CodecName, Language: lang(s.Tags.Language),
				Title: s.Tags.Title, Channels: s.Channels, Default: s.Disposition.Default == 1})
		case "subtitle":
			p.Subtitles = append(p.Subtitles, Stream{Index: s.Index, Codec: s.CodecName, Language: lang(s.Tags.Language),
				Title: s.Tags.Title, Default: s.Disposition.Default == 1, Forced: s.Disposition.Forced == 1})
		}
	}
	return p, nil
}

// containerName turns ffprobe's format list into one name.
func containerName(formats string) string {
	switch {
	case strings.Contains(formats, "matroska"):
		if strings.Contains(formats, "webm") {
			return "mkv" // ffprobe reports "matroska,webm" for both
		}
		return "mkv"
	case strings.Contains(formats, "mp4"), strings.Contains(formats, "mov"):
		return "mp4"
	case strings.Contains(formats, "mpegts"):
		return "ts"
	case strings.Contains(formats, "avi"):
		return "avi"
	}
	if i := strings.IndexByte(formats, ','); i > 0 {
		return formats[:i]
	}
	return formats
}

func lang(l string) string {
	if l == "" {
		return "und"
	}
	return strings.ToLower(l)
}
