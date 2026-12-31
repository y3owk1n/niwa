package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/y3owk1n/yomi/models/auto"
	"golang.org/x/image/draw"
)

// A server gives an AI the commands of niwa over the Model Context Protocol. Each tool
// runs niwa itself, so it does what the command does, with the same locks. Only the
// pictures and the texts come from here, because they have to fit a model.
type server struct {
	self string

	mu   sync.Mutex
	jobs []*job
}

// patience is how long a tool waits for a command. Many clients give up on a tool after a
// minute, and a build takes several.
const patience = 45 * time.Second

const mcpInstructions = `Run and test any program on disposable Linux and Windows desktops, which are virtual machines on this computer. A fresh start takes about a second and undoes everything on a machine, so install, delete, and break what you like there.

Start a machine, copy the program in, and run it. For a program with a window, act, look at the screen that comes back, then act again. Take fedora for a command line tool. Stop the machines that you started when you are done, and leave the others on.

Places are pixels of the screenshots that these tools return. Commands run as the user lab, and sudo needs no password. Build programs for the processor of this computer and the system of the machine. Errors can name a niwa command. Use the tool that does the same.

To keep a test and run it on many machines, call guide.`

//go:embed skills/niwa/SKILL.md
var skill string

// agentGuide is the skill without its header.
func agentGuide() string {
	_, text, _ := strings.Cut(strings.TrimPrefix(skill, "---\n"), "\n---\n")
	return strings.TrimSpace(text) + "\n"
}

func serveMCP() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	s := &server{self: self}
	stop, done := untilStopped()
	defer done()
	defer s.end()
	ended := make(chan error, 1)
	go func() { ended <- s.tools().Run(context.Background(), &mcp.StdioTransport{}) }()
	select {
	case err := <-ended:
		return err
	case <-stop.Done(): // Run itself would wait for the tools that still work
		return nil
	}
}

type (
	noInput  struct{}
	onScreen struct {
		Machine string `json:"machine" jsonschema:"the name of the machine, such as gnome"`
		Monitor int    `json:"monitor,omitempty" jsonschema:"1 or 2, and 1 when you leave it out"`
	}
	startInput struct {
		Machine  string `json:"machine" jsonschema:"the name of the machine, such as gnome"`
		Fresh    bool   `json:"fresh,omitempty" jsonschema:"put the machine back to its saved state when it already runs"`
		WithTool bool   `json:"with_tool,omitempty" jsonschema:"also build the tool of the project's niwa.toml and copy it in, on a fresh machine"`
		Project  string `json:"project,omitempty" jsonschema:"the folder with niwa.toml, for this and all later calls. Needed only when the server runs in another folder"`
	}
	stopInput struct {
		Machine string `json:"machine" jsonschema:"the name of the machine, or all"`
	}
	shotInput struct {
		onScreen
		Region *region `json:"region,omitempty" jsonschema:"show only this part, larger. Places for act still count from the whole screen"`
	}
	region struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	runInput struct {
		Machine string `json:"machine" jsonschema:"the name of the machine, such as gnome"`
		Command string `json:"command" jsonschema:"a script for bash, or for PowerShell on Windows. It runs in the desktop session, without input"`
	}
	openInput struct {
		onScreen
		Command string `json:"command,omitempty" jsonschema:"the program and its arguments, such as: gnome-text-editor notes.txt"`
		Page    string `json:"page,omitempty" jsonschema:"instead of command, a web address, the name of a copied file, or a path on the machine, to open in a browser"`
	}
	copyInput struct {
		Machine string   `json:"machine" jsonschema:"the name of the machine, such as gnome"`
		Files   []string `json:"files" jsonschema:"files or folders on this computer"`
	}
	displayInput struct {
		onScreen
		Monitors int     `json:"monitors,omitempty" jsonschema:"use 1 or 2 monitors"`
		Size     string  `json:"size,omitempty" jsonschema:"the new size of the monitor, such as 1920x1080"`
		Scale    float64 `json:"scale,omitempty" jsonschema:"the new scale of the monitor, such as 1.5"`
	}
	checkInput struct {
		Checks   []string `json:"checks,omitempty" jsonschema:"names of checks, and all when you leave it out"`
		Machines []string `json:"machines,omitempty" jsonschema:"names of machines, and those of niwa.toml when you leave it out"`
		Failed   bool     `json:"failed,omitempty" jsonschema:"run only what failed the last time"`
		Times    int      `json:"times,omitempty" jsonschema:"how often to run each check"`
		Project  string   `json:"project,omitempty" jsonschema:"the folder with niwa.toml, for this and all later calls. Needed only when the server runs in another folder"`
	}
	waitInput struct {
		Job  int  `json:"job" jsonschema:"the number of the job"`
		Stop bool `json:"stop,omitempty" jsonschema:"end the job instead"`
	}
	actInput struct {
		onScreen
		Actions []action `json:"actions" jsonschema:"in the order to do them"`
	}
	action struct {
		Do        string  `json:"do"`
		X         int     `json:"x,omitempty" jsonschema:"for the clicks, move, and drag: a pixel of the screenshot"`
		Y         int     `json:"y,omitempty"`
		ToX       int     `json:"to_x,omitempty" jsonschema:"for drag: where it ends"`
		ToY       int     `json:"to_y,omitempty"`
		Text      string  `json:"text,omitempty" jsonschema:"for type, which has only the characters of a US keyboard, and for paste, which takes any text. For a click: click this text on the screen, instead of a pixel"`
		Keys      string  `json:"keys,omitempty" jsonschema:"for key: keys to press together, such as enter, ctrl+s, or super"`
		Direction string  `json:"direction,omitempty" jsonschema:"for scroll: up or down"`
		Steps     int     `json:"steps,omitempty" jsonschema:"for scroll: how far, and 3 when you leave it out"`
		Seconds   float64 `json:"seconds,omitempty" jsonschema:"for wait"`
	}
)

