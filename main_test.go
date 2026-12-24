package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/snowbldr/fluent-sdfx/solid"
	"github.com/snowbldr/fluent-sdfx/validate"
	v2 "github.com/snowbldr/fluent-sdfx/vec/v2"
	v3 "github.com/snowbldr/fluent-sdfx/vec/v3"
	v3sdf "github.com/snowbldr/sdfx/vec/v3"
)

func pt(r, deg, z float64) v3sdf.Vec {
	return v3sdf.Vec{X: r * math.Cos(deg*math.Pi/180), Y: r * math.Sin(deg*math.Pi/180), Z: z}
}

// fingerSurface samples points on the fingers' surface (radial bisection)
// between z0 and z1.
func fingerSurface(fingers interface{ Evaluate(v3sdf.Vec) float64 }, z0, z1 float64) [][3]float64 {
	var out [][3]float64
	for z := z0; z <= z1; z += 2.0 {
		for a := 0.0; a < 360; a += 4 {
			ev := func(r float64) float64 { return fingers.Evaluate(pt(r, a, z)) }
			prev := ev(fingerRIn - 1)
			for r := fingerRIn - 0.95; r <= fingerROut+1; r += 0.05 {
				cur := ev(r)
				if (prev < 0) != (cur < 0) {
					lo, hi := r-0.05, r
					for k := 0; k < 25; k++ {
						mid := (lo + hi) / 2
						if (ev(mid) < 0) == (prev < 0) {
							lo = mid
						} else {
							hi = mid
						}
					}
					q := pt((lo+hi)/2, a, z)
					out = append(out, [3]float64{q.X, q.Y, q.Z})
				}
				prev = cur
			}
		}
	}
	return out
}

// edgeR walks out along a ray and returns the radius where the solid's
// state first flips: the surface, measured rather than derived.
func edgeR(s interface{ Evaluate(v3sdf.Vec) float64 }, deg, z, r0, r1 float64) float64 {
	prev := s.Evaluate(pt(r0, deg, z)) < 0
	for r := r0; r <= r1; r += 0.005 {
		if (s.Evaluate(pt(r, deg, z)) < 0) != prev {
			return r
		}
	}
	return math.NaN()
}

// TestFidget: the nut runs the whole travel without touching the fingers
// (slot clearance ≈ slotClr), the cap's pockets take the finger tips, the
// fingers root inside the key's knob, and the knobs are the sizes named.
// withRim runs fn with the rim switched, so both rims keep their probes.
func withRim(name string, fn func()) {
	old := rim
	rim = name
	defer func() { rim = old }()
	fn()
}

// TestFidget: the nut runs the whole travel without touching the fingers,
// the cap's pockets take the tips, the knobs are the sizes named, for
// whichever rim is fitted.
func TestFidget(t *testing.T) {
	for _, r := range []string{"strand", "blade", "flute"} {
		t.Run(r, func(t *testing.T) { withRim(r, func() { fidgetChecks(t) }) })
	}
}

func fidgetChecks(t *testing.T) {
	key := fidgetKey()
	nut := fidgetNut()
	cap := fidgetCap()
	fingers := helixOf(0, -fingerBury, fingerLen)

	// (1) nut sweep: finger surface points inside the nut's band, moved by
	// the nut's own motion (rise dz ↔ turn −k·dz), never inside the nut.
	surf := fingerSurface(fingers, 0.5, fingerLen-1)
	if len(surf) < 300 {
		t.Fatalf("too few finger surface samples: %d", len(surf))
	}
	touches, worst := 0, 0.0
	for dz := 0.0; dz <= nutTravel(); dz += 1.0 {
		rad := -kDegPerMM * dz * math.Pi / 180 // the nut at height dz is turned by −k·dz
		for _, p := range surf {
			// bring the finger point into the nut's own frame: undo the nut's turn and rise
			x := p[0]*math.Cos(-rad) - p[1]*math.Sin(-rad)
			y := p[0]*math.Sin(-rad) + p[1]*math.Cos(-rad)
			z := p[2] - dz
			if z < -0.1 || z > nutKnobT+0.1 {
				continue
			}
			if d := nut.Evaluate(v3sdf.Vec{X: x, Y: y, Z: z}); d < 0 {
				touches++
				if d < worst {
					worst = d
				}
			}
		}
	}
	if touches > 0 {
		t.Errorf("nut touches the fingers over the travel: %d samples, deepest %.3f", touches, worst)
	}
	// slot gap on the outer arc at three heights (bisection on both solids)
	edge := func(s interface{ Evaluate(v3sdf.Vec) float64 }, th, z, r0, r1 float64) float64 {
		prev := s.Evaluate(pt(r0, th, z)) < 0
		for r := r0 + 0.01; r <= r1; r += 0.01 {
			if (s.Evaluate(pt(r, th, z)) < 0) != prev {
				return r
			}
		}
		return math.NaN()
	}
	gMin, gMax := 99.0, 0.0
	for _, z := range []float64{1.0, nutKnobT / 2, nutKnobT - 1} {
		for i := 0; i < fingerCount; i++ {
			c := -kDegPerMM*z + 360*float64(i)/float64(fingerCount) + 20 // on a finger's outer arc, clear of the ridge channel
			fo := edge(fingers, c, z, fingerROut-2, fingerROut+2)
			so := edge(nut, c, z, fingerROut-2, fingerROut+3)
			g := so - fo
			gMin, gMax = math.Min(gMin, g), math.Max(gMax, g)
		}
	}
	t.Logf("slot gap on the outer arc %.3f .. %.3f (design %.2f); travel %.0f mm = %.2f turns", gMin, gMax, slotClr, nutTravel(), nutTravel()/lead)
	if gMin < slotClr-0.06 || gMax > slotClr+0.1 {
		t.Errorf("slot clearance off design: %.3f .. %.3f", gMin, gMax)
	}
	if padW > 0 {
		// off the pads the wall is cut back: on a flank's rounded end,
		// halfway round from the tip toward the outer arc, walk out from
		// the end's centre and read finger surface and nut wall
		z := nutKnobT / 2
		a := fingerArcDeg / 2 * math.Pi / 180
		midR, capR := (fingerRIn+fingerROut)/2, (fingerROut-fingerRIn)/2
		th := -kDegPerMM * z * math.Pi / 180
		c := v2.XY(midR*math.Cos(a), midR*math.Sin(a))
		dir := v2.XY(math.Cos(a+3*math.Pi/4), math.Sin(a+3*math.Pi/4)) // 45° past the tip toward the inner arc, away from the flank pad
		at := func(r float64) v3sdf.Vec {
			q := v2.XY(c.X+r*dir.X, c.Y+r*dir.Y)
			return v3sdf.Vec{X: q.X*math.Cos(th) - q.Y*math.Sin(th), Y: q.X*math.Sin(th) + q.Y*math.Cos(th), Z: z}
		}
		walk := func(s interface{ Evaluate(v3sdf.Vec) float64 }, r0, r1 float64) float64 {
			prev := s.Evaluate(at(r0)) < 0
			for r := r0; r <= r1; r += 0.005 {
				if (s.Evaluate(at(r)) < 0) != prev {
					return r
				}
			}
			return math.NaN()
		}
		gap := walk(nut, capR-0.3, capR+2) - walk(fingers, capR-0.3, capR+2)
		if math.Abs(gap-(slotClr+padRelief)) > 0.05 {
			t.Errorf("slot wall off the pads: gap %.3f, want %.2f", gap, slotClr+padRelief)
		}
		t.Logf("nut pads %.1f wide: wall off the pads %.3f from the finger", padW, gap)
	}

	// (2) cap: the finger tips sit in the pockets (surface points read air
	// in the cap) and the cap is solid above; with the snap joint the
	// bumps sit in the dimples too, in snapChecks
	tips := fingerSurface(fingers, fingerLen-capPocketD+1, fingerLen-1)
	inside := 0
	for _, p := range tips {
		if cap.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}) < -0.001 {
			inside++
		}
	}
	if inside > 0 {
		t.Errorf("cap material on %d finger-tip surface samples", inside)
	}
	if cap.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*(fingerLen+1)+30, fingerLen+1)) > 0 {
		t.Errorf("cap not solid above the pocket floors")
	}
	if join == "snap" {
		snapChecks(t, "top cap on the key", cap, key, fingerTop(), fingerLen, 1)
		// the nubs are still whole beside the tab slots: each crest is solid
		for i := 0; i < nubN; i++ {
			if cap.Evaluate(pt(nubR, 360*float64(i)/float64(nubN), fingerTop()-nubH+0.05)) > 0 {
				t.Errorf("cap nub %d cut by a tab slot", i)
			}
		}
	}
	if cap.Evaluate(v3sdf.Vec{X: 0.3, Y: 0.2, Z: fingerLen - capPocketD + 3}) > 0 {
		t.Errorf("cap centre not solid")
	}

	// (3) key: fingers buried, knob top at 0, knob Ø/thickness
	if key.Evaluate(pt((fingerRIn+fingerROut)/2, 0, -fingerBury+0.3)) > 0 {
		t.Errorf("fingers not rooted in the knob")
	}
	for _, k := range []struct {
		name string
		s    interface{ Evaluate(v3sdf.Vec) float64 }
		zLo  float64
		th   float64
	}{{"key", key, -keyKnobT, keyKnobT}, {"nut", nut, nubH, nutKnobT}, {"cap", cap, fingerLen - capPocketD, capKnobT}} {
		zm := k.zLo + k.th/2
		az := 4.5 // between the flutes' crests; on a fin's centre for fins
		if rim == "blade" {
			az = -kFinDegPerMM() * zm
		}
		if rim == "strand" {
			az = -kStrandDegPerMM() * (zm - strandPhaseZ())
		}
		rIn := knurlRoot - 0.5
		if k.name == "cap" && join == "snap" && rIn < 15 {
			// the cap's tab slots reach r 14 about each pocket: probe at 15 on
			// the strand and blade rims (solid out to the core), and on the
			// flute rim, whose floor is at 14, step the probe one flute pitch
			// round if it sits within 25° of a pocket
			if rim == "flute" {
				for i := 0; i < fingerCount; i++ {
					pocket := -kDegPerMM*zm + 360*float64(i)/float64(fingerCount)
					if d := math.Mod(math.Abs(az-pocket)+180, 360) - 180; math.Abs(d) < 25 {
						az += 360 / knurlN
					}
				}
			} else {
				rIn = 15
			}
		}
		if k.s.Evaluate(pt(rIn, az, zm)) > 0 {
			t.Errorf("%s knob smaller than Ø%.0f", k.name, knobD)
		}
		if k.s.Evaluate(pt(knobD/2+0.3, az, zm)) < 0 {
			t.Errorf("%s knob bigger than Ø%.0f", k.name, knobD)
		}
		if k.s.Evaluate(pt(15, az, k.zLo-0.3)) < 0 || k.s.Evaluate(pt(15, az, k.zLo+k.th+0.3)) < 0 {
			t.Errorf("%s knob not %.0f thick", k.name, k.th)
		}
	}
	// (4) the flutes are the deep cut now, so measure what is left between
	// a slot and the groove that crosses it: walk out along a ray and take
	// the solid run that starts on the slot's outer wall. A radial run is
	// an upper bound on the wall, so the threshold sits above the 2 mm the
	// depth limit is set for. The thin place is near the end faces, where
	// the roll-over has eaten into the groove floor.
	wall, wz, wa := 99.0, 0.0, 0.0
	if rim != "flute" {
		wall = 99 // measured for the V-knurl only; the others keep a solid core well clear of the slots
	}
	for _, z := range []float64{0.4, 0.8, 1.5, nutKnobT / 2, nutKnobT - 0.8, nutKnobT - 0.4} {
		for a := 0.13; a < 360; a += 1 {
			in, start := false, 0.0
			for r := 9.0; r <= 27; r += 0.05 {
				sol := nut.Evaluate(pt(r, a, z)) < 0
				if sol && !in {
					in, start = true, r
				} else if !sol && in {
					// a span that ends before the groove is a pad's sloped
					// edge, not a wall
					if start > 10.0 && start < 11.5 && r > 11.5 && r-start < wall {
						wall, wz, wa = r-start, z, a
					}
					in = false
				}
			}
		}
	}
	if rim != "flute" {
		return
	}
	t.Logf("nut wall from slot to groove %.2f mm (z %.1f, az %.0f°); flutes %.1f deep to Ø%.1f", wall, wz, wa, fluteDepth, 2*knurlRoot)
	if wall < 2.5 {
		t.Errorf("nut wall down to %.2f mm at z %.1f, az %.0f°", wall, wz, wa)
	}

	// nut bore open, key centre solid
	if nut.Evaluate(v3sdf.Vec{X: 0, Y: 0, Z: nubH + nutKnobT/2}) < 0 {
		t.Errorf("nut bore blocked")
	}
	if key.Evaluate(v3sdf.Vec{X: 0.3, Y: 0.2, Z: -keyKnobT / 2}) > 0 {
		t.Errorf("key knob centre not solid")
	}
}

