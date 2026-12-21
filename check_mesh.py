# Mesh audit for the exported STLs: watertight, one body, and no edge
# shared by anything other than two faces (a single bad edge is the
# mesher's wandering doubled edge, re-export that part one -res step
# away). Run with `make check`; needs trimesh (pip install trimesh numpy
# scipy).
import glob
import sys

import numpy as np
import trimesh

# parts that are several bodies by design: the helix is its fingers, the
# ladders are three slices, the snap ladder three blocks and a segment
def expected_bodies(path):
    name = path.split("/")[-1]
    double = "/double" in path or "_2x" in name
    if name.startswith("helix"):
        return 2 if double else 3
    for prefix, n in (("coupon_nuts", 3), ("coupon_cap", 3), ("nut_ladder", 3),
                      ("coupon_snap", 4), ("coupon_joint", 2)):
        if name.startswith(prefix):
            return n
    return 1

# --fix: strip speck bodies (under SPECK mm² of surface) and rewrite the
# file before auditing. The octree mesher sheds a few 0.05 mm fragments
# along some concave edges (the nut's slot pads did it on the 2x wheel at
# every resolution); they are far below print resolution and nothing
# else is wrong with the mesh once they are gone. A real second body is
# thousands of mm² and is never touched.
SPECK = 1.0
fix = "--fix" in sys.argv
files = [a for a in sys.argv[1:] if a != "--fix"]

bad = 0
for f in sorted(files or glob.glob("out/**/*.stl", recursive=True)):
    m = trimesh.load(f)
    if fix:
        parts = m.split(only_watertight=False)
        keep = [p for p in parts if p.area >= SPECK]
        if len(keep) < len(parts):
            m = trimesh.util.concatenate(keep)
            m.export(f)
            print(f, "stripped", len(parts) - len(keep), "specks")
    _, counts = np.unique(m.edges_sorted, axis=0, return_counts=True)
    edges = int((counts != 2).sum())
    bodies = len(m.split(only_watertight=False))
    print(f, "watertight", m.is_watertight, "bodies", bodies,
          "bad edges", edges, "extent", np.round(m.extents, 1))
    if not m.is_watertight or bodies != expected_bodies(f) or edges:
        bad += 1
sys.exit(1 if bad else 0)
