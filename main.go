// Helix fidget toy (2026-09-19). The extract tool's key screwing through
// its nut turned out to be "extremely satisfying", so this is that motion
// with nothing else attached: a knob carrying three helical fingers, a
// second knob threaded onto them that runs up and down as it turns, and an
// end cap glued onto the finger tips so the two can never be separated.
//
// Frame: z up along the helix axis. The KEY's knob sits under z = 0 with
// its top face at z = 0; the fingers rise from inside it to z = fingerLen.
// The NUT travels between the key's knob and the cap. The CAP's underside
// is at fingerLen − capPocketDepth; its pockets take the last
// capPocketDepth of the fingers (a press fit + glue: it screws on like a
// short, tight nut and never comes off).
//
// Fingers: three annular-sector pills (fingerRIn..fingerROut, fingerArcDeg
// of arc, round caps) swept on a constant-lead helix, the same law the
// extract tool's fingers follow, thicker and wider for strength. All
// helical solids share helixOf, so the fingers, the nut's slots and the
// cap's pockets are the same helix at every height.
//
// Run from the repo root (STLs land here, gitignored):
//
//	go run . -res 17                # key, nut, cap
//	go run . -res 16 -only cap      # one part at another resolution
//	go run . -coupons               # the fit coupons too
//
// The mesher occasionally leaves a single doubled edge at one resolution;
// check with trimesh (make check) and bump -res by one for that part.
//
// Prints (PLA is fine): key knob-down, fingers up; nut flat; cap flat,
// pockets up. Assemble: nut onto the fingers from the tip end, then twist
// the cap on with glue in its pockets.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/snowbldr/fluent-sdfx/shape"
	"github.com/snowbldr/fluent-sdfx/solid"
	v2 "github.com/snowbldr/fluent-sdfx/vec/v2"
	v3 "github.com/snowbldr/fluent-sdfx/vec/v3"
	"github.com/snowbldr/sdfx/sdf"
	v2sdf "github.com/snowbldr/sdfx/vec/v2"
	v3sdf "github.com/snowbldr/sdfx/vec/v3"
)

const (
	// Helix.
	fingerMidR   = 8.0  // the pill's mid radius; fingerRIn and fingerROut sit fingerThick/2 either side
	fingerArcDeg = 60.0 // sector arc between the cap centres
	lead         = 40.0 // mm of rise per turn (helix angle 38.5° at the pill's mid radius)
	fingerBury   = 1.5  // into the key's knob

	// Knobs.
	knobD    = 52.0 // was 40; +30% (user, after the coupons)
	keyKnobT = 12.0
	nutKnobT = 14.0 // was 18 for a while (2026-09-22); too thick in the hand, and the extra inertia killed the flick
	capKnobT = 12.0 // = keyKnobT: the two end wheels match (user, first full print)
	// Rim flutes. knurlN V-grooves cut straight in at the rim: two flat
	// flanks that converge on the axis and meet at a point, floored at
	// knurlRoot. A groove that points at the centre can be cut as deep as
	// the part allows without its neighbours running into each other ,
	// which is what the old constant-width pills could not do (user, on
	// the half-round rim: "cut the knurls deeper and straight in ... the
	// knurls meet at a point, since so many helixes moved together will
	// eventually overlap"). Tooth crest and groove mouth each take half
	// the pitch, so the rim still reads as the fingers' own rhythm.
	knurlN       = 8
	knurlCrestR  = 0.8 // round on the tooth's crest edges
	knurlValleyR = 1.0 // round in the V, so the groove floor is not a knife edge
	// The nut's centre hole, opened until the slots break into it: look
	// down the bore and the three helical cuts are open to it, so daylight
	// runs right through the helix as the nut spins (user: "cut the center
	// pin just big enough so that the helix cuts are open on the inside
	// ... that'll create a really cool color effect as it spins"). The
	// slots reach in to fingerRIn − slotClr = 5.67, so half a mm past that
	// opens each one along its whole inner arc, leaving three webs.
	nutBoreOpen = 0.5
	capPocketD  = 6.0 // cap pocket depth = finger length inside the cap
)

// The two dials the -flute and -round flags move (user, on the depth
// ladder: "deeper seems better, but we should leave this tunable in case
// I don't like it"). fluteDepth is how far the V is cut below the Ø52
// crest; knurlRoot, the floor it lands on, is what the geometry uses.
// The nut binds the depth: its slots reach fingerROut + slotClr = 10.33,
// and the end round eats about another mm of the floor near the faces,
// so the wall left over is roughly knurlRoot − 11.3.
// slotClr is the nut's slot clearance around the fingers, normal to the
// surface. Measured, not guessed: the coupon ladder of 2026-09-20 in
// plain PLA had 0.20 bound and 0.30 free up with use, so 0.33 for a
// fidget. It is a var so -slot can carry a number measured in another
// filament or at 100 % infill, print `-only coupon_nuts` there first,
// the ladder sits at slot − 0.05 / slot / slot + 0.05.
var slotClr = 0.33

// capClr is the cap pockets' clearance around the finger tips: 0.05 was a
// press fit plus glue. For a kit people assemble at a table (user: "people
// can just assemble their own fidget right there in person") the cap has
// to hold on its own and come off with a deliberate twist; the pockets
// are helical, so a cap cannot be pulled straight off, only unscrewed
// against friction on capPocketD of three pockets, and a slightly tighter
// fit should do it. Measure it: -only coupon_cap prints a ladder at
// cap − 0.05 / cap / cap + 0.05 (negative is interference), -cap sets it.
var capClr = 0.05

// nutBoreD follows the slots: half a mm past their inner arc (Ø12.34 at
// slotClr 0.33).
func nutBoreD() float64 { return 2 * (fingerRIn - slotClr + nutBoreOpen) }

var (
	fluteDepth = 12.0 // 12 mm deep, floor Ø28 (user, from the 5/8/12 ladder); was 2
	knurlRoot  = knobD/2 - fluteDepth
	// Every face of every wheel gets the same finish: the flat cut, the 45°
	// chamfer on the strand tips, and this round (user: "the caps/key end
	// have the same finish as both sides of the nut ... consistent"). It
	// used to be 2 mm on the assembly's two outer faces, which eroded every
	// strand's outline by 2 mm a side right where it had to meet its
	// finger; half a millimetre kills the razor where a flank meets a face
	// at the rim and is invisible in the width. -round.
	seatRound = 0.5

	// The rim, -rim. "strand" is a knurl made of the helix itself: copies
	// of a finger's own section, full size, standing the full 4 mm proud
	// of a core, spaced round the rim the way the fingers are spaced, at
	// the fingers' look. "blade" is the fingers continued out to the edge
	// on their own lead, one helix, but each 0.2 mm layer steps 0.82 mm
	// sideways at the rim, so every wheel needs supports under its fins
	// (user: "each layer is a ray out from the center, so the gap grows as
	// it gets further away ... New idea. We make the knurl out of a slice
	// of the helix itself and just repeat it around at roughly the same
	// space apart. that should print"). "flute" is the V-knurl.
	rim      = "strand"
	hubD     = 24.0        // the cylinder the fins stand on, -hub (-rim blade)
	finCount = fingerCount // how many fins around the wheel, -fins
	// The fins' lead, -finlead: the fingers' own, so a fin IS its finger
	// carried out to the rim, same section, same phase, same twist, one
	// continuous flank from the finger onto the fin. (A round on lead 120
	// made the fins a separate, slower helix; the finger visibly peeled
	// off the fin at the top face.) 0 asks instead for the lead that holds
	// a finger's outer-surface ANGLE at the rim, snapped to the seats ,
	// steeper flanks to print, but no longer the same helix.
	finLead = lead
	// The fin's section, -fin: "bar" is the finger's 12 mm carried out at
	// one width; "wedge" is the finger's own side rays carried out, finArc
	// wide, which on the fingers' lead stays as thick as the finger along
	// its helix; "pill" is the finger's own section rule (arc plus tangent
	// round caps) applied from the hub to the rim, fully round, fattest.
	finShape = "wedge"
	// The wedge's sides are the finger's own side lines: parallel to the
	// rays through the ends of its flat outer face (±fingerArcDeg/2) and
	// pushed out by the cap radius, so each side runs the way the flat
	// part runs and is tangent to the round shoulder where it is widest.
	// Rays through the axis could only do one or the other, on the flat
	// face's rays the shoulder stood 2.5 mm proud of the fin; on the
	// shoulders' tangents (±44.5°, 89°) the fin outgrew the flat face
	// (user, on the ladder: "C seems like the answer we've been missing
	// this whole time"). -finarc, -finoff.
	finArc = fingerArcDeg
	finOff = bladeRound
)

// bladeRound is the finger's own cap radius: the fin's four corners take
// the same round, so the section reads as the finger's.
// fingerThick is the fingers' radial thickness, -thick: 4 was the first
// two weeks; 5 after the 2x proved bendy in the hand (user, 2026-09-28:
// "we should probably increase the helix thickness for all versions"). A
// finger is a coil spring and its stiffness goes as thickness to the
// fourth, so 4 to 5 is 2.4 times stiffer. The clearances are offsets
// normal to the surface and carry over unchanged.
var (
	fingerThick = 5.0
	fingerRIn   = fingerMidR - fingerThick/2 // pill inner arc radius
	fingerROut  = fingerMidR + fingerThick/2 // pill outer arc radius
	bladeRound  = fingerThick / 2
	// finW is the finger measured across: the pill is the arc at its mid
	// radius grown by the cap radius, so the bar is 2·(midR·sin(arc/2) +
	// capR) wide. The fin keeps exactly that width the whole way out.
	finW = 2 * (fingerMidR*math.Sin(fingerArcDeg/2*math.Pi/180) + bladeRound)
)

// The strand rim keeps the section the fingers had at 4 mm: strandThick
// radial, strandW across. With 5 mm fingers their own section is 13 mm
// wide and ten of them close before the core of a Ø52 wheel; the rim
// stays the proven one and only the fingers change.
const strandThick = 4.0

var strandW = 2 * (fingerMidR*math.Sin(fingerArcDeg/2*math.Pi/180) + strandThick/2)

// setFingerThick sets the fingers' thickness and everything drawn from it.
func setFingerThick(t float64) {
	fingerThick = t
	fingerRIn, fingerROut, bladeRound = fingerMidR-t/2, fingerMidR+t/2, t/2
	finW = 2 * (fingerMidR*math.Sin(fingerArcDeg/2*math.Pi/180) + bladeRound)
}

// fluteMax() is the deepest cut that still leaves 2 mm of nut wall where a
// groove crosses a slot.
func fluteMax() float64 {
	deep := 0.0
	if join == "snap" {
		deep = ridgeH
	}
	if padW > 0 {
		deep += padRelief
	}
	return knobD/2 - (fingerROut + deep + slotClr + 3.0)
}

// fingerCount is how many fingers the helix has: three, or two for the
// double-helix version (user: "like a dna looking thing and we'd be able
// to see inside the helix really well"). Two costs the nut its third
// contact, so it can rock a degree or two about the line through the
// fingers. -fingers; parts export with a _2x suffix.
var fingerCount = 3

var kDegPerMM = 360.0 / lead

// The seats: a ring of small spherical nubs on the key's top face and the
// cap's underside, so the nut lands on nubN points instead of bedding
// flat on a Ø36 plateau and jamming there (user: "a ring of small
// spherical nubs would be better than a solid ring even because there
// would be very little contact and thus friction"). The nut's own faces
// are bed faces and stay flat. -nubs, -nub.
var (
	nubN   = 6
	nubH   = 0.5  // how far a nub stands proud, mm
	nubRad = 1.0  // the sphere's radius
	nubR   = 20.0 // on the wheels' solid ring (19 to 21, inside the strand band and outside the nut's spoke windows); 12 sat in the way of the cap's tab slots once the tab grew
)