// TestFidgetCoupons: the stub's fingers pass the middle nut slice and seat
// in the cap slice's pockets; the ladder's slots step by 0.05.
func TestFidgetCoupons(t *testing.T) {
	stub := fidgetCouponStub()
	nuts := fidgetCouponNuts()
	capS := fidgetCouponCap()
	fingers := helixOf(0, -fingerBury, couponFingerL)
	if stub.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*10, 10)) > 0 {
		t.Errorf("stub fingers missing at z 10")
	}
	// middle slice (x = 0): finger surface samples read air
	for _, p := range fingerSurface(fingers, 0.5, couponDiscT-0.5) {
		if nuts.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}) < 0 {
			t.Fatalf("middle nut slice touches the fingers")
		}
	}
	// ladder: outer-arc gap grows 0.05 per slice
	edge := func(s interface{ Evaluate(v3sdf.Vec) float64 }, x0, th, z, r0, r1 float64) float64 {
		prev := s.Evaluate(v3sdf.Vec{X: x0 + r0*math.Cos(th*math.Pi/180), Y: r0 * math.Sin(th*math.Pi/180), Z: z}) < 0
		for r := r0 + 0.01; r <= r1; r += 0.01 {
			if (s.Evaluate(v3sdf.Vec{X: x0 + r*math.Cos(th*math.Pi/180), Y: r * math.Sin(th*math.Pi/180), Z: z}) < 0) != prev {
				return r
			}
		}
		return math.NaN()
	}
	z := couponDiscT / 2
	c := -kDegPerMM*z + 20 // on the outer arc, clear of the ridge channel
	fo := edge(fingers, 0, c, z, fingerROut-2, fingerROut+2)
	for i, want := range []float64{slotClr - 0.05, slotClr, slotClr + 0.05} {
		so := edge(nuts, couponPitch*float64(i-1), c, z, fingerROut-2, fingerROut+3)
		if math.Abs((so-fo)-want) > 0.03 {
			t.Errorf("nut slice %d gap %.3f, want %.2f", i+1, so-fo, want)
		}
	}
	// cap slice: pockets from the bottom, 5 deep, solid above
	if capS.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*2, 2)) < 0 {
		t.Errorf("cap slice pocket missing at z 2")
	}
	if capS.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*5.5, 5.5)) > 0 {
		t.Errorf("cap slice not solid above the pocket floor")
	}
}

// TestFidgetCouponJoint: the joint coupon's segment, screwed into the
// block's pocket until its end sits at the pocket's depth, clears the
// pocket wall by capClr and the channel floor by chanClr; the lip stands
// in front of its ridge by lipSnap; the tab is cut free; the exported
// pair has the pocket up and the segment standing.
func TestFidgetCouponJoint(t *testing.T) {
	seg := couponJointSegment()
	block := couponJointBlock(lipSnap, 0)
	// the screw motion that carries the segment's end (z couponJointL) to
	// the pocket's depth (z capPocketD): the helix is its own image
	shift := couponJointL - capPocketD
	seated := seg.RotateZ(kDegPerMM * shift).TranslateZ(-shift)
	// no point on the seated segment's outline, in the plain run between
	// the mouth flare (to mouthR) and the chamfer (last 0.8), is inside the block
	for _, z := range []float64{1.8, 2.5, 4.0, 5.0} {
		for _, p := range fingerSurface(seated, z, z) {
			if d := block.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}); d < 0 {
				t.Fatalf("joint coupon: block touches the segment at z %.1f (%.2f, %.2f)", z, p[0], p[1])
			}
		}
	}
	walk := func(s *solid.Solid, az, z, r0, r1 float64) float64 {
		step := 0.005
		if r1 < r0 {
			step = -step
		}
		prev := s.Evaluate(pt(r0, az, z)) < 0
		for r := r0; (step > 0 && r <= r1) || (step < 0 && r >= r1); r += step {
			if (s.Evaluate(pt(r, az, z)) < 0) != prev {
				return r
			}
		}
		return math.NaN()
	}
	mid := (fingerRIn + fingerROut) / 2
	// the pocket wall at z 2.5: capClr off the inner arc on the centre ray
	// and off the outer arc 20° over, where there is no channel (walked,
	// not read off the field: the twist field under-reads)
	z := 2.5
	az := -kDegPerMM * z
	inner := walk(seated, az, z, mid, fingerRIn-2) - walk(block, az, z, mid, fingerRIn-2)
	outer := walk(block, az+20, z, mid, fingerROut+2) - walk(seated, az+20, z, mid, fingerROut+2)
	if math.Abs(outer-capClr) > 0.02 || math.Abs(inner-capClr) > 0.02 {
		t.Errorf("joint coupon: pocket gap outer %.3f inner %.3f, want %.2f", outer, inner, capClr)
	}
	// the ridge, seated at ridgeFrom..ridgeTo back from the end: its top
	// chanClr under the channel floor, and the ridge is really there
	zr := capPocketD - (ridgeFrom+ridgeTo)/2
	azr := -kDegPerMM * zr
	top := walk(seated, azr, zr, mid, fingerROut+2)
	floor := walk(block, azr, zr, mid, fingerROut+3)
	if math.Abs(top-(fingerROut+ridgeH)) > 0.02 || math.Abs(floor-top-chanClr) > 0.02 {
		t.Errorf("joint coupon: ridge top at r %.3f (want %.2f), channel floor %.3f over it (want %.2f)", top, fingerROut+ridgeH, floor-top, chanClr)
	}
	// the lip, lipZ in from the mouth on the centre ray: its crest stands
	// lipSnap inside the ridge's swept radius, and clear of the finger's
	// own outer arc; the tab it sits on is tabT thick with the slot behind
	zl := lipZ
	azl := -kDegPerMM * zl
	crest := walk(block, azl, zl, fingerROut+capClr+0.01, chanFloor())
	if math.Abs((fingerROut+ridgeH-crest)-lipSnap) > 0.02 {
		t.Errorf("joint coupon: lip crest at r %.3f, %.3f into the ridge, want %.2f", crest, fingerROut+ridgeH-crest, lipSnap)
	}
	if block.Evaluate(pt(fingerROut+capClr+0.01, azl, zl)) < 0 {
		t.Errorf("joint coupon: lip crest reaches the finger's outer arc")
	}
	zt := tabH / 2
	azt := -kDegPerMM * zt
	if block.Evaluate(pt(chanFloor()+tabT/2, azt, zt)) > 0 {
		t.Errorf("joint coupon: no tab")
	}
	if block.Evaluate(pt(chanFloor()+tabT+tabSlot/2, azt, zt)) < 0 {
		t.Errorf("joint coupon: no slot behind the tab")
	}
	half, side := tabAngles()
	rMid := lensR() + chanClr + tabT/2
	for _, sgn := range []float64{1, -1} {
		if block.Evaluate(lensPt(rMid, sgn*(half+side/2), zt, 0)) < 0 {
			t.Errorf("joint coupon: no slot beside the tab")
		}
		if block.Evaluate(lensPt(rMid, sgn*(half-side/2), zt, 0)) > 0 {
			t.Errorf("joint coupon: tab missing at its edge")
		}
	}
	if block.Evaluate(pt(chanFloor()+tabT+tabSlot/2, -kDegPerMM*(tabH+0.5), tabH+0.5)) > 0 {
		t.Errorf("joint coupon: block hollow under the tab's foot")
	}
	// exported: pocket up (air at the block's top under the mouth, solid at
	// its bottom), the segment standing beside it, couponJointL tall
	both := fidgetCouponJoint()
	if both.Evaluate(pt(mid, kDegPerMM*0.5, couponBlockT-0.5)) < 0 {
		t.Errorf("joint coupon: exported block's pocket not at the top")
	}
	if both.Evaluate(pt(mid, kDegPerMM*(couponBlockT-0.5), 0.5)) > 0 {
		t.Errorf("joint coupon: exported block open at the bottom")
	}
	bb := both.BoundingBox()
	if math.Abs(bb.Max.Z-couponJointL) > 0.1 || bb.Min.Z < -0.01 {
		t.Errorf("joint coupon: z %.2f to %.2f, want 0 to %.0f", bb.Min.Z, bb.Max.Z, couponJointL)
	}
	t.Logf("joint coupon: pocket gap %.3f/%.3f, channel %.3f over the ridge, lip %.3f into it; block %.0f tall", outer, inner, floor-top, fingerROut+ridgeH-crest, couponBlockT)
}