var doings = []any{"click", "double_click", "right_click", "middle_click", "move", "drag", "scroll", "type", "paste", "key", "wait"}

func (s *server) tools() *mcp.Server {
	to := mcp.NewServer(&mcp.Implementation{Name: "niwa", Title: "niwa", Version: ownVersion()}, &mcp.ServerOptions{
		Instructions: mcpInstructions, Capabilities: &mcp.ServerCapabilities{},
	})
	looks := &mcp.ToolAnnotations{ReadOnlyHint: true}
	// What the others change is on a machine, which is there to be changed.
	harmless := false
	acts := &mcp.ToolAnnotations{DestructiveHint: &harmless}
	add(to, "list_machines", "List the machines that are built, with their state, and all that niwa can build.", looks, s.list)
	add(to, "start_machine", "Start a machine. Builds a missing one first, which takes minutes. Ask the user before you build windows, because that takes about an hour and a manual download.", acts, s.start)
	add(to, "stop_machine", "Turn a machine off, which frees its memory and undoes what changed on it.", acts, s.stop)
	add(to, "copy_files", "Copy files or folders from this computer to a folder on the PATH of a machine. Returns the folder.", acts, s.copy)
	add(to, "run_command", "Run a command on a machine until it ends. Returns its output and exit code. For a program with a window, use open_app.", acts, s.run)
	add(to, "open_app", "Start a program with a window, or open a page in a browser. Returns the screen once it shows, and leaves the program running.", acts, s.open)
	add(to, "act", "Click, type, press keys, scroll, or drag on a machine. Does all actions in order, and returns the screen after the last one. Click by text where there is one.", acts, s.act)
	add(to, "screenshot", "Return the screen of a machine, or a part of it enlarged.", looks, s.shot)
	add(to, "read_screen", "List the texts on the screen as X Y TEXT. X Y is the pixel to click. More exact than a pixel that you estimate from a screenshot, but small text can be misread.", looks, s.read)
	add(to, "app_log", "Return what the last program of open_app printed.", looks, s.log)
	add(to, "set_display", "Turn the second monitor on or off, or set the size and scale of a monitor. Returns the screen of that monitor.", acts, s.display)
	add(to, "run_checks", "Run the checks of a project with a niwa.toml, each on a fresh machine. The scripts of the project run on this computer. Returns the results, and the screens of checks that failed.", nil, s.check)
	add(to, "wait", "Go on waiting for a job that another tool returned, or end it.", acts, s.wait)
	add(to, "guide", "Return how to write checks with niwa.toml, and how to use niwa from a shell. Read it before you write a check.", looks, func(context.Context, *mcp.CallToolRequest, noInput) (*mcp.CallToolResult, error) {
		return answer(agentGuide()), nil
	})
	return to
}

