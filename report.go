package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// What a check can end with.
const (
	pass = "PASS"
	fail = "FAIL"
	skip = "SKIP"
)

var colourOf = map[string]string{pass: green, fail: red, skip: yellow}

// A report is what niwa check --json prints.
type report struct {
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Skipped int      `json:"skipped"`
	Seconds float64  `json:"seconds"`
	Results []result `json:"results"`
}

type result struct {
	Machine  string  `json:"machine"`
	Check    string  `json:"check"`
	Result   string  `json:"result"` // PASS, FAIL, or SKIP
	Seconds  float64 `json:"seconds"`
	Output   string  `json:"output,omitempty"`
	Evidence string  `json:"evidence,omitempty"` // a folder
}

func printJSON(v any) error {
	to := json.NewEncoder(os.Stdout)
	to.SetEscapeHTML(false)
	to.SetIndent("", "  ")
	return to.Encode(v)
}

func tenths(seconds float64) float64 { return math.Round(seconds*10) / 10 }

// add prints the result of a check, and counts it.
func (c *checking) add(r result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results = append(c.results, r)
	to, paper := os.Stdout, toOut
	if c.json { // which has stdout for itself
		to, paper = os.Stderr, toErr
	}
	line := fmt.Sprintf("%s  %-*s %-*s %s\n", paper.paint(colourOf[r.Result], r.Result), c.wide, r.Machine, c.wideCheck, r.Check, paper.paint(dim, fmt.Sprintf("%5.1fs", r.Seconds)))
	if r.Output != "" {
		line += "      " + strings.ReplaceAll(r.Output, "\n", "\n      ") + "\n"
	}
	write(to, line)
	c.bar.says(tally(c.results, style{}))
}

func (c *checking) failedBefore(machine, check string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.ContainsFunc(c.results, func(r result) bool {
		return r.Machine == machine && r.Check == check && r.Result == fail
	})
}

// sum prints how all of it went, and returns an error when a check failed.
func (c *checking) sum(took time.Duration) error {
	failed := count(c.results, fail)
	if c.json {
		if err := printJSON(report{count(c.results, pass), failed, count(c.results, skip), tenths(took.Seconds()), c.results}); err != nil {
			return err
		}
	} else if len(c.machines) > 1 || c.times > 1 {
		c.table()
	}
	if c.stop.Err() != nil {
		if failed == 0 {
			return errStopped
		}
		return fmt.Errorf("%w, %d failed before that", errStopped, failed)
	}
	text := fmt.Sprintf("%s in %s", tally(c.results, toErr), elapsed(took))
	if failed > 0 {
		return errors.New(text)
	}
	say("", "%s", text)
	return nil
}

func count(results []result, of string) (n int) {
	for _, r := range results {
		if r.Result == of {
			n++
		}
	}
	return n
}

// tally is a text such as 1 failed, 2 passed.
func tally(results []result, s style) string {
	var parts []string
	for _, p := range [][2]string{{fail, "failed"}, {pass, "passed"}, {skip, "skipped"}} {
		if n := count(results, p[0]); n > 0 {
			parts = append(parts, s.paint(colourOf[p[0]], fmt.Sprintf("%d %s", n, p[1])))
		}
	}
	return strings.Join(parts, ", ")
}

// table prints a table with a row for each machine and a column for each check. A
// check that ran several times shows how many of them passed.
func (c *checking) table() {
	row := func(first string, cell func(check string) (text, colour string)) {
		line := fmt.Sprintf("%-*s", columns(c.machines), first)
		for _, check := range c.names {
			text, colour := cell(check)
			space := strings.Repeat(" ", max(len(check), 5)-len(text))
			if colour != "" {
				text = toOut.paint(colour, text)
			}
			line += "  " + text + space
		}
		fmt.Println(strings.TrimRight(line, " "))
	}
	fmt.Println()
	row("", func(check string) (string, string) { return check, "" })
	for _, m := range c.machines {
		row(m, func(check string) (string, string) {
			var all []result
			for _, r := range c.results {
				if r.Machine == m && r.Check == check {
					all = append(all, r)
				}
			}
			if len(all) == 0 {
				return "-", ""
			}
			if len(all) == 1 || all[0].Result == skip {
				return all[0].Result, colourOf[all[0].Result]
			}
			passed, colour := count(all, pass), green
			if passed < len(all) {
				colour = red
			}
			return fmt.Sprintf("%d/%d", passed, len(all)), colour
		})
	}
}