// TestFidgetSpokes: the nut's windows sit between the slot hub and the
// rim ring, a spoke stands at each flank pad at the nut's mid-height,
// and the ring and hub are solid; without spokes the band is solid.
func TestFidgetSpokes(t *testing.T) {
	nut := fidgetNut()
	zc := nubH + nutKnobT/2
	rHub := chanFloor() - chanClr + slotClr + padRelief + hubWall
	rRim := knobD/2 - strandThick - rimSolid
	az := -kDegPerMM * zc // finger 0's centre at mid-height
	if nut.Evaluate(pt((rHub+rRim)/2, az, zc)) < 0 {
		t.Errorf("spokes: no window between the flank spokes at the finger's centre (r %.1f)", (rHub+rRim)/2)
	}
	for _, z := range []float64{nubH + 1, nubH + nutKnobT - 1} {
		if nut.Evaluate(pt((rHub+rRim)/2, -kDegPerMM*zc-kStrandDegPerMM()*(z-zc), z)) < 0 {
			t.Errorf("spokes: window not following the strand law at z %.1f", z)
		}
	}
	a := fingerArcDeg / 2 * math.Pi / 180
	midR, capR := (fingerRIn+fingerROut)/2, (fingerROut-fingerRIn)/2
	on := (90 - padFlankDeg) * math.Pi / 180
	padDeg := math.Atan2(midR*math.Sin(a)+capR*math.Sin(a+on), midR*math.Cos(a)+capR*math.Cos(a+on)) * 180 / math.Pi
	// a spoke's centreline sweeps spokeSweep from rHub−1 to rRim+1, so
	// just outside the hub it has already turned a little
	along := spokeSweep * 1.6 / (rRim - rHub + 2)
	for _, sgn := range []float64{1, -1} {
		if nut.Evaluate(pt(rHub+0.6, az+sgn*padDeg+along, zc)) > 0 { // both spokes sweep the same way
			t.Errorf("spokes: no spoke rooted at the flank pad (%.0f°)", sgn*padDeg)
		}
	}
	if nut.Evaluate(pt(rRim+1.0, az, zc)) > 0 || nut.Evaluate(pt(rHub-0.6, az, zc)) > 0 {
		t.Errorf("spokes: ring or hub not solid")
	}
	old := spokes
	spokes = false
	if fidgetNut().Evaluate(pt((rHub+rRim)/2, az, zc)) > 0 {
		t.Errorf("no spokes: the band is not solid")
	}
	spokes = old
	t.Logf("spokes: windows r %.1f to %.1f, %d spokes, twisted at the strand law", rHub, rRim, 2*fingerCount)
	// the double: the same windows, four spokes
	oldN, oldS := fingerCount, strandN
	fingerCount = 2
	strandN = strandsForFingers()
	deriveFrame()
	nut2 := fidgetNut()
	az2 := -kDegPerMM * zc
	if nut2.Evaluate(pt((rHub+rRim)/2, az2, zc)) < 0 || nut2.Evaluate(pt(rHub+0.6, az2+padDeg+along, zc)) > 0 || nut2.Evaluate(pt(rRim+1.0, az2+90, zc)) > 0 {
		t.Errorf("spokes, double: window, spoke or ring missing")
	}
	fingerCount, strandN = oldN, oldS
	deriveFrame()
}

// TestFidgetLipAsym: with -lip asym the crest is where the symmetric
// lip's was, and 0.75 mm along the helix path from it the mouth-side
// flank still stands 0.2 proud while the deep-side flank has dropped
// below it: shallow in, steep out.
func TestFidgetLipAsym(t *testing.T) {
	for _, shape := range []string{"asym", "bar"} {
		t.Run(shape, func(t *testing.T) { lipChecks(t, shape) })
	}
}

func lipChecks(t *testing.T, shape string) {
	old := lipShape
	lipShape = shape
	defer func() { lipShape = old }()
	block := couponJointBlock(lipSnap, 0)
	lipH := lipSnap + chanClr
	// in the block's frame the pocket runs +z from the mouth at 0; the
	// crest is on finger 0's centre ray at z lipZ
	kr := kDegPerMM * math.Pi / 180 * chanFloor()
	path := [3]float64{0, -kr, 1}
	norm := math.Sqrt(path[1]*path[1] + 1)
	path[1], path[2] = path[1]/norm, path[2]/norm
	at := func(s, proud float64) v3sdf.Vec {
		// s along the path from the crest (negative toward the mouth), at
		// the given height off the channel floor, in the finger frame, then
		// carried round to where the helix puts that height
		x, y, z := chanFloor()-proud, s*path[1], lipZ+s*path[2]
		th := -kDegPerMM * lipZ * math.Pi / 180 // the whole lip is carried round by the crest's angle
		return v3sdf.Vec{X: x*math.Cos(th) - y*math.Sin(th), Y: x*math.Sin(th) + y*math.Cos(th), Z: z}
	}
	if block.Evaluate(at(0, lipH-0.05)) > 0 {
		t.Errorf("asym lip: no crest at the symmetric lip's place")
	}
	if block.Evaluate(at(-0.75, 0.2)) > 0 {
		t.Errorf("asym lip: the mouth-side ramp is not shallow (air 0.2 proud, 0.75 toward the mouth)")
	}
	if block.Evaluate(at(0.75, 0.2)) < 0 {
		t.Errorf("asym lip: the deep-side face is not steep (solid 0.2 proud, 0.75 deeper)")
	}
	// the ridge's mouth-side end is cut on the same plane: on the
	// segment, just mouth-ward of that plane the foot is solid and the
	// crest is air (the face leans with the lip's), and just deeper of it
	// the crest is solid
	seg := couponJointSegment()
	e, keep := ridgeExitPlane(couponJointL, -1)
	probe := func(alongKeep, down float64) v3sdf.Vec {
		th := math.Atan2(e.Y, e.X)
		in := v3.XYZ(-math.Cos(th), -math.Sin(th), 0) // radially inward, toward the finger's heart
		q := e.Add(keep.MulScalar(alongKeep)).Add(in.MulScalar(down))
		return v3sdf.Vec{X: q.X, Y: q.Y, Z: q.Z}
	}
	if seg.Evaluate(probe(0.25, 0.1)) > 0 {
		t.Errorf("ridge exit face: crest missing just inside the plane")
	}
	if seg.Evaluate(probe(-0.25, 0.1)) < 0 {
		t.Errorf("ridge exit face: crest present outside the plane (end not cut)")
	}
	if seg.Evaluate(probe(-0.25, ridgeH+0.2)) > 0 {
		t.Errorf("ridge exit face: the finger under the ridge is missing")
	}
	// printability, both faces: in the print the exit face's outward
	// normal points down by sin(exit)·(the path's z share), so the
	// overhang from vertical is asin of that; the lip in the cap (pockets
	// up) and the ridge on the standing finger see the same number
	zShare := 1 / math.Sqrt(1+math.Pow(kDegPerMM*math.Pi/180*chanFloor(), 2))
	overhang := math.Asin(math.Sin(lipExitDeg*math.Pi/180)*zShare) * 180 / math.Pi
	if overhang > 45 {
		t.Errorf("exit faces overhang %.1f° from vertical", overhang)
	}
	t.Logf("%s lip: exit face %.0f° to the path, crest %.2f proud at %.1f from the mouth; the exit faces print at %.1f° from vertical", shape, lipExitDeg, lipH, lipZ, overhang)
}

