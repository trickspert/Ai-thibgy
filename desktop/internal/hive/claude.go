package hive

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Claude describes the local Claude Code install the portal drives.
type Claude struct {
	State   string `json:"state"` // checking, missing, outdated, signedout, ready
	Detail  string `json:"detail"`
	Version string `json:"version"`
	Path    string `json:"-"`
}

// Flags the portal depends on. Without them the folder locks cannot be trusted.
var requiredFlags = []string{"--restricted", "--permission-mode", "--strict-mcp-config", "--tools",
	"--system-prompt", "--json-schema", "--no-session-persistence", "--disable-slash-commands", "--effort"}

func findClaude() string {
	if p := os.Getenv("HIVE_CLAUDE"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	if p, err := exec.LookPath("claude"); err == nil {
		candidates = append(candidates, p)
	}
	if runtime.GOOS == "windows" {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "claude.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links", "claude.exe"),
			filepath.Join(os.Getenv("APPDATA"), "npm", "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe"))
	} else {
		candidates = append(candidates, filepath.Join(home, ".local", "bin", "claude"))
	}
	for _, p := range candidates {
		// Batch shims (claude.cmd) are skipped: cmd.exe would reinterpret arguments.
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".cmd" || ext == ".bat" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// childEnv drops API keys so work is billed to the signed-in Claude plan.
func childEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		if name != "ANTHROPIC_API_KEY" && name != "ANTHROPIC_AUTH_TOKEN" {
			env = append(env, kv)
		}
	}
	return env
}

func output(ctx context.Context, path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = childEnv()
	prepare(cmd)
	out, err := cmd.Output()
	return string(out), err
}

// DetectClaude finds the CLI and reports whether it is usable.
func DetectClaude(ctx context.Context) Claude {
	path := findClaude()
	if path == "" {
		return Claude{State: "missing", Detail: "Claude Code is not installed yet."}
	}
	version, err := output(ctx, path, "--version")
	if err != nil {
		return Claude{State: "missing", Path: path, Detail: "Claude Code did not start: " + err.Error()}
	}
	c := Claude{Path: path, Version: strings.TrimSpace(version)}
	help, err := output(ctx, path, "--help")
	if err != nil {
		c.State, c.Detail = "outdated", "Could not read Claude Code options: "+err.Error()
		return c
	}
	for _, flag := range requiredFlags {
		if !strings.Contains(help, flag) {
			c.State, c.Detail = "outdated", "Claude Code is too old (no "+flag+"). Update it."
			return c
		}
	}
	// "auth status" exits non-zero when signed out, so the output decides.
	raw, _ := output(ctx, path, "auth", "status")
	var status struct {
		LoggedIn         bool   `json:"loggedIn"`
		SubscriptionType string `json:"subscriptionType"`
	}
	if json.Unmarshal([]byte(raw), &status) != nil || !status.LoggedIn {
		c.State, c.Detail = "signedout", "Sign in with your Claude account to wake the bees."
		return c
	}
	c.State, c.Detail = "ready", "Connected"
	if status.SubscriptionType != "" {
		c.Detail = "Connected · " + status.SubscriptionType + " plan"
	}
	return c
}

type request struct {
	Model, Effort, System, Prompt, Dir, Schema string
	Tools                                      string   // comma separated, "" for none
	Allow                                      []string // permission rules
	OnTool                                     func(name, path string)
	OnLimit                                    func(info map[string]any)
}

// Usage counts the tokens of one call.
type Usage struct {
	Input  int `json:"input"`
	Output int `json:"output"`
	Cached int `json:"cached"`
}

type reply struct {
	Text       string
	Structured json.RawMessage
	Usage      Usage
	Denied     []string
	Touched    []string
}

func (r request) args() []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose",
		"--model", r.Model, "--effort", r.Effort,
		"--permission-mode", "dontAsk", "--restricted", "--strict-mcp-config",
		"--disable-slash-commands", "--no-session-persistence",
		"--system-prompt", r.System, "--tools", r.Tools}
	if r.Schema != "" {
		args = append(args, "--json-schema", r.Schema)
	}
	if len(r.Allow) > 0 {
		args = append(append(args, "--allowedTools"), r.Allow...)
	}
	return args
}

