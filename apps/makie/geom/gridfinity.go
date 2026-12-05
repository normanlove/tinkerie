package geom

import (
	"fmt"
	"math"
)

// ===================== Gridfinity =====================
// Gridfinity is Zack Freedman's open modular storage system: baseplates with a
// 42 mm grid, and bins that drop into them. Sizes follow the public spec:
//
//	grid pitch 42 mm, bin footprint 41.5 mm (0.5 mm clearance), height unit 7 mm
//	bin foot: 0.8 mm 45° chamfer + 1.8 mm vertical + 2.15 mm 45° chamfer = 4.75 mm
//	stacking lip about 4 mm tall, magnets 6.5 × 2.4 mm at ±13 mm from each cell centre
//	baseplate profile 0.7 + 1.8 + 2.15 = 4.65 mm tall
//
// Parts are centred on X and Y and sit on z = 0.

const (
	gfPitch  = 42.0
	gfClear  = 0.5  // a bin is this much smaller than its cells
	gfUnitZ  = 7.0  // one height unit
	gfFootH  = 4.75 // height of the foot under the bin body
	gfFloor  = 5.75 // inside floor of a bin (1 mm over the groove between the feet of neighbouring cells)
	gfCorner = 3.75 // outer corner radius of a bin
	gfLipH   = 4.0  // stacking lip height
	gfPlateH = 4.65 // baseplate profile height
	gfMagD   = 6.5
	gfMagH   = 2.4
	gfMagOff = 13.0
)

// gfRing makes a rounded-rectangle ring of a bin inset by `inset` from its outer wall.
func gfRing(W, D, inset, z float64, segs int) []Vec3 {
	return rrRing(W-2*inset, D-2*inset, math.Max(0.3, gfCorner-inset), segs, z)
}

// gfFoot is the foot of one bin cell: narrow at the bottom, 41.5 mm square at z = 4.75.
func gfFoot(cx, cy float64, segs int) *Mesh {
	w := gfPitch - gfClear
	rings := [][]Vec3{
		gfRing(w, w, 2.95, 0, segs),
		gfRing(w, w, 2.15, 0.8, segs),
		gfRing(w, w, 2.15, 2.6, segs),
		gfRing(w, w, 0, gfFootH, segs),
	}
	return Loft(rings, true, true).Transformed(Translate(cx, cy, 0))
}

// gfCells lists the cell centres of an nx × ny grid.
func gfCells(nx, ny int) [][2]float64 {
	var out [][2]float64
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			out = append(out, [2]float64{(float64(i) - float64(nx-1)/2) * gfPitch, (float64(j) - float64(ny-1)/2) * gfPitch})
		}
	}
	return out
}

// gfMagnetSpots are the four magnet / screw positions of a cell.
func gfMagnetSpots(cx, cy float64) [][2]float64 {
	return [][2]float64{{cx - gfMagOff, cy - gfMagOff}, {cx + gfMagOff, cy - gfMagOff}, {cx - gfMagOff, cy + gfMagOff}, {cx + gfMagOff, cy + gfMagOff}}
}

