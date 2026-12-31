package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// patience is how long a tool waits for a command. Many clients give up on a tool after a
// minute, and a build takes several.
const patience = 45 * time.Second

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