// The caps' joint, -join. "snap": the twist-on cap's helical pockets with
// a ridge-and-lip detent, no glue. Near each end of a finger a short
// ridge stands ridgeH proud of the outer arc (user: "we COULD put snap
// ridges on the helix, because we can hollow out the flat part of the
// nuts so they just ride right over the ridges when installing"): the
// nut's slots carry a channel on their outer wall for it, so do the
// cap's pockets, and in the cap the channel floor near the mouth is a
// thin tab, free on three sides, carrying a spherical lip. Push and
// twist the cap on: the ridge rides under the lip, the tab springs out
// and back, and the lip sits in front of the ridge. The helix stops the
// cap pulling straight off, the lip stops it unscrewing in play, the
// pocket carries the side loads, and the ridge is the only thing proud
// of a finger, where the nut only passes on assembly. The first snap
// was a bump on the pocket floor under a dimple in the finger's end
// face; it printed with no hold at all (2026-09-24): the last
// half-millimetre of a screw-in is 1.26 mm of sideways travel per
// millimetre of depth, so the end face crosses a floor bump almost
// tangentially and a dimple wider than the bump swallows it. A detent
// on a helix has to act radially, and something has to give radially;
// the finger has capClr of room in its pocket and the cap wall is solid,
// hence the tab. The pocket mouth flares as a quarter round of mouthR
// (built in 0.2 mm steps, which is what the printer makes of a fillet
// at 0.2 mm layers; a rounded cut cannot be used, the twisted fields
// are distance-scaled for the mesher and a blend radius reaches two
// millimetres; a two-step terrace came first and looked wrong) and a
// two-step chamfer narrows the finger tip so they find each other.
// "pocket": the plain twist-on cap. -only coupon_joint prints one finger
// segment and one pocket block at -snap; coupon_snap prints the segment
// with blocks at snap − 0.1 / snap / snap + 0.1.
var (
	join    = "snap"
	lipSnap = 0.6 // the lip's interference with the ridge, -snap
	mouthR  = 0.8 // the pocket mouth's flare: a quarter round of this radius, in layer-height steps
	tipCut  = 0.5 // the finger tip's narrowing, in two steps over 0.8 mm
)

// The ridge, the channels and the tab, in a finger's own frame (its
// centre on +x). The ridge is a lens: the segment of a circle standing
// ridgeH proud of the outer arc over a chord ridgeW, blended into the
// arc with a ridgeFillet fillet (user: "a more organic, smooth cutout
// for the snap fit ridges instead of a hard edge"; the first ridge was
// a bar with 0.2 corners). It runs from ridgeFrom to ridgeTo along the
// helix back from the tip, its ends square across the path, because
// the ends are the faces the lip works against. The nut's channel is
// the same lens grown by slotClr like the rest of the slot; the cap's
// by chanClr, more than capClr so the ridge finds it, and carried on
// under the tab as a band tabSlot deep from the pocket floor to tabH:
// the tab is only a cantilever from tabH if it is free of the body all
// the way there, and the channel alone stops at the floor, which rooted
// every tab at 6.3 whatever -tabh said (found 2026-12-21). The lip is a
// sphere of lipR on the tab's face, lipSnap + chanClr proud of the
// channel's apex, lipZ in from the mouth. The tab is the arch of
// channel wall tabT thick over the lens, tabW wide at the apex, cut
// free by a slot tabSlot wide behind it and one down each side, all
// concentric with the lens so they meet the arch square (a slot that
// meets an arch at a glancing angle leaves a knife edge, which is a
// sliver in the mesh and a hair in the print), all tabH deep from the
// mouth (a cantilever from its foot: at 1 × 3 × 9 in PLA, about 3 N
// to spring it lipSnap).
const (
	ridgeW      = 4.0 // was 3; a wider channel carries a wider, stiffer tab
	ridgeH      = 1.0 // was 0.6; a 1 x 9 tab with a 0.4 lip on it had no bite (2026-10-01)
	ridgeFillet = 0.4
	ridgeFrom   = 1.0
	ridgeTo     = 3.0
	chanClr     = 0.15
	lipR        = 1.2
	tabW        = 3.9 // the channel (ridgeW + 2·chanClr) less 0.4, so the side slots open into it
	tabSlot     = 0.8
)

// tabT and tabH, -tab and -tabh: the tab's thickness and its depth from
// the mouth (its root). The spring is a cantilever from the root with
// the lip lipZ from the mouth, so the lever is tabH − lipZ: at 1 × 9 the
// first prints clicked but gave under rough play (user, 2026-10-01:
// "whether the nub is actually getting all the way under the latch, or
// if the spring is too bendy"). Thickness counts as the cube, the lever
// as the inverse cube: 1.5 thick is 3.4 times stiffer, a 6 mm root 5
// times.
var (
	tabT = 1.6
	tabH = 10.0
)

// lipZ, -lipz: the lip's crest from the mouth, set so its exit face
// stands just clear of the seated ridge's near end (capPocketD − ridgeTo
// = 3 deep): at 1.8 the cutaway showed 1 to 3 mm of play, at 2.6 the
// ridge backed out 0.14 in depth before it met the face, and at 2.7 it
// meets it inside 0.1 (TestFidgetTabSpring). The tip can also run
// pocketRelief past its seat to the pocket floor, so the cap's free
// travel is that plus this gap: 0.44 in depth before 2026-12-24, 0.25
// now. Deeper is tighter, until the ridge can no longer get past the
// lip before the tip is on the floor.
var lipZ = 2.7

// lensR is the ridge circle's radius, lensC its centre on the finger's
// centre ray: the circle through the chord's ends on the outer arc and
// the apex ridgeH above it.
func lensR() float64 { return (ridgeW*ridgeW/4 + ridgeH*ridgeH) / (2 * ridgeH) }
func lensC() float64 { return fingerROut + ridgeH - lensR() }

// chanFloor is the cap channel's apex radius in the finger's frame.
func chanFloor() float64 { return fingerROut + ridgeH + chanClr }

// The nut's slot walls, -pads: the nut only touches the fingers where
// touching does a job. Sliding friction does not care about area, but
// binding does: three slots pin the nut so any finger a few hundredths
// off nominal interferes, the slot and the finger are the same helix
// at the same layer height so their stairs can interlock, and every
// slot has a seam somewhere. So the wall is cut back padRelief
// everywhere except round pads padW across: one on each flank (the
// rounded ends, the surfaces that lift the nut when it spins) and two
// on the outer arc at ±padDeg, clear of the ridge channel, full nut
// thickness so the nut cannot rock (user, 2026-09-28, after the 2x ran
// freer than the 3x: "make the contact between the nut and the helix
// as minimal as possible"). The inner arc is open to the bore already.
// -pads 0 is the plain slot.
var padW = 3.0

const (
	padRelief   = 0.5
	padDeg      = 24.0
	padFlankDeg = 20.0
)

// fingerTop is where the fingers meet the top cap's face: the cap's
// underside in both joints. The pocket joint's fingers run capPocketD
// further, into the pockets.
func fingerTop() float64 { return fingerLen - capPocketD }

// fingerLen is the fingers' length above the key knob's top face: the
// travel, plus the nut, plus a cap pocket, plus a nub gap at each seat.
// Set from solveFrame at init and after the flags.
var fingerLen = 80.0

// solveFrame picks the travel nearest travelWant for which everything
// lines up at once, and the strands' twist that goes with it:
//   - the seat snap: the nut's turn over its travel (kDegPerMM·travel)
//     differs from the strands' advance by n whole pitches, so the knurl
//     lines up with the nut seated at either end;
//   - end-for-end symmetry: the nut goes on either way up and the cap
//     serves both ends of the standalone helix, which needs the knurl's
//     phase against the fingers to be 0 or half a pitch at the nut's
//     centre AND the cap's. Their centres are (travel + c) apart with
//     c = nutKnobT/2 + nubH + capKnobT/2, so with drift = pitch·n/travel
//     per mm, drift·c must be a multiple of half a pitch: travel = 2·n·c/j.
//
// Among the (n, j) near travelWant it takes the twist nearest the
// finger's own angle at the rim (rimTarget). With the 14 mm nut, 12 mm
// cap and 0.5 mm nubs that is n 9, j 4: travel 60.75, lead 117.
func solveFrame() (travel, kStrand float64) {
	c := nutKnobT/2 + nubH + capKnobT/2
	pitch := 360.0 / float64(strandN)
	best := math.Inf(1)
	for n := 4; n <= 14; n++ {
		for j := 1; j <= 12; j++ {
			tr := 2 * float64(n) * c / float64(j)
			ks := kDegPerMM - pitch*float64(n)/tr
			if math.Abs(tr-travelWant) > 8 || ks < 1 {
				continue
			}
			if travelLock > 0 && math.Abs(tr-travelLock) > 1e-9 {
				continue // every version shares the triple's travel, so the finger is one part
			}
			if cost := math.Abs(ks-rimTarget) + 0.02*math.Abs(tr-travelWant); cost < best {
				best, travel, kStrand = cost, tr, ks
			}
		}
	}
	return
}

// travelWant is the nut's travel we are after, -travel; the exact value
// is solved, see solveFrame. 60 is the toy; 120 is the long one the
// kids asked for (2026-09-29), a different finger, so it is its own
// listing with -suffix long.
var travelWant = 60.0

// travelLock is the triple's solved travel; the other versions solve
// their strand law at exactly this travel, so fingerLen, and the finger,
// is the same part in every version (user: "the helixes themselves are
// the same for 2x or 3x"). Set by lockTravel with the triple's own
// strands, at the current travelWant.
var travelLock = 0.0

func lockTravel() {
	oldN, oldS := fingerCount, strandN
	fingerCount = 3
	travelLock = 0
	strandN = strandsForFingers()
	travelLock, _ = solveFrame()
	fingerCount, strandN = oldN, oldS
}

func init() {
	lockTravel()
	strandN = strandsForFingers()
	deriveFrame()
}

// deriveFrame sets fingerLen from the solved travel.
func deriveFrame() {
	travel, _ := solveFrame()
	fingerLen = travel + capPocketD + nutKnobT + 2*nubH
}

// rimTarget is the twist rate at the rim that holds a finger's own helix
// ANGLE out there. A constant-lead helix cannot: its lead is fixed while
// the circumference grows, so the fingers' lead 40 lies 32.5° off
// horizontal at their Ø20 outer surface and 13.8° at the Ø52 rim.
// Holding the angle instead means a much longer lead at the rim. The
// angle the eye reads on a finger is its OUTER surface's (user, on the
// 39° try: "too far back to straight"; the 29.7° try "looks pretty
// good"). The flutes are built this way; the fins are not, they are the
// fingers' own helix and take the fingers' own lead, flattening at the
// rim as one helix must (-finlead 0 puts them on this instead).
var rimTarget = func() float64 {
	outer := math.Atan(lead / (2 * math.Pi * fingerROut))
	return 360.0 / (2 * math.Pi * (knobD / 2) * math.Tan(outer))
}()

// snapToSeats nudges a rim twist rate to the nearest value for which the
// nut's turn over its travel (kDegPerMM·travel) differs from the rim's own
// advance by a whole number of pitches, so the rim's pattern lines up
// across all three parts with the nut seated at either end.
func snapToSeats(target, pitch float64) float64 {
	travel := nutTravel()
	best, bestErr := 0.0, math.Inf(1)
	for n := -400; n <= 400; n++ {
		k := (kDegPerMM*travel + pitch*float64(n)) / travel
		if e := math.Abs(k - target); e < bestErr {
			best, bestErr = k, e
		}
	}
	return best
}

// The flutes' own helix: rimTarget, snapped to the flutes' pitch. (The
// flights' vertical pitch (lead/3) at the rim follows from knurlN, near
// enough, 12 against 13.3 with 8 pills.)
func kKnurlDegPerMM() float64 { return snapToSeats(rimTarget, 360.0/knurlN) }

