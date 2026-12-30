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
	m := own(args[0])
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
	commands, results := make([]string, len(files)), make([]string, len(files))
	for i, f := range files {
		b, _ := os.ReadFile(f)
		commands[i], results[i], _ = strings.Cut(string(b), "\n")
	}
	text := "Each picture shows the screen just before its command.\n\n"
	number := 0
	for i := 0; i < len(files); {
		length, times := loop(commands[i:])
		for j := range length {
			number++
			first, result := files[i+j], results[i+j+(times-1)*length]
			var began int64
			_, _ = fmt.Sscanf(filepath.Base(first), "%d-", &began)
			text += fmt.Sprintf("%6.1fs  niwa %s", time.Unix(0, began).Sub(start).Seconds(), commands[i+j])
			if times > 1 && length > 1 {
				text += fmt.Sprintf("  (%d times, in turn)", times)
			} else if times > 1 {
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
		i += length * times
	}
	file := filepath.Join(to, "steps.txt")
	if os.WriteFile(file, []byte(text), 0o644) != nil {
		return ""
	}
	return file
}

// loop finds a loop that waits for something at the start of the commands, such as one
// that looks at both monitors in turn. It returns how many commands the loop has, and how
// often it ran. A command that changes the screen is in no longer loop, because its
// pictures matter.
func loop(commands []string) (length, times int) {
	for length = 1; length <= 4 && 2*length <= len(commands); length++ {
		if length > 1 && slices.ContainsFunc(commands[:length], changesScreen) {
			break
		}
		for times = 1; (times+1)*length <= len(commands) && slices.Equal(commands[:length], commands[times*length:(times+1)*length]); times++ {
		}
		if times > 1 {
			return length, times
		}
	}
	return 1, 1
}

func changesScreen(command string) bool {
	name, _, _ := strings.Cut(command, " ")
	return slices.Contains(acts, name)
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
