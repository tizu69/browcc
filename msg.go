package main

import (
	"encoding/json"
	"fmt"
	"image/color"
)

type msg interface{ typ() string }

var msgs = map[string]func() msg{
	"redraw":   func() msg { return &Redraw{} },
	"resize":   func() msg { return &Resize{} },
	"navigate": func() msg { return &Navigate{} },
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