// add gives a tool a schema that lists the words of do.
func add[In any](to *mcp.Server, name, about string, hints *mcp.ToolAnnotations, handle func(context.Context, *mcp.CallToolRequest, In) (*mcp.CallToolResult, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err) // a mistake in a struct above
	}
	if actions := schema.Properties["actions"]; actions != nil {
		actions.Type, actions.Types = "array", nil // not null
		actions.Items.Properties["do"].Enum = doings
	}
	mcp.AddTool(to, &mcp.Tool{Name: name, Description: about, InputSchema: schema, Annotations: hints},
		func(ctx context.Context, r *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			out, err := handle(ctx, r, in)
			return out, nil, err
		})
}

func answer(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// An after makes the result of a tool from what its commands printed.
type after func(ctx context.Context, output string, err error) (*mcp.CallToolResult, error)

// printed is the result when nothing else has to happen.
func printed(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
	switch {
	case err != nil && output == "":
		return nil, err
	case err != nil:
		return nil, errors.New(output)
	case output == "":
		output = "done"
	}
	return answer(output), nil
}

// A job is a niwa command. It goes on when its tool stops waiting.
type job struct {
	number int
	what   string
	stop   func()
	done   chan struct{}
	then   after

	mu     sync.Mutex
	output []byte
	cut    int // bytes that are gone from the middle of output
	err    error
}

func (j *job) Write(b []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.output = append(j.output, b...)
	if over := len(j.output) - mostOutput; over > mostOutput { // a program can print without end
		j.output = append(j.output[:mostOutput/4], j.output[mostOutput/4+over:]...)
		j.cut += over
	}
	return len(b), nil
}

func (j *job) said() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return strings.TrimSpace(brief(string(j.output), j.cut))
}

const mostOutput = 16000

// brief keeps the start and the end of a long output, because a model has to read it.
// Some of the middle can be cut already.
func brief(text string, cut int) string {
	const most = mostOutput
	if cut += len(text) - most; cut <= 0 {
		return text
	}
	return fmt.Sprintf("%s\n[%d characters left out, write the output to a file to read all of it]\n%s",
		strings.ToValidUTF8(text[:most/4], ""), cut, strings.ToValidUTF8(text[len(text)-most*3/4:], ""))
}

// niwa runs commands one after another, and waits for a while.
func (s *server) niwa(ctx context.Context, r *mcp.CallToolRequest, then after, commands ...[]string) (*mcp.CallToolResult, error) {
	return s.feed(ctx, r, nil, then, commands...)
}

// feed is niwa for commands that read an input.
func (s *server) feed(ctx context.Context, r *mcp.CallToolRequest, in io.Reader, then after, commands ...[]string) (*mcp.CallToolResult, error) {
	life, stop := context.WithCancel(context.Background()) // it outlives this call
	j := &job{stop: stop, done: make(chan struct{}), then: then, what: "niwa " + strings.Join(commands[0], " ")}
	s.mu.Lock()
	s.jobs = append(s.jobs, j)
	j.number = len(s.jobs)
	s.mu.Unlock()
	go func() {
		defer close(j.done)
		defer stop()
		for _, args := range commands {
			c := exec.CommandContext(life, s.self, args...)
			c.Stdin, c.Stdout, c.Stderr = in, j, j
			// An interrupt for all that it started, as Ctrl+C does.
			c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGINT) }
			c.WaitDelay = 10 * time.Second
			if j.err = c.Run(); j.err != nil {
				return
			}
		}
	}()
	return s.await(ctx, r, j)
}

