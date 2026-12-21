# CLAUDE.md

Helix fidget toy in Go with fluent-sdfx (`main.go`, one package).

- Run everything from the repo root. `go run . -res 20` writes one
  variant's printable files to `out/triple/` (`-fingers 2`: `out/double/`,
  `-suffix long` appends); coupons and test prints go to
  `out/dev/<variant>/` with `-coupons` or `-only coupon_*`. `make build`
  (export.sh) does every variant at its first clean resolution and
  audits the lot. `out/` is gitignored.
- Use the fluent `solid`/`shape` API, degrees not radians. All helical
  solids go through `helixOf` / `knobAt` so they share one twist law.
- Before handing over an STL: `go test ./...` (SDF probes: nut sweep,
  clearances, cap fit, flute law) and `make check` (trimesh: strips the
  mesher's speck bodies under 1 mm², then watertight, one body, zero
  edges with ≠ 2 faces). A bad edge that survives the strip is the
  decimator's doubled edge: re-export that part one `-res` step away,
  or with `-deviation 0.03` (the 0.01 default forces it to keep slivers;
  0.03 is still far below a layer and cleared a nut that failed at every
  resolution). export.sh tries both. The octree mesher is not
  deterministic; the same part can come out clean or with specks on two
  runs.
- Fit numbers are measured, not guessed: the coupon ladder set the nut's
  0.33 slot clearance. Print coupons before changing a clearance.
