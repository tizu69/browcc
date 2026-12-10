package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

//go:embed client.lua
var clientLua string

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

		err = wsjson.Write(ctx, c, Redraw{Cols: cols, Rows: rows})
		if err != nil {
			log.Fatal(err)
		}

		for {
			var v envelope
			err := wsjson.Read(ctx, c, &v)
			if err != nil {
				log.Fatal(err)
			}
			switch v := v.msg.(type) {
			case *Resize:
				log.Println("resize", v.W, v.H)
			default:
				cancel()
				return
			}
		}
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}