// TestFidgetKnurlLaw: every knob's grooves follow θ = θ₀ − kKnurl·z in the
// global frame, kKnurl gives the fingers' helix angle at the rim (within
// 3°), and the nut's turn over its travel lands the grooves back on pitch,
// so they line up at both seats. Also the two end wheels are the same size.
func TestFidgetKnurlLaw(t *testing.T) {
	withSpokes(false, func() { withRim("flute", func() { knurlLawChecks(t) }) })
}

// withSpokes runs fn with the nut's spoke windows on or off. The rim-law
// checks walk rays through the wheel's core and want it solid; the
// windows have their own test.
func withSpokes(on bool, fn func()) {
	old := spokes
	spokes = on
	defer func() { spokes = old }()
	fn()
}

func knurlLawChecks(t *testing.T) {
	key := fidgetKey()
	nut := fidgetNut()
	cap := fidgetCap()
	rG := knobD/2 - 0.3 // just under the crest
	halfPitch := 180.0 / knurlN
	for _, k := range []struct {
		name string
		s    interface{ Evaluate(v3sdf.Vec) float64 }
		zs   []float64
	}{
		{"key", key, []float64{-keyKnobT + 2.5, -keyKnobT / 2, -2.5}},
		{"nut", nut, []float64{2.5, nutKnobT / 2, nutKnobT - 2.5}},
		{"cap", cap, []float64{fingerLen - capPocketD + 2.5, fingerLen - capPocketD + capKnobT/2, fingerLen - capPocketD + capKnobT - 2.5}},
	} {
		for _, z := range k.zs {
			th := -kKnurlDegPerMM()*z + 0.7 // a groove's centre (+0.7° off the
			// symmetry ray: a polygon field's inside test is degenerate where
			// the ray leaves through a vertex, and the V's apex is one)
			tooth := th + halfPitch
			if k.s.Evaluate(pt(rG, tooth, z)) > 0 {
				t.Errorf("%s: no tooth half a pitch from the groove (z %.1f)", k.name, z)
			}
			if k.s.Evaluate(pt(knobD/2+0.3, tooth, z)) < 0 {
				t.Errorf("%s: tooth crest past Ø%.0f (z %.1f)", k.name, knobD, z)
			}
			// the groove is open from the rim all the way down to knurlRoot,
			// and floored there: this is the whole point of the V
			for _, r := range []float64{rG, (knobD/2 + knurlRoot) / 2, knurlRoot + 0.3} {
				if k.s.Evaluate(pt(r, th, z)) < 0 {
					t.Errorf("%s: groove blocked at r %.1f (z %.1f)", k.name, r, z)
				}
			}
			if k.s.Evaluate(pt(knurlRoot-0.3, th, z)) > 0 {
				t.Errorf("%s: groove cuts past the floor at r %.1f (z %.1f)", k.name, knurlRoot-0.3, z)
			}
			// the flanks are straight and aimed at the axis: the groove's
			// half-width falls off with radius exactly as a V from knurlApex
			for _, r := range []float64{knurlRoot + 2, (knobD/2 + knurlRoot) / 2, knobD/2 - 1} {
				w := math.Atan2(0.6*(r-knurlApex())*math.Tan(knurlVHalf(knurlApex())), r) * 180 / math.Pi
				if k.s.Evaluate(pt(r, th+w, z)) < 0 {
					t.Errorf("%s: V flank too shallow at r %.1f (z %.1f)", k.name, r, z)
				}
				w2 := math.Atan2(1.5*(r-knurlApex())*math.Tan(knurlVHalf(knurlApex())), r) * 180 / math.Pi
				if w2 < halfPitch && k.s.Evaluate(pt(r, th+w2, z)) > 0 {
					t.Errorf("%s: V flank too wide at r %.1f (z %.1f)", k.name, r, z)
				}
			}
		}
	}
	// the faces roll over at their own round, seatRound on the assembly's
	// two outer faces, seatRound on a seat: the crest radius follows that
	// quarter-round, and the faces are still where they were
	for _, k := range []struct {
		name string
		s    interface{ Evaluate(v3sdf.Vec) float64 }
		top  float64
		rho  float64
		bed  bool // the face is printed on the bed
	}{{"key", key, 0, seatRound, true}, {"nut", nut, nubH + nutKnobT, seatRound, true}, {"cap", cap, fingerLen - capPocketD + capKnobT, seatRound, true}} {
		for _, d := range []float64{0.1, 0.5, 1.0, k.rho} {
			if d > k.rho {
				continue
			}
			z := k.top - d
			// every face is built faceExt past its plane with a round grown
			// by the same, then cut flat: what shows is that round from
			// faceExt up
			rho, dd := k.rho+faceExt(k.bed), d+faceExt(k.bed)
			want := knobD/2 - rho + math.Sqrt(math.Max(0, rho*rho-(rho-dd)*(rho-dd)))
			got := edgeR(k.s, -kKnurlDegPerMM()*z+180.0/knurlN+0.7, z, 15, 30)
			if math.Abs(got-want) > 0.1 {
				t.Errorf("%s: crest %.3f at %.2f below the top face, quarter-round %.1f wants %.3f", k.name, got, d, rho, want)
			}
		}
		// on the web under a tooth (the end round eats into the groove
		// floor near the face, so take the tooth's own line), inside the
		// groove floor and outside the slots and pockets: solid just under
		// the face, air just over it
		tooth := -kKnurlDegPerMM()*(k.top-0.2) + 180.0/knurlN + 0.7
		if k.s.Evaluate(pt(knurlRoot-1, tooth, k.top-0.2)) > 0 {
			t.Errorf("%s: top face not solid on the web", k.name)
		}
		if k.s.Evaluate(pt(knurlRoot-1, tooth, k.top+0.2)) < 0 {
			t.Errorf("%s: material above the top face", k.name)
		}
	}
	if keyKnobT != capKnobT {
		t.Errorf("end wheels differ: key %.0f, cap %.0f", keyKnobT, capKnobT)
	}
	// the grooves repeat vertically at the flights' pitch (lead/3) at the
	// rim, i.e. at the fingers' outer-surface helix angle
	knurlLead := 360 / kKnurlDegPerMM()
	knurlDeg := math.Atan(knurlLead/(2*math.Pi*knobD/2)) * 180 / math.Pi
	outerDeg := math.Atan(lead/(2*math.Pi*fingerROut)) * 180 / math.Pi
	vPitch := (2 * math.Pi * knobD / 2 / knurlN) * math.Tan(knurlDeg*math.Pi/180)
	t.Logf("knurl: %d grooves, lead %.1f mm, %.1f° at the rim (fingers' outer surface %.1f°), vertical pitch %.1f (flights %.1f)", knurlN, knurlLead, knurlDeg, outerDeg, vPitch, lead/float64(fingerCount))
	if math.Abs(vPitch-lead/float64(fingerCount)) > 2 {
		t.Errorf("knurl vertical pitch %.1f is not the flights' %.1f", vPitch, lead/float64(fingerCount))
	}
	if math.Abs(knurlDeg-outerDeg) > 4 {
		t.Errorf("knurl helix angle %.1f° is far from the fingers' outer-surface %.1f°", knurlDeg, outerDeg)
	}
	// seats: the nut's turn over the travel (k·travel) vs the knurl's own
	// advance over it (kKnurl·travel) differ by a whole number of pitches
	pitch := 360.0 / knurlN
	diff := (kDegPerMM - kKnurlDegPerMM()) * nutTravel()
	if r := math.Mod(diff, pitch); math.Min(r, pitch-r) > 0.05 {
		t.Errorf("grooves misaligned at the top seat by %.2f° (pitch %.1f°)", math.Min(r, pitch-r), pitch)
	}
}

