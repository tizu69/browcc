package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

//go:embed client.lua
var clientLua string

var (
	frameInterval     = 100 * time.Millisecond
	frameIntervalFlag = flag.Duration("interval", 100, "frame interval ms")
	addrFlag          = flag.String("addr", ":8080", "listen address")
	chromeBinFlag     = flag.String("chrome-bin", "", "chrome binary path (optional)")
	headfulFlag       = flag.Bool("headful", false, "whether to run the browser with a gui")
)

func main() {
	flag.Parse()
	if *frameIntervalFlag > 0 {
		frameInterval = *frameIntervalFlag * time.Millisecond
	}

	if *headfulFlag {
		log.Println("running in headful mode, window will open when you run the client")
	}

	l = launcher.New().Headless(!*headfulFlag)
	if bin := *chromeBinFlag; bin != "" {
		l = l.Bin(bin)
	}
	r = rod.New().ControlURL(l.MustLaunch()).MustConnect()
	defer r.Close()
	defer l.Cleanup()

	mux := http.NewServeMux()
	mux.HandleFunc("/browcc.lua", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, strings.ReplaceAll(clientLua, "%%HOST%%", r.Host))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Println("accept:", err)
			return
		}
		defer c.Close(websocket.StatusInternalError, "")

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		b := NewBrow()
		defer b.Close()

		wake := make(chan struct{}, 1)
		go func() {
			ticker := time.NewTicker(frameInterval)
			defer ticker.Stop()

			var lastShot, lastMsg []byte
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				case <-wake:
				}

				shot, err := b.Capture()
				if err != nil {
					log.Println("capture:", err)
					continue
				}
				if bytes.Equal(shot, lastShot) { // nothing visually changed
					continue
				}

				img, err := png.Decode(bytes.NewReader(shot))
				if err != nil {
					log.Println("decode:", err)
					continue
				}
				text, err := b.Text()
				if err != nil {
					log.Println("text:", err)
					continue
				}
				extras := make([]color.RGBA, 0, len(text))
				for _, t := range text {
					extras = append(extras, t.Color)
				}
				img, allcolors := SimplifyColors(img, 16, extras...)
				w, h := b.Size()
				cells := make([][]int, h*3)
				for y := range cells {
					cells[y] = make([]int, w*2)
				}
				for y := 0; y < h*3; y++ {
					for x := 0; x < w*2; x++ {
						c := img.At(x*cellW/2, y*cellH/3)
						rc := color.RGBAModel.Convert(c).(color.RGBA)
						idx := max(slices.Index(allcolors, rc), 0)
						cells[y][x] = idx
					}
				}
				for i := range text {
					text[i].FG = closestPaletteIndex(text[i].Color, allcolors)
				}
				data, err := json.Marshal(envelope{Redraw{
					P: allcolors, C: cells, T: text,
				}})
				if err != nil {
					log.Println("marshal:", err)
					continue
				}
				lastShot = shot
				if bytes.Equal(data, lastMsg) {
					continue
				}
				lastMsg = data
				if err := c.Write(ctx, websocket.MessageText, data); err != nil {
					log.Println("write:", err)
					return
				}
			}
		}()

		for {
			var v envelope
			err := wsjson.Read(ctx, c, &v)
			if err != nil {
				log.Println("read:", err)
				return
			}
			switch v := v.msg.(type) {
			case *Resize:
				b.Resize(v.W, v.H)
			case *Navigate:
				b.Navigate(v.URL)
			case *Back:
				b.GoBack()
			case *MouseClick:
				b.MouseClick(v.Button, v.X, v.Y)
			case *MouseUp:
				b.MouseUp(v.Button, v.X, v.Y)
			case *MouseDrag:
				b.MouseDrag(v.Button, v.X, v.Y)
			case *MouseScroll:
				b.MouseScroll(v.Dir, v.X, v.Y)
			case *Key:
				b.KeyDown(v.Key)
			case *KeyUp:
				b.KeyUp(v.Key)
			case *Char:
				b.Char(v.Char)
			case *Paste:
				b.Paste(v.Text)
			default:
				cancel()
				return
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	})
	log.Fatal(http.ListenAndServe(*addrFlag, mux))
}
