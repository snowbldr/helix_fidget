RES ?= 20
PYTHON ?= python3

.PHONY: build coupons test check

# Every variant into out/<variant>/ (all the files a listing prints) and
# out/dev/<variant>/ (coupons and test prints), each part at its first
# clean resolution, then the audit. One variant: go run . -res 20 -fingers 2
build:
	RES=$(RES) PYTHON=$(PYTHON) ./export.sh

coupons:
	go run . -res $(RES) -coupons -only coupon_joint,coupon_snap,coupon_stub,coupon_nuts,coupon_cap

test:
	go test ./... -count=1

# Mesh audit: watertight, one body, no edge shared by != 2 faces; --fix
# first strips the mesher's speck bodies (under 1 mm²) and rewrites.
# Needs python with trimesh (pip install trimesh numpy scipy).
check:
	@$(PYTHON) check_mesh.py --fix
