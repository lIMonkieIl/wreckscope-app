package wreckdb

import (
	"image"
	"image/png"
	"io/fs"
	"math"
	"strings"
)

const (
	priorSnapBlend   = 0.32 // soft pull toward PNG centerline — never ground truth
	priorActivateR   = 16.0 // metres: telemetry near prior may snap
	priorMinWorldPts = 10   // need some driven samples before fitting PNG→world
	priorLumaCut     = 40   // PNG track lines are bright on dark
	priorMaxMeanDist = 12.0 // tighter gate — refuse bad PNG fits before trail geometry warps
)

// priorSkeleton is a soft layout hint from the game track preview PNG.
type priorSkeleton struct {
	// World-space polyline points (after similarity fit to telemetry).
	Pts []RibbonPoint
	// Pixel-space samples before fit (u=x, v=z convention in image).
	pix []RibbonPoint
	fitted    bool
	validated bool // true only when priorAlignmentScore ≤ priorMaxMeanDist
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

func (l *Learner) priorHasLocked(id string) bool {
	if l.priorFS == nil || id == "" {
		return false
	}
	path := id + ".png"
	if l.priorDir != "" {
		path = l.priorDir + "/" + path
	}
	f, err := l.priorFS.Open(path)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// loadPriorLocked picks PreviewAssetID from game trackId+name, then loads that PNG.
func (l *Learner) loadPriorLocked(gameTrackID, trackName string) {
	l.prior = nil
	asset := PreviewAssetID(gameTrackID, trackName, l.priorHasLocked)
	l.previewAssetID = asset
	if l.priorFS == nil || asset == "" {
		return
	}
	path := asset + ".png"
	if l.priorDir != "" {
		path = l.priorDir + "/" + path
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
	// Cell centroids of bright pixels → single centerline (not dual edges).
	// Edge sampling zigzagged both sides of thick PNG strokes → scalloped ribbons.
	cell := 4
	if b.Dx() > 500 || b.Dy() > 500 {
		cell = 5
	}
	type acc struct {
		sx, sy float64
		n      int
	}
	cells := make(map[[2]int]*acc, 512)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0x4000 {
				continue
			}
			luma := (r*299 + g*587 + bl*114) / 1000 / 256
			if luma < uint32(priorLumaCut) {
				continue
			}
			k := [2]int{(x - b.Min.X) / cell, (y - b.Min.Y) / cell}
			c := cells[k]
			if c == nil {
				c = &acc{}
				cells[k] = c
			}
			c.sx += float64(x)
			c.sy += float64(y)
			c.n++
		}
	}
	minN := cell // need a real stroke through the cell, not speckles
	pts := make([]RibbonPoint, 0, len(cells))
	for _, c := range cells {
		if c.n < minN {
			continue
		}
		pts = append(pts, RibbonPoint{
			X: c.sx / float64(c.n),
			Z: c.sy / float64(c.n),
		})
	}
	return pts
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

// ensurePriorFitLocked is a no-op stub — v2 fits prior from journeys in learn.go.
func (l *Learner) ensurePriorFitLocked() {}

// nearestPriorOnSegment projects (x,z) onto the prior polyline (not raw vertices).
// Vertex nearest-neighbour zigzagged dual edges; segment projection stays on-centerline.
func nearestPriorOnSegment(prior []RibbonPoint, x, z float64) (RibbonPoint, float64) {
	best := RibbonPoint{X: x, Z: z}
	bestD := math.MaxFloat64
	if len(prior) == 1 {
		d := math.Hypot(prior[0].X-x, prior[0].Z-z)
		return prior[0], d
	}
	for i := 0; i < len(prior)-1; i++ {
		ax, az := prior[i].X, prior[i].Z
		bx, bz := prior[i+1].X, prior[i+1].Z
		dx, dz := bx-ax, bz-az
		len2 := dx*dx + dz*dz
		if len2 < 1e-9 {
			d := math.Hypot(ax-x, az-z)
			if d < bestD {
				bestD = d
				best = prior[i]
			}
			continue
		}
		t := ((x-ax)*dx + (z-az)*dz) / len2
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		px, pz := ax+t*dx, az+t*dz
		d := math.Hypot(px-x, pz-z)
		if d < bestD {
			bestD = d
			best = RibbonPoint{X: px, Y: prior[i].Y, Z: pz}
		}
	}
	return best, bestD
}

// priorAlignmentScore: mean nearest distance of journey samples to fitted prior (metres).
// Lower is better. Used to refuse a bad PNG fit before snapping geometry.
func priorAlignmentScore(prior []RibbonPoint, journeys []*Journey) float64 {
	if len(prior) < 3 || len(journeys) == 0 {
		return math.MaxFloat64
	}
	sum := 0.0
	n := 0
	for _, j := range journeys {
		if j == nil {
			continue
		}
		pts := decimateJourneySamples(j.Samples, journeyMinStep*1.2)
		for _, s := range pts {
			sum += nearestPriorDist(prior, s.X, s.Z)
			n++
			if n >= 200 {
				break
			}
		}
		if n >= 200 {
			break
		}
	}
	if n == 0 {
		return math.MaxFloat64
	}
	return sum / float64(n)
}

func priorSnapBlendForSessions(sessions int) float64 {
	w := priorSnapBlend
	if sessions >= 5 {
		w = 0.40
	} else if sessions >= 3 {
		w = 0.36
	} else if sessions >= 2 {
		w = 0.33
	}
	return w
}

// snapRibbonToPrior gently pulls driven centerline onto the PNG skeleton (segment project).
func snapRibbonToPrior(pts []RibbonPoint, prior []RibbonPoint) []RibbonPoint {
	return snapRibbonToPriorWeighted(pts, prior, priorSnapBlend)
}

func snapRibbonToPriorWeighted(pts []RibbonPoint, prior []RibbonPoint, blend float64) []RibbonPoint {
	if len(pts) < 2 || len(prior) < 3 || blend <= 0 {
		return pts
	}
	if blend > 0.45 {
		blend = 0.45
	}
	out := make([]RibbonPoint, len(pts))
	for i, p := range pts {
		np, d := nearestPriorOnSegment(prior, p.X, p.Z)
		if d > priorActivateR {
			out[i] = p
			continue
		}
		w := blend * (1 - d/priorActivateR)
		if w < 0.06 {
			w = 0.06
		}
		if w > blend {
			w = blend
		}
		out[i] = RibbonPoint{
			X: p.X*(1-w) + np.X*w,
			Y: p.Y,
			Z: p.Z*(1-w) + np.Z*w,
		}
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
