package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	card, head := "gpu0", monitor-1
	if m.windows() {
		card, head = fmt.Sprintf("gpu%d", monitor-1), 0
	}
	return q.do("screendump", map[string]any{"filename": path, "format": "png", "device": card, "head": head})
}

func (m machine) picture(monitor int) (image.Image, error) {
	dir, err := os.MkdirTemp("", "niwa")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "shot.png")
	if err := m.shot(monitor, file); err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// find prints where a colour is on a monitor, as X Y WIDTH HEIGHT in pixels.
func (m machine) find(monitor int, colour string) error {
	want, err := strconv.ParseUint(colour, 16, 24)
	if err != nil || len(colour) != 6 {
		return fmt.Errorf("%s is not a colour such as ff00ff", colour)
	}
	p, err := m.picture(monitor)
	if err != nil {
		return err
	}
	at := locate(p, uint32(want))
	if at.Empty() {
		return fmt.Errorf("monitor %d of %s shows nothing in the colour %s", monitor, m, colour)
	}
	fmt.Println(at.Min.X, at.Min.Y, at.Dx(), at.Dy())
	return nil
}

// locate returns the smallest box around every pixel of the colour.
func locate(p image.Image, want uint32) (found image.Rectangle) {
	for y := p.Bounds().Min.Y; y < p.Bounds().Max.Y; y++ {
		for x := p.Bounds().Min.X; x < p.Bounds().Max.X; x++ {
			if r, g, b, _ := p.At(x, y).RGBA(); r>>8<<16|g>>8<<8|b>>8 == want {
				found = found.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return found
}

// A box is a monitor's place on the desktop, in the desktop's own units.
type box struct{ X, Y, W, H float64 }

// layout lists the monitors that are on, the first one first. It is empty on a
// machine without a desktop.
func (m machine) layout() (monitors []box) {
	var out bytes.Buffer
	var err error
	if m.windows() {
		err = m.powershell(windowsLayout, &out)
	} else {
		err = m.ssh(inSession([]string{"/etc/niwa/layout"}), nil, &out, io.Discard)
	}
	if err != nil {
		return nil
	}
	for line := range strings.Lines(out.String()) {
		var b box
		if _, err := fmt.Sscan(line, &b.X, &b.Y, &b.W, &b.H); err == nil {
			monitors = append(monitors, b)
		}
	}
	return monitors
}

// listMonitors prints X Y WIDTH HEIGHT SCALE of each monitor that is on. A pixel
// of a screenshot, divided by the scale and added to X and Y, is a place on the
// desktop.
func (m machine) listMonitors() error {
	for i, b := range m.layout() {
		p, err := m.picture(i + 1)
		if err != nil {
			return err
		}
		fmt.Printf("%g %g %g %g %.4g\n", b.X, b.Y, b.W, b.H, float64(p.Bounds().Dx())/b.W)
	}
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

// screen sets the size and scale of a monitor. Each desktop has its own way, in
// /etc/niwa/screen.
func (m machine) screen(monitor int, size, scale string) error {
	var w, h int
	if _, err := fmt.Sscanf(size, "%dx%d", &w, &h); err != nil {
		return fmt.Errorf("%s is not a size such as 1920x1200", size)
	}
	if f, err := strconv.ParseFloat(scale, 64); err != nil || f <= 0 {
		return fmt.Errorf("%s is not a scale such as 1.5", scale)
	}
	return m.desktopScript("screen", strconv.Itoa(w), strconv.Itoa(h), scale, fmt.Sprintf("Virtual-%d", monitor))
}

// monitors turns the second monitor on or off.
func (m machine) monitors(count string) error {
	if m.windows() {
		return m.windowsMonitors(count)
	}
	return m.desktopScript("monitors", count)
}

func (m machine) desktopScript(name string, args ...string) error {
	if m.windows() {
		return fmt.Errorf("niwa %s does not work on Windows", name)
	}
	file := "/etc/niwa/" + name
	return m.run(append([]string{"sh", "-c", `[ -x "$0" ] || { echo "this machine has no $0" >&2; exit 1; }; exec "$0" "$@"`, file}, args...))
}

// view opens the live screen in the Mac's Screen Sharing app, with a password
// that is new each time.
func (m machine) view() error {
	q, err := m.qmp()
	if err != nil {
		return err
	}
	defer q.conn.Close()
	password := rand.Text()[:8] // VNC reads no more than 8 characters
	if err := q.do("set_password", map[string]any{"protocol": "vnc", "password": password}); err != nil {
		return err
	}
	b, err := q.ask("query-vnc", nil)
	if err != nil {
		return err
	}
	var vnc struct{ Host, Service string }
	if err := json.Unmarshal(b, &vnc); err != nil {
		return err
	}
	return exec.Command("open", "vnc://:"+password+"@"+vnc.Host+":"+vnc.Service).Run()
}
