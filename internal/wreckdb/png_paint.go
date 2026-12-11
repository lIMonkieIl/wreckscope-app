package wreckdb

import (
	"image"
	"image/color"
	"math"
)

func paintSegmentDisk(img *image.RGBA, toPix func(float64, float64) (int, int), ax, az, bx, bz float64, r int, col color.RGBA) {
	steps := int(math.Hypot(bx-ax, bz-az)/2) + 1
	if steps > 80 {
		steps = 80
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x, y := toPix(ax*(1-t)+bx*t, az*(1-t)+bz*t)
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx*dx+dy*dy > r*r {
					continue
				}
				px, py := x+dx, y+dy
				if !img.Rect.Overlaps(image.Rect(px, py, px+1, py+1)) {
					continue
				}
				blendOver(img, px, py, col)
			}
		}
	}
}

func blendOver(img *image.RGBA, x, y int, c color.RGBA) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() {
		return
	}
	i := img.PixOffset(x, y)
	a := float64(c.A) / 255
	img.Pix[i+0] = uint8(float64(img.Pix[i+0])*(1-a) + float64(c.R)*a)
	img.Pix[i+1] = uint8(float64(img.Pix[i+1])*(1-a) + float64(c.G)*a)
	img.Pix[i+2] = uint8(float64(img.Pix[i+2])*(1-a) + float64(c.B)*a)
	img.Pix[i+3] = 255
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := absInt(x1 - x0)
	dy := -absInt(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		if x0 >= 0 && y0 >= 0 && x0 < img.Rect.Dx() && y0 < img.Rect.Dy() {
			img.Set(x0, y0, col)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
