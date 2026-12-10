package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const cellW, cellH = 8, 16

const css = `*, *::before, *::after {
	font-family: monospace !important;
	font-size: 13px !important;
	line-height: 16px !important;
	letter-spacing: 0 !important;
	font-variant-ligatures: none !important;
	-webkit-text-fill-color: transparent !important;
	text-shadow: none !important;
}
/* HACK: hide common hidden elements "more" */
.sr-only, .sr-only-focusable, .visually-hidden, .visually-hidden-focusable,
.screen-reader-text, .sr_only, .skip-link:not(:focus) {
	visibility: hidden !important;
}`

var (
	l *launcher.Launcher
	r *rod.Browser
)

type Brow struct {
	page *rod.Page
	W, H int
}

func NewBrow() *Brow {
	b := &Brow{}
	b.page = r.MustPage()
	return b
}

func (b *Brow) Close() { b.page.MustClose() }
func (b *Brow) Navigate(url string) {
	b.page.MustNavigate(url).MustWaitLoad()
	if err := b.page.AddStyleTag("", css); err != nil {
		log.Println("cannot set style", err)
	}
}

func (b *Brow) Resize(w, h int) {
	b.page.MustSetViewport(w*cellW, h*cellH, 1, true)
	b.W, b.H = w, h
}

func (b *Brow) Capture() (image.Image, error) {
	sb, err := b.page.Screenshot(false, nil)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(sb))
}

type TextRepresentation struct {
	Text  string
	X, Y  int
	FG    int        `json:"FG"`
	Color color.RGBA `json:"-"`
}

func parseRGB(s string) (color.RGBA, bool) {
	s = strings.TrimSpace(s)
	a := 255
	switch {
	case s == "transparent":
		return color.RGBA{A: 0}, true
	case strings.HasPrefix(s, "rgba("):
		s = strings.TrimSuffix(strings.TrimPrefix(s, "rgba("), ")")
	case strings.HasPrefix(s, "rgb("):
		s = strings.TrimSuffix(strings.TrimPrefix(s, "rgb("), ")")
	default:
		return color.RGBA{}, false
	}
	parts := strings.Split(s, ",")
	if len(parts) < 3 {
		return color.RGBA{}, false
	}
	rf, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	gf, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	bf, err3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return color.RGBA{}, false
	}
	r, g, bv := int(math.Round(rf)), int(math.Round(gf)), int(math.Round(bf))
	if len(parts) >= 4 {
		af, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		if err == nil {
			if af <= 0 {
				a = 0
			} else if af >= 1 {
				a = 255
			} else {
				a = int(math.Round(af * 255))
			}
		}
	}
	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(bv), A: uint8(a)}, true
}

func (b *Brow) Text() ([]TextRepresentation, error) {
	snap, err := proto.DOMSnapshotCaptureSnapshot{
		ComputedStyles: []string{"color", "visibility", "opacity", "display", "clip-path", "clip", "overflow-x", "overflow-y"},
	}.Call(b.page)
	if err != nil {
		return nil, err
	}

	doc := snap.Documents[0]
	var scrollX, scrollY float64
	if doc.ScrollOffsetX != nil {
		scrollX = *doc.ScrollOffsetX
	}
	if doc.ScrollOffsetY != nil {
		scrollY = *doc.ScrollOffsetY
	}

	rep := make([]TextRepresentation, 0, len(doc.TextBoxes.LayoutIndex))
	boxes := doc.TextBoxes
	for i, li := range boxes.LayoutIndex {
		textIdx := doc.Layout.Text[li]
		style := doc.Layout.Styles[li] // same order as ComputedStyles
		if textIdx < 0 || len(style) < 8 {
			continue
		}
		if snap.Strings[style[1]] != "visible" || snap.Strings[style[3]] == "none" {
			continue
		}
		if op, err := strconv.ParseFloat(snap.Strings[style[2]], 64); err == nil && op <= 0 {
			continue
		}

		fg, ok := parseRGB(snap.Strings[style[0]])
		if ok && fg.A == 0 {
			continue
		}

		// HACK: skip elements with tiny clip-path
		cp := strings.TrimSpace(snap.Strings[style[4]])
		if cp != "none" && cp != "" {
			if strings.HasPrefix(cp, "inset(50") || strings.HasPrefix(cp, "inset(100") || strings.HasPrefix(cp, "circle(0") {
				continue
			}
		}
		clip := strings.TrimSpace(snap.Strings[style[5]])
		if clip != "auto" && clip != "" && strings.HasPrefix(clip, "rect(") {
			if strings.Contains(clip, "0px, 0px, 0px, 0px") || strings.Contains(clip, "1px, 1px, 1px, 1px") {
				continue
			}
		}

		box := boxes.Bounds[i] // x, y, width, height
		if box[2] <= 1 || box[3] <= 1 {
			continue
		}
		x, y := box[0]-scrollX, box[1]-scrollY
		col := int(math.Round(x/cellW)) + 1
		row := int(math.Floor((y+box[3]/2)/cellH)) + 1
		if col < 1 || col > b.W || row < 1 || row > b.H {
			continue
		}

		u := utf16.Encode([]rune(snap.Strings[textIdx]))
		start, end := boxes.Start[i], boxes.Start[i]+boxes.Length[i]
		if start < 0 || end > len(u) {
			continue
		}
		text := string(utf16.Decode(u[start:end]))
		if strings.TrimSpace(text) == "" {
			continue
		}

		rep = append(rep, TextRepresentation{
			X:     col,
			Y:     row,
			Text:  text,
			Color: fg,
		})
	}

	return rep, nil
}