// TestFidgetBlades: the rim IS the fingers. Every blade sits at a
// finger's own phase and follows the fingers' own lead, its sides are the
// fingers' side rays, and its crest lands exactly on the wheel's edge.
// Also measures what the change costs the nut: the slots' side walls now
// stand only as high as the joining disc.
func TestFidgetBlades(t *testing.T) {
	withSpokes(false, func() {
		withRim("blade", func() {
			key, nut, cap := fidgetKey(), fidgetNut(), fidgetCap()
			gap := 360.0 / float64(fingerCount) / 2 // half a pitch: the middle of a gap
			for _, k := range []struct {
				name string
				s    interface{ Evaluate(v3sdf.Vec) float64 }
				zs   []float64
			}{
				// heights at least seatRound clear of both faces: inside the
				// roll-over the profile is eroded on purpose
				{"key", key, []float64{-keyKnobT + seatRound + 0.6, -keyKnobT / 2, -seatRound - 0.6}},
				{"nut", nut, []float64{seatRound + 0.6, nutKnobT / 2, nutKnobT - seatRound - 0.6}},
				{"cap", cap, []float64{fingerLen - capPocketD + seatRound + 0.6, fingerLen - capPocketD + capKnobT - seatRound - 0.6}},
			} {
				for _, z := range k.zs {
					blade := -kFinDegPerMM() * z // a fin's centre azimuth at this height
					for i := 0; i < finCount; i++ {
						th := blade + 360*float64(i)/float64(finCount)
						for _, r := range []float64{hubD/2 + 3, 19.5, 24} { // 15: past the cap's tab slots (14.1); 19.5: past the nut's spoke windows (19)
							if k.s.Evaluate(pt(r, th, z)) > 0 {
								t.Errorf("%s: no fin at the finger's phase (r %.0f, z %.1f)", k.name, r, z)
							}
						}
						// open between the fins, from the hub out, at every
						// height, no disc closing the bottom
						for _, r := range []float64{hubD/2 + 3, 19.5, 24} { // 15: past the cap's tab slots (14.1); 19.5: past the nut's spoke windows (19)
							if k.s.Evaluate(pt(r, th+gap, z)) < 0 {
								t.Errorf("%s: gap between the fins filled (r %.0f, z %.1f)", k.name, r, z)
							}
						}
						// the crest is the wheel's edge, and the sides are the
						// fingers' own side rays
						if got := edgeR(k.s, th, z, 15, 30); math.Abs(got-knobD/2) > 0.1 {
							t.Errorf("%s: fin crest at %.2f, wheel's edge is %.2f (z %.1f)", k.name, got, knobD/2, z)
						}
						// the section is what -fin says: a bar keeps the finger's
						// 12 mm across at every radius; a wedge keeps the finger's
						// own side rays; a pill follows the finger's rule and is
						// only logged
						for _, r := range []float64{hubD/2 + 1, 16, 20, 23} {
							lo, hi := 0.0, gap
							for j := 0; j < 40; j++ {
								m := (lo + hi) / 2
								if k.s.Evaluate(pt(r, th+m, z)) < 0 {
									lo = m
								} else {
									hi = m
								}
							}
							switch finShape {
							case "bar":
								if w := 2 * r * math.Sin(lo*math.Pi/180); math.Abs(w-finW) > 0.2 {
									t.Errorf("%s: fin %.2f mm across at r %.0f, the finger's bar is %.2f (z %.1f)", k.name, w, r, finW, z)
								}
							case "wedge":
								// a side pushed out by finOff from its ray sits at
								// asin(finOff/r) past it
								want := finArc/2 + math.Asin(finOff/r)*180/math.Pi
								if math.Abs(lo-want) > 0.5 {
									t.Errorf("%s: fin half-width %.2f° at r %.0f, the side line is at %.2f° (z %.1f)", k.name, lo, r, want, z)
								}
							}
						}
					}
					// the hub carries them: solid across a gap, a little bigger
					// than the helix it holds
					if k.s.Evaluate(pt(hubD/2-0.5, blade+gap, z)) > 0 {
						t.Errorf("%s: hub missing between the fins at z %.1f", k.name, z)
					}
					if k.s.Evaluate(pt(hubD/2+0.3, blade+gap, z)) < 0 {
						t.Errorf("%s: hub wider than Ø%.0f at z %.1f", k.name, hubD, z)
					}
				}
			}
			if hubD/2 < fingerROut+slotClr+0.5 {
				t.Errorf("hub Ø%.1f is not clear of the slots' Ø%.2f", hubD, 2*(fingerROut+slotClr))
			}
			// The fins are the fingers' own helix: same lead, so one flank runs
			// from finger onto fin. A constant lead flattens with radius, that
			// is what one helix does, so log the rim angle and the layer step
			// rather than assert them; -finlead 0 trades the shared lead for a
			// steeper rim.
			kf := kFinDegPerMM()
			rimDeg := math.Atan(360/kf/(math.Pi*knobD)) * 180 / math.Pi
			outerDeg := math.Atan(lead/(2*math.Pi*fingerROut)) * 180 / math.Pi
			t.Logf("fins: %d on lead %.0f (fingers %.0f), %.1f° at the rim (a finger's outer surface is %.1f°); layer step at the rim %.2f mm (fingers' own %.2f)",
				finCount, 360/kf, lead, rimDeg, outerDeg, knobD/2*kf*math.Pi/180*0.2, fingerROut*kDegPerMM*math.Pi/180*0.2)
			if finLead == lead && math.Abs(kf-kDegPerMM) > 1e-9 {
				t.Errorf("fins on %.3f°/mm, the fingers are on %.3f", kf, kDegPerMM)
			}
			// measured, not assumed: the crest's azimuth against height
			crest := func(z float64) float64 {
				lo, hi := -kf*z, -kf*z+360.0/float64(finCount)
				for j := 0; j < 40; j++ {
					m := (lo + hi) / 2
					if key.Evaluate(pt(knobD/2-0.5, m, z)) < 0 {
						lo = m
					} else {
						hi = m
					}
				}
				return lo
			}
			if got := (crest(-3) - crest(-8)) / 5; math.Abs(got+kf) > 0.05 {
				t.Errorf("fins twist %.3f°/mm, want %.3f", got, -kf)
			}
			// in phase with the fingers where they meet, at the key's top face
			for _, r := range []float64{8, hubD/2 + 1, 20} {
				if key.Evaluate(pt(r, 0, -0.5)) > 0 {
					t.Errorf("key: fin and finger not in phase at the top face (r %.0f)", r)
				}
			}
			// and back on pitch at the far seat
			pitch := 360.0 / float64(finCount)
			if d := math.Mod((kDegPerMM-kf)*nutTravel(), pitch); math.Min(d, pitch-d) > 0.05 {
				t.Errorf("fins off by %.2f° at the top seat (pitch %.0f°)", math.Min(d, pitch-d), pitch)
			}
			// One helix, three wheels: with the nut seated at either end, a fin's
			// edge crosses the seat plane without a step, measured on the
			// assembly, the nut at travel dz being its own frame turned by −k·dz
			// and lifted by dz, as in the sweep (user: "make sure the wheel
			// helixes line up exactly ... the thing should just look like one
			// big helix with a skinny middle part").
			inNut := func(p v3sdf.Vec, dz float64) float64 {
				rad := -kDegPerMM * dz * math.Pi / 180
				x := p.X*math.Cos(-rad) - p.Y*math.Sin(-rad)
				y := p.X*math.Sin(-rad) + p.Y*math.Cos(-rad)
				return nut.Evaluate(v3sdf.Vec{X: x, Y: y, Z: p.Z - dz})
			}
			edge := func(ev func(v3sdf.Vec) float64, z float64) float64 { // a fin's edge, degrees past its centre
				c := -kDegPerMM * z
				if ev(pt(20, c, z)) > 0 {
					return math.NaN()
				}
				lo, hi := 0.0, 180.0/float64(finCount)
				for j := 0; j < 40; j++ {
					m := (lo + hi) / 2
					if ev(pt(20, c+m, z)) < 0 {
						lo = m
					} else {
						hi = m
					}
				}
				return lo
			}
			top := nutTravel() + nutKnobT
			for _, seat := range []struct {
				name         string
				z, dz        float64
				below, above func(v3sdf.Vec) float64
			}{
				{"key/nut, nut seated on the key", 0, 0,
					key.Evaluate, func(p v3sdf.Vec) float64 { return inNut(p, 0) }},
				{"nut/cap, nut seated against the cap", top, nutTravel(),
					func(p v3sdf.Vec) float64 { return inNut(p, nutTravel()) }, cap.Evaluate},
			} {
				b, a := edge(seat.below, seat.z-3), edge(seat.above, seat.z+3+2*nubH)
				t.Logf("seat %s (z %.0f): fin edge %.2f° below, %.2f° above", seat.name, seat.z, b, a)
				if math.IsNaN(b) || math.IsNaN(a) || math.Abs(b-a) > 0.15 {
					t.Errorf("seat %s: fin edges %.2f° / %.2f° across the seat plane", seat.name, b, a)
				}
			}
			// and the cap's fins against the fingers entering it
			for _, z := range []float64{fingerTop() + 1, fingerTop() + 3} {
				zf := math.Min(z, fingerTop()-5) // with the snap the fingers stop at the cap's face, and their last 4 mm hold the sockets
				if cap.Evaluate(pt(20, -kDegPerMM*z, z)) > 0 || fidgetKey().Evaluate(pt(8, -kDegPerMM*zf, zf)) > 0 {
					t.Errorf("cap fin and finger not on one helix at z %.0f", z)
				}
			}
			// the hub walls the slots over the whole thickness, the disc only
			// walled them over its own 4 mm
			slotHalf := fingerArcDeg/2 + math.Asin((bladeRound+slotClr)/((fingerRIn+fingerROut)/2))*180/math.Pi
			walled := 0.0
			for z := nubH + 0.05; z < nubH+nutKnobT; z += 0.1 {
				if nut.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*z+slotHalf+2, z)) < 0 {
					walled += 0.1
				}
			}
			t.Logf("nut: slot walled over %.1f mm of its %.0f", walled, nutKnobT)
			if walled < nutKnobT-2*seatRound-0.5 {
				t.Errorf("nut: slot walled over only %.1f mm of its %.0f", walled, nutKnobT)
			}
			// and the bore is open into the slots: daylight from the axis
			// straight out through a cut, with a web left between them
			for _, z := range []float64{nubH + 2, nubH + nutKnobT/2, nubH + nutKnobT - 2} {
				th := -kDegPerMM * z
				for r := nutBoreD()/2 + 0.05; r < fingerROut+slotClr-0.1; r += 0.05 {
					if nut.Evaluate(pt(r, th, z)) < 0 {
						t.Errorf("nut: bore not open into the slot at r %.2f (z %.1f)", r, z)
						break
					}
				}
				if nut.Evaluate(pt(nutBoreD()/2+0.5, th+180.0/float64(fingerCount), z)) > 0 {
					t.Errorf("nut: no web left between the slots at z %.1f", z)
				}
			}
		})
	})
}

// TestFidgetStrands: the rim is copies of the finger's own section, its
// thickness, its arc, its caps, standing the full 4 mm proud of the core,
// at the finger's look, lined up at both seats, and printable: the audit
// that flags the fins finds next to nothing here.
func TestFidgetStrands(t *testing.T) {
	withSpokes(false, func() { withRim("strand", func() { strandChecks(t) }) })
}

