package domain

import "testing"

func TestUnmapLidarrPath(t *testing.T) {
	rules := []PathMapRule{{From: "/out", To: "/data/downloads/"}, {From: "/watch", To: "/dl"}}
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"/data/downloads/Artist - Album", "/out/Artist - Album", true},
		{"/data/downloads", "/out", true},
		{"/data/downloadsX/A", "/data/downloadsX/A", false},
		{"/dl/A/b.flac", "/watch/A/b.flac", true},
		{"/other/A", "/other/A", false},
	}
	for _, c := range cases {
		got, ok := UnmapLidarrPath(c.in, rules)
		if got != c.want || ok != c.ok {
			t.Errorf("UnmapLidarrPath(%q) = %q,%v want %q,%v", c.in, got, ok, c.want, c.ok)
		}
	}
	// Round trip with MapLidarrPath.
	if back := MapLidarrPath("/out/Artist - Album", rules); back != "/data/downloads/Artist - Album" {
		t.Fatalf("MapLidarrPath = %q", back)
	}
}

func TestLidarrQueueStuckAndInterval(t *testing.T) {
	for _, s := range []string{"importPending", "importBlocked", "importFailed"} {
		if !LidarrQueueStuck(s) {
			t.Errorf("%s should be stuck", s)
		}
	}
	for _, s := range []string{"", "downloading", "importing", "imported", "failedPending"} {
		if LidarrQueueStuck(s) {
			t.Errorf("%s should not be stuck", s)
		}
	}
	for in, want := range map[int]int{0: 0, -5: 0, 1: 30, 30: 30, 120: 120, 999999: 86400} {
		if got := (Settings{LidarrQueuePollIntervalSec: in}).LidarrQueuePollInterval(); got != want {
			t.Errorf("interval(%d)=%d want %d", in, got, want)
		}
	}
}