// Limits for one call: total run time and silence before it counts as stuck.
var (
	runLimit   = 15 * time.Minute
	stallLimit = 6 * time.Minute
)

// tail keeps the last few KB of stderr for error messages.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 4000 {
		t.buf = t.buf[len(t.buf)-4000:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// run executes one headless Claude Code call and follows its event stream.
func run(ctx context.Context, path string, req request) (reply, error) {
	var out reply
	ctx, cancel := context.WithTimeout(ctx, runLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, req.args()...)
	cmd.Dir = req.Dir
	cmd.Env = childEnv()
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.WaitDelay = 5 * time.Second
	errTail := &tail{}
	cmd.Stderr = errTail
	prepare(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err := cmd.Start(); err != nil {
		return out, fmt.Errorf("start Claude Code: %w", err)
	}
	stalled := false
	var mu sync.Mutex
	watchdog := time.AfterFunc(stallLimit, func() {
		mu.Lock()
		stalled = true
		mu.Unlock()
		cancel()
	})
	defer watchdog.Stop()

	var finished bool
	var failure string
	reader := bufio.NewReader(stdout)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			watchdog.Reset(stallLimit)
			var event struct {
				Type    string `json:"type"`
				Message struct {
					Content []struct {
						Type  string         `json:"type"`
						Name  string         `json:"name"`
						Input map[string]any `json:"input"`
					} `json:"content"`
				} `json:"message"`
				RateLimit  map[string]any  `json:"rate_limit_info"`
				IsError    bool            `json:"is_error"`
				Result     string          `json:"result"`
				Errors     []string        `json:"errors"`
				Structured json.RawMessage `json:"structured_output"`
				Usage      struct {
					Input  int `json:"input_tokens"`
					Output int `json:"output_tokens"`
					Write  int `json:"cache_creation_input_tokens"`
					Read   int `json:"cache_read_input_tokens"`
				} `json:"usage"`
				Denials []struct {
					Tool  string         `json:"tool_name"`
					Input map[string]any `json:"tool_input"`
				} `json:"permission_denials"`
			}
			// "user" events carry content as other shapes; a decode error there is harmless.
			if json.Unmarshal(line, &event) == nil {
				switch event.Type {
				case "assistant":
					for _, c := range event.Message.Content {
						if c.Type != "tool_use" || c.Name == "StructuredOutput" {
							continue
						}
						target, _ := c.Input["file_path"].(string)
						if target != "" && (c.Name == "Write" || c.Name == "Edit") {
							out.Touched = append(out.Touched, target)
						}
						if target == "" {
							target, _ = c.Input["pattern"].(string)
						}
						if req.OnTool != nil {
							req.OnTool(c.Name, target)
						}
					}
				case "rate_limit_event":
					if req.OnLimit != nil && event.RateLimit != nil {
						req.OnLimit(event.RateLimit)
					}
				case "result":
					finished = true
					out.Text, out.Structured = event.Result, event.Structured
					out.Usage = Usage{event.Usage.Input + event.Usage.Write, event.Usage.Output, event.Usage.Read}
					for _, d := range event.Denials {
						target, _ := d.Input["file_path"].(string)
						out.Denied = append(out.Denied, strings.TrimSpace(d.Tool+" "+target))
					}
					if event.IsError {
						failure = event.Result
						if failure == "" {
							failure = strings.Join(event.Errors, "; ")
						}
						if failure == "" {
							failure = "Claude Code reported an error"
						}
					}
				}
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) && failure == "" {
				failure = readErr.Error()
			}
			break
		}
	}
	waitErr := cmd.Wait()
	mu.Lock()
	wasStalled := stalled
	mu.Unlock()
	switch {
	case wasStalled:
		return out, errors.New("stopped by the Queen: no output for too long")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return out, errors.New("stopped by the Queen: ran too long")
	case ctx.Err() != nil:
		return out, context.Canceled
	case failure != "":
		return out, errors.New(clip(failure, 600))
	case !finished:
		msg := errTail.String()
		if msg == "" && waitErr != nil {
			msg = waitErr.Error()
		}
		if msg == "" {
			msg = "Claude Code ended without a result"
		}
		return out, errors.New(clip(msg, 600))
	}
	return out, nil
}
