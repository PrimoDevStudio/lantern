// Package transcode runs ffmpeg to repackage or convert files into HLS for
// devices that cannot play the original.
package transcode

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Encoder is an H.264 encoder ffmpeg can use on this machine.
type Encoder struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Hardware bool   `json:"hardware"`
	device   string
}

var software = Encoder{Name: "libx264", Label: "Software (libx264)"}

type candidate struct {
	enc    Encoder
	probe  []string
	usable func() bool
}

func candidates() []candidate {
	vaapi := "/dev/dri/renderD128"
	list := []candidate{
		{enc: Encoder{Name: "h264_nvenc", Label: "NVIDIA NVENC", Hardware: true}},
		{enc: Encoder{Name: "h264_qsv", Label: "Intel Quick Sync", Hardware: true}},
		{enc: Encoder{Name: "h264_vaapi", Label: "VA-API", Hardware: true, device: vaapi},
			probe:  []string{"-vaapi_device", vaapi},
			usable: func() bool { _, err := os.Stat(vaapi); return err == nil }},
		{enc: Encoder{Name: "h264_videotoolbox", Label: "Apple VideoToolbox", Hardware: true},
			usable: func() bool { return runtime.GOOS == "darwin" }},
		{enc: Encoder{Name: "h264_amf", Label: "AMD AMF", Hardware: true},
			usable: func() bool { return runtime.GOOS == "windows" }},
	}
	return list
}

// DetectEncoder tries each hardware encoder with a tiny test encode and
// returns the first that works. Listing an encoder in `ffmpeg -encoders` is
// not enough: the driver or GPU may be missing.
func DetectEncoder(ctx context.Context, ffmpeg string, prefer string) Encoder {
	if ffmpeg == "" || prefer == "software" {
		return software
	}
	for _, c := range candidates() {
		if prefer != "" && prefer != "auto" && c.enc.Name != prefer {
			continue
		}
		if c.usable != nil && !c.usable() {
			continue
		}
		args := []string{"-hide_banner", "-loglevel", "error"}
		args = append(args, c.probe...)
		args = append(args, "-f", "lavfi", "-i", "color=c=black:s=256x144:r=10", "-frames:v", "5")
		if c.enc.Name == "h264_vaapi" {
			args = append(args, "-vf", "format=nv12,hwupload")
		}
		args = append(args, "-c:v", c.enc.Name, "-f", "null", "-")
		cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := exec.CommandContext(cctx, ffmpeg, args...).Run()
		cancel()
		if err == nil {
			return c.enc
		}
	}
	return software
}

// HasFilter reports whether ffmpeg was built with a filter, e.g. zscale for
// HDR tone mapping.
func HasFilter(ffmpeg, name string) bool {
	out, err := exec.Command(ffmpeg, "-hide_banner", "-filters").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[1] == name {
			return true
		}
	}
	return false
}

// videoArgs returns the encoder arguments for a target height and bitrate.
func (e Encoder) videoArgs(height, bitrate int, toneMap, canToneMap bool) (pre []string, args []string) {
	var filters []string
	if toneMap && canToneMap {
		filters = append(filters, "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv")
	}
	if height > 0 {
		filters = append(filters, fmt.Sprintf("scale=-2:'min(%d,ih)'", height))
	}
	rate := fmt.Sprintf("%dk", bitrate/1000)
	buf := fmt.Sprintf("%dk", bitrate*2/1000)

	switch e.Name {
	case "h264_vaapi":
		pre = []string{"-vaapi_device", e.device}
		filters = append(filters, "format=nv12", "hwupload")
		args = []string{"-c:v", e.Name, "-b:v", rate, "-maxrate", rate, "-bufsize", buf}
	case "h264_nvenc":
		filters = append(filters, "format=yuv420p")
		args = []string{"-c:v", e.Name, "-preset", "p4", "-b:v", rate, "-maxrate", rate, "-bufsize", buf}
	case "h264_qsv", "h264_videotoolbox", "h264_amf":
		filters = append(filters, "format=nv12")
		args = []string{"-c:v", e.Name, "-b:v", rate, "-maxrate", rate, "-bufsize", buf}
	default:
		filters = append(filters, "format=yuv420p")
		args = []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-maxrate", rate, "-bufsize", buf, "-profile:v", "high"}
	}
	return pre, append([]string{"-vf", strings.Join(filters, ",")}, args...)
}
