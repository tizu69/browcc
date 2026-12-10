package main

import (
	"context"
	_ "embed"
	"fmt"
	"image/color"
	"log"
	"net/http"
	"os"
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

func main() {
	l = launcher.New().Headless(false)
	if bin := os.Getenv("CHROME_BIN"); bin != "" {
		l = l.Bin(bin)
	}
	r = rod.New().ControlURL(l.MustLaunch()).MustConnect()
	defer r.Close()
	defer l.Cleanup()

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

		b := NewBrow()

		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					img, err := b.Capture()
					if err != nil {
						log.Fatal(err)
					}
					text, err := b.Text()
					if err != nil {
						log.Fatal(err)
					}
					extras := make([]color.RGBA, 0, len(text))
					for _, t := range text {
						extras = append(extras, t.Color)
					}
					img, allcolors := SimplifyColors(img, 16, extras...)
					cells := [][]int{}
					for x := 0; x < b.W*2; x++ {
						for y := 0; y < b.H*3; y++ {
							c := img.At(x*cellW/2, y*cellH/3)
							rc := color.RGBAModel.Convert(c).(color.RGBA)
							if len(cells) <= y {
								cells = append(cells, []int{})
							}
							cells[y] = append(cells[y], slices.Index(allcolors, rc))
						}
					}
					for i := range text {
						text[i].FG = closestPaletteIndex(text[i].Color, allcolors)
					}
					if err := wsjson.Write(ctx, c, envelope{Redraw{
						P: allcolors, C: cells, T: text,
					}}); err != nil {
						log.Fatal(err)
					}
				}
			}
		}()

		for {
			var v envelope
			err := wsjson.Read(ctx, c, &v)
			if err != nil {
				log.Fatal(err)
			}
			switch v := v.msg.(type) {
			case *Resize:
				b.Resize(v.W, v.H)
			case *Navigate:
				b.Navigate(v.URL)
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
		}
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}
