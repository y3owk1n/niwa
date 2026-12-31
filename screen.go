package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// shot saves what a monitor shows. QEMU writes the file.
func (m machine) shot(monitor int, file string) error {
	if filepath.Ext(file) != ".png" {
		return errors.New("a screenshot's name ends in .png")
	}
	path, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	if monitor > 1 {
		p, err := m.picture(monitor)
		if err != nil {
			return err
		}
		if m.off(monitor, p) {
			return m.offError(monitor)
		}
	}
	return m.dump(monitor, path, "png")
}

// off reports whether a picture is black because its monitor is off. QEMU then draws
// one small line of text, or nothing.
func (m machine) off(monitor int, p picture) bool {
	black := picture{p.w, p.h, make([]byte, len(p.rgb))}
	return monitor > 1 && !p.differs(black) && len(m.layout()) < monitor
}

func (m machine) offError(monitor int) error {
	return fmt.Errorf("monitor %d of %s is off, run: niwa monitors %s %d", monitor, m, m, monitor)
}

func (m machine) dump(monitor int, path, format string) error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	card, head := "gpu0", monitor-1
	if m.windows() {
		card, head = fmt.Sprintf("gpu%d", monitor-1), 0
	}
	return q.do("screendump", map[string]any{"filename": path, "format": format, "device": card, "head": head})
}

// A picture holds three bytes for each pixel, row by row.
type picture struct {
	w, h int
	rgb  []byte
}

// picture reads the screen as PPM, which QEMU writes several times faster than
// PNG. The machine stands still while QEMU writes.
func (m machine) picture(monitor int) (p picture, err error) {
	dir, err := os.MkdirTemp("", "niwa")
	if err != nil {
		return p, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "shot.ppm")
	if err := m.dump(monitor, file, "ppm"); err != nil {
		return p, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return p, err
	}
	return readPPM(b)
}

func (p picture) header() string { return fmt.Sprintf("P6\n%d %d\n255\n", p.w, p.h) }

func (p picture) ppm() []byte { return append([]byte(p.header()), p.rgb...) }

func readPPM(b []byte) (p picture, err error) {
	if _, err := fmt.Fscanf(bytes.NewReader(b), "P6\n%d %d", &p.w, &p.h); err != nil {
		return p, fmt.Errorf("read the screenshot from QEMU: %w", err)
	}
	rows, ok := bytes.CutPrefix(b, []byte(p.header()))
	row := p.w * 3
	padded := (row + 3) / 4 * 4 // QEMU can fill each row up to a multiple of 4 bytes
	switch {
	case ok && len(rows) == row*p.h:
		p.rgb = rows
	case ok && len(rows) == padded*p.h:
		p.rgb = make([]byte, 0, row*p.h)
		for r := range slices.Chunk(rows, padded) {
			p.rgb = append(p.rgb, r[:row]...)
		}
	default:
		return p, errors.New("QEMU wrote a screenshot that niwa cannot read")
	}
	return p, nil
}

// findColour returns the box around every pixel of a colour.
func (m machine) findColour(monitor int, colour string, limit time.Duration) ([]image.Rectangle, error) {
	want, err := hex.DecodeString(colour)
	if err != nil || len(want) != 3 {
		return nil, fmt.Errorf("%s is not a colour such as ff00ff", colour)
	}
	return m.find(monitor, "the colour "+colour, limit, func(p picture) (found []image.Rectangle, err error) {
		if at := p.locate(want); !at.Empty() {
			found = append(found, at)
		}
		return found, nil
	})
}

var errNotThere = errors.New("does not show")

// find looks at a monitor, and tries again until the limit. With a limit, what it
// finds must also stand still, because a new window can move.
func (m machine) find(monitor int, what string, limit time.Duration, look func(picture) ([]image.Rectangle, error)) ([]image.Rectangle, error) {
	var last []image.Rectangle
	for end := time.Now().Add(limit); ; time.Sleep(200 * time.Millisecond) {
		p, err := m.picture(monitor)
		if err != nil {
			return nil, err
		}
		found, err := look(p)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 && (limit == 0 || slices.Equal(found, last)) {
			return found, nil
		}
		if last = found; !time.Now().Before(end) {
			if m.off(monitor, p) {
				return nil, m.offError(monitor)
			}
			break
		}
	}
	if len(last) > 0 {
		return nil, fmt.Errorf("%s on monitor %d of %s keeps moving", what, monitor, m)
	}
	return nil, fmt.Errorf("monitor %d of %s %w %s", monitor, m, errNotThere, what)
}

// still waits until the screen does not change for half a second.
func (m machine) still(monitor int, limit time.Duration) error {
	var last picture
	for end := time.Now().Add(limit); ; time.Sleep(500 * time.Millisecond) {
		p, err := m.picture(monitor)
		if err != nil {
			return err
		}
		if bytes.Equal(p.rgb, last.rgb) {
			return nil
		}
		if last = p; time.Now().After(end) {
			return fmt.Errorf("the screen of %s still changes after %s", m, limit)
		}
	}
}

var errNothingNew = errors.New("nothing new on the screen")

