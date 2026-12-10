package main

import (
	"context"
	"image/color"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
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
	mu                     sync.RWMutex
	page                   *rod.Page
	W, H                   int
	ctrl, alt, shift, meta bool
	cancel                 context.CancelFunc
}

func NewBrow() *Brow {
	b := &Brow{}
	b.page = r.MustPage()
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel

	go r.Context(ctx).EachEvent(func(e *proto.TargetTargetCreated) {
		b.mu.RLock()
		cur := b.page
		b.mu.RUnlock()
		if e.TargetInfo.OpenerID != cur.TargetID {
			return
		}
		if e.TargetInfo.Type != proto.TargetTargetInfoTypePage {
			return
		}
		newPage, err := r.Context(ctx).PageFromTarget(e.TargetInfo.TargetID)
		if err != nil {
			log.Println("new tab:", err)
			return
		}
		b.mu.Lock()
		old := b.page
		b.page = newPage
		w, h := b.W, b.H
		b.mu.Unlock()
		if w > 0 && h > 0 {
			_ = newPage.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
				Width:             w * cellW,
				Height:            h * cellH,
				DeviceScaleFactor: 1.0,
				Mobile:            true,
			})
		}
		if old.TargetID != newPage.TargetID {
			_ = old.Close()
		}
	})()

	go func() {
		for {
			b.mu.RLock()
			p := b.page
			w, h := b.W, b.H
			b.mu.RUnlock()
			if p.GetContext().Err() != nil {
				return
			}
			if err := p.AddStyleTag("", css); err != nil {
				log.Println("cannot set style", err)
			}
			if w > 0 && h > 0 {
				_ = p.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
					Width:             w * cellW,
					Height:            h * cellH,
					DeviceScaleFactor: 1.0,
					Mobile:            true,
				})
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return b
}

func (b *Brow) Close() {
	b.mu.RLock()
	p := b.page
	cancel := b.cancel
	b.mu.RUnlock()
	if cancel != nil {
		cancel()
	}
	_ = p.Close()
}

func (b *Brow) Navigate(url string) {
	b.mu.RLock()
	p := b.page
	b.mu.RUnlock()
	p.Navigate(url)
}

func (b *Brow) GoBack() {
	b.mu.RLock()
	p := b.page
	b.mu.RUnlock()
	_ = p.NavigateBack()
}

func (b *Brow) pageRef() *rod.Page {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.page
}

func (b *Brow) Size() (int, int) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.W, b.H
}

func (b *Brow) Resize(w, h int) {
	b.mu.Lock()
	b.W, b.H = w, h
	p := b.page
	b.mu.Unlock()
	_ = p.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:             w * cellW,
		Height:            h * cellH,
		DeviceScaleFactor: 1.0,
		Mobile:            true,
	})
}

func (b *Brow) cellToPx(x, y int) (float64, float64) {
	return float64((x-1)*cellW) + float64(cellW)/2, float64((y-1)*cellH) + float64(cellH)/2
}

func ccMouseButton(btn int) proto.InputMouseButton {
	switch btn {
	case 2:
		return proto.InputMouseButtonRight
	case 3:
		return proto.InputMouseButtonMiddle
	default:
		return proto.InputMouseButtonLeft
	}
}

func (b *Brow) MouseClick(btn, x, y int) {
	px, py := b.cellToPx(x, y)
	b.pageRef().Mouse.MustMoveTo(px, py).MustDown(ccMouseButton(btn))
}

func (b *Brow) MouseUp(btn, x, y int) {
	px, py := b.cellToPx(x, y)
	b.pageRef().Mouse.MustMoveTo(px, py).MustUp(ccMouseButton(btn))
}

func (b *Brow) MouseDrag(btn, x, y int) {
	px, py := b.cellToPx(x, y)
	b.pageRef().Mouse.MustMoveTo(px, py)
}

func (b *Brow) MouseScroll(dir, x, y int) {
	px, py := b.cellToPx(x, y)
	b.pageRef().Mouse.MustMoveTo(px, py).MustScroll(0, float64(dir)*60)
}

func (b *Brow) Char(ch string) {
	_ = b.pageRef().InsertText(ch)
}

func (b *Brow) Paste(text string) {
	_ = b.pageRef().InsertText(text)
}

func isPrintableCCKey(code int) bool { return code >= 32 && code <= 96 }

