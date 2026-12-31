package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *server) act(ctx context.Context, _ *mcp.CallToolRequest, in actInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	p, err := m.look(monitor)
	if err != nil {
		return nil, err
	}
	for i, a := range in.Actions {
		commands, err := a.commands(in.Machine, monitor, p)
		for _, args := range commands {
			if err != nil {
				break
			}
			var out []byte
			if out, err = exec.CommandContext(ctx, s.self, args...).CombinedOutput(); err != nil {
				err = errors.New(strings.TrimSpace(string(out)))
			}
		}
		if err == nil && a.Do == "wait" {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(min(a.Seconds, 30) * float64(time.Second))):
			}
		}
		if err != nil {
			return s.shown(m, monitor, "", fmt.Errorf("action %d, %s, failed, and nothing after it happened: %w", i+1, a.Do, err))
		}
	}
	return s.shown(m, monitor, "", nil)
}

// commands are the niwa commands for an action.
func (a action) commands(name string, monitor int, p picture) ([][]string, error) {
	on := func(command string, more ...string) []string {
		return append([]string{command, "--monitor", strconv.Itoa(monitor), name}, more...)
	}
	w, h := fit(p.w, p.h)
	pixel := func(x, y int) ([]string, error) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return nil, fmt.Errorf("%d,%d is not on the screenshot, which has %dx%d pixels", x, y, w, h)
		}
		at := func(v, shown, size int) string {
			return strconv.Itoa(int((float64(v) + 0.5) * float64(size) / float64(shown)))
		}
		return []string{at(x, w, p.w), at(y, h, p.h)}, nil
	}
	at, err := pixel(a.X, a.Y)
	kinds := map[string][]string{"click": nil, "double_click": {"double"}, "right_click": {"right"}, "middle_click": {"middle"}}
	if kind, ok := kinds[a.Do]; ok {
		if a.Text != "" {
			return [][]string{append(on("click", "--wait", "5", "--text="+a.Text), kind...)}, nil
		}
		return [][]string{append(on("click", at...), kind...)}, err
	}
	switch a.Do {
	case "move":
		return [][]string{on("move", at...)}, err
	case "drag":
		to, toErr := pixel(a.ToX, a.ToY)
		return [][]string{append(on("drag", at...), to...)}, errors.Join(err, toErr)
	case "scroll":
		steps := a.Steps
		if steps == 0 {
			steps = 3
		}
		turn := []string{"scroll", name, a.Direction, strconv.Itoa(steps)}
		if a.X == 0 && a.Y == 0 {
			return [][]string{turn}, nil
		}
		return [][]string{on("move", at...), turn}, err
	case "type":
		return [][]string{{"type", name, a.Text}}, nil
	case "paste":
		return [][]string{{"clipboard", name, a.Text}, {"key", name, "ctrl+v"}}, nil
	case "key":
		return [][]string{{"key", name, a.Keys}}, nil
	case "wait":
		return nil, nil
	}
	return nil, fmt.Errorf("%q is not an action", a.Do)
}
