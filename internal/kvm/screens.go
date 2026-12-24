package kvm

// screen is a display's place on the desktop.
type screen struct{ left, top, right, bottom float64 }

// clampTo keeps a point on the screens: where it is when it is on one, else
// the nearest place on the nearest.
func clampTo(screens []screen, x, y float64) (float64, float64) {
	bx, by, best := x, y, -1.0
	for _, s := range screens {
		cx, cy := min(max(x, s.left), s.right-1), min(max(y, s.top), s.bottom-1)
		if d := (x-cx)*(x-cx) + (y-cy)*(y-cy); best < 0 || d < best {
			bx, by, best = cx, cy, d
		}
	}
	return bx, by
}