func gfBin(p Params) (*Mesh, error) {
	nx, ny, nz := p.I("gx", 2), p.I("gy", 1), p.I("gz", 3)
	w := clampF(p.F("wall", 1.2), 0.8, 2.4)
	lip := p.B("lip", true)
	solid := p.B("solid", false)
	dx, dy := p.I("divx", 0), p.I("divy", 0)
	scoop := p.F("scoop", 0)
	bottom := p.S("bottom", "Plain")
	if nx < 1 || ny < 1 || nz < 1 {
		return nil, fmt.Errorf("a bin needs at least 1 cell and 1 height unit")
	}
	segs := int(math.Max(3, math.Round(5*p.Q())))
	W := float64(nx)*gfPitch - gfClear
	D := float64(ny)*gfPitch - gfClear
	H := float64(nz) * gfUnitZ
	top := H
	if lip {
		top = H + gfLipH
	}

	// foot + body
	var parts []*Mesh
	cells := gfCells(nx, ny)
	for _, c := range cells {
		foot := gfFoot(c[0], c[1], segs)
		// magnet and screw holes in the underside of the cell
		if bottom != "Plain" {
			var holes []*Mesh
			for _, s := range gfMagnetSpots(0, 0) {
				prof := []P2{{0, -0.5}, {(gfMagD + 0.1) / 2, -0.5}, {(gfMagD + 0.1) / 2, gfMagH}}
				if bottom == "Magnet + screw holes" {
					prof = append(prof, P2{1.6, gfMagH}, P2{1.6, gfFootH + 0.5}, P2{0, gfFootH + 0.5})
				} else {
					prof = append(prof, P2{0, gfMagH})
				}
				holes = append(holes, RevolveProfile(prof, p.Segs(gfMagD)).Transformed(Translate(s[0]+c[0], s[1]+c[1], 0)))
			}
			foot = Subtract(foot, UnionAll(holes))
		}
		parts = append(parts, foot)
	}
	parts = append(parts, Loft([][]Vec3{gfRing(W, D, 0, gfFootH, segs), gfRing(W, D, 0, top, segs)}, true, true))
	m := UnionAll(parts)

	if !solid {
		// cavity: straight walls, then (for the lip) a 45° underside, the lip's inner profile
		rings := [][]Vec3{gfRing(W, D, w, gfFloor, segs)}
		if lip {
			ch := math.Max(0, 2.6-w)
			zc := math.Max(gfFloor+0.2, H-ch)
			rings = append(rings,
				gfRing(W, D, w, zc, segs),
				gfRing(W, D, 2.6, H, segs),
				gfRing(W, D, 1.9, H+0.7, segs),
				gfRing(W, D, 1.9, H+2.5, segs),
				gfRing(W, D, 0.4, H+gfLipH, segs),
				gfRing(W, D, 0.4, H+gfLipH+1, segs))
		} else {
			rings = append(rings, gfRing(W, D, w, H+1, segs))
		}
		m = Subtract(m, Loft(rings, true, true))

		// dividers and scoops go back in afterwards
		iw, id := W-2*w, D-2*w
		var add []*Mesh
		zb := gfFloor - 0.2
		for k := 1; k <= dx; k++ {
			x := -iw/2 + iw*float64(k)/float64(dx+1)
			add = append(add, boxAt(V(x-w/2, -id/2-0.3, zb), V(x+w/2, id/2+0.3, H)))
		}
		for k := 1; k <= dy; k++ {
			y := -id/2 + id*float64(k)/float64(dy+1)
			add = append(add, boxAt(V(-iw/2-0.3, y-w/2, zb), V(iw/2+0.3, y+w/2, H)))
		}
		if scoop > 0 {
			rows := dy + 1
			rowD := (id - w*float64(dy)) / float64(rows)
			r := math.Min(scoop, math.Min(rowD*0.9, H-gfFloor-0.5))
			if r >= 1 {
				for j := 0; j < rows; j++ {
					yf := -id/2 + float64(j)*(rowD+w) // front (-Y) inner face of this row
					l := Loop{{yf - 0.3, gfFloor - 0.2}, {yf + r, gfFloor - 0.2}, {yf + r, gfFloor}}
					for a := 0; a <= 12; a++ {
						ang := (-90 - 90*float64(a)/12) * math.Pi / 180
						l = append(l, P2{yf + r + r*math.Cos(ang), gfFloor + r + r*math.Sin(ang)})
					}
					l = append(l, P2{yf - 0.3, gfFloor + r})
					add = append(add, prismX(l, iw+0.6))
				}
			}
		}
		if len(add) > 0 {
			m = Union(m, UnionAll(add))
		}
	}

	return m, nil
}

