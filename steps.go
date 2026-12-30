package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// stepsFolder is the variable that niwa check sets for its checks. Each niwa command
// in a check then leaves a file there, and pictures of the screen from just before it.
const stepsFolder = "NIWA_STEPS"

// acts are the commands that change the screen. Only they take pictures.
var acts = []string{"app", "click", "drag", "key", "monitors", "move", "open", "quit", "screen", "scroll", "type"}

// maxPictures is how many steps keep their pictures, the newest ones. Each picture
// takes 7 MB until the check ends.
const maxPictures = 40

// A step is a niwa command in a check.
type step struct{ file, command string }

func newStep(args []string) *step {
	dir := os.Getenv(stepsFolder)
	if dir == "" || len(args) == 0 {
		return nil
	}
	words := make([]string, 0, len(args))
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"\\$|&;<>()*?#`") {
			a = quote(a)
		}
		words = append(words, strings.ReplaceAll(a, "\n", `\n`))
	}
	s := &step{filepath.Join(dir, fmt.Sprintf("%d-%d", time.Now().UnixNano(), os.Getpid())), strings.Join(words, " ")}
	s.write("did not finish")
	return s
}

func (s *step) write(result string) {
	_ = os.WriteFile(s.file+".step", []byte(s.command+"\n"+result), 0o600) // the check matters more
}

// look saves what the monitors show.
func (s *step) look(c *cobra.Command, args []string) {
	if s == nil || len(args) == 0 || !slices.Contains(acts, c.Name()) {
		return
	}
	m := machine(args[0])
	for i := range 2 {
		p, err := m.picture(i + 1)
		if err != nil || i > 0 && !p.differs(picture{p.w, p.h, make([]byte, len(p.rgb))}) {
			return // the monitor is off
		}
		_ = os.WriteFile(fmt.Sprintf("%s.%d.ppm", s.file, i+1), p.ppm(), 0o600)
	}
	all, _ := filepath.Glob(filepath.Join(filepath.Dir(s.file), "*.1.ppm")) // sorted by time
	for _, old := range all[:max(0, len(all)-maxPictures)] {
		_ = os.Remove(old)
		_ = os.Remove(strings.TrimSuffix(old, ".1.ppm") + ".2.ppm")
	}
}

func (s *step) end(err error) {
	if s == nil {
		return
	}
	result := ""
	if err != nil {
		result, _, _ = strings.Cut(err.Error(), "\n")
	}
	s.write(result)
}

// story writes steps.txt, with a line for each step of a check, and the pictures. It
// returns the path, or nothing when the check ran no niwa command.
func story(steps, to string, start time.Time) string {
	files, _ := filepath.Glob(filepath.Join(steps, "*.step"))
	if len(files) == 0 {
		return ""
	}
	text := "Each picture shows the screen just before its command.\n\n"
	number := 0
	for i := 0; i < len(files); {
		b, _ := os.ReadFile(files[i])
		command, result, _ := strings.Cut(string(b), "\n")
		first, times := files[i], 0
		for ; i < len(files); i++ { // a loop that waits for something is one step
			b, _ := os.ReadFile(files[i])
			again, last, _ := strings.Cut(string(b), "\n")
			if again != command {
				break
			}
			result = last
			times++
		}
		number++
		var began int64
		_, _ = fmt.Sscanf(filepath.Base(first), "%d-", &began)
		text += fmt.Sprintf("%6.1fs  niwa %s", time.Unix(0, began).Sub(start).Seconds(), command)
		if times > 1 {
			text += fmt.Sprintf("  (%d times)", times)
		}
		if result != "" {
			text += "\n         " + result
		}
		for on := 1; on <= 2; on++ {
			name := fmt.Sprintf("step-%02d-monitor-%d.png", number, on)
			if savePicture(fmt.Sprintf("%s.%d.ppm", strings.TrimSuffix(first, ".step"), on), filepath.Join(to, name)) == nil {
				text += "\n         " + name
			}
		}
		text += "\n"
	}
	file := filepath.Join(to, "steps.txt")
	if os.WriteFile(file, []byte(text), 0o644) != nil {
		return ""
	}
	return file
}

func savePicture(ppm, to string) error {
	b, err := os.ReadFile(ppm)
	if err != nil {
		return err
	}
	p, err := readPPM(b)
	if err != nil {
		return err
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, p.image())
}
