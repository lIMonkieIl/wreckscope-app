package wreckdb

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestDumpBonebreakerRacePNG: offline reconstruct → PNG.
// Prefers WF2_RACE_SAMPLES_CSV (dump); else LoadJourneys(WF2_RACE_PNG_TRACK) from wreckscope.db.
// WF2_RACE_PNG_OUT = output directory; WF2_RACE_PNG_NAME optional filename (default learned-vs-trails-after-fix.png).
func TestDumpBonebreakerRacePNG(t *testing.T) {
	outDir := os.Getenv("WF2_RACE_PNG_OUT")
	if outDir == "" {
		t.Skip("set WF2_RACE_PNG_OUT to dump learned road vs trails PNG")
	}
	var js []*Journey
	var label string
	if csvPath := os.Getenv("WF2_RACE_SAMPLES_CSV"); csvPath != "" {
		loaded, err := loadJourneysFromSamplesCSV(csvPath)
		if err != nil {
			t.Fatal(err)
		}
		js = loaded
		label = filepath.Base(csvPath)
	} else {
		trackID := os.Getenv("WF2_RACE_PNG_TRACK")
		if trackID == "" {
			t.Fatal("set WF2_RACE_SAMPLES_CSV or WF2_RACE_PNG_TRACK")
		}
		db, err := Open()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		js, err = db.LoadJourneys(trackID)
		if err != nil {
			t.Fatal(err)
		}
		meta, _ := db.LoadTrack(trackID)
		label = trackID
		if meta.Name != "" {
			label = meta.Name
		}
	}
	if len(js) == 0 {
		t.Fatal("no journeys to reconstruct")
	}
	secs := corridorRoad(js, 1)
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	name := os.Getenv("WF2_RACE_PNG_NAME")
	if name == "" {
		name = "learned-vs-trails-after-fix.png"
	}
	pngPath := filepath.Join(outDir, name)
	if err := writeRoadVsTrailsPNG(pngPath, label, js, secs); err != nil {
		t.Fatal(err)
	}
	maxW := 0.0
	for _, s := range secs {
		if s.Width > maxW {
			maxW = s.Width
		}
	}
	t.Logf("wrote %s journeys=%d sections=%d maxWidth=%.2f label=%s", pngPath, len(js), len(secs), maxW, label)
}

func loadJourneysFromSamplesCSV(path string) ([]*Journey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []*Journey
	var cur *Journey
	prevSlot, prevSeq := -1, -1
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	flush := func() {
		if cur != nil && len(cur.Samples) >= 2 {
			cur.Closed = true
			out = append(out, cur)
		}
		cur = nil
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 14 {
			parts = strings.Split(line, ",")
		}
		if len(parts) < 14 {
			continue
		}
		slot, _ := strconv.Atoi(parts[0])
		seq, _ := strconv.Atoi(parts[1])
		tms, _ := strconv.ParseInt(parts[2], 10, 64)
		x, _ := strconv.ParseFloat(parts[3], 64)
		y, _ := strconv.ParseFloat(parts[4], 64)
		z, _ := strconv.ParseFloat(parts[5], 64)
		spd, _ := strconv.ParseFloat(parts[6], 64)
		prog, _ := strconv.ParseFloat(parts[7], 64)
		hp, _ := strconv.Atoi(parts[8])
		hdg, _ := strconv.ParseFloat(parts[9], 64)
		hh, _ := strconv.Atoi(parts[10])
		ot, _ := strconv.Atoi(parts[11])
		lap, _ := strconv.Atoi(parts[12])
		hl, _ := strconv.Atoi(parts[13])
		if cur == nil || slot != prevSlot || seq < prevSeq {
			flush()
			cur = &Journey{Slot: slot}
		}
		cur.Samples = append(cur.Samples, JourneySample{
			T: time.UnixMilli(tms), X: x, Y: y, Z: z, Speed: spd,
			Progress: prog, HasProgress: hp != 0, Heading: hdg, HasHeading: hh != 0,
			OnTrack: ot != 0, Lap: lap, HasLap: hl != 0,
		})
		prevSlot, prevSeq = slot, seq
	}
	flush()
	return out, sc.Err()
}

func writeRoadVsTrailsPNG(path, title string, journeys []*Journey, secs []Section) error {
	const W, H = 1400, 1000
	const pad = 40.0
	minX, maxX := math.MaxFloat64, -math.MaxFloat64
	minZ, maxZ := math.MaxFloat64, -math.MaxFloat64
	add := func(x, z float64) {
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if z < minZ {
			minZ = z
		}
		if z > maxZ {
			maxZ = z
		}
	}
	for _, j := range journeys {
		for _, s := range j.Samples {
			add(s.X, s.Z)
		}
	}
	for _, sec := range secs {
		for _, p := range sec.Points {
			add(p.X, p.Z)
		}
	}
	if maxX <= minX || maxZ <= minZ {
		return fmt.Errorf("empty bounds")
	}
	spanX := maxX - minX
	spanZ := maxZ - minZ
	scale := math.Min((W-2*pad)/spanX, (H-2*pad)/spanZ)
	toPix := func(x, z float64) (int, int) {
		px := int(pad + (x-minX)*scale)
		py := int(pad + (maxZ-z)*scale)
		return px, py
	}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	bg := color.RGBA{18, 20, 24, 255}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			img.Set(x, y, bg)
		}
	}
	red := color.RGBA{220, 40, 40, 160}
	for _, sec := range secs {
		half := sec.Width * 0.5
		if half < 1.5 {
			half = 1.5
		}
		r := int(half * scale)
		if r < 2 {
			r = 2
		}
		for i := 0; i < len(sec.Points)-1; i++ {
			paintSegmentDisk(img, toPix, sec.Points[i].X, sec.Points[i].Z, sec.Points[i+1].X, sec.Points[i+1].Z, r, red)
		}
	}
	trailCols := []color.RGBA{
		{80, 220, 200, 255}, {120, 180, 255, 255}, {240, 200, 80, 255},
		{200, 120, 255, 255}, {180, 255, 120, 255},
	}
	for _, j := range journeys {
		if j == nil || len(j.Samples) < 2 {
			continue
		}
		col := trailCols[j.Slot%len(trailCols)]
		for i := 0; i < len(j.Samples)-1; i++ {
			x0, y0 := toPix(j.Samples[i].X, j.Samples[i].Z)
			x1, y1 := toPix(j.Samples[i+1].X, j.Samples[i+1].Z)
			drawLine(img, x0, y0, x1, y1, col)
		}
	}
	white := color.RGBA{255, 255, 255, 220}
	for _, sec := range secs {
		for i := 0; i < len(sec.Points)-1; i++ {
			x0, y0 := toPix(sec.Points[i].X, sec.Points[i].Z)
			x1, y1 := toPix(sec.Points[i+1].X, sec.Points[i+1].Z)
			drawLine(img, x0, y0, x1, y1, white)
		}
	}
	_ = title
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
