package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A server gives an AI the commands of niwa over the Model Context Protocol. Each tool
// runs niwa itself, so it does what the command does, with the same locks. Only the
// pictures and the texts come from here, because they have to fit a model.
type server struct {
	self string

	mu   sync.Mutex
	jobs []*job
}

const mcpInstructions = `Run and test any program on disposable Linux, Windows, and macOS desktops, which are virtual machines on this computer. A fresh start takes about a second on Linux, and up to 12 seconds on Windows and macOS. It undoes everything on a machine, so install, delete, and break what you like there.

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
	add(to, "start_machine", "Start a machine. Builds a missing one first, which takes minutes. Ask the user before you build windows or macos. windows takes about an hour and a manual download, and macos a download of 25 GB and a Mac with macOS 27.", acts, s.start)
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
		return answer("copied to " + m.guest().folder(t.Name) + ", which is on PATH"), nil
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
	command, script := m.guest().script(in.Command)
	return s.feed(ctx, r, script, func(_ context.Context, output string, err error) (*mcp.CallToolResult, error) {
		code := 0
		if err != nil {
			if code = exitCode(err); code < 0 && output == "" {
				return nil, err
			}
		}
		return answer(strings.TrimSpace(fmt.Sprintf("%s\n[exit code %d]", output, code))), nil
	}, append([]string{"run", in.Machine}, command...))
}

func (s *server) open(ctx context.Context, r *mcp.CallToolRequest, in openInput) (*mcp.CallToolResult, error) {
	m, monitor, err := in.place()
	if err != nil {
		return nil, err
	}
	if (in.Command == "") == (in.Page == "") {
		return nil, errors.New("give either command or page")
	}
	args := append([]string{"app", "--wait", "20", in.Machine}, m.guest().program(in.Command)...)
	if in.Page != "" {
		args = []string{"open", "--wait", "20", in.Machine, "--", in.Page}
		if monitor == 2 {
			args = append([]string{"open", "--monitor", "2"}, args[1:]...)
		}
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
