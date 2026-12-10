package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	badgeFill   = color.RGBA{R: 0xE7, G: 0x4C, B: 0x3C, A: 0xFF} // Discord-ish red
	badgeStroke = color.RGBA{R: 0x1A, G: 0x1A, B: 0x1A, A: 0xFF}
	badgeText   = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
)

// badgeTrayPNG draws a Discord-style count badge onto the bottom-right of the tray PNG.
func badgeTrayPNG(basePNG []byte, label string) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)

	size := b.Dx()
	if size < 16 {
		size = b.Dy()
	}
	diameter := size * 38 / 100
	if diameter < 14 {
		diameter = 14
	}
	radius := float64(diameter) / 2
	margin := float64(size) * 0.04
	cx := float64(b.Max.X) - radius - margin
	cy := float64(b.Max.Y) - radius - margin
	ring := math.Max(2, float64(size)*0.025)

	minX := int(cx - radius - ring)
	maxX := int(cx + radius + ring)
	minY := int(cy - radius - ring)
	maxY := int(cy + radius + ring)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if !dst.Rect.Overlaps(image.Rect(x, y, x+1, y+1)) {
				continue
			}
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			d := math.Hypot(dx, dy)
			if d <= radius {
				dst.Set(x, y, badgeFill)
			} else if d <= radius+ring {
				dst.Set(x, y, badgeStroke)
			}
		}
	}

	if err := drawBadgeLabel(dst, label, cx, cy, diameter); err != nil {
		return nil, err
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func drawBadgeLabel(dst *image.RGBA, label string, cx, cy float64, diameter int) error {
	ttf, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return err
	}
	fontSize := float64(diameter) * 0.52
	if len(label) > 1 {
		fontSize = float64(diameter) * 0.42
	}
	face, err := opentype.NewFace(ttf, &opentype.FaceOptions{
		Size:    fontSize,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return err
	}
	defer face.Close()

	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(badgeText),
		Face: face,
	}
	width := d.MeasureString(label).Ceil()
	metrics := face.Metrics()
	ascent := metrics.Ascent.Round()
	height := (metrics.Ascent + metrics.Descent).Round()
	d.Dot = fixed.P(int(cx)-width/2, int(cy)-height/2+ascent)
	d.DrawString(label)
	return nil
}
