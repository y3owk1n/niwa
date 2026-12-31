package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/y3owk1n/yomi/models/auto"
	"golang.org/x/image/draw"
)

func (o onScreen) place() (m machine, monitor int, err error) {
	if m, err = named(o.Machine); err != nil {
		return "", 0, err
	}
	if o.Monitor < 0 || o.Monitor > 2 {
		return "", 0, errors.New("monitor is 1 or 2")
	}
	return m, max(1, o.Monitor), m.on()
}

// look returns the screen once it stands still, or after two seconds.
func (s *server) look(m machine, monitor int, before string) (*mcp.CallToolResult, error) {
	_ = m.still(monitor, 2*time.Second) // a cursor can blink
	p, err := m.look(monitor)
	if err != nil {
		return nil, err
	}
	w, h := fit(p.w, p.h)
	shot, err := encode(p.image(), image.Rect(0, 0, p.w, p.h), w, h)
	if err != nil {
		return nil, err
	}
	text := &mcp.TextContent{Text: fmt.Sprintf("%sThe screenshot of monitor %d has %dx%d pixels.", before, monitor, w, h)}
	return &mcp.CallToolResult{Content: []mcp.Content{text, shot}}, nil
}

// shown is look for a tool that did something. After an error, the screen can say why.
func (s *server) shown(m machine, monitor int, output string, failed error) (*mcp.CallToolResult, error) {
	before := ""
	if failed != nil {
		if before = output; before == "" {
			before = failed.Error()
		}
		before += "\n"
	}
	out, err := s.look(m, monitor, before)
	if err != nil {
		return nil, errors.Join(failed, err)
	}
	out.IsError = failed != nil
	return out, nil
}

func (s *server) shot(_ context.Context, _ *mcp.CallToolRequest, in shotInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	if in.Region == nil {
		return s.look(m, monitor, "")
	}
	p, err := m.picture(monitor)
	if err != nil {
		return nil, err
	}
	w, h := fit(p.w, p.h)
	x, y := float64(p.w)/float64(w), float64(p.h)/float64(h)
	part := image.Rect(int(float64(in.Region.X)*x), int(float64(in.Region.Y)*y),
		int(float64(in.Region.X+in.Region.Width)*x), int(float64(in.Region.Y+in.Region.Height)*y)).Intersect(image.Rect(0, 0, p.w, p.h))
	if part.Empty() {
		return nil, fmt.Errorf("the region is not on the screenshot, which has %dx%d pixels", w, h)
	}
	w, h = fit(part.Dx()*3, part.Dy()*3)
	shot, err := encode(p.image(), part, w, h)
	if err != nil {
		return nil, err
	}
	text := &mcp.TextContent{Text: fmt.Sprintf("This is only the region, %.3g times as large. For act, count from the whole screenshot.", float64(w)/float64(part.Dx())*x)}
	return &mcp.CallToolResult{Content: []mcp.Content{text, shot}}, nil
}

func (s *server) read(ctx context.Context, _ *mcp.CallToolRequest, in onScreen) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	reader, err := auto.New()
	if err != nil {
		return nil, err
	}
	p, err := m.look(monitor)
	if err != nil {
		return nil, err
	}
	lines, err := reader.Read(ctx, p.image(), 1)
	if err != nil {
		return nil, err
	}
	w, h := fit(p.w, p.h)
	var out strings.Builder
	for _, l := range lines {
		middle := l.Box.Min.Add(l.Box.Max)
		fmt.Fprintln(&out, middle.X*w/p.w/2, middle.Y*h/p.h/2, lineText(l))
	}
	if out.Len() == 0 {
		return answer("there is no text on the screen"), nil
	}
	return answer(out.String()), nil
}

// fit is the size of the picture that a model gets. A larger one would be made smaller
// on the way, and the places that the model then names would be wrong.
func fit(w, h int) (int, int) {
	const side, area = 1568, 1_150_000
	by := min(1, side/float64(max(w, h)), math.Sqrt(area/float64(w*h)))
	return int(float64(w) * by), int(float64(h) * by)
}

func encode(from image.Image, part image.Rectangle, w, h int) (*mcp.ImageContent, error) {
	to := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(to, to.Bounds(), from, part, draw.Src, nil)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, to, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return &mcp.ImageContent{Data: b.Bytes(), MIMEType: "image/jpeg"}, nil
}

func pngFile(path string) (*mcp.ImageContent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	from, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	w, h := fit(from.Bounds().Dx(), from.Bounds().Dy())
	return encode(from, from.Bounds(), w, h)
}