// The fins' helix: the fingers' own, unless -finlead 0 asks for rimTarget
// snapped to the fins' pitch (with three fins that snap is coarse, 120°
// steps land on lead 120, 36.3° at the rim against a finger's 32.5°).
func kFinDegPerMM() float64 {
	if finLead > 0 {
		return 360.0 / finLead
	}
	return snapToSeats(rimTarget, 360.0/float64(finCount))
}

// pill is one finger's cross-section centred on the +x axis: annular
// sector with half-disc caps tangent to both arcs (C¹).
func pill() *shape.Shape { return pillOf(fingerRIn, fingerROut, fingerArcDeg) }

// pillOf is the annular-sector pill between rIn and rOut spanning arcDeg
// between its cap centres, caps tangent to both arcs.
func pillOf(rIn, rOut, arcDeg float64) *shape.Shape {
	const arcSeg, capSeg = 24, 12
	a := arcDeg * math.Pi / 180
	midR := (rIn + rOut) / 2
	capR := (rOut - rIn) / 2
	end := v2.XY(midR*math.Cos(a/2), midR*math.Sin(a/2))
	start := v2.XY(midR*math.Cos(-a/2), midR*math.Sin(-a/2))
	var pts []v2.Vec
	for i := 0; i <= arcSeg; i++ {
		t := -a/2 + a*float64(i)/arcSeg
		pts = append(pts, v2.XY(rOut*math.Cos(t), rOut*math.Sin(t)))
	}
	for i := 1; i < capSeg; i++ {
		t := a/2 + math.Pi*float64(i)/capSeg
		pts = append(pts, v2.XY(end.X+capR*math.Cos(t), end.Y+capR*math.Sin(t)))
	}
	for i := 0; i <= arcSeg; i++ {
		t := a/2 - a*float64(i)/arcSeg
		pts = append(pts, v2.XY(rIn*math.Cos(t), rIn*math.Sin(t)))
	}
	for i := 1; i < capSeg; i++ {
		t := -a/2 + math.Pi + math.Pi*float64(i)/capSeg
		pts = append(pts, v2.XY(start.X+capR*math.Cos(t), start.Y+capR*math.Sin(t)))
	}
	return shape.Polygon(pts)
}

// wedgeOf is the finger's own section continued outward as a WEDGE: the
// same annular sector between the same two side rays (±arcDeg/2, the
// rays the finger's outer arc ends on), from rIn to rOut, all four
// corners rounded at `round`. On the fingers' lead a wedge is what stays
// as thick as the finger along its own helix: the helix flattens with
// radius, so holding the finger's thickness perpendicular to its path
// means the section must widen across the top in step, which a
// constant-angle sector does. A bar of one width (barOf) thins to 2.9 mm
// at the rim for the same reason.
//
// off pushes each side out, parallel to its ray, by that much: with off =
// the finger's cap radius the sides are the finger's own side lines ,
// tangent to its round shoulders yet running the way its flat face's
// edge runs, rather than rays through the axis.
func wedgeOf(rIn, rOut, arcDeg, round, off float64) *shape.Shape {
	const arcSeg, filSeg = 16, 10
	a := arcDeg * math.Pi / 180 / 2 // half width, to the side rays
	// A fillet of radius `round` tangent to a side line at distance off
	// from its ray sits at polar (c, γ) with c·sin(a−γ) = round − off;
	// tangent inside rOut puts it at rOut−round, tangent outside rIn at
	// rIn+round.
	co, ci := rOut-round, rIn+round
	go2 := a - math.Asin((round-off)/co)
	gi := a - math.Asin((round-off)/ci)
	n := a + math.Pi/2 // the side ray's outward normal
	up := arcPts(v2.XY(0, 0), rOut, 0, go2, arcSeg)
	up = append(up, arcPts(polarV(co, go2), round, go2, n, filSeg)[1:]...)
	up = append(up, arcPts(polarV(ci, gi), round, n, gi+math.Pi, filSeg)...)
	up = append(up, arcPts(v2.XY(0, 0), rIn, gi, 0, arcSeg)[1:]...)
	return mirrorClose(up)
}

func polarV(r, rad float64) v2.Vec { return v2.XY(r*math.Cos(rad), r*math.Sin(rad)) }

// arcPts samples an arc of radius r about c from angle `from` to `to`.
func arcPts(c v2.Vec, r, from, to float64, seg int) []v2.Vec {
	var out []v2.Vec
	for i := 0; i <= seg; i++ {
		t := from + (to-from)*float64(i)/float64(seg)
		out = append(out, v2.XY(c.X+r*math.Cos(t), c.Y+r*math.Sin(t)))
	}
	return out
}

// mirrorClose closes a +y half-outline that starts and ends on the x
// axis by appending its mirror, less the two points on the axis.
func mirrorClose(up []v2.Vec) *shape.Shape {
	pts := append([]v2.Vec{}, up...)
	for i := len(up) - 2; i > 0; i-- {
		pts = append(pts, v2.XY(up[i].X, -up[i].Y))
	}
	return shape.Polygon(pts)
}

// barOf is the finger's own bar, run straight out: a bar of constant
// width, the sides are PARALLEL, not radial rays, so it never gets wider
// as it goes out (user: "I do not want the helix to get wider as it goes
// out toward the outside of the wheel. It should literally be like the
// same helix bar all the way out"), capped by the wheel's own arc at
// rOut and the finger's at rIn, all four corners rounded at the finger's
// own cap radius.
//
// The fillets: a circle of radius `round` tangent to the side line y =
// width/2 has its centre on y = width/2 − round, and tangent to the arc
// at rOut (inside) or rIn (outside) puts that centre at rOut − round or
// rIn + round from the origin, which fixes its x, and with it the angle
// where the fillet meets the arc.
func barOf(rIn, rOut, width, round float64) *shape.Shape {
	const arcSeg, filSeg = 16, 10
	h := width/2 - round // the fillet centres' offset from the bar's axis
	xo := math.Sqrt((rOut-round)*(rOut-round) - h*h)
	xi := math.Sqrt((rIn+round)*(rIn+round) - h*h)
	go2 := math.Atan2(h, xo) // where the outer fillet meets the wheel's arc
	gi := math.Atan2(h, xi)  // and the inner one the finger's
	o := v2.XY(0, 0)
	// the +y half of the outline: the wheel's arc, the outer fillet, up
	// the side line (the straight run between the fillets is implicit),
	// the inner fillet, the finger's arc
	up := arcPts(o, rOut, 0, go2, arcSeg)
	up = append(up, arcPts(v2.XY(xo, h), round, go2, math.Pi/2, filSeg)[1:]...)
	up = append(up, arcPts(v2.XY(xi, h), round, math.Pi/2, gi+math.Pi, filSeg)...)
	up = append(up, arcPts(o, rIn, gi, 0, arcSeg)[1:]...)
	return mirrorClose(up)
}

// helixOf sweeps the three-finger profile (grown by grow, normal to its
// outline) along the helix from z0 to z1. One law for every part:
// TwistExtrude turns the profile from +twist/2 at its bottom to −twist/2
// at its top, so pre-rotating by −k·zc makes the profile's angle −k·z at
// every height regardless of the span.
func helixOf(grow, z0, z1 float64) *solid.Solid { return helixN(fingerCount, grow, z0, z1) }

// helixN is helixOf with n fingers: one, for the single finger that is
// the same part in every version.
func helixN(n int, grow, z0, z1 float64) *solid.Solid {
	p := pill()
	if grow != 0 {
		p = p.Offset(grow)
	}
	return helixProf(p, n, z0, z1)
}

// helixProf sweeps any section drawn in one finger's frame (the finger's
// centre on +x) along the helix, n copies around the axis: the fingers,
// their ridges, the nut's and cap's channelled slots, the cap's tab
// slots all follow the one law.
func helixProf(p *shape.Shape, n int, z0, z1 float64) *solid.Solid {
	prof := p
	if n > 1 {
		// explicit copies: a relieved slot section spans more than 120°,
		// which the folding RotateCopy refuses
		prof = p.RotateUnion(n, shape.Rotate2d(360/float64(n)))
	}
	h := z1 - z0
	zc := (z0 + z1) / 2
	return solid.TwistExtrude(prof.Rotate(-kDegPerMM*zc).SDF2, h, kDegPerMM*h).
		Correct(twistCorrection(p)).
		BottomAt(z0)
}

// twistCorrection is how far a twisted extrusion's field can overstate
// the distance: a face whose section normal is tangential leans by
// atan(k·r), and the field reads the distance in the flat section, so at
// the section's outer radius the true distance is at most cos(atan(k·r))
// of it. The octree renderer prunes cells on the field's word; a fixed
// 0.7 let the tab slots at r 12.5 (0.45 here) shed slivers.
func twistCorrection(p *shape.Shape) float64 {
	b := p.Bounds()
	rMax := 0.0
	for _, c := range []v2.Vec{b.Min, b.Max, v2.XY(b.Min.X, b.Max.Y), v2.XY(b.Max.X, b.Min.Y)} {
		rMax = math.Max(rMax, c.Length())
	}
	k := kDegPerMM * math.Pi / 180
	return 0.95 / math.Sqrt(1+k*k*rMax*rMax)
}

// ridgeLens is the ridge circle grown by clr: the ridge itself at 0, the
// channel for it at a slot's or pocket's clearance. The circle is
// clipped to the outer 0.8 mm of the finger: the rest of it lies inside
// the finger anyway, and left whole its inner side comes within the
// fillet's reach of the inner arc and pulls that wall out.
func ridgeLens(clr float64) *shape.Shape {
	inside := shape.Rect(v2.XY(20, 20), 0).CenterAt(v2.XY(fingerROut-0.8-10, 0))
	return shape.Circle(lensR() + clr).CenterAt(v2.XY(lensC(), 0)).Cut(inside)
}

// fingerProf is a finger's section grown by clr, with its ridge lens
// blended on when the caps snap: the finger where the ridge runs, and
// the shape every channel is cut to.
func fingerProf(clr float64) *shape.Shape {
	p := pill()
	if clr != 0 {
		p = p.Offset(clr)
	}
	if join == "snap" {
		return p.SmoothUnion(solid.RoundMin(ridgeFillet), ridgeLens(clr))
	}
	return p
}

// slotProf is the nut's slot section at clearance clr: the finger's
// section grown by clr at the pads, by clr + padRelief everywhere else.
func slotProf(clr float64) *shape.Shape {
	base := fingerProf(clr)
	if padW <= 0 {
		return base
	}
	// the pads' edges ramp at 45° over the relief (a chamfered cut), not a
	// step: the nut glides onto a pad, and the mesher shed fragments along
	// a square step's edge
	return base.Union(fingerProf(clr+padRelief).SmoothCut(sdf.ChamferMax(padRelief), padDiscs()))
}

// padDiscs is where the slot wall stays at the design clearance: discs
// padW across centred on the finger's outline, one on each flank and
// two on the outer arc at ±padDeg. The flank discs sit padFlankDeg
// round the rounded end from its tip toward the outer arc: centred on
// the tip they reach nearly to the bore, and a pad edge running out
// onto the bore left mesh fragments in the 2x nut.
func padDiscs() *shape.Shape {
	a := fingerArcDeg / 2 * math.Pi / 180
	midR, capR := (fingerRIn+fingerROut)/2, (fingerROut-fingerRIn)/2
	disc := shape.Circle(padW / 2)
	on := (90 - padFlankDeg) * math.Pi / 180 // the flank point, as an angle about the end's centre from the finger's own ray
	flankA := v2.XY(midR*math.Cos(a)+capR*math.Cos(a+on), midR*math.Sin(a)+capR*math.Sin(a+on))
	flankB := v2.XY(flankA.X, -flankA.Y)
	return disc.CenterAt(flankA).Union(
		disc.CenterAt(flankB),
		disc.CenterAt(polar(fingerROut, padDeg)),
		disc.CenterAt(polar(fingerROut, -padDeg)))
}

