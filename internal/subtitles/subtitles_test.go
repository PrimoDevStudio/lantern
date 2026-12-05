package subtitles

import (
	"strings"
	"testing"
)

const sample = `WEBVTT

1
00:00:05.000 --> 00:00:08.500
The lamp has to be lit by six.

2
00:01:02.250 --> 00:01:04.000 line:90%
Then we leave at dawn.

00:59:59.000 --> 01:00:01.500
Last one.
`

func TestShift(t *testing.T) {
	got := string(Shift([]byte(sample), 60))
	if strings.Contains(got, "lamp") {
		t.Errorf("cue that ended before the offset was kept:\n%s", got)
	}
	for _, want := range []string{
		"WEBVTT",
		"2\n00:00:02.250 --> 00:00:04.000 line:90%\nThen we leave at dawn.",
		"00:58:59.000 --> 00:59:01.500\nLast one.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestShiftClampsStart(t *testing.T) {
	got := string(Shift([]byte("WEBVTT\n\n00:00:05.000 --> 00:00:09.000\nOverlap\n"), 7))
	if !strings.Contains(got, "00:00:00.000 --> 00:00:02.000") {
		t.Errorf("got:\n%s", got)
	}
}

func TestShiftZeroIsNoop(t *testing.T) {
	if string(Shift([]byte(sample), 0)) != sample {
		t.Error("zero offset changed the file")
	}
}
