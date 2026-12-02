package display

import "testing"

func TestSizeLabelIgnoresRotation(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		want string
	}{
		{3840, 2160, "4K"},
		{2560, 1440, "2K"},
		{1920, 1080, "1080p"},
		{5120, 2880, "5K"},
		{0, 0, ""},
	} {
		for _, size := range [][2]int{{tc.w, tc.h}, {tc.h, tc.w}} {
			if got := SizeLabel(size[0], size[1]); got != tc.want {
				t.Errorf("SizeLabel(%d, %d) = %q, want %q", size[0], size[1], got, tc.want)
			}
		}
	}
}