// pocketProf is the cap's pocket section at clearance clr around the
// finger, its channel chanClr around the ridge (the lead-in widens the
// finger's part only; the tab's face stays).
func pocketProf(clr float64) *shape.Shape {
	p := pill().Offset(clr)
	if join == "snap" {
		return p.SmoothUnion(solid.RoundMin(ridgeFillet), ridgeLens(chanClr))
	}
	return p
}

// tabProf is the cut around the tab in the finger's frame, drawn
// about the lens centre so every slot meets the arch square: a band
// behind the tab, a wedge down each side that starts inside the
// channel, and a band under the tab (inside the channel where there is
// one, and the tab's freedom below the pocket floor, where there is
// not).
func tabProf() *shape.Shape {
	c := v2.XY(lensC(), 0)
	rChan := lensR() + chanClr
	rTab := rChan + tabT
	rOut := rTab + tabSlot
	half := math.Asin(tabW/2/rChan) * 180 / math.Pi
	side := tabSlot / rTab * 180 / math.Pi
	return sector(c, rTab, rOut, -(half+side), half+side).Union(
		sector(c, rChan-0.3, rOut, half, half+side),
		sector(c, rChan-0.3, rOut, -(half+side), -half),
		sector(c, rChan-tabSlot, rChan, -(half+side), half+side))
}

// sector is the annular sector about c between rIn and rOut from
// fromDeg to toDeg.
func sector(c v2.Vec, rIn, rOut, fromDeg, toDeg float64) *shape.Shape {
	f, t := fromDeg*math.Pi/180, toDeg*math.Pi/180
	pts := arcPts(c, rOut, f, t, 12)
	pts = append(pts, arcPts(c, rIn, t, f, 12)...)
	return shape.Polygon(pts)
}

// knurlProfile is the knobs' cross-section: a disc of radius r with
// knurlN V-grooves cut straight in, each groove a pair of flat flanks
// meeting at a point on the groove's own radius, rounded off at
// knurlValleyR so the floor is not a knife edge. Crest and mouth each
// span half the pitch. knurlApex is where the sharp V would close; it is
// sunk below knurlRoot so that the ROUNDED floor lands on knurlRoot.
func knurlProfile(r float64) *shape.Shape {
	const crestSeg, roundSeg = 8, 6
	pitch := 360.0 / knurlN
	p := shape.NewPoly()
	for i := 0; i < knurlN; i++ {
		g := pitch * float64(i) // this groove's centre
		p.AddV2(polar(knurlApex(), g)).Smooth(knurlValleyR, roundSeg)
		for j := 0; j <= crestSeg; j++ { // the tooth's crest arc, on r
			a := g + pitch/4 + (pitch/2)*float64(j)/crestSeg
			v := p.AddV2(polar(r, a))
			if j == 0 || j == crestSeg {
				v.Smooth(knurlCrestR, roundSeg)
			}
		}
	}
	return p.Close().Build()
}

func polar(r, deg float64) v2.Vec {
	a := deg * math.Pi / 180
	return v2.XY(r*math.Cos(a), r*math.Sin(a))
}

// knurlVHalf is the groove's half-angle at its apex: the angle between a
// flank and the groove's centre line, for a V closing at radius apex.
func knurlVHalf(apex float64) float64 {
	r := knobD / 2
	b := (360.0 / knurlN / 4) * math.Pi / 180 // the mouth's half-width at the rim
	return math.Atan2(r*math.Sin(b), r*math.Cos(b)-apex)
}

// knurlApex sinks the sharp V below knurlRoot by exactly what the
// knurlValleyR fillet lifts it back, so the groove floor measures
// knurlRoot. (Fixed point: the fillet's lift depends on the V angle,
// which depends on the apex.)
func knurlApex() float64 {
	a := knurlRoot
	for i := 0; i < 32; i++ {
		a = knurlRoot - knurlValleyR*(1/math.Sin(knurlVHalf(a))-1)
	}
	return a
}

// twistRound is TwistExtrude with both end edges rolled over at radius
// rho, the WHOLE outline, crests, flanks and groove floors alike, not
// just the rim a revolved trim can reach (user: rounded top and bottom so
// the whole thing is smooth in the hands). The field is the rounded-box
// form on (profile distance, height): erode the profile by rho, shorten
// the slab by rho, grow both back. Its zero set is exact, the in-plane
// distance of a polygon is exact and the twist is a rotation, and the
// value carries sdfx's own Lipschitz bound for a twist so the mesher's
// empty-cube skip stays safe. A smooth boolean cannot do this job: on a
// field this slanted (the flutes lie 60° off vertical) the blend runs
// several mm and eats the end faces.
type twistRound struct {
	prof   sdf.SDF2
	k      float64 // radians of twist per mm of z
	half   float64 // half the height; z runs −half..half, like sdfx's extrudes
	rb, rt float64 // the roll-over at the bottom and at the top
	inv    float64
	bb     sdf.Box3
}

func twistRoundExtrude(prof *shape.Shape, rMax, height, twistDeg, rhoBot, rhoTop float64) *solid.Solid {
	k := twistDeg * math.Pi / 180 / height
	return solid.Wrap(&twistRound{
		prof: prof.SDF2,
		k:    k,
		half: height / 2,
		rb:   rhoBot,
		rt:   rhoTop,
		inv:  1 / math.Sqrt(1+k*k*rMax*rMax),
		bb: sdf.Box3{
			Min: v3sdf.Vec{X: -rMax, Y: -rMax, Z: -height / 2},
			Max: v3sdf.Vec{X: rMax, Y: rMax, Z: height / 2},
		},
	})
}

// end is one end's rounded-box term: the profile eroded by rho and the
// end plane pulled in by rho, then both grown back. The knob is the
// intersection of the two ends' terms, so each end carries its own round
// (a disc wants one rounded face and one square one, where the blades
// stand on it).
func end(a, b, rho float64) float64 {
	a += rho
	b += rho
	d := math.Max(a, b)
	if a > 0 && b > 0 {
		d = math.Hypot(a, b)
	}
	return d - rho
}

func (e *twistRound) Evaluate(p v3sdf.Vec) float64 {
	q := sdf.Rotate(p.Z * e.k).MulPosition(v2sdf.Vec{X: p.X, Y: p.Y})
	a := e.prof.Evaluate(q)
	d := math.Max(end(a, -p.Z-e.half, e.rb), end(a, p.Z-e.half, e.rt))
	return d * e.inv
}

func (e *twistRound) BoundingBox() sdf.Box3 { return e.bb }

// knobBladed spans z0..z0+t: the fingers' own bar continued out to the
// wheel's edge on the fingers' own helix (kFinDegPerMM, the fingers' lead
// unless -finlead says otherwise), standing on a plain cylinder that runs the knob's whole
// thickness and is a little bigger than the helix it carries (user, on
// the disc: "I really dislike the solid disc on the bottom ... the wheel
// helix is too small because the real helix hangs off on both sides.
// There should be a solid cylinder slightly bigger than the helix"). A
// disc at one end made the wheel a full cylinder at the bottom and fins
// with gaps at the top, which is the mismatch; a hub joins the fins over
// their whole height instead, so every fin runs face to face, and the
// nut's slots get walled the whole way up again.
//
// Because the fins and the fingers are one helix law, the nut's turn as
// it travels IS the fins' advance: every part's fins stay in phase with
// the key's at every height, with nothing to snap. (On any other lead
// they line up only at the seats, and only if that lead was snapped.)
func knobBladed(t, z0, rb, rt float64) *solid.Solid {
	zc := z0 + t/2
	// RotateUnion, not RotateCopy: the blade's bounding box spans 130° of
	// azimuth even though the blade itself spans 60, and RotateCopy guards
	// on the box.
	var sect *shape.Shape
	switch finShape {
	case "bar":
		sect = barOf(fingerRIn, knobD/2, finW, bladeRound)
	case "pill":
		// sunk 1 mm into the hub so the caps cross its surface instead of
		// kissing it tangentially (a cusp)
		sect = pillOf(hubD/2-1, knobD/2, finArc)
	default:
		sect = wedgeOf(fingerRIn, knobD/2, finArc, bladeRound, finOff)
	}
	prof := sect.RotateUnion(finCount, shape.Rotate2d(360.0/float64(finCount)))
	k := kFinDegPerMM()
	fins := twistRoundExtrude(prof.Rotate(-k*zc), knobD/2, t, k*t, rb, rt).
		Correct(0.7).
		BottomAt(z0)
	hub := twistRoundExtrude(shape.Circle(hubD/2), hubD/2, t, 0, rb, rt).BottomAt(z0)
	return fins.Union(hub)
}

// strandN is how many copies of the finger's section go round the rim:
// the fingers' own spacing, 2π·8/3 = 16.8 mm centre to centre, carried
// to the strands' mid radius, 9 on a Ø52 wheel. -strands.
var strandN = 9 // set by strandsForFingers in init and after the flags

// strandsForFingers picks the strand count for the rim. The fingers' own
// spacing carried to the rim says 9 for three fingers and 6 for two, but
// the count also sets the pitch the seat snap and the end-for-end
// symmetries have to land on, and with 6 strands that grid is so coarse
// the nearest solution lies 43° at the rim instead of the finger's 32.5°.
// So: among counts that are whole multiples of the finger count (so the
// fingers sit on strands), with the bars closing no further out than
// Ø40 (or the grooves vanish), take the one whose solved rim angle is
// nearest the finger's, leaning toward the spacing rule. Three fingers: 9
// (35.6°); two fingers: 10 (31.0°).
func strandsForFingers() int {
	rule := strandMidR() * float64(fingerCount) / ((fingerRIn + fingerROut) / 2)
	outer := math.Atan(lead/(2*math.Pi*fingerROut)) * 180 / math.Pi
	old := strandN
	defer func() { strandN = old }()
	best, bestCost := fingerCount*3, math.Inf(1)
	for n := fingerCount * 2; n <= 12; n += fingerCount {
		// the strands must not close before the core they stand on (at 5 mm
		// fingers, ten 13 mm strands close at r 20.7 on a 21 core: tight)
		if float64(n)*strandW/(2*math.Pi) > knobD/2-strandThick {
			continue
		}
		strandN = n
		_, ks := solveFrame()
		rim := math.Atan(360/ks/(math.Pi*knobD)) * 180 / math.Pi
		if cost := math.Abs(rim-outer) + 0.5*math.Abs(float64(n)-rule); cost < bestCost {
			best, bestCost = n, cost
		}
	}
	return best
}

func strandMidR() float64 { return knobD/2 - strandThick/2 }

// kStrandDegPerMM is the strands' twist: rimTarget, the finger's own
// outer-surface angle held at the rim, snapped to the strands' pitch so
// they line up at both seats. With 9 strands the snap lands on lead 98,
// 31.0° at the rim against the finger's 32.5°.
func kStrandDegPerMM() float64 { _, ks := solveFrame(); return ks }

// strandPhaseZ anchors the strands' law, θ = −kStrand·(z − strandPhaseZ):
// the height at which a strand centre sits exactly on a finger centre. It
// is chosen so that happens at the nut's mid-height; the seat snap then
// puts it at every wheel's mid-height too (the wheels' centres are whole
// pitches apart along the drift (kDegPerMM − kStrand)·z). With the knurl
// centred on the pockets like that, a cap turned end for end is the same
// part: it seats on the fingers with its knurl still on the law, so one
// cap serves both ends of the standalone helix. (Without the anchor the
// phase was 8°, and a flipped cap sat 16° off.)
func strandPhaseZ() float64 {
	ks := kStrandDegPerMM()
	pitch := 360.0 / float64(strandN)
	rel := math.Mod((kDegPerMM-ks)*(nubH+nutKnobT/2), pitch)
	return -rel / ks
}

// strandSink is how far the core surface sits inside the strands' inner
// arc (see knobStrand); the strands stand 4 − strandSink proud of it.
const strandSink = 0.3

