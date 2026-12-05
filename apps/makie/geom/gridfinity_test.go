package geom

import (
	"math"
	"testing"
	"time"
)

func gfCheck(t *testing.T, typ string, p Params, wx, wy, wz float64) *Mesh {
	t.Helper()
	start := time.Now()
	m, err := Generate(typ, p)
	if err != nil {
		t.Fatalf("%s %v: %v", typ, p, err)
	}
	st := MeshStats(m)
	t.Logf("%s %v: tris=%d vol=%.0f open=%d size=%.2f x %.2f x %.2f  %v", typ, p, st.Tris, st.Volume, st.OpenEdges,
		st.Max[0]-st.Min[0], st.Max[1]-st.Min[1], st.Max[2]-st.Min[2], time.Since(start).Round(time.Millisecond))
	if st.OpenEdges != 0 || m.Volume() <= 0 {
		t.Errorf("%s %v: not a closed solid (open %d, vol %.1f)", typ, p, st.OpenEdges, m.Volume())
	}
	for i, got := range []float64{st.Max[0] - st.Min[0], st.Max[1] - st.Min[1], st.Max[2] - st.Min[2]} {
		if want := []float64{wx, wy, wz}[i]; want > 0 && math.Abs(got-want) > 0.02 {
			t.Errorf("%s %v: axis %d size %.3f, want %.3f", typ, p, i, got, want)
		}
	}
	if st.Min[2] < -1e-6 {
		t.Errorf("%s %v: goes below z=0 (%.3f)", typ, p, st.Min[2])
	}
	return m
}

func TestGridfinity(t *testing.T) {
	// outside sizes follow the spec: 42 mm cells less 0.5 mm, 7 mm height units, 4 mm lip
	gfCheck(t, "gf_bin", Params{}, 83.5, 41.5, 3*7+gfLipH)
	gfCheck(t, "gf_bin", Params{"gx": 1.0, "gy": 1.0, "gz": 1.0, "lip": false}, 41.5, 41.5, 7)
	gfCheck(t, "gf_bin", Params{"gx": 3.0, "gy": 2.0, "gz": 4.0, "divx": 2.0, "divy": 1.0, "scoop": 12.0}, 125.5, 83.5, 4*7+gfLipH)
	gfCheck(t, "gf_bin", Params{"bottom": "Magnet holes"}, 83.5, 41.5, 25)
	gfCheck(t, "gf_bin", Params{"bottom": "Magnet + screw holes", "gx": 2.0, "gy": 2.0}, 83.5, 83.5, 25)
	gfCheck(t, "gf_bin", Params{"solid": true}, 83.5, 41.5, 25)
	gfCheck(t, "gf_bin", Params{"wall": 2.4, "gz": 1.0}, 83.5, 41.5, 11)
	gfCheck(t, "gf_baseplate", Params{}, 126, 126, gfPlateH)
	gfCheck(t, "gf_baseplate", Params{"gx": 2.0, "gy": 1.0, "style": "Closed floor"}, 84, 42, 1.6+gfPlateH)
	gfCheck(t, "gf_baseplate", Params{"gx": 2.0, "gy": 2.0, "style": "Magnet holes"}, 84, 84, gfMagH+1.2+gfPlateH)
}

// the biggest sizes must still build quickly enough for the editor
func TestGridfinityBig(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	gfCheck(t, "gf_bin", Params{"gx": 6.0, "gy": 4.0, "gz": 6.0, "divx": 3.0, "divy": 2.0, "scoop": 15.0, "bottom": "Magnet holes"}, 251.5, 167.5, 46)
	gfCheck(t, "gf_baseplate", Params{"gx": 6.0, "gy": 6.0, "style": "Magnet holes"}, 252, 252, 0)
}

// sweep many sizes and options: every one must be a closed solid
func TestGridfinitySweep(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	for _, g := range [][2]float64{{1, 1}, {1, 3}, {2, 2}, {3, 1}, {3, 2}, {4, 3}, {5, 5}} {
		for _, bot := range []string{"Plain", "Magnet holes", "Magnet + screw holes"} {
			gfCheck(t, "gf_bin", Params{"gx": g[0], "gy": g[1], "gz": 2.0, "bottom": bot, "divx": 1.0, "scoop": 8.0}, g[0]*42-0.5, g[1]*42-0.5, 2*7+gfLipH)
		}
		for _, st := range []string{"Open (lightest)", "Closed floor", "Magnet holes"} {
			gfCheck(t, "gf_baseplate", Params{"gx": g[0], "gy": g[1], "style": st}, g[0]*42, g[1]*42, 0)
		}
	}
}
