# helix_fidget

A fidget toy: a knob carrying three helical fingers, a second knob threaded
onto them that runs up and down as it turns, and an end cap glued onto the
finger tips so the two can never be separated.

Built with [fluent-sdfx](https://github.com/snowbldr/fluent-sdfx) (Go). Every
helical solid, fingers, nut slots, cap pockets, the rim flutes, is one
`TwistExtrude` law, so the parts agree at every height by construction.

## Parts

| STL | What | Print |
|---|---|---|
| `fidget_key.stl` | Ø52 wheel + three fingers, 84 mm | knob down, fingers up |
| `fidget_nut.stl` | Ø52 fluted knob with the finger slots (0.33 clr) and a Ø8 bore | flat |
| `fidget_cap.stl` | Ø52 fluted knob with blind pockets for the finger tips (0.05 press fit) | flat, pockets up |

PLA is fine. Assemble: nut onto the fingers from the tip end, then a drop
of CA in each cap pocket and twist the cap on until it bottoms. Keep the
nut parked at the key's knob while it cures.

## Build

```
make build          # every variant into out/<variant>/, coupons into out/dev/<variant>/, audited
go run . -res 20 -fingers 2      # one variant: the double, into out/double/
go run . -res 20                 # the triple, into out/triple/
go run . -res 20 -fingers 2 -travel 120 -suffix long   # the long double, out/double_long/
go run . -res 20 -coupons -only coupon_joint,coupon_snap  # test prints, out/dev/<variant>/
make test           # geometry tests: nut sweep, clearances, cap fit, flute law
make check          # trimesh audit of every STL under out/ (strips mesher specks, then watertight, bodies, no bad edges)
                    # a bad edge that survives is the decimator's: re-export one -res step away or with -deviation 0.03
```

Each `out/<variant>/` holds every file that listing prints: `key.stl`
(wheel + helix), `nut.stl`, `cap.stl` (print two for the standalone
set), `helix.stl` (the fingers alone, standing), `finger.stl` (one
finger, the same part in the double and the triple), `cap_glue.stl` (the
plain twist-on cap, for a printer whose tab does not print) and
`nut_ladder.stl` (the three-slice fit ladder). `out/dev/<variant>/` holds
the coupons: `coupon_joint`, `coupon_snap`, `coupon_stub`, `coupon_nuts`,
`coupon_cap`.

The mesher occasionally leaves a single doubled edge at one resolution;
`make check` finds it, then re-export that part with `-only <part>` one
resolution step up or down.

## Double helix version

`go run . -fingers 2` builds the same fidget on two fingers instead of
three, DNA-like, open enough to see straight through; the helix file
for the two-cap helix. Parts export as `fidget_*_2x.stl` beside the
triple's. The rim takes 10 strands (every fifth on a finger; the
spacing rule's 6 would leave the seat snap on a grid too coarse for the
finger's angle), and its own solved frame lands on the same travel,
60.75, on lead 98 (31.0° at the rim). The one cost: the nut rides two
slots, so it can rock a degree or two about the line through the
fingers, which the third finger prevents on the triple.

## Caps: snap or twist-on

`-join snap` (default): the twist-on cap's helical pockets with a
ridge-and-lip detent, no glue. Near each end of a finger a short ridge
(a lens 4 wide and 1 mm proud, filleted into the outer arc, 1 to 3 mm
back from the tip) stands on the outer arc. The nut's slots carry a
smooth channel of the same shape on their outer wall for it, so the nut
passes the ridges on assembly and never meets them in play; the cap's
pockets carry the same channel, and in the cap the channel's arch near
the mouth is a tab (1.6 mm thick, 3.9 wide, rooted 10 deep, cut free by
slots concentric with the arch) carrying a lip that stands `-snap`
(0.6 mm) into the ridge's path. The first tab, 1 × 2.9 × 9 with a 0.4
lip on a 0.6 ridge, was a 1.5 N spring with nothing to catch and
printed with no bite. Push and twist the cap on: the ridge rides under the lip,
the tab springs out and back, and the lip sits in front of the ridge.
The helix stops the cap pulling straight off, the lip stops it
unscrewing in play, the pocket carries the side loads. The pocket mouth
flares (a 0.8 mm quarter round in 0.2 mm steps) and a two-step chamfer narrows the
finger tip (0.25 then 0.5 over 0.8 mm) so they find each other.

The first snap was a bump on the pocket floor under a dimple in the
finger's end face. It printed with no hold at all: the last
half-millimetre of a screw-in is 1.26 mm of sideways travel per
millimetre of depth, so the end face crosses a floor bump almost
tangentially and a dimple wider than the bump swallows it. A detent on
a helix has to act radially, and something has to give radially; the
finger has 0.05 of room in its pocket and the cap wall is solid, hence
the tab.

Coupons: `-only coupon_joint` prints the joint alone, a 25 mm segment of
one finger and an 11 mm block with a single pocket for it (a 3.5 mm
wall around the pocket, the tab and lip, nothing more), to press and
twist together in the hand. `-only coupon_snap` prints the segment with
three blocks at snap − 0.1 / snap / snap + 0.1, notched 1/2/3 on the
inner flank; pass the click that holds as `-snap`. `-join pocket` is the
plain twist-on cap.

## Finger thickness

`-thick 5` (default; 4 for the first two weeks): the fingers' radial
thickness, on the same Ø16 mid circle. A helical finger is a coil
spring and its stiffness goes as thickness to the fourth power, so 5 mm
is 2.4 times stiffer than 4; the double helix was bendy at 4. Every
clearance is an offset normal to the surface and carries over. The
finger is the same length in every version because every version solves
its strand law at the triple's travel, and the wheels' strand rim keeps
the 4 mm section (ten 13 mm strands would close before the core of a
Ø52 wheel), so only the fingers change.

## Spoked nut

`-spokes` (default on): windows through the nut between the slot hub
(the relieved slot walls plus 2.5 mm) and a 3.5 mm solid ring inside the
strand band, leaving a rim, a hub and one curved spoke per flank pad,
the pattern twisted through the thickness at the strands' law so the
spokes flow into the rim's swirl. Print it solid: the mass sits in the
rim, more inertia for the weight, which helps if a flick is limited by
finger speed and hurts if it is limited by finger force. `-spokes=false`
is the plain nut.

## Long version

`-travel 120 -suffix long`: the same toy with twice the travel (the
fingers become a different part, so it is its own listing). `-suffix`
appends to every file name.

## Lip shape

`-lip bar` (default): a flat bar across the tab's full width, 0.8 mm
long at the crest, a `-ramp` (30°) climb from the mouth and a `-exit`
(80°) face on the inside, sitting right against the seated ridge's near
end (the cutaway showed 1 to 3 mm of play with the lip at 1.8 from the
mouth; `-lipz` is 2.7 now, which with a 0.2 pocket relief leaves the
seated cap about 0.27 mm of travel in depth). `-lip asym`: a sphere in, a flat face out.
`-lip sym`: one sphere, the same ramp both ways, so the cap comes off
with the twist that put it on. Same crest and `-snap` for all three.

The spring is the tab: `-tab` is its thickness (1.6; 0 cuts no slots
and leaves the lip on a rigid wall, a pure interference fit) and
`-tabh` its depth from the mouth (10, the root); the lever is `-tabh` minus
`-lipz`, so thickness counts as the cube and the lever as the inverse
cube. The tab is cut free under it as well as behind and beside it, all
the way to `-tabh` (until 2026-12-24 the channel under it stopped at the
pocket floor, so every tab was rooted at 6.3 and `-tabh` did nothing). `-tag` appends to coupon file names so a test set can
share a folder, `-notches` marks a block, and the joint coupon splits
into `coupon_block` (the pocket block alone, where every variable lives)
and `coupon_segment` (the finger piece, the same for every block except
a 90° latch, whose ridge end is cut square). `coupon_cutaway` is the
block halved along the helix through the lip, to see the ridge under it
with a segment pushed in:

```
go run . -res 20 -fingers 2 -lip asym -suffix asym -coupons -only coupon_block -snap 0.5 -tab 1.5 -notches 2 -tag 2_tab1.5
go run . -res 20 -fingers 2 -lip asym -suffix asym -coupons -only coupon_segment
```

## Nut slot pads

`-pads 3` (default): the nut touches the fingers only on pads 3 mm
across, one at each flank's tip (the surfaces that lift the nut) and two
on the outer arc at ±24° clear of the ridge channel, full nut thickness
so it cannot rock; everywhere else the slot wall is cut back 0.5 mm.
Sliding friction does not care about area, but binding does: three
slots pin the nut so a finger a few hundredths off nominal interferes,
slot and finger are the same helix at the same layer height so their
stairs can interlock, and every slot has a seam. The pads are the
answer to the 2x running freer than the 3x in the hand. `-pads 0` is the
plain slot; print nuts at 2 / 3 / 4 and count flicks to the top.

## Standalone version

Every variant folder has `helix.stl` (the fingers alone,
90 mm, a cap pocket longer at the bottom) with the same nut and the same
cap; print the cap twice, one for each end. The helix prints standing,
three separate springs on a brim. A cap turned end for end seats on the
fingers' bottom pocket with its knurl still on the strands' law, so the
nut lines up with it at the bottom seat exactly as at the top; that only
works because the strands' law is anchored so a strand centre sits on a
finger centre at every wheel's mid-height (`strandPhaseZ`), and a test
proves it on the flipped cap.

| part | prints | orientation |
|---|---|---|
| `fidget_helix.stl` | once | standing, on a brim |
| `fidget_finger.stl` | two or three | standing, on a brim; the same part in the double and the triple |
| `fidget_nut.stl` | once | flat |
| `fidget_cap.stl` | twice | flat, pockets up |

## Design numbers

- Fingers: annular-sector pills r 6–10 (4 mm thick, 2 mm caps), 60° of
  arc, lead 40 mm/turn, 81.75 mm long. Nut 14 mm. Nut travel 60.75 mm:
  solved, not declared (`solveFrame`), as the value nearest 60 at which
  the strand snap holds and the nut and the cap are each the same part
  turned end for end.
- Seats: six spherical nubs, Ø2, 0.5 mm proud on Ø24, on the key's top
  face and the cap's underside (`-nubs`, `-nub`). The nut lands on six
  points instead of bedding flat, so it cannot jam itself against the
  end wheels; its own faces stay flat and print on the bed.
- Rim, `-rim strand` (default): a knurl made of the helix itself. Nine
  copies of a finger's own section, 4 mm thick, 8.4 mm of arc between
  the cap centres, 2 mm caps, 12.4 mm across, stand the full 4 mm proud
  of a Ø44 core, spaced round the rim as the fingers are spaced (16.8 mm
  centre to centre; `-strands`), swept at the finger's outer-surface
  angle on lead 117 (35.6° at the rim against 32.5°), snapped so the nut's
  turn over its travel lands them on pitch at both seats. This is the
  rim that prints: the layer step at the rim is 0.33 mm, the fingers'
  own 0.31, and the overhang audit (faces past 60° from vertical, each
  part in its print frame) finds 13 / 3 / 13 mm² on key / nut / cap,
  against 1334 / 1578 / 1336 mm² for the fins on the fingers' lead. A
  test holds all of that. The wheel is one swirled lens: each copy runs
  in from the rim as a bar of the finger's width until the nine close up
  against each other at Ø36, so inside that it is solid; between the bars
  is the only cut, a groove that closes in width where the bars meet and
  in depth because its floor, the core's face, rises at 45° from a 4 mm
  band at the rim (`-faceband`, `-facebot`; steeper if that is what reaching
  the band from where the bars close takes) to full
  thickness right where the bars close, on both faces, so it prints
  either way up; the bars'
  own tops drop 2 mm to the rim (`-loft`), as a shallow loft on the face
  that prints upward and a 45° chamfer on the bed face (every face is a
  bed face now, so the loft is off unless a rim asks for it). Then it is
  smoothed: a blend where each groove floor meets a strand (`-fillet`
  0.6, which measures as a ~1.4 mm fillet, the strands' field
  understates distance, so the number is not the radius) and a 2 mm
  blend on every edge a cone leaves (`-edge`), so the grooves are U's
  that fade to dimples where the bars close and the loft rolls into the
  top over about ±3 mm. Every wheel is built past both faces and cut
  flat at the nominal planes (`bedExt` 1 mm on the bed side, `topExt` 0.5
  on the other): the blends pull the flat face beside a crease by up to
  0.3 mm, which had the first layer touching only in islands and the top
  face slicing into wandering terraces; each round is grown by its
  extension so the edge above the cut stays soft. Tests require ≥ 90 % of
  the footprint on the bed at 0.1 mm (95–96 %) and both faces at their
  plane to 0.02 mm on the plateau. Audit ~2 / 0.5 / 1.5 mm² on key / nut
  / cap.
- Rim, `-rim blade`: the finger's own section carried out to
  the wheel's edge as a wedge whose sides are the finger's own side
  lines, parallel to the rays through the ends of its flat outer face
  (±30°) and pushed out by the 2 mm cap radius, so each side runs the
  way the flat part runs and is tangent to the round shoulder where it is
  widest (`-fin wedge`, `-finarc 60 -finoff 2`), standing on a plain
  hub, `-hub` Ø24, that runs the knob's whole thickness and is a little
  bigger than the Ø20.7 the slots reach. The fins are on the fingers' own
  lead 40, so a fin IS its finger carried out: same section, same phase,
  same twist, one continuous flank from finger onto fin, and every part's
  fins in phase at every height with nothing to snap (the nut's turn as it
  travels is the fins' advance), a test seats the nut at each end and
  measures a fin's edge either side of the seat plane: 44.36° / 44.36°.
  `-finoff 0 -finarc 89` puts the sides back on rays through the axis
  tangent to the shoulders. One helix flattens with radius, so the
  flank that lies 32.5° off horizontal at Ø20 lies 13.8° at Ø52: each 0.2
  mm layer steps 0.82 mm sideways at the rim (the fingers' own 0.31), so
  the fins want support. `-finlead 0` trades that for the lead that holds
  the finger's angle at the rim (120 with three fins, 36.3°, 0.27 mm
  steps), steeper to print, but a slower, separate helix. `-fins` sets
  how many: bars of one width must open outward, so the count decides
  where they meet, 6 touch exactly at the hub's Ø24 edge, 9 or more
  overlap there into a continuous rim. On one lead a fin's thickness
  along its own helix is its angular width over the twist rate, so the
  fin is 79° at the hub (8.8 mm) easing to 69° at the rim (7.6 mm); rays
  through the axis could only match the flat face (60°, the shoulder
  standing 2.5 mm proud) or graze the shoulders (89°); `-fin bar` holds the finger's 12 mm across instead and thins to
  2.9 mm at the rim; `-fin pill` applies the finger's own arc-and-caps
  rule from hub to rim and is the fattest.
- Nut bore: Ø12.34, opened half a mm past the slots' own inner radius so
  the three helical cuts are open to it, daylight straight through the
  helix as it spins, with three webs left between them.
- Rim flutes, `-rim flute`: 8 V-grooves cut straight in at the rim,
  flanks aimed at the axis and meeting at a point, floored at Ø28 (12 mm deep) with a 1 mm
  round; crest and mouth each take half the pitch, crest edges rounded
  0.8. Cut at the fingers' outer-surface helix angle (~30°), lead snapped
  so the nut's turn over its travel lands them on pitch, the flutes line
  up across all three parts when the nut is seated at either end.
  `-flute` moves the depth; the nut is what limits it, since its slots
  reach Ø20.7 and the wall measures 2.9 mm at 12 deep (the flag refuses
  anything past 12.67).
- Knob faces: the whole outline, crests, flanks, groove floors, rolls
  over at a quarter-round (`twistRound`, measured against the analytic
  quarter-round in the tests): 2 mm on the assembly's two outer faces
  (`-round`), 0.5 mm on the seats, the key's top, both faces of the nut,
  the cap's underside (`-seatround`). A round erodes the outline by its
  own radius right at the face, and 2 mm there took a 12.6 mm fin down to
  8.6 where it had to run into its 12 mm finger; half a millimetre still
  kills the 14° razor where a flank meets the face at the rim.
- Cap pockets: 0.05 (`-cap`), a press fit that was glued. For a kit
  assembled by hand the cap has to hold by itself and unscrew with a
  twist; print the cap ladder (`-only coupon_cap`, three slices at
  cap − 0.05 / cap / cap + 0.05, negative being interference) on the
  stub and pass the one that grips.
- Clearances came from the coupon ladder: 0.20 bound, 0.30 ran free after
  working in; the nut uses 0.33.
