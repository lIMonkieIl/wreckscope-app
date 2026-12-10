package wreckdb

import (
	"image"
	"image/png"
	"io/fs"
	"math"
	"strings"
)

const (
	priorSnapBlend   = 0.42 // pull ribbon toward PNG skeleton (soft, not ground truth)
	priorActivateR   = 22.0 // metres: telemetry near prior activates that span
	priorMinWorldPts = 10   // need some driven samples before fitting PNG→world
	priorLumaCut     = 40   // PNG track lines are bright on dark
)

// priorSkeleton is a soft layout hint from the game track preview PNG.
type priorSkeleton struct {
	// World-space polyline points (after similarity fit to telemetry).
	Pts []RibbonPoint
	// Pixel-space samples before fit (u=x, v=z convention in image).
	pix []RibbonPoint
	fitted bool
}

// SetPriorFS gives the learner access to track preview PNGs (e.g. embed ui/dist track-previews).
func (l *Learner) SetPriorFS(fsys fs.FS, dir string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.priorFS = fsys
	l.priorDir = strings.Trim(dir, "/")
}

func (l *Learner) loadPriorLocked(trackID string) {
	l.prior = nil
	if l.priorFS == nil || trackID == "" {
		return
	}
	name := trackID + ".png"
	path := name
	if l.priorDir != "" {
		path = l.priorDir + "/" + name
	}
	f, err := l.priorFS.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return
	}
	pix := extractPNGSkeleton(img)
	if len(pix) < 24 {
		return
	}
	// Chain into along-track order — scanline order zigzags and feathers the ribbon.
	pix = orderSkeletonPolyline(downsamplePriorPix(pix, 480))
	if len(pix) < 24 {
		return
	}
	l.prior = &priorSkeleton{pix: pix}
}

func extractPNGSkeleton(img image.Image) []RibbonPoint {
	b := img.Bounds()
	// Downsample grid — keep thin stroke samples, skip filled blobs if any.
	step := 2
	if b.Dx() > 400 {
		step = 3
	}
	var pts []RibbonPoint
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0x4000 {
				continue
			}
			// 16-bit channels → luma
			luma := (r*299 + g*587 + bl*114) / 1000 / 256
			if luma < uint32(priorLumaCut) {
				continue
			}
			// Prefer edge-ish pixels (neighbour darker) so ear interiors don't dominate.
			if !pngEdgeish(img, x, y, step) {
				continue
			}
			pts = append(pts, RibbonPoint{X: float64(x), Z: float64(y)})
		}
	}
	return pts
}

func pngEdgeish(img image.Image, x, y, step int) bool {
	b := img.Bounds()
	r, g, bl, _ := img.At(x, y).RGBA()
	self := float64((r*299 + g*587 + bl*114) / 1000 / 256)
	darker := 0
	for _, d := range [][2]int{{-step, 0}, {step, 0}, {0, -step}, {0, step}} {
		nx, ny := x+d[0], y+d[1]
		if nx < b.Min.X || ny < b.Min.Y || nx >= b.Max.X || ny >= b.Max.Y {
			darker++
			continue
		}
		rr, gg, bb, aa := img.At(nx, ny).RGBA()
		if aa < 0x4000 {
			darker++
			continue
		}
		luma := float64((rr*299 + gg*587 + bb*114) / 1000 / 256)
		if luma < self-18 {
			darker++
		}
	}
	return darker >= 1
}

func bboxOf(pts []RibbonPoint) (minX, maxX, minZ, maxZ float64) {
	minX, maxX = pts[0].X, pts[0].X
	minZ, maxZ = pts[0].Z, pts[0].Z
	for _, p := range pts[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Z < minZ {
			minZ = p.Z
		}
		if p.Z > maxZ {
			maxZ = p.Z
		}
	}
	return
}

func centroidOf(pts []RibbonPoint) (cx, cz float64) {
	for _, p := range pts {
		cx += p.X
		cz += p.Z
	}
	n := float64(len(pts))
	return cx / n, cz / n
}

