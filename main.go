package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

//go:embed client.lua
var clientLua string

const (
	cols, rows   = 120, 40
	cellW, cellH = 8, 16
)

const css = `*, *::before, *::after {
	font-family: monospace !important;
	font-size: 13px !important;
	line-height: 16px !important;
	letter-spacing: 0 !important;
	font-variant-ligatures: none !important;
	-webkit-text-fill-color: transparent !important;
	text-shadow: none !important;
}`

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/browcc.lua", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		host := r.Host
		if !strings.Contains(host, ":") {
			host += ":8080"
		}
		fmt.Fprint(w, strings.ReplaceAll(clientLua, "%%HOST%%", host))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Fatal(err)
		}
		defer c.Close(websocket.StatusInternalError, "")

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		err = wsjson.Write(ctx, c, map[string]any{
			"t":    "redraw",
			"cols": cols,
			"rows": rows,
		})
		if err != nil {
			log.Fatal(err)
		}

		for {
			var v map[string]any
			err := wsjson.Read(ctx, c, &v)
			if err != nil {
				log.Fatal(err)
			}
		}
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func start() {
	url := "https://github.com"

	l := launcher.New().Headless(false)
	if bin := os.Getenv("CHROME_BIN"); bin != "" {
		l = l.Bin(bin)
	}
	defer l.Cleanup()
	browser := rod.New().ControlURL(l.MustLaunch()).MustConnect()
	defer browser.MustClose()

	page := browser.MustPage()
	page.MustSetViewport(cols*cellW, rows*cellH, 1, false)
	page.MustNavigate(url).MustWaitLoad()
	if err := page.AddStyleTag("", css); err != nil {
		log.Fatal(err)
	}
	page.MustWaitStable()

	snap, err := proto.DOMSnapshotCaptureSnapshot{
		ComputedStyles: []string{"color", "visibility"},
	}.Call(page)
	if err != nil {
		log.Fatal(err)
	}

	go func() {
		for {
			png, err := page.Screenshot(false, nil)
			if err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile("screenshot.png", png, 0o644); err != nil {
				log.Fatal(err)
			}

			printText(snap)
			time.Sleep(time.Second)
		}
	}()

	sigchan := make(chan os.Signal, 1)
	signal.Notify(sigchan, syscall.SIGINT, syscall.SIGTERM)
	<-sigchan
}

func printText(snap *proto.DOMSnapshotCaptureSnapshotResult) {
	doc := snap.Documents[0]
	var scrollX, scrollY float64
	if doc.ScrollOffsetX != nil {
		scrollX = *doc.ScrollOffsetX
	}
	if doc.ScrollOffsetY != nil {
		scrollY = *doc.ScrollOffsetY
	}

	boxes := doc.TextBoxes
	for i, li := range boxes.LayoutIndex {
		textIdx := doc.Layout.Text[li]
		style := doc.Layout.Styles[li] // same order as ComputedStyles
		if textIdx < 0 || len(style) < 2 || snap.Strings[style[1]] != "visible" {
			continue
		}

		b := boxes.Bounds[i] // x, y, width, height
		x, y := b[0]-scrollX, b[1]-scrollY
		col := int(math.Round(x / cellW))
		row := int((y + b[3]/2) / cellH)
		if x < 0 || col >= cols || y+b[3]/2 < 0 || row >= rows {
			continue
		}

		// Start and Length count UTF-16 code units.
		u := utf16.Encode([]rune(snap.Strings[textIdx]))
		start, end := boxes.Start[i], boxes.Start[i]+boxes.Length[i]
		if start < 0 || end > len(u) {
			continue
		}
		text := string(utf16.Decode(u[start:end]))

		fmt.Printf("row=%2d col=%3d color=%s %q\n", row, col, snap.Strings[style[0]], text)
	}
}