// end stops the jobs that still run, because nobody waits for them any more.
func (s *server) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		j.stop()
	}
	for _, j := range s.jobs {
		<-j.done
	}
}

func (s *server) await(ctx context.Context, r *mcp.CallToolRequest, j *job) (*mcp.CallToolResult, error) {
	end := time.After(patience)
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for n := 1.0; ; n++ {
		select {
		case <-j.done:
			return j.then(ctx, j.said(), j.err)
		case <-ctx.Done():
			j.stop() // the client does not want it any more
			return nil, ctx.Err()
		case <-end:
			return answer(fmt.Sprintf("%s still runs as job %d. Call wait with that number to go on waiting. It printed so far:\n%s", j.what, j.number, j.said())), nil
		case <-tick.C:
			if token := r.Params.GetProgressToken(); token != nil {
				last := j.said()
				_ = r.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Progress: n, Message: last[strings.LastIndex(last, "\n")+1:]})
			}
		}
	}
}

func (s *server) wait(ctx context.Context, r *mcp.CallToolRequest, in waitInput) (*mcp.CallToolResult, error) {
	s.mu.Lock()
	if in.Job < 1 || in.Job > len(s.jobs) {
		s.mu.Unlock()
		return nil, fmt.Errorf("there is no job %d", in.Job)
	}
	j := s.jobs[in.Job-1]
	s.mu.Unlock()
	if in.Stop {
		j.stop()
		<-j.done
		return answer("stopped\n" + j.said()), nil
	}
	return s.await(ctx, r, j)
}

// named returns the machine that a name means here. The name must not be a flag.
func named(name string) (machine, error) {
	if name == "" || strings.HasPrefix(name, "-") {
		return "", fmt.Errorf("%q is not the name of a machine", name)
	}
	if err := machine(name).known(); err != nil {
		return "", err
	}
	return own(name), nil
}

// enter makes a project's folder the current one, which decides what niwa.toml counts.
func enter(project string) error {
	if project == "" {
		return nil
	}
	return os.Chdir(project)
}

func (s *server) list(ctx context.Context, r *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, error) {
	return s.niwa(ctx, r, func(ctx context.Context, built string, err error) (*mcp.CallToolResult, error) {
		if err != nil {
			return printed(ctx, built, err)
		}
		return s.niwa(ctx, r, func(ctx context.Context, all string, err error) (*mcp.CallToolResult, error) {
			return printed(ctx, "Built, and ready to start in seconds:\n"+built+"\n\nAll that niwa can build:\n"+all, err)
		}, []string{"machines"})
	}, []string{"list"})
}

func (s *server) start(ctx context.Context, r *mcp.CallToolRequest, in startInput) (*mcp.CallToolResult, error) {
	if err := enter(in.Project); err != nil {
		return nil, err
	}
	if _, err := named(in.Machine); err != nil {
		return nil, err
	}
	command := "start"
	if in.WithTool {
		command = "up"
	} else if in.Fresh {
		command = "reset"
	}
	return s.niwa(ctx, r, func(ctx context.Context, output string, err error) (*mcp.CallToolResult, error) {
		if err != nil {
			return printed(ctx, output, err)
		}
		m := own(in.Machine) // it can be a new copy
		if r, err := m.recipe(); err == nil && !r.desktop {
			return answer(in.Machine + " runs. It has no desktop, so use run_command."), nil
		}
		return s.look(m, 1, in.Machine+" runs. ")
	}, []string{command, in.Machine})
}

func (s *server) stop(ctx context.Context, r *mcp.CallToolRequest, in stopInput) (*mcp.CallToolResult, error) {
	if in.Machine == "all" {
		return s.niwa(ctx, r, printed, []string{"down", "--all"})
	}
	if _, err := named(in.Machine); err != nil {
		return nil, err
	}
	return s.niwa(ctx, r, printed, []string{"down", in.Machine})
}