// opens starts something, and waits until it shows on a monitor. With no limit it
// does not wait.
func (m machine) opens(limit time.Duration, start func() error) error {
	if limit == 0 {
		return start()
	}
	_, err := m.appears(limit, start, nil, 1, 2)
	return err
}

// opensOn is the same for one monitor. Most desktops open a window on the monitor in
// use, which is where the last click was.
func (m machine) opensOn(monitor int, limit time.Duration, start func() error) error {
	p, err := m.picture(monitor)
	if err != nil {
		return err
	}
	if m.off(monitor, p) {
		return m.offError(monitor)
	}
	if err := errors.Join(m.click(monitor, p.w/2, p.h/2, "left"), m.key("escape")); err != nil { // labwc opens a menu there
		return err
	}
	_ = m.still(monitor, 3*time.Second) // Windows can still be drawing a monitor that just came on
	if limit == 0 {
		limit = 20 * time.Second
	}
	changed, err := m.appears(limit, start, nil, monitor)
	if errors.Is(err, errNothingNew) && changed != 0 {
		return fmt.Errorf("it opened on monitor %d of %s, not on %d", changed, m, monitor)
	}
	return err
}

// appears waits until one of the monitors shows something new and stands still. It
// returns the monitor that changed, also when that is another one. It ends early when
// failed, which can be nil, returns an error.
func (m machine) appears(limit time.Duration, start, failed func() error, on ...int) (changed int, err error) {
	look := func() (all [2]picture, err error) {
		all[0], err = m.picture(1)
		all[1], _ = m.picture(2) // it can be off
		return all, err
	}
	before, err := look()
	if err != nil {
		return 0, err
	}
	if err := start(); err != nil {
		return 0, err
	}
	last := before
	for end := time.Now().Add(limit); ; time.Sleep(300 * time.Millisecond) {
		now, err := look()
		if err != nil {
			return 0, err
		}
		if failed != nil {
			if err := failed(); err != nil {
				return 0, err
			}
		}
		changed = 0
		for i := range now {
			if now[i].differs(before[i]) && !now[i].differs(last[i]) {
				changed = i + 1
				if slices.Contains(on, changed) {
					return changed, nil
				}
			}
		}
		if last = now; time.Now().After(end) {
			return changed, fmt.Errorf("%w of %s after %s", errNothingNew, m, limit)
		}
	}
}

// differs reports whether more than 1% of the pixels are not the same. A clock or a
// cursor changes less.
func (p picture) differs(from picture) bool {
	if p.w != from.w || p.h != from.h {
		return true
	}
	changed := 0
	for i := 0; i < len(p.rgb); i += 3 {
		if p.rgb[i] != from.rgb[i] || p.rgb[i+1] != from.rgb[i+1] || p.rgb[i+2] != from.rgb[i+2] {
			changed++
		}
	}
	return changed > p.w*p.h/100
}

