// Package playback decides how a file reaches a particular device: sent as
// it is, repackaged without touching the picture, or converted.
package playback

import (
	"fmt"
	"strings"
)

type Mode string

const (
	// Direct sends the original file with range requests. Nothing runs on
	// the server.
	Direct Mode = "direct"
	// Remux repackages into HLS, copying the video. Audio is converted only
	// if the device cannot play it. Cheap: no picture is re-encoded.
	Remux Mode = "remux"
	// Transcode converts the video too. The only expensive mode.
	Transcode Mode = "transcode"
)

// Caps describes what a client can play. Clients send it with each play
// request; the web player builds it from MediaSource.isTypeSupported.
type Caps struct {
	Containers  []string `json:"containers"`  // e.g. mp4, webm, mkv
	VideoCodecs []string `json:"videoCodecs"` // h264, hevc, vp9, av1
	AudioCodecs []string `json:"audioCodecs"` // aac, mp3, opus, ac3, eac3, flac
	MaxHeight   int      `json:"maxHeight"`   // 0 means no limit
	HDR         bool     `json:"hdr"`
	// MaxBitrate in bits per second, 0 means no limit. Set it for remote
	// playback on a slow connection.
	MaxBitrate int `json:"maxBitrate"`
}

// Media is the part of a probed file that matters for the decision.
type Media struct {
	Container  string
	VideoCodec string
	PixFmt     string
	Height     int
	HDR        bool
	Bitrate    int
	AudioCodec string // the chosen audio track
	Channels   int
}

type Decision struct {
	Mode       Mode   `json:"mode"`
	CopyVideo  bool   `json:"copyVideo"`
	CopyAudio  bool   `json:"copyAudio"`
	Height     int    `json:"height"` // output height when transcoding
	Reason     string `json:"reason"`
	ToneMap    bool   `json:"toneMap"`
	AudioCodec string `json:"audioCodec,omitempty"`
}

// Browsers and both mobile platforms play these inside HLS fMP4.
var hlsVideo = map[string]bool{"h264": true, "hevc": true}

func Decide(m Media, c Caps) Decision {
	video := has(c.VideoCodecs, m.VideoCodec) && !tenBitProblem(m, c)
	audio := m.AudioCodec == "" || has(c.AudioCodecs, m.AudioCodec)
	container := has(c.Containers, m.Container)
	fitsHeight := c.MaxHeight == 0 || m.Height <= c.MaxHeight
	fitsBitrate := c.MaxBitrate == 0 || m.Bitrate == 0 || m.Bitrate <= c.MaxBitrate
	hdrOK := !m.HDR || c.HDR

	if video && audio && container && fitsHeight && fitsBitrate && hdrOK {
		return Decision{Mode: Direct, CopyVideo: true, CopyAudio: true, Height: m.Height, Reason: "Playing the original file"}
	}

	// Inside HLS only AAC, plus Dolby audio on devices that say they take it
	// (Apple's native player), is copied. MP3, Opus and FLAC play fine as plain
	// files but are not reliably accepted inside fragmented MP4 by browser
	// media sources, so they are converted, which is cheap.
	hlsAudio := m.AudioCodec == "" || m.AudioCodec == "aac" ||
		(audio && (m.AudioCodec == "ac3" || m.AudioCodec == "eac3"))

	if video && hlsVideo[m.VideoCodec] && fitsHeight && fitsBitrate && hdrOK {
		d := Decision{Mode: Remux, CopyVideo: true, CopyAudio: hlsAudio, Height: m.Height}
		switch {
		case !hlsAudio:
			d.AudioCodec = "aac"
			d.Reason = fmt.Sprintf("Original picture, %s audio converted on the fly", label(m.AudioCodec))
		default:
			d.Reason = fmt.Sprintf("Original picture and sound, repackaged from %s", strings.ToUpper(m.Container))
		}
		return d
	}

	d := Decision{Mode: Transcode, CopyAudio: hlsAudio && audio, Height: m.Height}
	if !d.CopyAudio {
		d.AudioCodec = "aac"
	}
	if !fitsHeight && c.MaxHeight > 0 {
		d.Height = c.MaxHeight
	}
	if !fitsBitrate {
		d.Height = min(nonZero(d.Height, 1080), heightForBitrate(c.MaxBitrate))
	}
	d.ToneMap = m.HDR && !c.HDR
	switch {
	case !has(c.VideoCodecs, m.VideoCodec):
		d.Reason = fmt.Sprintf("Converting %s video, this device cannot play it", label(m.VideoCodec))
	case tenBitProblem(m, c):
		d.Reason = "Converting 10-bit video, this device cannot play it"
	case m.HDR && !c.HDR:
		d.Reason = "Converting HDR to SDR for this screen"
	case !fitsBitrate:
		d.Reason = "Converting to a lower bitrate for this connection"
	case !fitsHeight:
		d.Reason = fmt.Sprintf("Converting to %dp for this device", d.Height)
	default:
		d.Reason = "Converting for this device"
	}
	return d
}

// Most browsers decode 10-bit H.264 in software poorly or not at all.
func tenBitProblem(m Media, c Caps) bool {
	return m.VideoCodec == "h264" && strings.Contains(m.PixFmt, "10")
}

func heightForBitrate(bps int) int {
	switch {
	case bps >= 8_000_000:
		return 1080
	case bps >= 4_000_000:
		return 720
	case bps >= 1_500_000:
		return 480
	default:
		return 360
	}
}

func nonZero(v, fallback int) int {
	if v == 0 {
		return fallback
	}
	return v
}

func has(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func label(codec string) string {
	switch codec {
	case "hevc":
		return "HEVC"
	case "eac3":
		return "E-AC-3"
	case "ac3":
		return "AC-3"
	case "truehd":
		return "TrueHD"
	case "dts":
		return "DTS"
	case "":
		return "unknown"
	}
	return strings.ToUpper(codec)
}

// Bitrate for a transcode at a given output height.
func TargetBitrate(height int) int {
	switch {
	case height >= 2000:
		return 16_000_000
	case height >= 1000:
		return 6_000_000
	case height >= 700:
		return 3_000_000
	case height >= 470:
		return 1_500_000
	default:
		return 800_000
	}
}