func (b *Brow) KeyDown(code int) {
	k, ok := ccKey(code)
	if !ok {
		return
	}
	switch k {
	case input.ControlLeft, input.ControlRight:
		b.ctrl = true
	case input.AltLeft, input.AltRight:
		b.alt = true
	case input.ShiftLeft, input.ShiftRight:
		b.shift = true
	case input.MetaLeft, input.MetaRight:
		b.meta = true
	}
	// printable keys are handled via char events unless a modifier is active
	if isPrintableCCKey(code) && !b.ctrl && !b.alt && !b.meta {
		return
	}
	_ = b.pageRef().Keyboard.Press(k)
}

func (b *Brow) KeyUp(code int) {
	k, ok := ccKey(code)
	if !ok {
		return
	}
	wasPrintableNoMod := isPrintableCCKey(code) && !b.ctrl && !b.alt && !b.meta
	switch k {
	case input.ControlLeft, input.ControlRight:
		b.ctrl = false
	case input.AltLeft, input.AltRight:
		b.alt = false
	case input.ShiftLeft, input.ShiftRight:
		b.shift = false
	case input.MetaLeft, input.MetaRight:
		b.meta = false
	}
	if wasPrintableNoMod {
		return
	}
	_ = b.pageRef().Keyboard.Release(k)
}

func ccKey(code int) (input.Key, bool) {
	switch code {
	case 32:
		return input.Space, true
	case 39:
		return input.Quote, true
	case 44:
		return input.Comma, true
	case 45:
		return input.Minus, true
	case 46:
		return input.Period, true
	case 47:
		return input.Slash, true
	case 59:
		return input.Semicolon, true
	case 61:
		return input.Equal, true
	case 91:
		return input.BracketLeft, true
	case 92:
		return input.Backslash, true
	case 93:
		return input.BracketRight, true
	case 96:
		return input.Backquote, true
	case 256:
		return input.Escape, true
	case 257:
		return input.Enter, true
	case 258:
		return input.Tab, true
	case 259:
		return input.Backspace, true
	case 260:
		return input.Insert, true
	case 261:
		return input.Delete, true
	case 262:
		return input.ArrowRight, true
	case 263:
		return input.ArrowLeft, true
	case 264:
		return input.ArrowDown, true
	case 265:
		return input.ArrowUp, true
	case 266:
		return input.PageUp, true
	case 267:
		return input.PageDown, true
	case 268:
		return input.Home, true
	case 269:
		return input.End, true
	case 280:
		return input.CapsLock, true
	case 284:
		return input.Pause, true
	case 340:
		return input.ShiftLeft, true
	case 341:
		return input.ControlLeft, true
	case 342:
		return input.AltLeft, true
	case 343:
		return input.MetaLeft, true
	case 344:
		return input.ShiftRight, true
	case 345:
		return input.ControlRight, true
	case 346:
		return input.AltRight, true
	case 347:
		return input.MetaRight, true
	}
	if code >= 48 && code <= 57 { // 0-9
		return input.Key('0' + rune(code-48)), true
	}
	if code >= 65 && code <= 90 { // A-Z
		return input.Key('A' + rune(code-65)), true
	}
	if code >= 290 && code <= 301 { // F1-F12
		return input.F1 + input.Key(code-290), true
	}
	return 0, false
}

func (b *Brow) Capture() ([]byte, error) {
	return b.pageRef().Screenshot(false, nil)
}

type TextRepresentation struct {
	Text  string
	X, Y  int
	FG    int        `json:"FG"`
	Color color.RGBA `json:"-"`
}

func toASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x20 && r <= 0x7e {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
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
	w, h := b.Size()
	p := b.pageRef()
	snap, err := proto.DOMSnapshotCaptureSnapshot{
		ComputedStyles: []string{"color", "visibility", "opacity", "display", "clip-path", "clip", "overflow-x", "overflow-y"},
	}.Call(p)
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
		if col < 1 || col > w || row < 1 || row > h {
			continue
		}

		u := utf16.Encode([]rune(snap.Strings[textIdx]))
		start, end := boxes.Start[i], boxes.Start[i]+boxes.Length[i]
		if start < 0 || end > len(u) {
			continue
		}
		text := toASCII(string(utf16.Decode(u[start:end])))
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