// The strand rim is one swirled lens (user: "each helix copy should
// extend all the way in, then the space between them should be tapered
// only and the tops of the helix copies on the knurl are lofted to this
// disk ... an organic shape all smooth together with tapered grooves in
// both vertical and horizontal direction"). Each copy of the finger's
// section runs in from the rim as a bar of the finger's width until the
// nine of them close up against each other, at 9·12.4/2π = 17.8 mm
// radius, so inside that the wheel is solid and the fingers, slots and
// pockets stay walled. Between the bars is the only cut: a groove that
// closes in width where the bars meet, and in depth because its floor
// is the core's face, which rises from a faceBand-thick band at the rim
// to full thickness right where the bars close. The bars' own tops are
// lofted down toward the rim by strandLoft so the strands dip into the
// lens rather than standing off it.
//
// Every face is either upward-facing or a ceiling. The core's faces are
// held to faceBotDeg (45°: 0.2 mm of sideways step per layer) on BOTH
// sides, that is what lets the floor meet the top where the bars close,
// and it prints either way up. The strands' loft is shallow on the face
// that prints upward and a 45° chamfer of the same drop on the bed face.
// -faceband, -facebot, -loft.
var (
	faceBand   = 4.0  // core thickness left at the rim between its two faces, mm
	faceBotDeg = 45.0 // the core faces' slope and the bed-face chamfer, degrees off horizontal
	strandLoft = 2.0  // how far a strand's top drops from full thickness to the rim, mm; 0 = flat
	// Smoothing (user: "blocky instead of smooth ... would feel nicer in
	// the hand if it was smooth"). Two blend sizes, both set by
	// measurement because the strands' field is a twisted one that
	// understates distance by about 2.8×, so a blend of k there rounds
	// over ~2.8k of real geometry; the core's field is exact and a blend
	// of k there rounds k. grooveFillet is the concave blend where a
	// groove floor meets a strand's flank; edgeRound the convex blend on
	// every edge a cone leaves, loft, chamfer, the core faces' creases.
	// -fillet, -edge; 0 turns either off.
	grooveFillet = 0.6
	edgeRound    = 2.0
)

// strandCloseR is the radius at which strandN bars of the finger's width
// touch: inside it the wheel is solid.
func strandCloseR() float64 { return float64(strandN) * strandW / (2 * math.Pi) }

// knobStrand spans z0..z0+t: a core with strandN copies of the finger's
// section round it (the 4 mm section: strandThick radial, the same 8.4
// mm of arc between the cap centres, 2 mm caps), so each is a slice of
// the helix laid on the rim, swept at the finger's look. The layer step
// at the rim is then the fingers' own 0.3 mm, which is why it prints
// where the fins would not: a helix on the fingers' lead flattens with
// radius, one at the fingers' ANGLE does not.
// bedBot and bedTop say which faces are bed faces: their strand tips take
// the 45° chamfer instead of the shallow loft.
func knobStrand(t, z0, rb, rt float64, bedBot, bedTop bool) *solid.Solid {
	zc := z0 + t/2
	coreR := knobD/2 - strandThick
	rimR := coreR + strandSink
	k := kStrandDegPerMM()
	// the strands: the finger's bar, from well inside the closure radius
	// out to the rim, twisted at the finger's look
	bar := barOf(strandCloseR()-3, knobD/2, strandW, strandThick/2).
		RotateUnion(strandN, shape.Rotate2d(360.0/float64(strandN)))
	strands := twistRoundExtrude(bar.Rotate(-k*(zc-strandPhaseZ())), knobD/2, t, k*t, rb, rt).
		Correct(0.7).
		BottomAt(z0)
	core := twistRoundExtrude(shape.Circle(rimR), rimR, t, 0, rb, rt).BottomAt(z0)
	// coneFrom trims everything above (top) or below (bottom) a slope of
	// rise/run that leaves the face at radius r0: a frustum with its apex
	// on the axis
	coneTop := func(r0, slope float64) *solid.Solid {
		apex := t + slope*r0
		return solid.Cone(apex, apex/slope, 0, 0).BottomAt(z0)
	}
	coneBot := func(r0, slope float64) *solid.Solid {
		apex := slope * r0
		return solid.Cone(apex+t, 0, (apex+t)/slope, 0).BottomAt(z0 - apex)
	}
	// the strands' field understates distance by inv·0.7 (twistRound's
	// Lipschitz bound and Correct), so a blend on them is scaled down to
	// round the same real distance the core's exact field does
	strandScale := 0.7 / math.Sqrt(1+math.Pow(k*math.Pi/180*knobD/2, 2))
	cut := func(s *solid.Solid, tool *solid.Solid, k float64) *solid.Solid {
		if k <= 0 {
			return s.Intersect(tool)
		}
		return s.SmoothIntersect(solid.PolyMax(k), tool)
	}
	if faceBand > 0 && faceBand < t {
		// the core's faces: from where the bars close, down to the band at
		// the rim, the groove floor, at faceBotDeg, or steeper if that is
		// what it takes to reach the band from there (a thick wheel), so the
		// groove floor always meets the top where the bars meet and the
		// groove fades out instead of ending in a notch
		drop := (t - faceBand) / 2
		sc := math.Max(math.Tan(faceBotDeg*math.Pi/180), drop/(rimR-strandCloseR()))
		core = cut(core, coneTop(rimR-drop/sc, sc), edgeRound)
		core = cut(core, coneBot(rimR-drop/sc, sc), edgeRound)
	}
	if strandLoft > 0 {
		// the strands' tops: lofted from where the bars close to
		// strandLoft below full thickness at the rim on the face that
		// prints upward; the bed face takes the same drop as a chamfer
		sUp := strandLoft / (knobD/2 - strandCloseR())
		sBed := math.Tan(faceBotDeg * math.Pi / 180)
		sTop, sBot := sUp, sUp
		if bedTop {
			sTop = sBed
		}
		if bedBot {
			sBot = sBed
		}
		strands = cut(strands, coneTop(knobD/2-strandLoft/sTop, sTop), edgeRound*strandScale)
		strands = cut(strands, coneBot(knobD/2-strandLoft/sBot, sBot), edgeRound*strandScale)
	}
	if grooveFillet <= 0 {
		return strands.Union(core)
	}
	return strands.SmoothUnion(solid.RoundMin(grooveFillet), core)
}

// knobAt is a fluted disc spanning z0..z0+t: knurlProfile's teeth, HELICAL
// at the fingers' look (θ = θ₀ − kKnurl·z in the global frame, see
// kKnurlDegPerMM()), so the flutes leave the key's knob, cross the nut and
// enter the cap in line when the nut is seated at either end. (User, after
// the first full print: the straight knurls only lined up by luck, and the
// rim should read as the helix continuing.) TwistExtrude turns the profile
// from +twist/2 to −twist/2 over the span, so pre-rotating by −kKnurl·zc
// puts the profile's angle at −kKnurl·z at every height, the same trick
// helixOf uses.
// Every knob is built a little past both faces and cut flat at the
// nominal planes. The smooth blends that round the cone creases also
// pull the flat face beside them, up to 0.3 mm over a band several mm
// wide, and the roll-over insets the outline, which had two costs: on
// the bed the first layer touched only in islands and the slicer painted
// supports under the strand tips (user: "floating until the 3rd layer
// lol"), and on top a 2–3° dish sliced into wandering terraces (user:
// "jagged edges"). A face built past its plane and cut back is flat
// where it should be flat, with the blends still there beyond the plane.
// The bed side gets a full millimetre (the lift there was the whole
// problem), the other face half of one, enough to take out the dish
// without eating much of the strands' loft. Each round is grown by its
// extension so its upper part survives the cut and the edge stays soft.
const (
	bedExt = 1.0
	topExt = 0.5
)

// faceExt is how far past a face the knob is built: bedExt on the face
// that prints on the bed, topExt on the other.
func faceExt(bed bool) float64 {
	if bed {
		return bedExt
	}
	return topExt
}

// rb and rt are the roll-overs on its bottom and top face, bedBot and
// bedTop say which faces get the bed treatment (the flat cut a full
// millimetre in, the 45° chamfer on the strand tips). Every wheel now
// gets it on both faces, so all faces match and every part prints either
// way up; the dials stay for the other rims.
func knobAt(t, z0, rb, rt float64, bedBot, bedTop bool) *solid.Solid {
	eb, et := faceExt(bedBot), faceExt(bedTop)
	k := knobBuilt(t+eb+et, z0-eb, rb+eb, rt+et, bedBot, bedTop)
	// the flat cuts at the nominal planes
	return k.Intersect(solid.Box(v3.XYZ(2*knobD, 2*knobD, t), 0).BottomAt(z0))
}

func knobBuilt(t, z0, rb, rt float64, bedBot, bedTop bool) *solid.Solid {
	switch rim {
	case "blade":
		return knobBladed(t, z0, rb, rt)
	case "strand":
		return knobStrand(t, z0, rb, rt, bedBot, bedTop)
	}
	zc := z0 + t/2
	prof := knurlProfile(knobD / 2).Rotate(-kKnurlDegPerMM() * zc)
	return twistRoundExtrude(prof, knobD/2, t, kKnurlDegPerMM()*t, rb, rt).
		Correct(0.7).
		BottomAt(z0)
}

// fidgetKey: knob under z = 0, fingers from inside it to fingerLen.
func fidgetKey() *solid.Solid {
	knob := knobAt(keyKnobT, -keyKnobT, seatRound, seatRound, true, true).Union(nubs(0, 1))
	fingers := helixOf(0, -fingerBury, fingerLen)
	if join == "snap" {
		fingers = fingers.Union(ridges(fingerLen, -1)).Cut(tipChamfer(fingerLen, -1))
	}
	return knob.Union(fingers)
}

// fidgetNut: knob with the finger slots through it and a bore down the
// middle, built where it sits seated at the bottom: on the key's nubs,
// bottom face at nubH. (Exported with its bottom at 0.)
func fidgetNut() *solid.Solid {
	slots := helixProf(slotProf(slotClr), fingerCount, nubH-1, nubH+nutKnobT+1)
	bore := solid.Cylinder(nutKnobT+2, nutBoreD()/2, 0).CenterAt(v3.XYZ(0, 0, nubH+nutKnobT/2))
	nut := knobAt(nutKnobT, nubH, seatRound, seatRound, true, true).Cut(slots, bore)
	if spokes {
		nut = nut.Cut(spokeWindows(nubH, nutKnobT))
	}
	return nut
}

// The spoked nut, -spokes (user, 2026-09-29: "spiral spokes that
// initiate at the contact pads, then radiate out leaving 5-10 mm of
// solid circle not counting the knurling ... print this solid ... behave
// more like a flywheel"). Windows through the whole thickness between
// the slot hub (the slots' relieved walls plus hubWall) and a solid ring
// rimSolid wide inside the strand band, so what is left is a rim, a hub
// and spokes. One spoke per flank pad (the pads that lift the nut),
// spokeW wide, curved spokeSweep across the window band, and the whole
// pattern twisted through the thickness at the strands' law, phased so
// the spoke roots sit on the pads at the nut's mid-height and the
// spokes flow into the rim's swirl. Window corners rounded windowRound.
// Printed solid, the mass sits in the rim: more inertia for the weight.
var spokes = true

const (
	hubWall     = 2.5
	rimSolid    = 3.5
	spokeW      = 3.5
	spokeSweep  = 40.0
	windowRound = 0.8
)