func strandChecks(t *testing.T) {
	{
		key, nut, cap := fidgetKey(), fidgetNut(), fidgetCap()
		ks := kStrandDegPerMM()
		pitch := 360.0 / float64(strandN)
		midR := strandMidR()
		coreR := knobD/2 - strandThick
		// the strand is the finger's bar run inward: strandW across at every radius
		for _, k := range []struct {
			name string
			s    interface{ Evaluate(v3sdf.Vec) float64 }
			zs   []float64
		}{
			{"key", key, []float64{-keyKnobT + seatRound + 0.6, -keyKnobT / 2, -seatRound - 0.6}},
			{"nut", nut, []float64{nubH + seatRound + 0.6, nubH + nutKnobT/2, nubH + nutKnobT - seatRound - 0.6}},
			{"cap", cap, []float64{fingerLen - capPocketD + seatRound + 0.6, fingerLen - capPocketD + capKnobT - seatRound - 0.6}},
		} {
			for _, z := range k.zs {
				for i := 0; i < strandN; i++ {
					th := -ks*(z-strandPhaseZ()) + pitch*float64(i)
					// walk out from inside the strand: near the faces the lens
					// core has receded and the strand's inner arc is bare; the
					// crest itself is lofted within strandLoft of a face
					nearFace := math.Abs(z-(k.zs[0]+k.zs[len(k.zs)-1])/2) > (k.zs[len(k.zs)-1]-k.zs[0])/2-strandLoft-0.5
					if got := edgeR(k.s, th+0.3, z, coreR+1, 30); !nearFace && math.Abs(got-knobD/2) > 0.1 {
						t.Errorf("%s: strand crest at %.2f, wants %.2f (z %.1f)", k.name, got, knobD/2, z)
					}
					// the core between strands: the full band at mid-height,
					// receded on the lens slopes near either face
					core := edgeR(k.s, th+pitch/2, z, 15, 30)
					mid := k.zs[1]
					if k.name == "cap" {
						mid = (k.zs[0] + k.zs[1]) / 2
					}
					if math.Abs(z-mid) < 0.5 {
						// the band is 4 mm with 2 mm blends on both edges, and the
						// bed extension shifts its centre half a mm, so the probe
						// lands on the blend's shoulder: allow a quarter mm
						if math.Abs(core-(coreR+strandSink)) > 0.25 {
							t.Errorf("%s: core at %.2f between strands at mid-height, wants %.2f", k.name, core, coreR+strandSink)
						}
					} else if faceBand > 0 && core > coreR+strandSink-0.5 {
						// the slope starts where the bars close, so how far it has
						// receded 2.6 mm off a face depends on the strand count:
						// ask only that it has
						t.Errorf("%s: core at %.2f between strands near a face, the lens has not receded (z %.1f)", k.name, core, z)
					}
					// the section is the finger's: as wide across as the finger
					// is, at heights clear of the loft that dips its top
					if math.Abs(z-(k.zs[0]+k.zs[len(k.zs)-1])/2) > (k.zs[len(k.zs)-1]-k.zs[0])/2-strandLoft-0.5 {
						continue
					}
					lo, hi := 0.0, pitch/2
					for j := 0; j < 40; j++ {
						m := (lo + hi) / 2
						if k.s.Evaluate(pt(midR, th+m, z)) < 0 {
							lo = m
						} else {
							hi = m
						}
					}
					if w := 2 * midR * math.Sin(lo*math.Pi/180); math.Abs(w-strandW) > 0.2 {
						t.Errorf("%s: strand %.2f mm across at its mid radius, the strand bar is %.2f (z %.1f)", k.name, w, strandW, z)
					}
				}
			}
		}
		// the look: the finger's outer-surface angle at the rim, within the snap
		rimDeg := math.Atan(360/ks/(math.Pi*knobD)) * 180 / math.Pi
		outerDeg := math.Atan(lead/(2*math.Pi*fingerROut)) * 180 / math.Pi
		t.Logf("strands: %d of the finger's section on lead %.1f, %.1f° at the rim (a finger's outer surface is %.1f°); layer step at the rim %.2f mm (fingers' own %.2f)",
			strandN, 360/ks, rimDeg, outerDeg, knobD/2*ks*math.Pi/180*0.2, fingerROut*kDegPerMM*math.Pi/180*0.2)
		// the solved frame trades a little angle for the end-for-end
		// symmetries (35.6° against 32.5° with the 14 mm nut)
		if math.Abs(rimDeg-outerDeg) > 5 { // 35.6° against 31.2° at 5 mm fingers; the eye accepted 29.7° to 35.6°
			t.Errorf("strands lie %.1f° at the rim, a finger's outer surface is %.1f°", rimDeg, outerDeg)
		}
		// lined up at both seats: the nut's turn over its travel vs the
		// strands' own advance differ by whole pitches
		if d := math.Mod((kDegPerMM-ks)*nutTravel(), pitch); math.Min(d, pitch-d) > 0.05 {
			t.Errorf("strands off by %.2f° at the top seat (pitch %.0f°)", math.Min(d, pitch-d), pitch)
		}
		// lined up in the flesh, not just in the formula: seat the nut at
		// each end (its own frame turned by −k·dz and lifted by dz) and
		// bisect a strand's edge 3 mm either side of the seat plane, the
		// loft and chamfer have dipped the strands below the plane itself
		// out here, at a radius clear of the core band and the rim
		// chamfer. The edge is read as an offset from the strand's own
		// law, −k·z, so the two heights compare directly.
		inNut := func(p v3sdf.Vec, dz float64) float64 {
			rad := -kDegPerMM * dz * math.Pi / 180
			x := p.X*math.Cos(-rad) - p.Y*math.Sin(-rad)
			y := p.X*math.Sin(-rad) + p.Y*math.Cos(-rad)
			return nut.Evaluate(v3sdf.Vec{X: x, Y: y, Z: p.Z - dz})
		}
		edge := func(ev func(v3sdf.Vec) float64, z float64) float64 {
			c := -ks * (z - strandPhaseZ())
			if ev(pt(22.5, c, z)) > 0 {
				return math.NaN()
			}
			lo, hi := 0.0, pitch/2
			for j := 0; j < 40; j++ {
				m := (lo + hi) / 2
				if ev(pt(22.5, c+m, z)) < 0 {
					lo = m
				} else {
					hi = m
				}
			}
			return lo
		}
		for _, seat := range []struct {
			name         string
			z, dz        float64
			below, above func(v3sdf.Vec) float64
		}{
			{"key/nut", 0, 0, key.Evaluate, func(p v3sdf.Vec) float64 { return inNut(p, 0) }},
			{"nut/cap", nutTravel() + nutKnobT, nutTravel(), func(p v3sdf.Vec) float64 { return inNut(p, nutTravel()) }, cap.Evaluate},
		} {
			b, a := edge(seat.below, seat.z-3), edge(seat.above, seat.z+3)
			t.Logf("seat %s (z %.0f): strand edge %.2f° off its law 3 mm below the plane, %.2f° 3 mm above", seat.name, seat.z, b, a)
			if math.IsNaN(b) || math.IsNaN(a) || math.Abs(b-a) > 0.15 {
				t.Errorf("seat %s: strand edges %.2f° / %.2f° across the seat plane", seat.name, b, a)
			}
		}
		// the nut is the same face up and down: the strand crest steps in by
		// the same chamfer at the same height off either face
		for _, d := range []float64{0.3, 1.0, 1.7} {
			zb, zt := nubH+d, nubH+nutKnobT-d
			b := edgeR(nut, -ks*(zb-strandPhaseZ())+0.3, zb, 20, 30)
			a := edgeR(nut, -ks*(zt-strandPhaseZ())+0.3, zt, 20, 30)
			if math.Abs(b-a) > 0.05 {
				t.Errorf("nut faces differ: crest %.2f at %.1f off the bottom, %.2f at %.1f off the top", b, d, a, d)
			}
		}
		// and its faces are flat where they should be: on the plateau, clear
		// of the slots and of the crease's blend, the face is at its plane
		// to a hundredth, a 2–3° dish there sliced into wandering terraces
		for _, p := range []struct {
			name     string
			s        interface{ Evaluate(v3sdf.Vec) float64 }
			top, bot float64
		}{{"key", key, 0, -keyKnobT}, {"nut", nut, nubH + nutKnobT, nubH}, {"cap", cap, fingerLen - capPocketD + capKnobT, fingerLen - capPocketD}} {
			for _, r := range []float64{11.5, 13, 14.5, 16} {
				for _, az := range []float64{20, 140, 260} { // between the slots and pockets
					for _, face := range []struct {
						name string
						z    float64
						dir  float64
					}{{"top", p.top, -1}, {"bottom", p.bot, 1}} {
						in, out := p.s.Evaluate(pt(r, az, face.z+face.dir*0.02)), p.s.Evaluate(pt(r, az, face.z-face.dir*0.02))
						if in > 0 || out < 0 {
							t.Errorf("%s: %s face not at its plane at r %.1f, az %.0f° (%.3f in, %.3f out)", p.name, face.name, r, az, in, out)
						}
					}
				}
			}
		}
		// and it sits on the bed: the footprint 0.1 mm up must be nearly all
		// of the footprint 0.6 mm up, the first layer, not the third
		for _, p := range []struct {
			name string
			s    *solid.Solid
		}{{"key, knob down", key}, {"nut, flat", nut}, {"cap, pockets up", cap.RotateX(180)}} {
			zLo := p.s.BoundingBox().Min.Z
			count := func(z float64) (n int) {
				for x := -knobD / 2; x <= knobD/2; x += 0.5 {
					for y := -knobD / 2; y <= knobD/2; y += 0.5 {
						if p.s.Evaluate(v3sdf.Vec{X: x, Y: y, Z: zLo + z}) < 0 {
							n++
						}
					}
				}
				return
			}
			first, third := count(0.1), count(0.6)
			t.Logf("%s: bed contact %d of %d samples (%.0f%%) at 0.1 mm up vs 0.6 mm up", p.name, first, third, 100*float64(first)/float64(third))
			if float64(first) < 0.9*float64(third) {
				t.Errorf("%s: only %.0f%% of the footprint touches the bed", p.name, 100*float64(first)/float64(third))
			}
		}
		// the nut goes on either way up: flipped end for end (and turned to
		// put its slots back on the fingers) it runs the fingers and its
		// knurl is still on the law at the bottom seat
		zc := nubH + nutKnobT/2
		flippedNut := nut.RotateX(180).Translate(v3.XYZ(0, 0, 2*zc)).RotateZ(-2 * kDegPerMM * zc)
		touches := 0
		for _, p := range fingerSurface(helixOf(0, -capPocketD, fingerLen), nubH+0.5, nubH+nutKnobT-0.5) {
			if flippedNut.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}) < -0.001 {
				touches++
			}
		}
		if touches > 0 {
			t.Errorf("the nut flipped end for end touches the fingers on %d samples", touches)
		}
		fb, fa := edge(key.Evaluate, -3), edge(flippedNut.Evaluate, nubH+3)
		t.Logf("nut flipped end for end, seated on the key: strand edge %.2f° off its law below the seat, %.2f° above", fb, fa)
		if math.IsNaN(fb) || math.IsNaN(fa) || math.Abs(fb-fa) > 0.15 {
			t.Errorf("nut flipped: strand edges %.2f° / %.2f° across the bottom seat", fb, fa)
		}
		// and it prints: unsupported area past 60° from vertical, each part
		// in its print frame, against the fingers alone
		o := validate.OverhangOptions{MaxDeg: 60}
		base := validate.Overhangs(helixOf(0, 0, fingerLen), 5, o)
		for _, p := range []struct {
			name string
			s    *solid.Solid
		}{{"key, knob down", key}, {"nut, flat", nut}, {"cap, pockets up", cap.RotateX(180)}} {
			r := validate.Overhangs(p.s, 5, o)
			t.Logf("%s: %s", p.name, r.String())
			if r.Area > 40 {
				t.Errorf("%s: %.0f mm² unsupported past 60° (the fingers alone: %.1f)", p.name, r.Area, base.Area)
			}
		}
	}
}

