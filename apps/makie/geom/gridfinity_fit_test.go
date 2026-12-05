package geom

import "testing"

// bins must drop into a baseplate and stack on each other without colliding
func TestGridfinityFit(t *testing.T) {
	plate, _ := Generate("gf_baseplate", Params{"gx": 2.0, "gy": 2.0})
	bin, _ := Generate("gf_bin", Params{"gx": 1.0, "gy": 1.0, "gz": 2.0, "solid": true})
	for _, c := range gfCells(2, 2) {
		hit := Intersect(plate, bin.Transformed(Translate(c[0], c[1], 0)))
		t.Logf("bin in plate cell %v: overlap %.2f mm³ (bin is %.0f mm³)", c, hit.Volume(), bin.Volume())
		if hit.Volume() > 1 {
			t.Errorf("bin collides with the baseplate in cell %v: %.2f mm³", c, hit.Volume())
		}
	}
	// the next bin's foot sits in the lip of the one below
	low, _ := Generate("gf_bin", Params{"gx": 1.0, "gy": 1.0, "gz": 1.0})
	up, _ := Generate("gf_bin", Params{"gx": 1.0, "gy": 1.0, "gz": 1.0})
	hit := Intersect(low, up.Transformed(Translate(0, 0, gfUnitZ)))
	t.Logf("stacked: overlap %.2f mm³", hit.Volume())
	if hit.Volume() > 1 {
		t.Errorf("stacked bins collide: %.2f mm³", hit.Volume())
	}
	// seated, not floating: one millimetre lower must touch
	bumped := Intersect(low, up.Transformed(Translate(0, 0, gfUnitZ-1.0)))
	t.Logf("stacked 1 mm lower: overlap %.2f mm³ (should be > 0)", bumped.Volume())
	if bumped.Volume() < 1 {
		t.Errorf("stacking lip does not touch the foot even 1 mm lower")
	}
	// and the bin sits low in the plate: 1 mm lower must touch too
	b2 := Intersect(plate, bin.Transformed(Translate(gfCells(2, 2)[0][0], gfCells(2, 2)[0][1], -1.0)))
	t.Logf("bin 1 mm lower in plate: overlap %.2f mm³ (should be > 0)", b2.Volume())
	if b2.Volume() < 1 {
		t.Errorf("bin does not seat in the baseplate")
	}
}