// locate returns the smallest box around every pixel of the colour.
func (p picture) locate(want []byte) (found image.Rectangle) {
	for y := range p.h {
		for x := range p.w {
			if i := (y*p.w + x) * 3; p.rgb[i] == want[0] && p.rgb[i+1] == want[1] && p.rgb[i+2] == want[2] {
				found = found.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return found
}

func (p picture) image() *image.RGBA {
	to := image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	for i := range p.w * p.h {
		copy(to.Pix[i*4:], p.rgb[i*3:i*3+3])
		to.Pix[i*4+3] = 255
	}
	return to
}

// A box is a monitor's place on the desktop, in the desktop's own units. Windows, where they
// are pixels, adds the scale of its first monitor.
type box struct{ X, Y, W, H, First float64 }

var (
	errFrozen    = errors.New("the desktop does not answer")
	errNoDesktop = errors.New("has no desktop")
)

// layout is askLayout for those who can do without an answer.
func (m machine) layout() []box {
	monitors, _ := m.askLayout()
	return monitors
}

// askLayout lists the monitors that are on, the first one first.
func (m machine) askLayout() (monitors []box, err error) {
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		monitors, err = m.askLayoutOnce()
		if len(monitors) > 0 || errors.Is(err, errFrozen) {
			return monitors, err
		}
		if r, e := m.recipe(); e == nil && !r.desktop {
			return nil, fmt.Errorf("%s %w", m, errNoDesktop)
		}
		if time.Now().After(end) { // a desktop that is busy with a new monitor can miss one question
			return nil, errors.Join(fmt.Errorf("the desktop of %s names no monitor, look with: niwa shot %s", m, m), err)
		}
	}
}

func (m machine) askLayoutOnce() (monitors []box, err error) {
	var out, errs bytes.Buffer
	if m.windows() {
		err = m.powershell(windowsLayout, &out)
	} else {
		err = m.ssh(inSession([]string{"timeout", "10", "/etc/niwa/layout"}), nil, &out, &errs)
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 124 {
			return nil, fmt.Errorf("%w, look with: niwa shot %s", errFrozen, m)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, tail(errs.Bytes(), 5))
	}
	for line := range strings.Lines(out.String()) {
		var b box
		if n, _ := fmt.Sscan(line, &b.X, &b.Y, &b.W, &b.H, &b.First); n >= 4 {
			monitors = append(monitors, b)
		}
	}
	return monitors, nil
}

// listMonitors prints X Y WIDTH HEIGHT SCALE of each monitor that is on. A pixel
// of a screenshot, divided by the scale and added to X and Y, is a place on the
// desktop.
func (m machine) listMonitors() error {
	if err := m.on(); err != nil {
		return err
	}
	all, err := m.askLayout()
	if err != nil {
		return err
	}
	var out strings.Builder // one write, because head -1 in a script ends a command that writes on
	if toOut.live {
		out.WriteString(toOut.paint(dim, "X Y WIDTH HEIGHT SCALE") + "\n")
	}
	for i, b := range all {
		p, err := m.picture(i + 1)
		if err != nil {
			return err
		}
		fmt.Fprintf(&out, "%g %g %g %g %.4g\n", b.X, b.Y, b.W, b.H, float64(p.w)/b.W)
	}
	fmt.Print(out.String())
	return nil
}

// whole is the smallest box around all monitors.
func whole(monitors []box) box {
	all := monitors[0]
	for _, b := range monitors[1:] {
		right, bottom := max(all.X+all.W, b.X+b.W), max(all.Y+all.H, b.Y+b.H)
		all.X, all.Y = min(all.X, b.X), min(all.Y, b.Y)
		all.W, all.H = right-all.X, bottom-all.Y
	}
	return all
}

// screen sets the size and scale of a monitor, or its scale alone. Each desktop has
// its own way, in /etc/niwa/screen.
func (m machine) screen(monitor int, args []string) error {
	var w, h int
	scale := args[0]
	_, err := fmt.Sscanf(args[0], "%dx%d", &w, &h)
	sized := err == nil
	if sized {
		scale = append(args[1:], "1")[0]
	} else if len(args) > 1 {
		return fmt.Errorf("%s is not a size such as 1920x1200", args[0])
	}
	factor, err := strconv.ParseFloat(scale, 64)
	if err != nil || factor <= 0 {
		return fmt.Errorf("%s is not a scale such as 1.5", scale)
	}
	if !sized {
		p, err := m.picture(monitor)
		if err != nil {
			return err
		}
		if m.off(monitor, p) {
			return m.offError(monitor)
		}
		w, h = p.w, p.h
	}
	if m.windows() {
		err = m.windowsScreen(monitor, w, h, factor)
	} else {
		err = m.desktopScript("screen", strconv.Itoa(w), strconv.Itoa(h), scale, fmt.Sprintf("Virtual-%d", monitor))
	}
	if err != nil {
		if p, e := m.picture(monitor); e == nil && m.off(monitor, p) {
			return m.offError(monitor)
		}
		return err
	}
	// The desktop can need a moment, or succeed and take another size.
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		p, err := m.picture(monitor)
		if err != nil || p.w == w && p.h == h {
			return err
		}
		if time.Now().After(end) {
			if m.off(monitor, p) {
				return nil
			}
			return fmt.Errorf("monitor %d of %s did not take %dx%d, it has %dx%d", monitor, m, w, h, p.w, p.h)
		}
	}
}

// monitors turns the second monitor on or off.
func (m machine) monitors(count string) error {
	if m.windows() {
		return m.windowsMonitors(count)
	}
	if err := m.desktopScript("monitors", count); err != nil {
		return err
	}
	// GNOME keeps the windows on a monitor for some seconds after it is gone.
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if strconv.Itoa(len(m.layout())) == count {
			return nil
		}
	}
	return fmt.Errorf("the desktop of %s still has another number of monitors, look with: niwa monitors %s", m, m)
}

func (m machine) desktopScript(name string, args ...string) error {
	file := "/etc/niwa/" + name
	missing := fmt.Sprintf("niwa: %s %v", m, errNoDesktop)
	if r, err := m.recipe(); err == nil && r.desktop {
		missing = fmt.Sprintf("niwa: %s cannot do this, because its script does not write %s", m, file)
	}
	return m.run(append([]string{"sh", "-c", `[ -x "$1" ] || { echo "$0" >&2; exit 1; }; exec "$@"`, missing, file}, args...))
}

// A vnc is the live screen, and who watches it.
type vnc struct {
	Host, Service string
	Clients       []any
}

func (q *qmp) vnc() (v vnc, err error) {
	b, err := q.ask("query-vnc", nil)
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal(b, &v)
}

// view opens the live screen in a VNC app, with a password that is new each time.
func (m machine) view() error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	if m.windows() { // a viewer sends places, which the mouse cannot take
		if err := q.use(true); err != nil {
			return err
		}
	}
	password := rand.Text()[:8] // VNC reads no more than 8 characters
	if err := q.do("set_password", map[string]any{"protocol": "vnc", "password": password}); err != nil {
		return err
	}
	vnc, err := q.vnc()
	if err != nil {
		return err
	}
	return openScreen(vnc.Host+":"+vnc.Service, password)
}
