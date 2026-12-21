#!/bin/sh
# Export every variant at the first clean resolution and audit the lot.
# A part that meshes with a stray edge is re-exported one -res step
# away (the octree mesher is not deterministic). A refused export leaves
# no file and is reported. PYTHON needs trimesh, numpy, scipy.
set -u
PYTHON=${PYTHON:-python3}
RES=${RES:-20}
part() { # part <variant dir> <part> <go flags...>
  dir=$1; part=$2; shift 2
  case $part in coupon_*) f="out/dev/$dir/$part.stl";; *) f="out/$dir/$part.stl";; esac
  # a stray edge is the decimator's: first step the resolution, then
  # loosen its deviation (0.01 mm default; 0.03 is still far below a
  # layer), which cleared a nut that failed at every resolution
  for try in "$RES 0.01" "$((RES-1)) 0.01" "$((RES+1)) 0.01" "$RES 0.02" "$RES 0.03" "$((RES-1)) 0.03" "$((RES+1)) 0.03"; do
    set -- "$@"
    r=${try%% *}; dev=${try##* }
    rm -f "$f"
    go run . -res "$r" -deviation "$dev" -only "$part" "$@" >/dev/null 2>&1
    [ -f "$f" ] || { echo "$f: NOT EXPORTED (the exporter refused)"; return 1; }
    if "$PYTHON" check_mesh.py --fix "$f" >/dev/null 2>&1; then echo "$f clean at res $r, deviation $dev"; return 0; fi
    echo "$f: sliver at res $r, deviation $dev"
  done
  return 1
}
variant() { # variant <dir> <go flags...>
  dir=$1; shift
  for p in key nut cap helix finger cap_glue nut_ladder; do part "$dir" "$p" "$@"; done
  for p in coupon_joint coupon_snap coupon_stub coupon_nuts coupon_cap; do part "$dir" "$p" "$@"; done
}
variant double -fingers 2
variant triple
variant double_long -fingers 2 -travel 120 -suffix long
variant triple_long -travel 120 -suffix long
"$PYTHON" check_mesh.py --fix