// fitPriorToWorld maps PNG pixel skeleton into world XZ using telemetry AABB/centroid.
// Soft prior only — not exact geometry. Tries 0° and 90° PNG rotations.
func fitPriorToWorld(pix []RibbonPoint, world []RibbonPoint) []RibbonPoint {
	if len(pix) < 8 || len(world) < priorMinWorldPts {
		return nil
	}
	wMinX, wMaxX, wMinZ, wMaxZ := bboxOf(world)
	wCX, wCZ := centroidOf(world)
	wSpanX := math.Max(wMaxX-wMinX, 1)
	wSpanZ := math.Max(wMaxZ-wMinZ, 1)

	best := []RibbonPoint(nil)
	bestScore := math.MaxFloat64
	for _, rot90 := range []bool{false, true} {
		var src []RibbonPoint
		if !rot90 {
			src = pix
		} else {
			src = make([]RibbonPoint, len(pix))
			for i, p := range pix {
				src[i] = RibbonPoint{X: p.Z, Z: -p.X}
			}
		}
		pMinX, pMaxX, pMinZ, pMaxZ := bboxOf(src)
		pCX, pCZ := centroidOf(src)
		pSpanX := math.Max(pMaxX-pMinX, 1)
		pSpanZ := math.Max(pMaxZ-pMinZ, 1)
		scale := 0.5*((wSpanX/pSpanX)+(wSpanZ/pSpanZ))
		if scale <= 0 {
			continue
		}
		out := make([]RibbonPoint, len(src))
		for i, p := range src {
			out[i] = RibbonPoint{
				X: wCX + (p.X-pCX)*scale,
				Z: wCZ + (p.Z-pCZ)*scale,
			}
		}
		// Score: mean nearest-neighbour distance from world samples → prior.
		score := 0.0
		n := 0
		step := 1
		if len(world) > 40 {
			step = len(world) / 40
		}
		for i := 0; i < len(world); i += step {
			d := nearestPriorDist(out, world[i].X, world[i].Z)
			score += d
			n++
		}
		if n > 0 {
			score /= float64(n)
		}
		if score < bestScore {
			bestScore = score
			best = out
		}
	}
	if bestScore > 80 {
		// Fit too poor — don't warp the ribbon toward a bad prior.
		return nil
	}
	return best
}

func nearestPriorDist(prior []RibbonPoint, x, z float64) float64 {
	best := math.MaxFloat64
	for _, p := range prior {
		d := math.Hypot(p.X-x, p.Z-z)
		if d < best {
			best = d
		}
	}
	return best
}

func nearestPriorPoint(prior []RibbonPoint, x, z float64) (RibbonPoint, float64) {
	best := RibbonPoint{}
	bestD := math.MaxFloat64
	for _, p := range prior {
		d := math.Hypot(p.X-x, p.Z-z)
		if d < bestD {
			bestD = d
			best = p
		}
	}
	return best, bestD
}

func worldSamplesFromBins(bins []binState) []RibbonPoint {
	var out []RibbonPoint
	for _, b := range bins {
		if !b.occupied || b.Hits < 1 {
			continue
		}
		if len(b.Path) >= 2 {
			out = append(out, b.Path...)
			continue
		}
		out = append(out, RibbonPoint{X: b.X, Y: b.Y, Z: b.Z})
	}
	return out
}

func (l *Learner) ensurePriorFitLocked() {
	if l.prior == nil || l.prior.fitted || len(l.prior.pix) < 24 {
		return
	}
	world := worldSamplesFromBins(l.bins)
	if len(world) < priorMinWorldPts {
		return
	}
	fitted := fitPriorToWorld(l.prior.pix, world)
	if len(fitted) < 24 {
		return
	}
	// Re-chain after similarity fit in case rotation scrambled locality slightly.
	l.prior.Pts = orderSkeletonPolyline(fitted)
	l.prior.fitted = true
}