// spokeWindows is the windows to cut from a nut z0..z0+t.
func spokeWindows(z0, t float64) *solid.Solid {
	rHub := chanFloor() - chanClr + slotClr + padRelief + hubWall // past the relieved channel apex
	rRim := knobD/2 - strandThick - rimSolid
	// the flank pads' angles in the finger frame
	a := fingerArcDeg / 2 * math.Pi / 180
	midR, capR := (fingerRIn+fingerROut)/2, (fingerROut-fingerRIn)/2
	on := (90 - padFlankDeg) * math.Pi / 180
	flank := v2.XY(midR*math.Cos(a)+capR*math.Cos(a+on), midR*math.Sin(a)+capR*math.Sin(a+on))
	padDeg := math.Atan2(flank.Y, flank.X) * 180 / math.Pi
	spoke := func(deg float64) *shape.Shape {
		// a curved bar from inside the hub to inside the ring, its
		// centreline sweeping spokeSweep across the band
		var left, right []v2.Vec
		for i := 0; i <= 16; i++ {
			f := float64(i) / 16
			r := rHub - 1 + f*(rRim-rHub+2)
			th := (deg + spokeSweep*f) * math.Pi / 180
			half := spokeW / 2 / r
			left = append(left, v2.XY(r*math.Cos(th+half), r*math.Sin(th+half)))
			right = append(right, v2.XY(r*math.Cos(th-half), r*math.Sin(th-half)))
		}
		for i := len(right) - 1; i >= 0; i-- {
			left = append(left, right[i])
		}
		// wind the same way whichever way the spoke sweeps (the winding
		// shape.Polygon reads as solid is the one the +sweep spoke had, a
		// negative signed area); the other way is inside out
		area := 0.0
		for i := range left {
			j := (i + 1) % len(left)
			area += left[i].X*left[j].Y - left[j].X*left[i].Y
		}
		if area < 0 {
			for i, j := 0, len(left)-1; i < j; i, j = i+1, j-1 {
				left[i], left[j] = left[j], left[i]
			}
		}
		return shape.Polygon(left)
	}
	band := shape.Circle(rRim).Cut(shape.Circle(rHub))
	// every finger's two spokes, then one cut: a union of each finger's
	// windows would leave no spoke standing anywhere
	allSpokes := spoke(padDeg).Union(spoke(-padDeg)).RotateUnion(fingerCount, shape.Rotate2d(360/float64(fingerCount)))
	windows := band.Cut(allSpokes).Offset(-windowRound).Offset(windowRound) // corners rounded
	zc := z0 + t/2
	ks := kStrandDegPerMM()
	return solid.TwistExtrude(windows.Rotate(-kDegPerMM*zc).SDF2, t+2, ks*(t+2)).
		Correct(twistCorrection(windows)).
		CenterAt(v3.XYZ(0, 0, zc))
}

// fidgetCap: end knob with blind pockets for the finger tips, built in the
// key's frame (underside at fingerLen − capPocketD) so the pockets are the
// fingers' own helix; exported flipped, pockets up. With the snap: the
// channels, the mouths flared, the tabs cut free and the lips on them.
func fidgetCap() *solid.Solid {
	z0 := fingerTop()
	cap := knobAt(capKnobT, z0, seatRound, seatRound, true, true).Union(nubs(z0, -1))
	pockets := helixProf(pocketProf(capClr), fingerCount, z0-1, fingerLen+pocketRelief)
	if join == "snap" {
		if tabT <= 0 { // no spring: the lip on a rigid wall
			return cap.Cut(pockets, mouthFlare(z0, 1)).Union(lips(z0, 1, lipSnap))
		}
		return cap.Cut(pockets, mouthFlare(z0, 1), tabSlots(z0, 1)).Union(lips(z0, 1, lipSnap))
	}
	return cap.Cut(pockets)
}

// fidgetHelix is the standalone version's helix: the fingers alone, a cap
// pocket's worth longer at the bottom so a second cap takes that end
// too (user: "the bottom becomes another cap, and the helix just fits
// into both sides"). Three separate helical bars, exported standing on
// the bed; they print like springs, on a brim. Same nut, same cap twice.
func fidgetHelix() *solid.Solid { return fingersN(fingerCount) }

// fingersN is the standalone helix with n fingers, standing on the bed,
// a pocket's depth past each cap face; with the snap joint its ends carry
// the ridges and the tip chamfers.
func fingersN(n int) *solid.Solid {
	f := helixN(n, 0, -capPocketD, fingerLen)
	if join == "snap" {
		f = f.Union(ridgesN(n, -capPocketD, 1), ridgesN(n, fingerLen, -1)).
			Cut(tipChamferN(n, -capPocketD, 1), tipChamferN(n, fingerLen, -1))
	}
	return f.BottomAt(0)
}

// fidgetFinger is one finger of the standalone helix, the part that is
// the same in the double and the triple: print these in bulk, in any
// colours, and the caps and nut decide whether two or three make a
// fidget (user: "the helixes themselves are the same for 2x or 3x").
func fidgetFinger() *solid.Solid { return fingersN(1) }

// ridges is the ridge on every finger, ridgeFrom to ridgeTo back from
// the finger's end at zEnd (the finger running away in direction dir).
func ridges(zEnd, dir float64) *solid.Solid { return ridgesN(fingerCount, zEnd, dir) }

// ridgesN is ridges for n fingers. With the asymmetric lip the ridge's
// mouth-side end (ridgeTo from the tip, the end that meets the lip's
// exit face coming out) is cut by the same plane the lip's face lies in,
// at lipExitDeg to the helix path, so the two meet face on face; the
// tip-side end, which rides the lip's sphere going in, stays square.
func ridgesN(n int, zEnd, dir float64) *solid.Solid {
	a, b := zEnd+dir*ridgeFrom, zEnd+dir*ridgeTo
	if lipShape == "sym" {
		return helixProf(fingerProf(0), n, math.Min(a, b), math.Max(a, b))
	}
	// one finger's ridge, a millimetre longer toward the mouth, then the cut
	b2 := zEnd + dir*(ridgeTo+1)
	ridge := helixProf(fingerProf(0), 1, math.Min(a, b2), math.Max(a, b2))
	e, keep := ridgeExitPlane(zEnd, dir)
	// explicit copies: the cut ridge's bounding box reads wider than a
	// third of a turn, which the folding RotateCopyZ refuses
	return ridge.CutPlane(e, keep).RotateUnionZ(n, solid.RotateZMatrix(360/float64(n)))
}

// ridgeExitPlane is the plane that ends a finger's ridge on its mouth
// side: through the ridge's crest at ridgeTo from the tip (finger 0, its
// centre at −k·z), tilted lipExitDeg to the helix path; the normal
// returned points into the ridge (deeper, and inward), the side to keep.
func ridgeExitPlane(zEnd, dir float64) (e, keep v3.Vec) {
	z := zEnd + dir*ridgeTo
	th := -kDegPerMM * z * math.Pi / 180
	r := fingerROut + ridgeH
	e = v3.XYZ(r*math.Cos(th), r*math.Sin(th), z)
	kr := kDegPerMM * math.Pi / 180 * r
	tangent := v3.XYZ(kr*math.Sin(th), -kr*math.Cos(th), 1).Normalize() // along the helix as z rises
	path := tangent.MulScalar(-dir)                                     // deeper into the pocket: toward the tip
	out := v3.XYZ(math.Cos(th), math.Sin(th), 0)                        // radially outward, toward the channel floor
	b := lipExitDeg * math.Pi / 180
	keep = path.MulScalar(math.Sin(b)).Add(out.MulScalar(-math.Cos(b)))
	return
}

// tabSlots is the U cut around each pocket's tab, tabH deep from the
// cap's face at zFace (the pockets running in direction dir).
func tabSlots(zFace, dir float64) *solid.Solid { return tabSlotsN(fingerCount, zFace, dir) }

// tabSlotsN is tabSlots for n pockets.
func tabSlotsN(n int, zFace, dir float64) *solid.Solid {
	a, b := zFace-dir, zFace+dir*tabH
	return helixProf(tabProf(), n, math.Min(a, b), math.Max(a, b))
}

// lips is the lip on every tab: a sphere on the channel floor, snap +
// chanClr proud of it, lipZ in from the face at zFace, clipped to the
// tab so it does not fill the slot behind.
func lips(zFace, dir, snap float64) *solid.Solid { return lipsN(fingerCount, zFace, dir, snap) }

// lipShape, -lip: "sym" is one sphere of lipR, the same ramp both ways,
// so the cap comes off with the twist that put it on. "asym" is a
// sphere of lipRMouth, a long shallow ramp the ridge climbs going in,
// cut on the inside by a flat face through the crest at lipExitDeg to
// the helix path, the steeper face it has to climb coming out. Same
// crest, same -snap; the radius sets the entry force, the angle the
// exit force, and 90 is a latch (user, 2026-10-01: "I suspect that we
// will want the lip asymmetric"; a second, small sphere was the exit
// first and looked like a wart).
var (
	lipShape   = "bar"
	lipExitDeg = 80.0
	lipRampDeg = 30.0
)

// The bar lip, -lip bar: a flat-topped bar across the tab's whole width,
// lipCrestL long along the helix path at the crest, a lipRampDeg ramp
// up from the mouth and a lipExitDeg face down on the inside (user,
// 2026-10-02, from the cutaway: "that tiny latch on the spring is just
// barely contacting the nub at all ... the latch seems too small and
// rounded"). Built as a box cut by the two planes and confined like the
// others. With -tab 0 there are no tab slots and the bar stands on a
// rigid wall: a pure interference fit, the ridge squeezing past.
const lipCrestL = 0.8

const lipRMouth = 2.5

// lipsN is lips for n pockets.
func lipsN(n int, zFace, dir, snap float64) *solid.Solid {
	z := zFace + dir*lipZ
	lipH := snap + chanClr
	crest := v3.XYZ(chanFloor()-lipH, 0, z) // the crest, on the channel's centre ray
	var lip *solid.Solid
	if lipShape == "bar" {
		kr := kDegPerMM * math.Pi / 180 * chanFloor()
		path := v3.XYZ(0, -kr*dir, dir).Normalize() // deeper into the pocket
		out := v3.XYZ(1, 0, 0)                      // toward the channel floor
		be, br := lipExitDeg*math.Pi/180, lipRampDeg*math.Pi/180
		deepEdge := crest.Add(path.MulScalar(lipCrestL / 2))
		mouthEdge := crest.Add(path.MulScalar(-lipCrestL / 2))
		exitKeep := path.MulScalar(-math.Sin(be)).Add(out.MulScalar(math.Cos(be)))
		rampKeep := path.MulScalar(math.Sin(br)).Add(out.MulScalar(math.Cos(br)))
		lip = solid.Box(v3.XYZ(lipH+1, tabW+2, 8), 0).CenterAt(v3.XYZ(chanFloor()-lipH+(lipH+1)/2, 0, z)).
			CutPlane(deepEdge, exitKeep).CutPlane(mouthEdge, rampKeep)
	} else if lipShape == "asym" {
		// the helix path through the crest, in the finger's frame (the
		// finger's centre on +x): tangential −r·k per mm of z, with dir
		kr := kDegPerMM * math.Pi / 180 * chanFloor()
		path := v3.XYZ(0, -kr*dir, dir).Normalize() // deeper into the pocket
		// the exit face: through the crest, descending toward the floor
		// (+x) at lipExitDeg to the path; what is kept lies on its mouth
		// side and under it
		b := lipExitDeg * math.Pi / 180
		face := path.MulScalar(-math.Sin(b)).Add(v3.XYZ(math.Cos(b), 0, 0))
		lip = solid.Sphere(lipRMouth).CenterAt(v3.XYZ(chanFloor()-lipH+lipRMouth, 0, z)).CutPlane(crest, face)
	} else {
		lip = solid.Sphere(lipR).CenterAt(v3.XYZ(chanFloor()-lipH+lipR, 0, z))
	}
	// confined: to the tab (not into the slot behind it), to the pocket's
	// own helical volume (not into the side slots or the wall), and to
	// below the face (the mouth-side sphere of the asymmetric lip reaches
	// 2.5 mm each way and came out of the mouth as a blob)
	// with -tab 0 the lip stands on the wall, buried 2.5 into it; on a tab
	// it stops 0.1 short of the tab's back face (at max(tabT, 2.5) the
	// bar's corners came through a 1.6 tab and bridged the slot behind it)
	wall := 2.5
	if tabT > 0 {
		wall = tabT - 0.1
	}
	tab := solid.Cylinder(2*lipRMouth+8, lensR()+chanClr+wall, 0).CenterAt(v3.XYZ(lensC(), 0, z))
	placed := lip.Intersect(tab).RotateCopyZ(n).RotateZ(-kDegPerMM * z)
	a, b := zFace-dir, zFace+dir*(capPocketD+pocketRelief)
	pocket := helixProf(pocketProf(capClr), n, math.Min(a, b), math.Max(a, b))
	// and into the tab's own body, so the lip's base is buried in it
	// rather than lying on its face (a cutaway meshed the lip as a loose
	// piece)
	rChan := lensR() + chanClr
	half := math.Asin(tabW/2/rChan) * 180 / math.Pi
	ta, tb := zFace-dir, zFace+dir*tabH
	tabBody := helixProf(sector(v2.XY(lensC(), 0), rChan-0.3, rChan+wall, -half, half), n, math.Min(ta, tb), math.Max(ta, tb))
	return placed.Intersect(pocket.Union(tabBody)).CutPlane(v3.XYZ(0, 0, zFace+dir*0.4), v3.XYZ(0, 0, dir))
}

