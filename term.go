package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// How niwa writes to a person. On a terminal it adds colour, and a line at the bottom for
// each thing that runs. Anywhere else, such as a pipe, a CI log, or an AI, it writes plain
// lines, so what a script reads never depends on the terminal.

const (
	bold   = "1"
	dim    = "2"
	red    = "31"
	green  = "32"
	yellow = "33"
	cyan   = "36"
)

type style struct {
	live, colour bool
	width        int
}

// styleOf follows NO_COLOR and FORCE_COLOR, as other tools do.
func styleOf(f *os.File) (s style) {
	if term.IsTerminal(int(f.Fd())) && os.Getenv("TERM") != "dumb" {
		s.live = true
		if s.width, _, _ = term.GetSize(int(f.Fd())); s.width <= 0 {
			s.width = 80
		}
	}
	s.colour = (s.live || os.Getenv("FORCE_COLOR") != "") && os.Getenv("NO_COLOR") == ""
	return s
}

func (s style) paint(code, text string) string {
	if !s.colour || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

var toOut, toErr = styleOf(os.Stdout), styleOf(os.Stderr)

// A wait is something that runs right now.
type wait struct {
	of, line, note string
	since          time.Time
}

// board holds the lines at the bottom of the terminal.
var board struct {
	mu    sync.Mutex
	waits []*wait
	drawn int
	frame int
	stop  chan struct{}
}

const (
	frames   = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	flash    = 200 * time.Millisecond // what ends sooner is not worth a line
	maxWaits = 8
)

// say writes a line that stays, above the waits.
func say(who, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if who != "" {
		code := bold
		if who == "niwa" { // an error
			code = "1;" + red
		}
		line = toErr.paint(code, who) + ": " + line
	}
	write(os.Stderr, line+"\n")
}

func write(to *os.File, text string) {
	board.mu.Lock()
	defer board.mu.Unlock()
	_, _ = os.Stderr.WriteString(erase())
	_, _ = to.WriteString(text)
	redraw("")
}

// busy shows on a terminal that something runs, until done is called. Of several waits of
// the same thing, only the last one shows. The one of nothing stands below the others.
func busy(of, line string) (w *wait, done func()) {
	w = &wait{of: of, line: line, since: time.Now()}
	if !toErr.live {
		return w, func() {}
	}
	board.mu.Lock()
	defer board.mu.Unlock()
	if board.waits = append(board.waits, w); len(board.waits) == 1 {
		board.stop = make(chan struct{})
		go spin(board.stop)
	}
	return w, sync.OnceFunc(func() {
		board.mu.Lock()
		defer board.mu.Unlock()
		old := erase()
		board.waits = slices.DeleteFunc(board.waits, func(o *wait) bool { return o == w })
		if len(board.waits) == 0 {
			close(board.stop)
		}
		redraw(old)
	})
}

// says changes the end of the line of a wait.
func (w *wait) says(note string) {
	board.mu.Lock()
	defer board.mu.Unlock()
	w.note = note
}

// is changes what a wait is for.
func (w *wait) is(line string) {
	board.mu.Lock()
	defer board.mu.Unlock()
	w.line, w.note = line, ""
}

func spin(stop chan struct{}) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			board.mu.Lock()
			board.frame++
			redraw(erase())
			board.mu.Unlock()
		}
	}
}

// erase returns what removes the lines.
func erase() string {
	n := board.drawn
	board.drawn = 0
	if n == 0 {
		return ""
	}
	return strings.Repeat("\x1b[1A\x1b[2K", n) + "\r"
}

// redraw writes the lines after what erases the old ones. Two writes would flicker.
func redraw(old string) {
	var show []*wait
	for i, w := range board.waits {
		later := slices.ContainsFunc(board.waits[i+1:], func(o *wait) bool { return o.of == w.of })
		if !later && time.Since(w.since) > flash {
			show = append(show, w)
		}
	}
	slices.SortStableFunc(show, func(a, b *wait) int { return strings.Compare(last(a), last(b)) })
	show = show[max(0, len(show)-maxWaits):]
	spinner := []rune(frames)
	var out strings.Builder
	for _, w := range show {
		end := "  " + elapsed(time.Since(w.since))
		if w.note != "" {
			end += ", " + w.note
		}
		// A line that wraps could not be erased again.
		text, tail := []rune(w.line), []rune(end)
		text = text[:min(len(text), max(0, toErr.width-3))]
		tail = tail[:min(len(tail), max(0, toErr.width-3-len(text)))]
		out.WriteString(toErr.paint(cyan, string(spinner[board.frame%len(spinner)])) + " " + string(text) + toErr.paint(dim, string(tail)) + "\n")
	}
	_, _ = os.Stderr.WriteString(old + out.String())
	board.drawn = len(show)
}

// columns is how wide a list of names is.
func columns[name ~string](names []name) int {
	wide := 16
	for _, n := range names {
		wide = max(wide, len(n))
	}
	return wide
}

// closest returns the word that a typing mistake most likely meant, if any. The first letter
// is almost always right.
func closest(typed string, words []string) string {
	best, near := 3, ""
	for _, w := range words {
		row := make([]int, len(w)+1) // how many changes make typed[:i] into w[:j]
		for j := range row {
			row[j] = j
		}
		for i := range len(typed) {
			before := row[0]
			row[0] = i + 1
			for j := range len(w) {
				change := before
				if typed[i] != w[j] {
					change++
				}
				before = row[j+1]
				row[j+1] = min(change, row[j]+1, before+1)
			}
		}
		if d := row[len(w)]; d < best && typed != "" && typed[0] == w[0] {
			best, near = d, w
		}
	}
	return near
}

func last(w *wait) string {
	if w.of == "" {
		return "z"
	}
	return ""
}

func elapsed(d time.Duration) string {
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return d.Round(time.Second).String()
}

func tail(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
