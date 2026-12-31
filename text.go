package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/y3owk1n/yomi"
	"github.com/y3owk1n/yomi/models/auto"
)

// letters keeps only what two readings of a text share. A space or a dot is easy to
// miss.
func letters(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

// findText returns the box around each place with the text.
func (m machine) findText(monitor int, text string, limit time.Duration) ([]image.Rectangle, error) {
	reader, err := auto.New()
	if err != nil {
		return nil, err
	}
	var lines []yomi.Line
	found, err := m.find(monitor, strconv.Quote(text), limit, func(p picture) (_ []image.Rectangle, err error) {
		lines, err = reader.Read(context.Background(), p.image(), 1)
		return places(lines, letters(text)), err
	})
	if errors.Is(err, errNotThere) {
		var all []string
		for _, l := range lines {
			if t := lineText(l); letters(t) != "" {
				all = append(all, t)
			}
		}
		if all == nil {
			err = fmt.Errorf("%w, and no other text", err)
		} else {
			err = fmt.Errorf("%w, only: %s", err, strings.Join(all, " | "))
		}
	}
	return found, err
}

func lineText(l yomi.Line) string {
	words := make([]string, 0, len(l.Words))
	for _, w := range l.Words {
		words = append(words, w.Text)
	}
	return strings.Join(words, " ")
}

// read prints each line of text on a monitor, as X Y WIDTH HEIGHT TEXT.
func (m machine) read(monitor int) error {
	reader, err := auto.New()
	if err != nil {
		return err
	}
	p, err := m.picture(monitor)
	if err != nil {
		return err
	}
	if m.off(monitor, p) {
		return m.offError(monitor)
	}
	lines, err := reader.Read(context.Background(), p.image(), 1)
	var out strings.Builder
	for _, l := range lines {
		fmt.Fprintln(&out, l.Box.Min.X, l.Box.Min.Y, l.Box.Dx(), l.Box.Dy(), lineText(l))
	}
	fmt.Print(out.String())
	return err
}

// places finds whole words that stand in one line. A line that is only this text wins
// over a longer one, so "Allow" is the button and not the question above it.
func places(lines []yomi.Line, want string) []image.Rectangle {
	var whole, part []image.Rectangle
	for _, line := range lines {
		all := ""
		for _, w := range line.Words {
			all += letters(w.Text)
		}
		for i := range line.Words {
			got, at := "", image.Rectangle{}
			for _, w := range line.Words[i:] {
				word := letters(w.Text)
				if word == "" {
					if got == "" {
						break // the next word starts here
					}
					continue
				}
				got, at = got+word, at.Union(w.Box)
				if got == want && got == all {
					whole = append(whole, at)
				} else if got == want {
					part = append(part, at)
				}
				if !strings.HasPrefix(want, got) || got == want {
					break
				}
			}
		}
	}
	if len(whole) > 0 {
		return whole
	}
	return part
}

// clickText clicks the middle of a text that is on the screen once.
func (m machine) clickText(monitor int, text, kind string, limit time.Duration) error {
	found, err := m.findText(monitor, text, limit)
	if err != nil {
		return err
	}
	if len(found) > 1 {
		list := ""
		for _, at := range found {
			list += fmt.Sprintf("\n%d %d", at.Min.X+at.Dx()/2, at.Min.Y+at.Dy()/2)
		}
		return fmt.Errorf("monitor %d of %s shows %q %d times, click one of these:%s", monitor, m, text, len(found), list)
	}
	at := found[0]
	return m.click(monitor, at.Min.X+at.Dx()/2, at.Min.Y+at.Dy()/2, kind)
}