// mouthFlare is the flare cut at a pocket mouth at zMouth, the pocket
// running in direction dir: a quarter round of mouthR on the mouth edge,
// as steps mouthStep deep, each as wide as the round is at its shallow
// end.
func mouthFlare(zMouth, dir float64) *solid.Solid { return mouthFlareN(fingerCount, zMouth, dir) }

const mouthStep = 0.2

// mouthFlareN is mouthFlare for n pockets.
func mouthFlareN(n int, zMouth, dir float64) *solid.Solid {
	var steps []*solid.Solid
	for d := 0.0; d < mouthR-mouthStep/2; d += mouthStep {
		w := mouthR - math.Sqrt(mouthR*mouthR-(mouthR-d)*(mouthR-d)) // the round's width at depth d
		a, b := zMouth-dir, zMouth+dir*(d+mouthStep)
		steps = append(steps, helixProf(pocketProf(capClr+w), n, math.Min(a, b), math.Max(a, b)))
	}
	return steps[0].Union(steps[1:]...)
}

// tipChamfer is what to cut from a finger tip at zEnd (the finger running
// away in direction dir) to narrow it: the shell between the section and
// the section shrunk by tipCut/2 over the last 0.8 mm, and by tipCut over
// the last 0.4.
func tipChamfer(zEnd, dir float64) *solid.Solid { return tipChamferN(fingerCount, zEnd, dir) }

// tipChamferN is tipChamfer for n fingers.
func tipChamferN(n int, zEnd, dir float64) *solid.Solid {
	shell := func(shrink, from, to float64) *solid.Solid {
		lo, hi := math.Min(from, to), math.Max(from, to)
		return helixN(n, 0, lo, hi).Cut(helixN(n, -shrink, lo-1, hi+1))
	}
	// each shell runs from 1 mm past the tip back into the finger
	return shell(tipCut/2, zEnd-dir, zEnd+dir*0.8).Union(shell(tipCut, zEnd-dir, zEnd+dir*0.4))
}

// nutTravel is how far the nut can rise, from seated on the key's nubs to
// seated on the cap's.
func nutTravel() float64 { return fingerLen - capPocketD - nutKnobT - 2*nubH }

// nubs is the ring of spherical nubs standing nubH proud of a face at
// zFace, pointing up (dir +1) or down (−1).
func nubs(zFace, dir float64) *solid.Solid {
	ball := solid.Sphere(nubRad).CenterAt(v3.XYZ(nubR, 0, zFace-dir*(nubRad-nubH)))
	return ball.RotateCopyZ(nubN)
}

// Coupons (fit checks before the full prints, all plain discs, no knurl):
//   - stub: a Ø24 × 4 disc with 24 mm of fingers, enough to pass a nut
//     slice and reach the cap slice's pockets;
//   - nut ladder: three Ø26 × 6 slices with the slots at slotClr − 0.05,
//     slotClr, slotClr + 0.05, marked by 1/2/3 notches on the rim, laid
//     out along x in one STL;
//   - cap ladder: three Ø26 × 6 slices with the pockets at capClr − 0.05,
//     capClr, capClr + 0.05, 5 deep, notched 1/2/3 like the nut ladder;
//   - joint: the snap joint on its own, a 25 mm segment of one finger and
//     a block with a single pocket for it, the block the pocket's own
//     outline with a couponWall wall around it on the same twist, nothing
//     more (user: "one short segment, just enough to grab onto, of one
//     finger, a single pocket to try pressing and threading into", then
//     "the socket coupon is very wasteful, let's trim the excess");
//   - snap ladder: the same segment with three blocks, their lips at
//     snap − 0.1 / snap / snap + 0.1, notched 1/2/3 on the inner flank.
const (
	couponDiscD   = 26.0
	couponDiscT   = 6.0
	couponStubD   = 24.0
	couponStubT   = 4.0
	couponFingerL = 24.0
	couponNotchW  = 1.5
	couponPitch   = 32.0
	couponJointL  = 25.0 // the joint coupon's finger segment
	couponWall    = 3.5  // the joint coupon's wall around its pocket
	couponBlockT  = 13.0 // the joint coupon's block: the tab slot (tabH 10) and a 3 mm floor
	pocketRelief  = 0.2  // the pocket floor sits this much past the finger end: one layer (0.3 until 2026-12-24; it is free travel for the seated cap)
)

func fidgetCouponStub() *solid.Solid {
	stub := solid.Cylinder(couponStubT, couponStubD/2, 0.5).TopAt(0).
		Union(helixOf(0, -fingerBury, couponFingerL))
	if join == "snap" {
		return stub.Union(ridges(couponFingerL, -1)).Cut(tipChamfer(couponFingerL, -1))
	}
	return stub
}

// fidgetCouponSnap: the joint coupon's segment with three of its blocks,
// the lips at lipSnap − 0.1 / lipSnap / lipSnap + 0.1, notched 1/2/3.
// Exported pockets up, the segment standing.
func fidgetCouponSnap() *solid.Solid {
	parts := []*solid.Solid{couponJointSegment().TranslateX(-couponPitch * 1.5)}
	for i, snap := range []float64{lipSnap - 0.1, lipSnap, lipSnap + 0.1} {
		block := couponJointBlock(snap, i+1).RotateX(180).BottomAt(0) // pocket up, like the cap
		parts = append(parts, block.TranslateX(couponPitch*float64(i)-couponPitch/2))
	}
	return parts[0].Union(parts[1:]...)
}

// couponNotches, -notches: identification notches on a joint or cutaway
// coupon block, so a test set printed together can be told apart.
var couponNotches = 0

// fidgetCouponJoint: the snap joint alone. A couponJointL segment of a
// single finger, the ridge and the tip chamfer at its top, standing on
// the bed; beside it a block with one pocket for it, the lead-in at the
// mouth, the channel, the tab and its lip at lipSnap, pocket up. Push and
// twist the segment in; if it clicks and holds, that is the -snap for
// the caps.
func fidgetCouponJoint() *solid.Solid {
	return couponJointBlock(lipSnap, couponNotches).RotateX(180).BottomAt(0). // pocket up, like the cap
											Union(couponJointSegment().TranslateX(couponPitch))
}

// fidgetCouponCutaway is the joint coupon's block halved along the
// finger's own helix: the half-plane through the axis and the finger's
// centre ray, swept on the twist law, so the tab and the lip are
// bisected along their centrelines at every depth and stay rooted (a
// flat cut severed the tab's top from its root 65° away). The segment
// beside it: push it into the half pocket and look at the lip and the
// ridge in section (user: "whether the nub is actually getting all the
// way under the latch"). The block alone; coupon_segment is the finger.
func fidgetCouponCutaway() *solid.Solid {
	keep := shape.Rect(v2.XY(80, 40), 0).CenterAt(v2.XY(0, -20)) // y ≤ 0 in the finger's frame
	halfSpace := helixProf(keep, 1, -1, couponBlockT+1)
	return couponJointBlock(lipSnap, couponNotches).Intersect(halfSpace).RotateX(180).BottomAt(0)
}

// couponJointSegment is the joint coupon's finger, z 0 to couponJointL,
// the snap end at the top.
func couponJointSegment() *solid.Solid {
	return helixN(1, 0, 0, couponJointL).
		Union(ridgesN(1, couponJointL, -1)).
		Cut(tipChamferN(1, couponJointL, -1))
}

// couponJointBlock is the joint coupon's pocket in the cap's frame: the
// mouth at z 0 flared to mouthR, the pocket running up to capPocketD +
// pocketRelief, the tab slots to tabH, the lip snap proud of the ridge. The body is the
// pocket's outline grown by couponWall on the finger's own twist,
// couponBlockT tall: a wall of one thickness around the pocket, no disc.
// notches marks the ladder on the block's inner flank at the mouth.
func couponJointBlock(snap float64, notches int) *solid.Solid {
	body := helixProf(fingerProf(0).Offset(couponWall), 1, 0, couponBlockT)
	block := body.Cut(helixProf(pocketProf(capClr), 1, -1, capPocketD+pocketRelief), mouthFlareN(1, 0, 1))
	if tabT > 0 {
		block = block.Cut(tabSlotsN(1, 0, 1))
	}
	block = block.Union(lipsN(1, 0, 1, snap))
	for i := 0; i < notches; i++ {
		notch := solid.Box(v3.XYZ(2, couponNotchW, 2), 0).
			CenterAt(v3.XYZ(fingerRIn-couponWall, 2.5*float64(i)-2.5*float64(notches-1)/2, 0))
		block = block.Cut(notch)
	}
	return block
}

func couponSlice(prof *shape.Shape, blindDepth float64, n int) *solid.Solid {
	disc := solid.Cylinder(couponDiscT, couponDiscD/2, 0.5).BottomAt(0)
	z0, z1 := -1.0, couponDiscT+1
	if blindDepth > 0 {
		z1 = blindDepth
	}
	cut := helixProf(prof, fingerCount, z0, z1)
	for i := 0; i < n; i++ {
		notch := solid.Box(v3.XYZ(4, couponNotchW, 2), 0).
			CenterAt(v3.XYZ(couponDiscD/2, 0, couponDiscT)).
			RotateZ(90 + 12*float64(i))
		disc = disc.Cut(notch)
	}
	return disc.Cut(cut)
}

func fidgetCouponNuts() *solid.Solid {
	var parts []*solid.Solid
	for i, clr := range []float64{slotClr - 0.05, slotClr, slotClr + 0.05} {
		parts = append(parts, couponSlice(slotProf(clr), 0, i+1).TranslateX(couponPitch*float64(i-1)))
	}
	return parts[0].Union(parts[1:]...)
}

func fidgetCouponCap() *solid.Solid {
	var parts []*solid.Solid
	for i, clr := range []float64{capClr - 0.05, capClr, capClr + 0.05} {
		parts = append(parts, couponSlice(pocketProf(clr), 5.0, i+1).TranslateX(couponPitch*float64(i-1)))
	}
	return parts[0].Union(parts[1:]...)
}