func (s *server) copy(ctx context.Context, r *mcp.CallToolRequest, in copyInput) (*mcp.CallToolResult, error) {
	m, err := named(in.Machine)
	if err != nil {
		return nil, err
	}
	if len(in.Files) == 0 {
		return nil, errors.New("name at least one file")
	}
	t, err := anyTool()
	if err != nil {
		return nil, err
	}
	files := make([]string, len(in.Files))
	for i, f := range in.Files {
		if files[i], err = filepath.Abs(f); err != nil { // so none looks like a flag
			return nil, err
		}
	}
	return s.niwa(ctx, r, func(ctx context.Context, output string, err error) (*mcp.CallToolResult, error) {
		if err != nil {
			return printed(ctx, output, err)
		}
		return answer("copied to " + t.folder(m) + ", which is on PATH"), nil
	}, append([]string{"push", in.Machine}, files...))
}

func (s *server) run(ctx context.Context, r *mcp.CallToolRequest, in runInput) (*mcp.CallToolResult, error) {
	m, err := named(in.Machine)
	if err != nil {
		return nil, err
	}
	if err := m.on(); err != nil {
		return nil, err
	}
	command, script := []string{"bash", "-c", in.Command}, io.Reader(nil)
	if m.windows() {
		command = []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", readScript}
		script = windowsInput(anyText(in.Command))
	}
	return s.feed(ctx, r, script, func(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
		code := 0
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			return nil, err
		}
		return answer(strings.TrimSpace(fmt.Sprintf("%s\n[exit code %d]", output, code))), nil
	}, append([]string{"run", in.Machine}, command...))
}

// anyText is a script for PowerShell that reads and prints characters of any language.
// Windows would read the input in its old code page. As in bash, the last command decides the
// exit code.
func anyText(script string) string {
	script += "\nif (-not $?) { if ($LASTEXITCODE) { exit $LASTEXITCODE }; exit 1 }"
	return `$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false
iex ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + base64.StdEncoding.EncodeToString([]byte(script)) + `')))`
}

func (s *server) open(ctx context.Context, r *mcp.CallToolRequest, in openInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	if (in.Command == "") == (in.Page == "") {
		return nil, errors.New("give either command or page")
	}
	args := []string{"app", "--wait", "20", in.Machine, "bash", "-c", in.Command}
	switch {
	case in.Page != "":
		args = []string{"open", "--wait", "20", in.Machine, "--", in.Page}
		if monitor == 2 {
			args = append([]string{"open", "--monitor", "2"}, args[1:]...)
		}
	case m.windows():
		args = append(args[:4], words(in.Command)...)
	}
	return s.niwa(ctx, r, func(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
		out, lookErr := s.shown(m, monitor, output, err)
		if lookErr != nil || err != nil || in.Page != "" {
			return out, lookErr
		}
		// Something else can have changed the screen while the program failed.
		if log := tail(m.appLog(), 10); log != "" {
			out.Content = append(out.Content, &mcp.TextContent{Text: "The program printed:\n" + log})
		}
		return out, nil
	}, args)
}

// words splits a command for Windows. Quotes keep a path with spaces together.
func words(command string) []string {
	var all []string
	for _, w := range regexp.MustCompile(`(?:[^\s"]|"[^"]*")+`).FindAllString(command, -1) {
		all = append(all, strings.ReplaceAll(w, `"`, ""))
	}
	return all
}