func gfPlate(p Params) (*Mesh, error) {
	nx, ny := p.I("gx", 3), p.I("gy", 3)
	style := p.S("style", "Open (lightest)")
	if nx < 1 || ny < 1 {
		return nil, fmt.Errorf("a baseplate needs at least 1 cell")
	}
	segs := int(math.Max(3, math.Round(5*p.Q())))
	f := 0.0
	switch style {
	case "Closed floor":
		f = 1.6
	case "Magnet holes":
		f = gfMagH + 1.2
	}
	topZ := f + gfPlateH
	// pocket, bottom to top: 0.7 mm chamfer, 1.8 mm vertical, 2.15 mm chamfer out to the top
	ring := func(width, z float64) []Vec3 {
		return rrRing(width, width, math.Max(0.3, 4.0-(41.8-width)/2), segs, z)
	}
	magnets := style == "Magnet holes"
	var rs [][]Vec3
	if f == 0 {
		rs = append(rs, ring(36.3, -0.5))
	}
	rs = append(rs, ring(36.3, f), ring(37.7, f+0.7), ring(37.7, f+2.5), ring(41.8, topZ), ring(41.8, topZ+1))
	pocket := Loft(rs, true, true)

	W, D := float64(nx)*gfPitch, float64(ny)*gfPitch
	cells := gfCells(nx, ny)
	var cut []*Mesh
	for _, c := range cells {
		cut = append(cut, pocket.Transformed(Translate(c[0], c[1], 0)))
	}
	slab := roundedBlock(W, D, topZ, 4.0, 0, 0, false, false, segs)
	m := Subtract(slab, UnionAll(cut))
	if magnets {
		var holes []*Mesh
		for _, c := range cells {
			for _, sp := range gfMagnetSpots(c[0], c[1]) {
				prof := []P2{{(gfMagD + 0.1) / 2, f - gfMagH}, {(gfMagD + 0.1) / 2, f + 0.5}, {0, f + 0.5}}
				prof = append([]P2{{0, f - gfMagH}}, prof...)
				holes = append(holes, RevolveProfile(prof, p.Segs(gfMagD)).Transformed(Translate(sp[0], sp[1], 0)))
			}
		}
		m = Subtract(m, UnionAll(holes))
	}
	return m, nil
}

func init() {
	gf := func(typ, name, desc string, params []Param, gen func(p Params) (*Mesh, error)) {
		register(&ShapeDef{Type: typ, Name: name, Category: "Gridfinity", Fixed: true,
			Desc: desc + " Follows the Gridfinity spec (42 mm grid, 7 mm height units), so it fits other Gridfinity bins and baseplates.",
			Tags: "gridfinity grid finity storage bin baseplate base plate organiser drawer modular zack freedman", Color: "#f59e0b", Params: params, Gen: gen})
	}
	gf("gf_bin", "Gridfinity bin", "Stackable storage bin with a stacking lip, optional dividers, a scoop and magnet or screw holes in the underside. Tick Solid for a blank to carve your own pockets into.",
		[]Param{
			num("gx", "Cells wide (X)", 2, 1, 8, 1, "").help("Each cell is 42 mm."),
			num("gy", "Cells deep (Y)", 1, 1, 8, 1, ""),
			num("gz", "Height units", 3, 1, 15, 1, "× 7 mm").help("Height of the bin body. The stacking lip adds about 4 mm."),
			boolp("lip", "Stacking lip", true).help("The ridge on top that lets another bin stack."),
			boolp("solid", "Solid (no cavity)", false).help("A solid block in the Gridfinity footprint, ready for you to subtract holes or text from."),
			num("wall", "Wall thickness", 1.2, 0.8, 2.4, 0.05, "mm").show("solid=false"),
			num("divx", "Dividers across X", 0, 0, 7, 1, "").help("Dividers that split the bin into side-by-side compartments.").show("solid=false"),
			num("divy", "Dividers across Y", 0, 0, 7, 1, "").help("Dividers that split the bin into front-to-back rows.").show("solid=false"),
			num("scoop", "Scoop radius", 0, 0, 30, 0.5, "mm").help("Curved ramp at the front (−Y) of each row so small parts slide out. 0 = none.").show("solid=false"),
			sel("bottom", "Underside", "Plain", "Plain", "Magnet holes", "Magnet + screw holes").help("6.5 × 2.4 mm magnet pockets at each cell corner; screw holes are 3.2 mm for M3."),
		}, gfBin)
	gf("gf_baseplate", "Gridfinity baseplate", "Grid that bins click into. Open style is the lightest; Magnet holes keeps a floor with magnet pockets.",
		[]Param{
			num("gx", "Cells wide (X)", 3, 1, 8, 1, ""),
			num("gy", "Cells deep (Y)", 3, 1, 8, 1, ""),
			sel("style", "Style", "Open (lightest)", "Open (lightest)", "Closed floor", "Magnet holes").help("Magnet holes keeps a 3.6 mm floor with 6.5 × 2.4 mm magnet pockets at every cell corner."),
		}, gfPlate)
}
