package main

import (
	"bytes"
	"image"
	"image/png"
	"log"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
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

//
// func start() {
// 	url := "https://github.com"
//
// 	browser := rod.New().ControlURL(l.MustLaunch()).MustConnect()
// 	defer browser.MustClose()
//
// 	page := browser.MustPage()
// 	page.MustSetViewport(2*cellW, 2*cellH, 1, false)
// 	page.MustWaitStable()
//
// 	go func() {
// 		for {
// 			snap, err := proto.DOMSnapshotCaptureSnapshot{
// 				ComputedStyles: []string{"color", "visibility"},
// 			}.Call(page)
// 			if err != nil {
// 				log.Fatal(err)
// 			}
// 			png, err := page.Screenshot(false, nil)
// 			if err != nil {
// 				log.Fatal(err)
// 			}
// 			if err := os.WriteFile("screenshot.png", png, 0o644); err != nil {
// 				log.Fatal(err)
// 			}
//
// 			printText(snap)
// 			time.Sleep(time.Second)
// 		}
// 	}()
//
// 	sigchan := make(chan os.Signal, 1)
// 	signal.Notify(sigchan, syscall.SIGINT, syscall.SIGTERM)
// 	<-sigchan
// }
//
// func printText(snap *proto.DOMSnapshotCaptureSnapshotResult) {
// 	doc := snap.Documents[0]
// 	var scrollX, scrollY float64
// 	if doc.ScrollOffsetX != nil {
// 		scrollX = *doc.ScrollOffsetX
// 	}
// 	if doc.ScrollOffsetY != nil {
// 		scrollY = *doc.ScrollOffsetY
// 	}
//
// 	boxes := doc.TextBoxes
// 	for i, li := range boxes.LayoutIndex {
// 		textIdx := doc.Layout.Text[li]
// 		style := doc.Layout.Styles[li] // same order as ComputedStyles
// 		if textIdx < 0 || len(style) < 2 || snap.Strings[style[1]] != "visible" {
// 			continue
// 		}
//
// 		b := boxes.Bounds[i] // x, y, width, height
// 		x, y := b[0]-scrollX, b[1]-scrollY
// 		col := int(math.Round(x / cellW))
// 		row := int((y + b[3]/2) / cellH)
// 		if x < 0 || col >= cols || y+b[3]/2 < 0 || row >= rows {
// 			continue
// 		}
//
// 		// Start and Length count UTF-16 code units.
// 		u := utf16.Encode([]rune(snap.Strings[textIdx]))
// 		start, end := boxes.Start[i], boxes.Start[i]+boxes.Length[i]
// 		if start < 0 || end > len(u) {
// 			continue
// 		}
// 		text := string(utf16.Decode(u[start:end]))
//
// 		fmt.Printf("row=%2d col=%3d color=%s %q\n", row, col, snap.Strings[style[0]], text)
// 	}
// }