func main() {
	res := flag.Float64("res", 20, "mesh resolution (cells per mm along the longest axis)")
	decimate := flag.Float64("decimate", 0.9, "decimation factor, 0 = off")
	// The facets you see come from decimation, not the mesher: it keeps
	// triangles only where the surface would stray more than this from
	// the true one, and at 0.05 mm a Ø52 crest breaks into ~3 mm flats
	// (user: "we have a lot of facets, I'd like something very smooth").
	deviation := flag.Float64("deviation", 0.01, "decimation's max deviation from the true surface, mm; smaller = more triangles, smoother")
	coupons := flag.Bool("coupons", false, "also export the fit coupons (stub, nut ladder, cap slice)")
	flute := flag.Float64("flute", fluteDepth, "rim flute depth in mm below the Ø52 crest (the V's floor)")
	rimF := flag.String("rim", rim, `rim: "strand" (copies of the finger's section round the rim), "blade" (the fingers continued to the edge) or "flute" (the V-knurl)`)
	strandsF := flag.Int("strands", strandN, "how many strands round the rim (-rim strand)")
	bandF := flag.Float64("faceband", faceBand, "core thickness left at the rim between the two face slopes, mm; 0 = flat faces (-rim strand)")
	botF := flag.Float64("facebot", faceBotDeg, "the core faces' slope and the bed-face chamfer, degrees off horizontal (-rim strand)")
	filletF := flag.Float64("fillet", grooveFillet, "blend where a groove floor meets a strand, k (see grooveFillet); 0 = sharp (-rim strand)")
	edgeF := flag.Float64("edge", edgeRound, "blend on the loft, chamfer and core-face edges, mm on the core (-rim strand)")
	loftF := flag.Float64("loft", strandLoft, "how far a strand's top drops to the rim, mm; 0 = flat tops (-rim strand)")
	finsF := flag.Int("fins", finCount, "how many fins around the wheel (-rim blade)")
	finF := flag.String("fin", finShape, `fin section: "wedge" (finger's rays, -finarc), "pill" (finger's section rule, -finarc) or "bar" (finger's 12 mm at one width)`)
	finArcF := flag.Float64("finarc", finArc, "fin width in degrees, for -fin wedge and pill")
	finOffF := flag.Float64("finoff", finOff, "wedge sides pushed out from their rays, mm (2 with -finarc 60 = the finger's own side lines)")
	finLeadF := flag.Float64("finlead", finLead, "the fins' lead in mm; 0 = hold a finger's rim angle instead, snapped to the seats (-rim blade)")
	hubF := flag.Float64("hub", hubD, "diameter of the cylinder the fins stand on, mm (-rim blade)")
	nubsF := flag.Int("nubs", nubN, "spherical nubs on each seat face (key top, cap underside)")
	nubF := flag.Float64("nub", nubH, "how far a nub stands proud, mm")
	joinF := flag.String("join", join, `caps: "snap" (twist-on helical pockets, a ridge on the finger under a sprung lip in the cap) or "pocket" (plain twist-on helical pockets)`)
	lipF := flag.String("lip", lipShape, `the cap's lip: "bar" (a flat bar across the tab, a ramp in, a flat face out), "asym" (a sphere in, a flat face out) or "sym" (one sphere, off with the twist that put it on)`)
	rampF := flag.Float64("ramp", lipRampDeg, "with -lip bar: the entry ramp's angle to the helix path, degrees")
	tabF := flag.Float64("tab", tabT, "the cap tab's thickness, mm; 0 = no tab slots, the lip on a rigid wall (a pure interference fit)")
	tabhF := flag.Float64("tabh", tabH, "the cap tab's depth from the mouth (its root), mm")
	lipzF := flag.Float64("lipz", lipZ, "the cap lip's crest from the mouth, mm; deeper is less play, until the ridge cannot get past it")
	tagF := flag.String("tag", "", "appended to the coupon file names, e.g. e90_s0.5")
	notchF := flag.Int("notches", 0, "identification notches on the joint and cutaway coupon blocks' inner edge at the mouth")
	exitF := flag.Float64("exit", lipExitDeg, "with -lip asym: the exit face's angle to the helix path, degrees; 90 is a latch")
	spokesF := flag.Bool("spokes", spokes, "windows through the nut between the slot hub and the rim ring, one curved spoke per flank pad; print the nut solid")
	travelF := flag.Float64("travel", travelWant, "the nut's travel we are after, mm; 120 for the long one")
	suffixF := flag.String("suffix", "", "appended to every file name, e.g. long")
	thickF := flag.Float64("thick", fingerThick, "the fingers' radial thickness, mm (the helix stays on its Ø16 mid circle)")
	padsF := flag.Float64("pads", padW, "the nut touches the fingers only on pads this wide (mm) at each flank and twice on the outer arc, the wall cut back 0.5 elsewhere; 0 = plain slots")
	snapF := flag.Float64("snap", lipSnap, "the cap lips' interference with the finger ridges, mm; coupon_snap prints snap−0.1 / snap / snap+0.1, coupon_joint prints snap")
	capF := flag.Float64("cap", capClr, "cap pocket clearance around the finger tips, mm (negative = interference); the coupon ladder prints cap−0.05 / cap / cap+0.05")
	slotF := flag.Float64("slot", slotClr, "nut slot clearance around the fingers, mm; the coupon ladder prints slot−0.05 / slot / slot+0.05")
	roundF := flag.Float64("round", seatRound, "roll-over on every wheel face, mm")
	only := flag.String("only", "", "comma-separated parts to export: key,nut,cap,helix,finger,cap_glue,nut_ladder,coupon_stub,coupon_nuts,coupon_cap,coupon_snap,coupon_joint,coupon_block,coupon_segment,coupon_cutaway (empty = every printable part; -coupons adds the coupons)")
	fingersF := flag.Int("fingers", fingerCount, "fingers in the helix: 3 (out/triple) or 2 for the double helix (out/double)")
	flag.Parse()
	if *rimF == "flute" && *flute > fluteMax() {
		fmt.Printf("fidget: -flute %.1f would leave under 2 mm of nut wall; the deepest that fits is %.2f\n", *flute, fluteMax())
		return
	}
	if *rimF != "strand" && *rimF != "blade" && *rimF != "flute" {
		fmt.Printf("fidget: -rim %q is none of strand, blade, flute\n", *rimF)
		return
	}
	strandN, faceBand, faceBotDeg, strandLoft, grooveFillet, edgeRound = *strandsF, *bandF, *botF, *loftF, *filletF, *edgeF
	nubN, nubH = *nubsF, *nubF
	fingerCount = *fingersF
	setFingerThick(*thickF)
	spokes, travelWant = *spokesF, *travelF
	lockTravel()
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["strands"] {
		strandN = strandsForFingers()
	}
	if !set["fins"] {
		finCount = fingerCount
	}
	deriveFrame()
	// Output: out/<variant>/ holds every file a listing prints, out/dev/
	// <variant>/ the coupons and test prints. The variant is the finger
	// count (double, triple) plus -suffix (long, mini).
	variant := map[int]string{2: "double", 3: "triple"}[fingerCount]
	if variant == "" {
		variant = fmt.Sprintf("%dx", fingerCount)
	}
	if *suffixF != "" {
		variant += "_" + *suffixF
	}
	dir, dev := filepath.Join("out", variant), filepath.Join("out", "dev", variant)
	for _, d := range []string{dir, dev} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fmt.Println("fidget:", err)
			return
		}
	}
	file := func(part string) string { return filepath.Join(dir, part+".stl") }
	devFile := func(part string) string {
		if *tagF != "" {
			part += "_" + *tagF
		}
		return filepath.Join(dev, part+".stl")
	}
	slotClr, capClr, fluteDepth, knurlRoot, seatRound = *slotF, *capF, *flute, knobD/2-*flute, *roundF
	join, lipSnap, padW, lipShape, lipExitDeg, lipRampDeg, tabT, tabH, lipZ, couponNotches = *joinF, *snapF, *padsF, *lipF, *exitF, *rampF, *tabF, *tabhF, *lipzF, *notchF
	rim, hubD, finCount, finLead, finShape, finArc, finOff = *rimF, *hubF, *finsF, *finLeadF, *finF, *finArcF, *finOffF
	want := func(name string) bool {
		if *only == "" {
			return !strings.HasPrefix(name, "coupon_") || *coupons
		}
		for _, n := range strings.Split(*only, ",") {
			if strings.TrimSpace(n) == name {
				return true
			}
		}
		return false
	}
	start := time.Now()
	if want("key") {
		fidgetKey().STL(file("key"), *res, *decimate, *deviation)
	}
	if want("nut") {
		fidgetNut().BottomAt(0).STL(file("nut"), *res, *decimate, *deviation)
	}
	if want("cap") {
		fidgetCap().RotateX(180).STL(file("cap"), *res, *decimate, *deviation) // pockets up
	}
	if want("helix") {
		fidgetHelix().STL(file("helix"), *res, *decimate, *deviation)
	}
	if want("finger") {
		fidgetFinger().STL(file("finger"), *res, *decimate, *deviation) // the same part in the double and the triple at one travel
	}
	if want("cap_glue") {
		// the plain twist-on cap, for anyone whose tab does not print: glue instead of click
		old := join
		join = "pocket"
		fidgetCap().RotateX(180).STL(file("cap_glue"), *res, *decimate, *deviation)
		join = old
	}
	if want("nut_ladder") {
		fidgetCouponNuts().STL(file("nut_ladder"), *res, *decimate, *deviation) // the fit ladder the description promises
	}
	if want("coupon_stub") {
		fidgetCouponStub().STL(devFile("coupon_stub"), *res, *decimate, *deviation)
	}
	if want("coupon_nuts") {
		fidgetCouponNuts().STL(devFile("coupon_nuts"), *res, *decimate, *deviation)
	}
	if want("coupon_snap") {
		fidgetCouponSnap().STL(devFile("coupon_snap"), *res, *decimate, *deviation) // flipped inside: pockets up, segment standing
	}
	if want("coupon_joint") {
		fidgetCouponJoint().STL(devFile("coupon_joint"), *res, *decimate, *deviation) // flipped inside: pocket up, segment standing
	}
	if want("coupon_block") {
		couponJointBlock(lipSnap, couponNotches).RotateX(180).BottomAt(0).STL(devFile("coupon_block"), *res, *decimate, *deviation) // the joint block alone, pocket up
	}
	if want("coupon_segment") {
		couponJointSegment().STL(devFile("coupon_segment"), *res, *decimate, *deviation) // the joint segment alone, standing
	}
	if want("coupon_cutaway") {
		fidgetCouponCutaway().STL(devFile("coupon_cutaway"), *res, *decimate, *deviation) // half a block: the lip and the ridge in section
	}
	if want("coupon_cap") {
		fidgetCouponCap().RotateX(180).STL(devFile("coupon_cap"), *res, *decimate, *deviation) // pockets up, like the cap
	}
	rimDesc := fmt.Sprintf("%d %s fins on lead %.0f (%.1f° at the rim, a finger's outer surface is %.1f°), hub Ø%.0f, bore Ø%.2f",
		finCount, finShape, 360/kFinDegPerMM(), math.Atan(360/kFinDegPerMM()/(math.Pi*knobD))*180/math.Pi,
		math.Atan(lead/(2*math.Pi*fingerROut))*180/math.Pi, hubD, nutBoreD())
	if rim == "flute" {
		rimDesc = fmt.Sprintf("flutes %.1f deep to Ø%.1f on lead %.1f", fluteDepth, 2*knurlRoot, 360/kKnurlDegPerMM())
	}
	if rim == "strand" {
		rimDesc = fmt.Sprintf("%d strands of the finger's section on lead %.1f (%.1f° at the rim, a finger's outer surface is %.1f°)",
			strandN, 360/kStrandDegPerMM(), math.Atan(360/kStrandDegPerMM()/(math.Pi*knobD))*180/math.Pi,
			math.Atan(lead/(2*math.Pi*fingerROut))*180/math.Pi)
	}
	fmt.Printf("fidget: %s in %v (fingers %.2f long, nut travel %.2f mm = %.2f turns; %s; faces rounded %.1f, %d nubs %.1f proud; caps %s, lip %s; nut pads %.1f, spokes %v)\n",
		dir, time.Since(start), fingerLen, nutTravel(), nutTravel()/lead, rimDesc, seatRound, nubN, nubH, join, lipShape, padW, spokes)
}
