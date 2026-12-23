package main

import (
	"math"
	"testing"
	"time"
)

func TestFollowFastGlideNoOvershoot(t *testing.T) {
	for _, pair := range [][2]float64{{0, 100}, {100, 0}, {40, 42}, {42, 40}} {
		v, target := pair[0], pair[1]
		for range int(600 * time.Millisecond / followInterval) {
			next := easeToward(v, target)
			if next < math.Min(v, target) || next > math.Max(v, target) {
				t.Fatal("overshoot")
			}
			if math.Abs(target-v) > 1 && math.Abs(next-v) >= math.Abs(target-v) {
				t.Fatal("not a glide")
			}
			v = next
		}
		if v != target {
			t.Fatalf("did not settle: %v → %v", v, target)
		}
	}
	gain := 1 - math.Exp(-float64(followInterval)/float64(100*time.Millisecond))
	if got := easeToward(40, 42); math.Abs(got-(40+2*gain)) > 1e-10 || got-40 >= 1 {
		t.Fatal("minimum step returned")
	}
}

// Reading the built-in display's brightness wakes the CPU, so it is read
// often only while a backlight glides.
func TestFollowAllPace(t *testing.T) {
	p, _ := testPanel(t)
	s := p.s
	s.hasBuiltin, s.hasBrightness, s.brightness = true, true, 20
	reads := 0
	builtin := func() (float64, bool) { reads++; return 0.9, true }
	if _, next := s.followAll(builtin); next != followOff || reads != 0 {
		t.Fatalf("not following: again in %v after %d reads", next, reads)
	}
	s.prefs.FollowBuiltin = true
	changed, next := s.followAll(builtin)
	if !changed || next != followInterval {
		t.Fatalf("gliding: changed %v, again in %v", changed, next)
	}
	for range 60 {
		changed, next = s.followAll(builtin)
	}
	if changed || next != followPoll || s.brightness != s.followTarget {
		t.Fatalf("settled: changed %v, again in %v, at %v of %v", changed, next, s.brightness, s.followTarget)
	}
}