// TestFidgetStandalone: the standalone set is the same nut and the same
// cap twice, on a helix a pocket longer at the bottom. The cap turned end
// for end has to seat on the fingers' bottom pocket AND keep its knurl on
// the strands' law, so the nut lines up with it at the bottom seat; the
// helix stands on the bed as three springs.
func TestFidgetStandalone(t *testing.T) {
	withSpokes(false, func() { withRim("strand", func() { standaloneChecks(t) }) })
}

func standaloneChecks(t *testing.T) {
	{
		helix := fidgetHelix()
		nut := fidgetNut()
		ks := kStrandDegPerMM()
		pitch := 360.0 / float64(strandN)
		// the bottom cap: the top cap flipped about the origin and moved so
		// its pocket face is at z 0 (the nut's bottom seat), then turned so
		// its pockets sit on the fingers' phase
		z0 := fingerTop()
		flipped := fidgetCap().RotateX(180).Translate(v3.XYZ(0, 0, z0))
		// the pocket centre at −capPocketD/2 came from the top cap's
		// z0 + capPocketD/2, where the finger sat at −k·that; flipped, its
		// azimuth is +k·that; the finger there is at −k·(−capPocketD/2)
		zTop := z0 + capPocketD/2
		turn := kDegPerMM*capPocketD/2 - kDegPerMM*zTop
		bottom := flipped.RotateZ(turn)
		// (a) it takes the fingers' bottom end: with pockets their surface
		// reads air in it and it is solid below the floors; with the snap
		// its pegs sit in the bottom sockets
		{
			fingers := helixOf(0, -capPocketD, fingerLen)
			inside := 0
			for _, p := range fingerSurface(fingers, -capPocketD+1, -1) {
				if bottom.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}) < -0.001 {
					inside++
				}
			}
			if inside > 0 {
				t.Errorf("bottom cap (the cap flipped) has material on %d finger-surface samples", inside)
			}
			if bottom.Evaluate(pt((fingerRIn+fingerROut)/2, -kDegPerMM*(-capPocketD-1)+30, -capPocketD-1)) > 0 {
				t.Errorf("bottom cap not solid below its pocket floors")
			}
			if join == "snap" {
				// the helix as it sits in the key frame: standing on the bed it
				// is capPocketD higher
				snapChecks(t, "bottom cap (the cap flipped) on the helix", bottom, helix.Translate(v3.XYZ(0, 0, -capPocketD)), 0, -capPocketD, -1)
			}
		}
		// (b) its knurl is on the law: the nut seated on it at z 0 runs
		// straight across the seat plane
		edge := func(ev func(v3sdf.Vec) float64, z float64) float64 {
			c := -ks * (z - strandPhaseZ())
			if ev(pt(22.5, c, z)) > 0 {
				return math.NaN()
			}
			lo, hi := 0.0, pitch/2
			for j := 0; j < 40; j++ {
				m := (lo + hi) / 2
				if ev(pt(22.5, c+m, z)) < 0 {
					lo = m
				} else {
					hi = m
				}
			}
			return lo
		}
		b, a := edge(bottom.Evaluate, -3), edge(nut.Evaluate, 3)
		t.Logf("standalone bottom seat (z 0): strand edge %.2f° off its law 3 mm below, %.2f° 3 mm above (the cap flipped, turned %.1f°)", b, a, turn)
		if math.IsNaN(b) || math.IsNaN(a) || math.Abs(b-a) > 0.15 {
			t.Errorf("standalone bottom seat: strand edges %.2f° / %.2f° across the plane", b, a)
		}
		// (c) the helix prints standing: three bodies' worth of flat feet on
		// the bed, and nothing past 60° that the fingers do not already have
		zLo := helix.BoundingBox().Min.Z
		count := func(z float64) (n int) {
			for x := -fingerROut; x <= fingerROut; x += 0.25 {
				for y := -fingerROut; y <= fingerROut; y += 0.25 {
					if helix.Evaluate(v3sdf.Vec{X: x, Y: y, Z: zLo + z}) < 0 {
						n++
					}
				}
			}
			return
		}
		// 0.1 against 0.3 mm up: both inside the tip chamfer's first step, so
		// this reads flatness, not the chamfer
		first, third := count(0.1), count(0.3)
		t.Logf("helix: bed contact %d of %d samples (%.0f%%) at 0.1 mm up vs 0.3 mm up; %.0f mm tall", first, third, 100*float64(first)/float64(third), helix.BoundingBox().Max.Z-zLo)
		if float64(first) < 0.95*float64(third) {
			t.Errorf("helix: only %.0f%% of its feet touch the bed", 100*float64(first)/float64(third))
		}
		r := validate.Overhangs(helix, 5, validate.OverhangOptions{MaxDeg: 60})
		t.Logf("helix standing: %s", r.String())
		if r.Area > 25 { // the sockets' bead grooves are 3 mm internal bridges, a few mm² each
			t.Errorf("helix: %.1f mm² unsupported past 60°", r.Area)
		}
	}
}

// TestFidgetDouble: the two-finger version passes everything the triple
// does, nut sweep and fit, cap fit, seats, the nut and the cap turned
// end for end, bed contact, overhangs, the standalone helix, with its
// own solved frame and its own strand count.
func TestFidgetDouble(t *testing.T) {
	oldN, oldS, oldF := fingerCount, strandN, finCount
	defer func() { fingerCount, strandN, finCount = oldN, oldS, oldF; deriveFrame() }()
	fingerCount = 2
	strandN, finCount = strandsForFingers(), 2
	deriveFrame()
	travel, ks := solveFrame()
	t.Logf("double helix: %d strands, fingers %.2f, travel %.2f, lead %.1f (%.1f° at the rim)", strandN, fingerLen, travel, 360/ks, math.Atan(360/ks/(math.Pi*knobD))*180/math.Pi)
	withRim("strand", func() {
		fidgetChecks(t)
		withSpokes(false, func() {
			strandChecks(t)
			standaloneChecks(t)
		})
	})
}

// TestFidgetFinger: the single finger is one body of the standalone helix
// in either version, so a stock of fingers serves both.
func TestFidgetFinger(t *testing.T) {
	finger := fidgetFinger()
	for _, fc := range []int{3, 2} {
		oldN, oldS := fingerCount, strandN
		fingerCount = fc
		strandN = strandsForFingers()
		deriveFrame()
		helix := fidgetHelix()
		off := 0
		for _, p := range fingerSurface(finger, 1, finger.BoundingBox().Max.Z-1) {
			if d := helix.Evaluate(v3sdf.Vec{X: p[0], Y: p[1], Z: p[2]}); math.Abs(d) > 0.01 {
				off++
			}
		}
		if off > 0 {
			t.Errorf("%d fingers: the single finger's surface is off the helix at %d samples", fc, off)
		}
		fingerCount, strandN = oldN, oldS
		deriveFrame()
	}
	t.Logf("finger: %.2f mm, one body, the same in the double and the triple", finger.BoundingBox().Max.Z-finger.BoundingBox().Min.Z)
}

// lensPt is a point about the ridge lens's centre (rho, deg in the
// finger's frame) at height z, carried to finger i's place on the helix.
func lensPt(rho, deg, z float64, i int) v3sdf.Vec {
	a := deg * math.Pi / 180
	x, y := lensC()+rho*math.Cos(a), rho*math.Sin(a)
	th := (-kDegPerMM*z + 360*float64(i)/float64(fingerCount)) * math.Pi / 180
	return v3sdf.Vec{X: x*math.Cos(th) - y*math.Sin(th), Y: x*math.Sin(th) + y*math.Cos(th), Z: z}
}

