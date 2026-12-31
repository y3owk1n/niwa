package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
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
	if err := m.on(); err != nil {
		return nil, err
	}
	c, err := net.Dial("unix", filepath.Join(m.dir(), "qmp.sock"))
	if err != nil {
		return nil, fmt.Errorf("reach QEMU of %s: %w", m, err)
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

var errNoKey = errors.New("is not a key")

// shifted holds the characters that need Shift on a US keyboard.
var shifted = map[rune]string{
	'!': "1", '@': "2", '#': "3", '$': "4", '%': "5", '^': "6", '&': "7", '*': "8", '(': "9", ')': "0",
	'_': "-", '+': "=", ':': ";", '"': "'", '<': ",", '>': ".", '?': "/", '{': "[", '}': "]", '|': "\\", '~': "`",
}

func (q *qmp) press(keys ...string) error {
	return q.pressFor(40*time.Millisecond, 40*time.Millisecond, keys)
}

// pressFor holds the keys, and then waits before the next one.
func (q *qmp) pressFor(hold, pause time.Duration, keys []string) error {
	var codes []map[string]string
	named := map[string]string{} // what the user called each key
	for _, key := range keys {
		k := strings.ToLower(key)
		if name, ok := keyNames[k]; ok {
			k = name
		}
		named[k] = key
		codes = append(codes, map[string]string{"type": "qcode", "data": k})
	}
	err := q.do("send-key", map[string]any{"keys": codes, "hold-time": hold.Milliseconds()})
	if err != nil {
		for k, key := range named {
			if strings.HasSuffix(err.Error(), "does not accept value '"+k+"'") {
				err = fmt.Errorf("%q %w", key, errNoKey)
			}
		}
	}
	time.Sleep(hold + pause)
	return err
}

func (m machine) typeText(text string) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	for _, r := range text {
		// Shorter than this, a busy KDE gets letters wrong. Shift needs more time.
		keys, hold, pause := []string{string(r)}, 20*time.Millisecond, time.Duration(0)
		if base, ok := shifted[r]; ok {
			keys = []string{"shift", base}
		} else if unicode.IsUpper(r) {
			keys = []string{"shift", string(r)}
		}
		if len(keys) > 1 {
			hold, pause = 2*hold, 2*hold
		}
		if err := q.pressFor(hold, pause, keys); err != nil {
			if errors.Is(err, errNoKey) {
				err = errors.New("a US keyboard does not have it, so paste the text, see: niwa help clipboard")
			}
			return fmt.Errorf("cannot type %q: %w", r, err)
		}
	}
	time.Sleep(60 * time.Millisecond) // the app needs a moment for the last key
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

// A pointer moves and presses the machine's mouse. Its tablet covers the whole
// desktop, so a pixel of a monitor's screenshot is first placed on that.
type pointer struct {
	*qmp
	w, h    int // of the screenshot
	at, all box // the monitor, and what the tablet covers

	// Something else moved the pointer. Linux drops a place that is the last one of the
	// tablet, so the pointer has to go through another one.
	moved bool

	// On the second monitor of Windows, which the tablet cannot reach, place puts the
	// pointer on a pixel, and returns the scale there. A mouse does the rest.
	place func(x, y int) (scale float64, err error)
	scale float64
	x, y  int
}

func (m machine) pointer(monitor int) (*pointer, error) {
	p, err := m.picture(monitor)
	if err != nil {
		return nil, err
	}
	at, all, moved := box{W: 1, H: 1}, box{W: 1, H: 1}, false
	if m.windows() {
		if m.off(monitor, p) {
			return nil, m.offError(monitor)
		}
	} else if layout := m.layout(); len(layout) >= monitor {
		at, all = layout[monitor-1], whole(layout)
		// On a desktop with this script, the tablet covers only the monitor that has
		// the pointer. The script moves the pointer to the right one.
		if len(layout) > 1 && m.ssh(inSession([]string{"/etc/niwa/point", strconv.Itoa(monitor)}), nil, io.Discard, io.Discard) == nil {
			all, moved = at, true
		}
	} else if monitor > 1 {
		return nil, m.offError(monitor)
	}
	q, err := m.qmp()
	if err != nil {
		return nil, err
	}
	to := &pointer{qmp: q, w: p.w, h: p.h, at: at, all: all, moved: moved}
	if m.windows() {
		if monitor == 2 {
			to.place = m.placePointer
		}
		if err := q.use(monitor == 1); err != nil {
			q.conn.Close()
			return nil, err
		}
	}
	return to, nil
}

// use has the buttons and the wheel come from the tablet, or from the mouse. With each
// event, the tablet also takes the pointer back to where it left it.
func (q *qmp) use(tablet bool) error {
	out, err := q.ask("query-mice", nil)
	if err != nil {
		return err
	}
	var mice []struct {
		Index    int
		Absolute bool
	}
	if err := json.Unmarshal(out, &mice); err != nil {
		return err
	}
	for _, mouse := range mice {
		if mouse.Absolute == tablet {
			return q.do("human-monitor-command", map[string]any{"command-line": fmt.Sprintf("mouse_set %d", mouse.Index)})
		}
	}
	return errors.New("the machine has no mouse")
}

func (p *pointer) send(events ...any) error {
	defer time.Sleep(80 * time.Millisecond)
	return p.do("input-send-event", map[string]any{"events": events})
}

func (p *pointer) move(x, y int) error {
	if p.place != nil {
		return p.moveMouse(x, y)
	}
	if p.moved {
		p.moved = false
		next := func(pixel int) int { return max(pixel-1, 1-pixel) }
		if err := p.move(next(x), next(y)); err != nil {
			return err
		}
	}
	axis := func(name string, pixel, size int, at, length, from, total float64) any {
		value := int((at + float64(pixel)/float64(size)*length - from) / total * 32767)
		return map[string]any{"type": "abs", "data": map[string]any{"axis": name, "value": value}}
	}
	return p.send(axis("x", x, p.w, p.at.X, p.at.W, p.all.X, p.all.W), axis("y", y, p.h, p.at.Y, p.at.H, p.all.Y, p.all.H))
}

// moveMouse moves on from where the pointer is. Windows multiplies that by the scale.
func (p *pointer) moveMouse(x, y int) (err error) {
	from := image.Pt(p.x, p.y)
	p.x, p.y = x, y
	if p.scale == 0 {
		p.scale, err = p.place(x, y)
		return err
	}
	counts := func(from, to int) int {
		return int(math.Round(float64(to)/p.scale) - math.Round(float64(from)/p.scale))
	}
	const most = 127 // the driver drops what is over it
	for dx, dy := counts(from.X, x), counts(from.Y, y); dx != 0 || dy != 0; {
		stepX, stepY := max(-most, min(most, dx)), max(-most, min(most, dy))
		if err := p.send(rel("x", stepX), rel("y", stepY)); err != nil {
			return err
		}
		dx, dy = dx-stepX, dy-stepY
	}
	return nil
}

func rel(axis string, value int) any {
	return map[string]any{"type": "rel", "data": map[string]any{"axis": axis, "value": value}}
}

func (p *pointer) button(name string, down bool) error {
	return p.send(map[string]any{"type": "btn", "data": map[string]any{"button": name, "down": down}})
}

func (p *pointer) press(button string) error {
	return errors.Join(p.button(button, true), p.button(button, false))
}

// click clicks a pixel. The kind is left, right, middle, or double.
func (m machine) click(monitor, x, y int, kind string) error {
	p, err := m.pointer(monitor)
	if err != nil {
		return err
	}
	defer p.conn.Close()
	if err := p.move(x, y); err != nil {
		return err
	}
	if kind == "double" {
		return errors.Join(p.press("left"), p.press("left"))
	}
	return p.press(kind)
}

// move leaves the pointer on a pixel.
func (m machine) move(monitor, x, y int) error {
	p, err := m.pointer(monitor)
	if err != nil {
		return err
	}
	defer p.conn.Close()
	return p.move(x, y)
}

// drag holds the left button from one pixel to another. It stops on the way,
// because a program can ignore a drag that jumps.
func (m machine) drag(monitor, x, y, toX, toY int) error {
	p, err := m.pointer(monitor)
	if err != nil {
		return err
	}
	defer p.conn.Close()
	if err := errors.Join(p.move(x, y), p.button("left", true)); err != nil {
		return err
	}
	const steps = 10
	for i := 1; i <= steps && err == nil; i++ {
		err = p.move(x+(toX-x)*i/steps, y+(toY-y)*i/steps)
	}
	return errors.Join(err, p.button("left", false))
}

// scroll turns the wheel where the pointer is.
func (m machine) scroll(direction string, steps int) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	p := pointer{qmp: q}
	defer p.conn.Close()
	for i := 0; i < steps && err == nil; i++ {
		err = p.press("wheel-" + direction)
	}
	return err
}
