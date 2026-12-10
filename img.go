package main

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// SimplifyColors reduces the number of colors in an image to at most count.
func SimplifyColors(img image.Image, count int, extra ...color.RGBA) (image.Image, []color.RGBA) {
	b := img.Bounds()
	dst := image.NewRGBA(b)
	if count < 1 || b.Empty() {
		return dst, nil
	}

	pixels := make([]color.RGBA, 0, b.Dx()*b.Dy()+len(extra)*200)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			pixels = append(pixels, color.RGBAModel.Convert(img.At(x, y)).(color.RGBA))
		}
	}
	seen := map[color.RGBA]bool{}
	for _, c := range extra {
		c = color.RGBAModel.Convert(c).(color.RGBA)
		if seen[c] {
			continue
		}
		seen[c] = true
		for range 200 {
			pixels = append(pixels, c)
		}
	}

	palette := medianCut(pixels, count)

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			dst.Set(x, y, findClosestColor(c, palette))
		}
	}
	return dst, palette
}

func channel(c color.RGBA, i int) uint8 { return [4]uint8{c.R, c.G, c.B, c.A}[i] }
func widest(box []color.RGBA) (ch, span int) {
	for i := 0; i < 4; i++ {
		lo, hi := 255, 0
		for _, c := range box {
			v := int(channel(c, i))
			lo, hi = min(lo, v), max(hi, v)
		}
		if hi-lo > span {
			ch, span = i, hi-lo
		}
	}
	return ch, span
}

func medianCut(pixels []color.RGBA, count int) []color.RGBA {
	boxes := [][]color.RGBA{pixels}
	for len(boxes) < count {
		best, ch, span := -1, 0, 0
		for i, box := range boxes {
			if c, s := widest(box); s > span {
				best, ch, span = i, c, s
			}
		}
		if best < 0 {
			break
		}
		box := boxes[best]
		sort.Slice(box, func(i, j int) bool { return channel(box[i], ch) < channel(box[j], ch) })

		mid := len(box) / 2
		v := channel(box[mid], ch)
		cut := sort.Search(len(box), func(i int) bool { return channel(box[i], ch) >= v })
		if cut == 0 {
			cut = sort.Search(len(box), func(i int) bool { return channel(box[i], ch) > v })
		}
		boxes[best] = box[:cut]
		boxes = append(boxes, box[cut:])
	}

	palette := make([]color.RGBA, 0, len(boxes))
	for _, box := range boxes {
		var sum [4]int
		for _, c := range box {
			for i := range sum {
				sum[i] += int(channel(c, i))
			}
		}
		n := len(box)
		palette = append(palette, color.RGBA{
			uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n), uint8(sum[3] / n),
		})
	}
	return palette
}

func findClosestColor(c color.RGBA, palette []color.RGBA) color.RGBA {
	best, bestDist := palette[0], math.MaxInt
	for _, p := range palette {
		// use int() to avoid overflow
		dr := int(c.R) - int(p.R)
		dg := int(c.G) - int(p.G)
		db := int(c.B) - int(p.B)
		da := int(c.A) - int(p.A)
		if d := dr*dr + dg*dg + db*db + da*da; d < bestDist {
			best, bestDist = p, d
		}
	}
	return best
}

func closestPaletteIndex(c color.RGBA, palette []color.RGBA) int {
	best, bestDist := 0, math.MaxInt
	for i, p := range palette {
		dr := int(c.R) - int(p.R)
		dg := int(c.G) - int(p.G)
		db := int(c.B) - int(p.B)
		da := int(c.A) - int(p.A)
		if d := dr*dr + dg*dg + db*db + da*da; d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}
