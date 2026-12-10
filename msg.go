package main

import (
	"encoding/json"
	"fmt"
	"image/color"
)

type msg interface{ typ() string }

var msgs = map[string]func() msg{
	"redraw":       func() msg { return &Redraw{} },
	"resize":       func() msg { return &Resize{} },
	"navigate":     func() msg { return &Navigate{} },
	"back":         func() msg { return &Back{} },
	"mouse_click":  func() msg { return &MouseClick{} },
	"mouse_up":     func() msg { return &MouseUp{} },
	"mouse_drag":   func() msg { return &MouseDrag{} },
	"mouse_scroll": func() msg { return &MouseScroll{} },
	"key":          func() msg { return &Key{} },
	"key_up":       func() msg { return &KeyUp{} },
	"char":         func() msg { return &Char{} },
	"paste":        func() msg { return &Paste{} },
}

type envelope struct{ msg }

func (e *envelope) UnmarshalJSON(data []byte) (err error) {
	var head struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	newMsg, ok := msgs[head.T]
	if !ok {
		return fmt.Errorf("unknown message type %q", head.T)
	}
	m := newMsg()
	if err := json.Unmarshal(data, m); err != nil {
		return err
	}
	e.msg = m
	return nil
}

func (e envelope) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(e.msg)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	fields["t"], err = json.Marshal(e.typ())
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

// Redraw is S -> C
type Redraw struct {
	P []color.RGBA
	C [][]int
	T []TextRepresentation
}

func (Redraw) typ() string { return "redraw" }

// Resize is C -> S
type Resize struct{ W, H int }

func (Resize) typ() string { return "resize" }

// Navigate is C -> S
type Navigate struct{ URL string }

func (Navigate) typ() string { return "navigate" }

// Back is C -> S
type Back struct{}

func (Back) typ() string { return "back" }

// MouseClick is C -> S
type MouseClick struct{ Button, X, Y int }

func (MouseClick) typ() string { return "mouse_click" }

// MouseUp is C -> S
type MouseUp struct{ Button, X, Y int }

func (MouseUp) typ() string { return "mouse_up" }

// MouseDrag is C -> S
type MouseDrag struct{ Button, X, Y int }

func (MouseDrag) typ() string { return "mouse_drag" }

// MouseScroll is C -> S. Dir: -1 up, 1 down.
type MouseScroll struct{ Dir, X, Y int }

func (MouseScroll) typ() string { return "mouse_scroll" }

// Key is C -> S
type Key struct {
	Key  int
	Held bool
}

func (Key) typ() string { return "key" }

// KeyUp is C -> S
type KeyUp struct{ Key int }

func (KeyUp) typ() string { return "key_up" }

// Char is C -> S
type Char struct{ Char string }

func (Char) typ() string { return "char" }

// Paste is C -> S
type Paste struct{ Text string }

func (Paste) typ() string { return "paste" }
