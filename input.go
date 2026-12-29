package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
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
	_, err := q.ask(cmd, args)
	return err
}

func (q *qmp) ask(cmd string, args any) (json.RawMessage, error) {
	msg := map[string]any{"execute": cmd}
	if args != nil {
		msg["arguments"] = args
	}
	if err := json.NewEncoder(q.conn).Encode(msg); err != nil {
		return nil, err
	}
	for { // events arrive between replies
		var r struct {
			Return *json.RawMessage
			Error  *struct{ Desc string }
		}
		if err := q.dec.Decode(&r); err != nil {
			return nil, err
		}
		if r.Error != nil {
			return nil, errors.New(r.Error.Desc)
		}
		if r.Return != nil {
			return *r.Return, nil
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

// click clicks a pixel of a monitor's screenshot. The tablet covers the whole
// desktop, so the pixel is first placed on that.
func (m machine) click(monitor, x, y int) error {
	p, err := m.picture(monitor)
	if err != nil {
		return err
	}
	if m.windows() && monitor == 2 {
		return m.windowsClick(x, y)
	}
	at, all := box{W: 1, H: 1}, box{W: 1, H: 1}
	if m.windows() {
		// Its tablet covers the first monitor only.
	} else if layout := m.layout(); len(layout) >= monitor {
		at, all = layout[monitor-1], whole(layout)
		// On a desktop with this script, the tablet covers only the monitor that has
		// the pointer. The script moves the pointer to the right one.
		if len(layout) > 1 && m.ssh(inSession([]string{"/etc/niwa/point", strconv.Itoa(monitor)}), nil, io.Discard, io.Discard) == nil {
			all = at
		}
	} else if monitor > 1 {
		return fmt.Errorf("monitor %d of %s is off, run: niwa monitors %s %d", monitor, m, m, monitor)
	}
	tablet := func(pixel, size int, at, length, from, total float64) int {
		return int((at + float64(pixel)/float64(size)*length - from) / total * 32767)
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
		send(event("abs", map[string]any{"axis": "x", "value": tablet(x, p.Bounds().Dx(), at.X, at.W, all.X, all.W)}),
			event("abs", map[string]any{"axis": "y", "value": tablet(y, p.Bounds().Dy(), at.Y, at.H, all.Y, all.H)})),
		send(event("btn", map[string]any{"button": "left", "down": true})),
		send(event("btn", map[string]any{"button": "left", "down": false})),
	)
}