// tabAngles is the tab's half-angle and a side slot's angle about the
// lens centre, as tabProf draws them.
func tabAngles() (half, side float64) {
	rChan := lensR() + chanClr
	return math.Asin(tabW/2/rChan) * 180 / math.Pi, tabSlot / (rChan + tabT) * 180 / math.Pi
}

// withJoin runs fn with the caps' joint switched.
func withJoin(name string, fn func()) {
	old := join
	join = name
	defer func() { join = old }()
	fn()
}

// snapChecks: a cap seated on a fingered part, its face at zFace and the
// finger ends at zEnd (the pockets running from face to end in direction
// dir): every finger carries its ridge, the ridge sits in the cap's
// channel with chanClr over it, the lip on the tab stands lipSnap into
// the ridge's path and clear of the finger's arc, the tab is cut free
// and the cap is solid past the slots, the nubs survived, the pocket
// mouth is wider than the finger and the finger tip is stepped.
func snapChecks(t *testing.T, name string, cap, part *solid.Solid, zFace, zEnd, dir float64) {
	t.Helper()
	var bad []string
	for i := 0; i < fingerCount; i++ {
		off := 360 * float64(i) / float64(fingerCount)
		at := func(r, z, da float64) v3sdf.Vec { return pt(r, -kDegPerMM*z+off+da, z) }
		// the ridge, mid-length, on the centre ray: solid to its top in the
		// finger, air just over it; gone a millimetre past its far end
		zr := zEnd - dir*(ridgeFrom+ridgeTo)/2
		if part.Evaluate(at(fingerROut+ridgeH-0.05, zr, 0)) > 0 || part.Evaluate(at(fingerROut+ridgeH+0.05, zr, 0)) < 0 {
			bad = append(bad, "ridge")
		}
		if part.Evaluate(at(fingerROut+0.15, zEnd-dir*(ridgeTo+1), 0)) < 0 {
			bad = append(bad, "ridge too long")
		}
		// the channel: air over the ridge top by chanClr, floor beyond
		if cap.Evaluate(at(fingerROut+ridgeH+chanClr-0.03, zr, 0)) < 0 || cap.Evaluate(at(chanFloor()+0.1, zr, 0)) > 0 {
			bad = append(bad, "channel")
		}
		// the lip: crest lipSnap into the ridge's swept radius, not into
		// the finger's arc
		zl := zFace + dir*lipZ
		if cap.Evaluate(at(fingerROut+ridgeH-lipSnap+0.05, zl, 0)) > 0 || cap.Evaluate(at(fingerROut+ridgeH-lipSnap-0.05, zl, 0)) < 0 {
			bad = append(bad, "lip")
		}
		if cap.Evaluate(at(fingerROut+capClr+0.01, zl, 0)) < 0 {
			bad = append(bad, "lip into the finger")
		}
		// the tab: solid, slot behind it and beside it (about the lens
		// centre, where tabProf draws them), solid past the foot
		zt := zFace + dir*tabH/2
		half, side := tabAngles()
		rMid := lensR() + chanClr + tabT/2
		if cap.Evaluate(at(chanFloor()+tabT/2, zt, 0)) > 0 || cap.Evaluate(at(chanFloor()+tabT+tabSlot/2, zt, 0)) < 0 ||
			cap.Evaluate(lensPt(rMid, half+side/2, zt, i)) < 0 || cap.Evaluate(lensPt(rMid, -(half+side/2), zt, i)) < 0 ||
			cap.Evaluate(lensPt(rMid, half-side/2, zt, i)) > 0 {
			bad = append(bad, "tab")
		}
		if cap.Evaluate(at(chanFloor()+tabT+tabSlot/2, zFace+dir*(tabH+0.5), 0)) > 0 {
			bad = append(bad, "cap hollow past the tab's foot")
		}
		// the mouth flares: 0.1 in from the face, 20° off the centre (clear
		// of the channel), a point 0.3 outside the pocket wall is air; at
		// mouthR + 0.2 in, the wall is back at capClr
		if cap.Evaluate(at(fingerROut+capClr+0.3, zFace+dir*0.1, 20)) < 0 || cap.Evaluate(at(fingerROut+capClr+0.1, zFace+dir*(mouthR+0.2), 20)) > 0 {
			bad = append(bad, "mouth without flare")
		}
		// the tip's two steps, on the finger's centre ray where the outer
		// arc is at fingerROut: 1.0 from the end the arc is whole, 0.6 from
		// the end it is in by tipCut/2, 0.2 from the end by tipCut; just
		// inside each step is solid, just outside is air
		for _, c := range []struct{ back, shrink float64 }{{1.0, 0}, {0.6, tipCut / 2}, {0.2, tipCut}} {
			z := zEnd - dir*c.back
			if part.Evaluate(at(fingerROut-c.shrink-0.06, z, 0)) > 0 || (c.shrink > 0 && part.Evaluate(at(fingerROut-c.shrink+0.06, z, 0)) < 0) {
				bad = append(bad, "tip step")
			}
		}
	}
	if len(bad) > 0 {
		t.Errorf("%s: %s", name, strings.Join(bad, ", "))
	}
}

// TestFidgetPocket: the twist-on caps still work with the snap as default.
func TestFidgetPocket(t *testing.T) {
	withJoin("pocket", func() {
		withRim("strand", func() {
			fidgetChecks(t)
			standaloneChecks(t)
		})
	})
}

// withTabH runs fn with the tab's root depth switched.
func withTabH(h float64, fn func()) {
	old := tabH
	tabH = h
	defer func() { tabH = old }()
	fn()
}

// TestFidgetTabSpring: what the 2026-12-21 review of the joint found
// wrong, as requirements. The tab is a cantilever from tabH, so it has to
// be free of the body all the way there: air under it below the pocket
// floor (the channel used to stop at the floor, which rooted every tab at
// 6.3 whatever -tabh said), and solid again past tabH. The slot behind
// it is air everywhere (the lip's body used to poke through a 1.6 tab
// and bridge the slot at one corner). And the lip holds the seated ridge:
// with the tip on the floor or at its seat nothing overlaps, and backed
// out seatPlay from the seat the ridge is already in the lip.
func TestFidgetTabSpring(t *testing.T) {
	const seatPlay = 0.1
	for _, h := range []float64{10, 8.5} {
		withTabH(h, func() {
			block := couponJointBlock(lipSnap, 0)
			half, side := tabAngles()
			rChan := lensR() + chanClr
			floor := capPocketD + pocketRelief
			// under the tab, from the pocket floor to the root
			tied := 0
			for z := floor - 0.1; z < h-0.25; z += 0.1 {
				for deg := -half; deg <= half+0.01; deg += half / 4 {
					if block.Evaluate(lensPt(rChan-0.2, deg, z, 0)) < 0 {
						tied++
					}
				}
			}
			if tied > 0 {
				t.Errorf("tab to %.1f: tied to the body under it at %d points below the pocket floor (%.1f)", h, tied, floor)
			}
			if block.Evaluate(lensPt(rChan-0.2, 0, h+0.4, 0)) > 0 || block.Evaluate(lensPt(rChan+tabT+tabSlot/2, 0, h+0.4, 0)) > 0 {
				t.Errorf("tab to %.1f: block hollow past the tab's root", h)
			}
			// the slot behind the tab
			webbed, first := 0, ""
			for z := 0.3; z < h-0.25; z += 0.05 {
				for deg := -(half + side) * 0.93; deg <= (half+side)*0.93+0.01; deg += (half + side) * 0.93 / 15 { // inside the slot's own edges
					for rho := rChan + tabT + 0.05; rho < rChan+tabT+tabSlot-0.04; rho += 0.1 {
						if block.Evaluate(lensPt(rho, deg, z, 0)) < 0 {
							if webbed == 0 {
								first = fmt.Sprintf("depth %.2f, %.0f° round the lens, %.2f behind the tab", z, deg, rho-rChan-tabT)
							}
							webbed++
						}
					}
				}
			}
			if webbed > 0 {
				t.Errorf("tab to %.1f: %d solid points in the slot behind the tab, the first at %s", h, webbed, first)
			}
		})
	}
	// the seated ridge against the lip
	block, seg := couponJointBlock(lipSnap, 0), couponJointSegment()
	overlap := func(tipD float64) (n int) { // points in both, the tip tipD deep in the pocket
		for d := 1.0; d < 5; d += 0.05 {
			for off := -12.0; off <= 12; off += 0.5 {
				for r := fingerROut + 0.1; r < chanFloor(); r += 0.05 {
					p := pt(r, -kDegPerMM*d+off, d)
					q := pt(r, -kDegPerMM*d+off-kDegPerMM*(couponJointL-tipD), d+couponJointL-tipD)
					if block.Evaluate(p) < 0 && seg.Evaluate(q) < 0 {
						n++
					}
				}
			}
		}
		return
	}
	onFloor, seated, backed := overlap(capPocketD+pocketRelief), overlap(capPocketD), overlap(capPocketD-seatPlay)
	if onFloor > 0 || seated > 0 {
		t.Errorf("seated ridge: overlaps the lip at %d points on the floor, %d at its seat; it cannot latch", onFloor, seated)
	}
	if backed == 0 {
		t.Errorf("seated ridge: backed out %.2f from its seat it has not met the lip", seatPlay)
	}
	if pocketRelief > 0.2+1e-9 {
		t.Errorf("pocket relief %.2f: the tip can run more than a layer past its seat", pocketRelief)
	}
	t.Logf("ridge against the lip: %d points on the floor, %d seated, %d backed out %.2f; free travel in depth at most %.2f", onFloor, seated, backed, seatPlay, pocketRelief+seatPlay)
}