// snapRibbonToPrior gently pulls driven centerline points onto the PNG skeleton.
// Only snaps when near an activated prior sample — no ear-interior fill.
func snapRibbonToPrior(pts []RibbonPoint, prior []RibbonPoint) []RibbonPoint {
	if len(pts) < 2 || len(prior) < 3 {
		return pts
	}
	out := make([]RibbonPoint, len(pts))
	for i, p := range pts {
		np, d := nearestPriorPoint(prior, p.X, p.Z)
		if d > priorActivateR {
			out[i] = p
			continue
		}
		// Closer → stronger snap, but always soft.
		w := priorSnapBlend * (1 - d/priorActivateR)
		if w < 0.12 {
			w = 0.12
		}
		out[i] = RibbonPoint{
			X: p.X*(1-w) + np.X*w,
			Y: p.Y,
			Z: p.Z*(1-w) + np.Z*w,
		}
	}
	return out
}

// activatePriorRibbon returns a thin grow-as-driven stroke along the PNG skeleton
// wherever telemetry has approached — avoids messy telemetry blobs when prior fits.
func activatePriorRibbon(prior, driven []RibbonPoint) []RibbonPoint {
	if len(prior) < 24 || len(driven) < 4 {
		return nil
	}
	// Mark prior samples near any driven point.
	on := make([]bool, len(prior))
	active := 0
	step := 1
	if len(driven) > 80 {
		step = len(driven) / 80
	}
	for i := 0; i < len(driven); i += step {
		d := driven[i]
		for j, p := range prior {
			if on[j] {
				continue
			}
			if math.Hypot(p.X-d.X, p.Z-d.Z) <= priorActivateR {
				on[j] = true
				active++
			}
		}
	}
	if active < 8 {
		return nil
	}
	// Emit contiguous runs as one polyline (gaps stay open — grow-as-driven).
	out := make([]RibbonPoint, 0, active)
	gap := 0
	for i, p := range prior {
		if !on[i] {
			gap++
			continue
		}
		if gap > 6 && len(out) > 0 {
			// Large undriven gap — keep stroke continuous only for small holes.
			// Skip connecting across big undriven spans by inserting nothing;
			// caller uses a single path, so just don't bridge: drop isolated crumbs.
		}
		gap = 0
		out = append(out, p)
	}
	if len(out) < 8 {
		return nil
	}
	// Decimate for wire/UI cost.
	if len(out) > 220 {
		dec := make([]RibbonPoint, 0, 220)
		stride := len(out) / 200
		if stride < 1 {
			stride = 1
		}
		for i := 0; i < len(out); i += stride {
			dec = append(dec, out[i])
		}
		if dec[len(dec)-1] != out[len(out)-1] {
			dec = append(dec, out[len(out)-1])
		}
		out = dec
	}
	return out
}

func downsamplePriorPix(pix []RibbonPoint, maxN int) []RibbonPoint {
	if len(pix) <= maxN {
		return pix
	}
	out := make([]RibbonPoint, 0, maxN)
	stride := len(pix) / maxN
	if stride < 1 {
		stride = 1
	}
	for i := 0; i < len(pix); i += stride {
		out = append(out, pix[i])
	}
	return out
}

// orderSkeletonPolyline turns a scattered PNG mask into one along-track chain
// (nearest-neighbour walk from an extremity). Avoids scanline zigzag feathering.
func orderSkeletonPolyline(pts []RibbonPoint) []RibbonPoint {
	if len(pts) < 3 {
		return pts
	}
	// Start at the point farthest from the centroid (usually an ear tip / S-F end).
	cx, cz := centroidOf(pts)
	start := 0
	best := -1.0
	for i, p := range pts {
		d := math.Hypot(p.X-cx, p.Z-cz)
		if d > best {
			best = d
			start = i
		}
	}
	used := make([]bool, len(pts))
	out := make([]RibbonPoint, 0, len(pts))
	cur := start
	for len(out) < len(pts) {
		used[cur] = true
		out = append(out, pts[cur])
		next, nextD := -1, math.MaxFloat64
		px, pz := pts[cur].X, pts[cur].Z
		for i, p := range pts {
			if used[i] {
				continue
			}
			d := math.Hypot(p.X-px, p.Z-pz)
			if d < nextD {
				nextD = d
				next = i
			}
		}
		if next < 0 {
			break
		}
		// Jump too far → leftover island; stop this chain (oval is one component).
		if nextD > 28 && len(out) > len(pts)/4 {
			break
		}
		cur = next
	}
	if len(out) < len(pts)/3 {
		return pts // fallback: better than empty
	}
	return out
}
