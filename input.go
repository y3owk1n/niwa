package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// qmp is QEMU's control socket. Keys and clicks sent here reach the guest as
// real hardware events.
type qmp struct {
	conn net.Conn
	dec  *json.Decoder
}

func (m machine) qmp() (*qmp, error) {
	c, err := net.Dial("unix", filepath.Join(m.dir(), "qmp.sock"))
	if err != nil {
		return nil, fmt.Errorf("%s is not running: %w", m, err)
	}
	q := &qmp{c, json.NewDecoder(c)}
	var hello any
	if err := q.dec.Decode(&hello); err != nil {
		return nil, err
	}
	return q, q.do("qmp_capabilities", nil)
}

func (q *qmp) do(cmd string, args any) error {
	msg := map[string]any{"execute": cmd}
	if args != nil {
		msg["arguments"] = args
	}
	if err := json.NewEncoder(q.conn).Encode(msg); err != nil {
		return err
	}
	for { // events arrive between replies
		var r struct {
			Return *json.RawMessage
			Error  *struct{ Desc string }
		}
		if err := q.dec.Decode(&r); err != nil {
			return err
		}
		if r.Error != nil {
			return errors.New(r.Error.Desc)
		}
		if r.Return != nil {
			return nil
		}
	}
}

var keyNames = map[string]string{
	" ": "spc", "space": "spc", "escape": "esc", "return": "ret", "enter": "ret", "super": "meta_l", "control": "ctrl",
	"/": "slash", ".": "dot", ",": "comma", "-": "minus", "=": "equal", ";": "semicolon", "'": "apostrophe", "\n": "ret",
	"[": "bracket_left", "]": "bracket_right", "\\": "backslash", "`": "grave_accent", "\t": "tab",
}

// shifted holds the characters that need Shift on a US keyboard.
var shifted = map[rune]string{
	'!': "1", '@': "2", '#': "3", '$': "4", '%': "5", '^': "6", '&': "7", '*': "8", '(': "9", ')': "0",
	'_': "-", '+': "=", ':': ";", '"': "'", '<': ",", '>': ".", '?': "/", '{': "[", '}': "]", '|': "\\", '~': "`",
}

func (q *qmp) press(keys ...string) error {
	var codes []map[string]string
	for _, k := range keys {
		k = strings.ToLower(k)
		if name, ok := keyNames[k]; ok {
			k = name
		}
		codes = append(codes, map[string]string{"type": "qcode", "data": k})
	}
	err := q.do("send-key", map[string]any{"keys": codes, "hold-time": 40})
	time.Sleep(80 * time.Millisecond)
	return err
}

func (m machine) typeText(text string) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	for _, r := range text {
		keys := []string{string(r)}
		if base, ok := shifted[r]; ok {
			keys = []string{"shift", base}
		} else if unicode.IsUpper(r) {
			keys = []string{"shift", string(r)}
		}
		if err := q.press(keys...); err != nil {
			return fmt.Errorf("cannot type %q: %w", r, err)
		}
	}
	return nil
}

func (m machine) key(combo string) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	return q.press(strings.Split(combo, "+")...)
}

func (m machine) click(x, y int) error {
	w, h, err := m.size()
	if err != nil {
		return err
	}
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	send := func(events ...any) error {
		defer time.Sleep(80 * time.Millisecond)
		return q.do("input-send-event", map[string]any{"events": events})
	}
	event := func(kind string, data map[string]any) any { return map[string]any{"type": kind, "data": data} }
	return errors.Join(
		send(event("abs", map[string]any{"axis": "x", "value": x * 32767 / w}), event("abs", map[string]any{"axis": "y", "value": y * 32767 / h})),
		send(event("btn", map[string]any{"button": "left", "down": true})),
		send(event("btn", map[string]any{"button": "left", "down": false})),
	)
}