func (s *server) act(ctx context.Context, _ *mcp.CallToolRequest, in actInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	p, err := m.picture(monitor)
	if err != nil {
		return nil, err
	}
	if m.off(monitor, p) {
		return nil, m.offError(monitor)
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
	on := []string{"--monitor", strconv.Itoa(monitor)}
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
			return [][]string{append(append([]string{"click", "--wait", "5", "--text=" + a.Text}, on...), append([]string{name}, kind...)...)}, nil
		}
		return [][]string{append(append(append([]string{"click"}, on...), name), append(at, kind...)...)}, err
	}
	switch a.Do {
	case "move":
		return [][]string{append(append(append([]string{"move"}, on...), name), at...)}, err
	case "drag":
		to, toErr := pixel(a.ToX, a.ToY)
		return [][]string{append(append(append(append([]string{"drag"}, on...), name), at...), to...)}, errors.Join(err, toErr)
	case "scroll":
		steps := a.Steps
		if steps == 0 {
			steps = 3
		}
		turn := []string{"scroll", name, a.Direction, strconv.Itoa(steps)}
		if a.X == 0 && a.Y == 0 {
			return [][]string{turn}, nil
		}
		return [][]string{append(append(append([]string{"move"}, on...), name), at...), turn}, err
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

func (o onScreen) place() (m machine, monitor int, err error) {
	if m, err = named(o.Machine); err != nil {
		return "", 0, err
	}
	if o.Monitor < 0 || o.Monitor > 2 {
		return "", 0, errors.New("monitor is 1 or 2")
	}
	return m, max(1, o.Monitor), m.on()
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

// look returns the screen once it stands still, or after two seconds.
func (s *server) look(m machine, monitor int, before string) (*mcp.CallToolResult, error) {
	_ = m.still(monitor, 2*time.Second) // a cursor can blink
	p, err := m.picture(monitor)
	if err != nil {
		return nil, err
	}
	if m.off(monitor, p) {
		return nil, m.offError(monitor)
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
	p, err := m.picture(monitor)
	if err != nil {
		return nil, err
	}
	if m.off(monitor, p) {
		return nil, m.offError(monitor)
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

func (s *server) log(_ context.Context, _ *mcp.CallToolRequest, in onScreen) (*mcp.CallToolResult, error) {
	m, _, err := in.place()
	if err != nil {
		return nil, err
	}
	log := brief(string(m.appLog()), 0)
	if log == "" {
		log = "it printed nothing"
	}
	return answer(log), nil
}

func (s *server) display(ctx context.Context, r *mcp.CallToolRequest, in displayInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	var commands [][]string
	if in.Monitors != 0 {
		if in.Monitor == 0 && in.Size == "" && in.Scale == 0 {
			monitor = in.Monitors // the one that is new
		}
		commands = append(commands, []string{"monitors", in.Machine, strconv.Itoa(in.Monitors)})
	}
	if in.Size != "" || in.Scale != 0 {
		args := []string{"screen", "--monitor", strconv.Itoa(monitor), "--", in.Machine}
		if in.Size != "" {
			args = append(args, in.Size)
		}
		if in.Scale != 0 {
			args = append(args, strconv.FormatFloat(in.Scale, 'g', -1, 64))
		}
		commands = append(commands, args)
	}
	if len(commands) == 0 {
		return nil, errors.New("give monitors, size, or scale")
	}
	return s.niwa(ctx, r, func(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
		return s.shown(m, monitor, output, err)
	}, commands...)
}

func (s *server) check(ctx context.Context, r *mcp.CallToolRequest, in checkInput) (*mcp.CallToolResult, error) {
	if err := enter(in.Project); err != nil {
		return nil, err
	}
	args := []string{"check"}
	if in.Failed {
		args = append(args, "--failed")
	}
	if in.Times > 0 {
		args = append(args, "--times", strconv.Itoa(in.Times))
	}
	args = append(append(append(args, "--"), in.Checks...), in.Machines...)
	return s.niwa(ctx, r, func(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
		if err != nil && output == "" {
			return nil, err
		}
		out := answer(output)
		out.IsError = err != nil
		// What the first checks that failed left on the screen.
		for _, shot := range regexp.MustCompile(`(?m)^ *see (.*/monitor-[12]\.png)$`).FindAllStringSubmatch(output, 3) {
			if picture, err := pngFile(shot[1]); err == nil {
				out.Content = append(out.Content, &mcp.TextContent{Text: shot[1]}, picture)
			}
		}
		return out, nil
	}, args)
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
