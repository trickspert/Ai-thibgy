// Package hive runs the Queen and the ten worker bees.
package hive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Code unlocks the portal. It is a screen lock, not protection of the files.
const Code = "1103"

// Host is what the engine needs from the operating system.
type Host interface {
	PickFolder(done func(path string))
	Open(target string) error
	Terminal(claudePath string, args string) error // visible window for install and sign-in
	Shortcut() error
}

type Project struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Locked bool   `json:"locked"`
	Lanes  bool   `json:"lanes"` // false for imported folders: one bee at a time, any file
}

type Run struct {
	ID       string    `json:"id"`
	Mission  string    `json:"mission,omitempty"`
	Project  string    `json:"project"`
	Bee      string    `json:"bee"`
	Model    string    `json:"model"`
	Task     string    `json:"task"`
	Wave     int       `json:"wave,omitempty"`
	Status   string    `json:"status"` // queued, working, done, failed, stopped
	Activity string    `json:"activity"`
	Summary  string    `json:"summary"`
	Files    []Change  `json:"files"`
	Denied   []string  `json:"denied"`
	Usage    Usage     `json:"usage"`
	Started  time.Time `json:"started"`
	Ended    time.Time `json:"ended"`
	Undone   bool      `json:"undone"`
}

type Mission struct {
	ID      string    `json:"id"`
	Project string    `json:"project"`
	Brief   string    `json:"brief"`
	Plan    string    `json:"plan"`
	Report  string    `json:"report"`
	Status  string    `json:"status"` // working, reviewing, done, stopped
	Started time.Time `json:"started"`
}

type Task struct {
	Bee  string `json:"bee"`
	Task string `json:"task"`
	Wave int    `json:"wave"`
}

type Plan struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Brief   string `json:"brief"`
	Summary string `json:"summary"`
	Tasks   []Task `json:"tasks"`
}

type Message struct {
	Role string    `json:"role"` // you, queen, error
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

type Settings struct {
	Queen    string            `json:"queen"`
	Parallel int               `json:"parallel"`
	Review   bool              `json:"review"`
	Models   map[string]string `json:"models"`
}

type saved struct {
	Settings Settings             `json:"settings"`
	Projects []*Project           `json:"projects"`
	Current  string               `json:"current"`
	Runs     []*Run               `json:"runs"`
	Missions []*Mission           `json:"missions"`
	Chats    map[string][]Message `json:"chats"`
}

// Engine owns all state. Every exported method is safe to call from any goroutine.
type Engine struct {
	mu       sync.Mutex
	data     saved
	dir      string // portal data
	home     string // where new projects are created
	know     *Knowledge
	host     Host
	claude   Claude
	plan     *Plan
	queen    string // idle, planning, answering, reviewing
	queenNow string
	queenEnd context.CancelFunc
	cancels  map[string]context.CancelFunc // by run or mission id
	active   int
	openBusy map[string]bool // imported projects with a bee inside
	limit    map[string]any
	notice   string
	noticeN  int
	rev      int
	seq      int
	unlocked bool
	fails    int
	until    time.Time
	wg       sync.WaitGroup
}

// New loads saved state from dir.
func New(dir, projects string, know *Knowledge, host Host) (*Engine, error) {
	e := &Engine{dir: dir, home: projects, know: know, host: host, queen: "idle", rev: 1,
		cancels: map[string]context.CancelFunc{}, openBusy: map[string]bool{}, claude: Claude{State: "checking"}}
	if err := os.MkdirAll(filepath.Join(dir, "undo"), 0o700); err != nil {
		return nil, err
	}
	e.data.Settings = Settings{Queen: "sonnet", Parallel: 3, Review: true}
	state := filepath.Join(dir, "state.json")
	if raw, err := os.ReadFile(state); err == nil {
		if err := json.Unmarshal(raw, &e.data); err != nil {
			// Keep the damaged file for recovery instead of overwriting it.
			os.Rename(state, fmt.Sprintf("%s.damaged-%d", state, time.Now().Unix()))
			e.data = saved{Settings: Settings{Queen: "sonnet", Parallel: 3, Review: true}}
			e.notice, e.noticeN = "Saved state was damaged. A copy was kept and a fresh one started.", 1
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if e.data.Settings.Models == nil {
		e.data.Settings.Models = map[string]string{}
	}
	if e.data.Chats == nil {
		e.data.Chats = map[string][]Message{}
	}
	for _, r := range e.data.Runs {
		if r.Status == "working" || r.Status == "queued" {
			r.Status, r.Activity = "stopped", "Portal was closed"
		}
	}
	for _, m := range e.data.Missions {
		if m.Status == "working" || m.Status == "reviewing" {
			m.Status = "stopped"
		}
	}
	return e, nil
}

// changed saves state and tells the UI to repaint. Caller holds the lock.
func (e *Engine) changed() {
	e.rev++
	if n := len(e.data.Runs); n > 300 {
		for _, r := range e.data.Runs[:n-300] {
			os.Remove(e.undoFile(r.ID))
		}
		e.data.Runs = e.data.Runs[n-300:]
	}
	if n := len(e.data.Missions); n > 60 {
		e.data.Missions = e.data.Missions[n-60:]
	}
	raw, err := json.Marshal(e.data)
	if err == nil {
		err = writeAtomic(filepath.Join(e.dir, "state.json"), raw)
	}
	if err != nil {
		e.say("Could not save: " + err.Error())
	}
}

func (e *Engine) say(text string) {
	e.notice = text
	e.noticeN++
	e.rev++
}

func (e *Engine) id(prefix string) string {
	e.seq++
	return fmt.Sprintf("%s%x-%d", prefix, time.Now().UnixMilli(), e.seq)
}

func (e *Engine) project(id string) *Project {
	for _, p := range e.data.Projects {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (e *Engine) model(bee Bee) string {
	if m := e.data.Settings.Models[bee.ID]; models[m] {
		return m
	}
	return bee.Model
}

// CheckClaude re-detects the CLI in the background.
func (e *Engine) CheckClaude() {
	e.mu.Lock()
	e.claude.State = "checking"
	e.rev++
	e.mu.Unlock()
	go func() {
		c := DetectClaude(context.Background())
		e.mu.Lock()
		e.claude = c
		e.rev++
		e.mu.Unlock()
	}()
}

// Shutdown stops every running bee.
func (e *Engine) Shutdown() {
	e.Stop()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
}

// Stop cancels the Queen, every mission and every bee.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, cancel := range e.cancels {
		cancel()
	}
	if e.queenEnd != nil {
		e.queenEnd()
	}
}

// ready checks that work may start on the current project. Caller holds the lock.
func (e *Engine) ready(writes bool) (*Project, error) {
	if e.claude.State != "ready" {
		return nil, errors.New("connect Claude first")
	}
	p := e.project(e.data.Current)
	if p == nil {
		return nil, errors.New("create or add a project first")
	}
	if writes && p.Locked {
		return nil, fmt.Errorf("%s is locked. The bees will not touch it", p.Name)
	}
	if info, err := os.Stat(p.Path); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the project folder is missing: %s", p.Path)
	}
	return p, nil
}

func (e *Engine) busy(bee string) bool {
	for _, r := range e.data.Runs {
		if r.Bee == bee && (r.Status == "working" || r.Status == "queued") {
			return true
		}
	}
	return false
}

func describe(tool, target, dir string) string {
	if rel, ok := inside(dir, target); ok && (tool == "Read" || tool == "Write" || tool == "Edit") {
		target = rel
	}
	verb := map[string]string{"Read": "Reading", "Write": "Writing", "Edit": "Editing", "Glob": "Looking for", "Grep": "Searching"}[tool]
	if verb == "" {
		verb = "Using " + tool
	}
	return strings.TrimSpace(verb + " " + clip(target, 60))
}

// layout tells a model what the project looks like without it having to explore.
func layout(p *Project, names []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s\nRojo layout: src/shared -> ReplicatedStorage.Shared, src/server -> ServerScriptService.Server, src/client -> StarterPlayerScripts.Client. *.server.luau is a Script, *.client.luau a LocalScript, other .luau a ModuleScript. The place opened in Studio already has a Baseplate (top at y=0) and a SpawnLocation at the origin.\nFiles now (%d):\n", p.Name, len(names))
	for i, n := range names {
		if i == 150 {
			fmt.Fprintf(&b, "… and %d more\n", len(names)-i)
			break
		}
		b.WriteString(n + "\n")
	}
	return b.String()
}

func (e *Engine) systemFor(bee Bee, p *Project) string {
	rules := "You may edit any file in the project, but only what your task needs."
	if p.Lanes {
		rules = "You may only write inside: " + strings.Join(append(append([]string{}, bee.Lanes...), "docs/notes/"+bee.ID+".md"), ", ") +
			". Writes anywhere else are refused, so do not retry them; note in your summary what another bee must change."
	}
	return fmt.Sprintf("You are %s, the %s bee in a Roblox development swarm. %s\nWrite complete, working Luau. The server is authoritative: validate every remote. Never invent asset IDs; use a clearly named unset constant. %s\nBe economical: read only files you need. End with a summary under 80 words that starts with what improved.", bee.Name, bee.Role, bee.About, rules)
}

// RunBee sends one bee to work on the current project.
func (e *Engine) RunBee(beeID, task string) error {
	bee, ok := beeByID(beeID)
	task = strings.TrimSpace(task)
	if !ok || task == "" {
		return errors.New("choose a bee and describe the task")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	p, err := e.ready(true)
	if err != nil {
		return err
	}
	if e.busy(beeID) {
		return fmt.Errorf("%s is already working", bee.Name)
	}
	r := e.queue(p, bee, clip(task, 4000), "", 0)
	ctx, cancel := context.WithCancel(context.Background())
	e.cancels[r.ID] = cancel
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.work(ctx, r, "")
		e.mu.Lock()
		delete(e.cancels, r.ID)
		e.mu.Unlock()
		cancel()
	}()
	e.changed()
	return nil
}

func (e *Engine) queue(p *Project, bee Bee, task, mission string, wave int) *Run {
	r := &Run{ID: e.id("r"), Mission: mission, Project: p.ID, Bee: bee.ID, Model: e.model(bee), Task: task, Wave: wave,
		Status: "queued", Activity: "Waiting for a free slot", Started: time.Now()}
	e.data.Runs = append(e.data.Runs, r)
	return r
}

// slot waits until a bee may start: within the parallel limit, project unlocked,
// and alone when the project has no lanes.
func (e *Engine) slot(ctx context.Context, r *Run) (*Project, error) {
	for {
		e.mu.Lock()
		p := e.project(r.Project)
		if p == nil || p.Locked {
			e.mu.Unlock()
			return nil, errors.New("project was locked or removed")
		}
		if ctx.Err() == nil && e.active < e.data.Settings.Parallel && !e.openBusy[p.ID] {
			e.active++
			if !p.Lanes {
				e.openBusy[p.ID] = true
			}
			copy := *p
			e.mu.Unlock()
			return &copy, nil
		}
		e.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, context.Canceled
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// work runs one queued bee to completion and records what changed.
func (e *Engine) work(ctx context.Context, r *Run, team string) {
	bee, _ := beeByID(r.Bee)
	p, err := e.slot(ctx, r)
	if err != nil {
		e.finish(r, reply{}, nil, nil, err)
		return
	}
	defer func() {
		e.mu.Lock()
		e.active--
		if !p.Lanes {
			delete(e.openBusy, p.ID)
		}
		e.mu.Unlock()
	}()
	before, names := snapshot(p.Path)

	e.mu.Lock()
	r.Status, r.Activity, r.Started = "working", "Taking off", time.Now()
	var past []string
	for i := len(e.data.Runs) - 1; i >= 0 && len(past) < 3; i-- {
		old := e.data.Runs[i]
		if old.Bee == r.Bee && old.Project == p.ID && old.Status == "done" && !old.Undone {
			past = append(past, "- "+clip(old.Summary, 200))
		}
	}
	path, system := e.claude.Path, e.systemFor(bee, p)
	e.changed()
	e.mu.Unlock()

	prompt := layout(p, names)
	if team != "" {
		prompt += "\nThe mission and who does what:\n" + team
	}
	if len(past) > 0 {
		prompt += "\nYour earlier work here:\n" + strings.Join(past, "\n") + "\n"
	}
	if refs := e.know.refs(r.Task+" "+bee.Role, 4); refs != "" {
		prompt += "\nReference notes from Roblox Creator Docs (use if relevant):\n" + refs
	}
	prompt += "\nYour task:\n" + r.Task + "\n"

	allow := []string{"Edit(**)"}
	if p.Lanes {
		allow = []string{"Edit(docs/notes/" + bee.ID + ".md)"}
		for _, lane := range bee.Lanes {
			allow = append(allow, "Edit("+lane+")")
		}
	}
	effort := "low"
	if r.Model != "haiku" {
		effort = "medium"
	}
	got, err := run(ctx, path, request{
		Model: r.Model, Effort: effort, System: system, Prompt: prompt, Dir: p.Path,
		Tools: "Read,Write,Edit,Glob,Grep", Allow: allow,
		OnTool: func(tool, target string) {
			e.mu.Lock()
			r.Activity = describe(tool, target, p.Path)
			e.rev++
			e.mu.Unlock()
		},
		OnLimit: e.onLimit,
	})
	files, undo := changes(p.Path, before, names, got.Touched)
	e.finish(r, got, files, undo, err)
}

func (e *Engine) onLimit(info map[string]any) {
	e.mu.Lock()
	e.limit = info
	e.rev++
	e.mu.Unlock()
}

func (e *Engine) undoFile(run string) string { return filepath.Join(e.dir, "undo", run+".json") }

func (e *Engine) finish(r *Run, got reply, files []Change, undo []backup, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r.Ended, r.Usage, r.Denied, r.Files = time.Now(), got.Usage, got.Denied, files
	switch {
	case errors.Is(err, context.Canceled):
		r.Status, r.Activity = "stopped", "Stopped"
	case err != nil:
		r.Status, r.Activity, r.Summary = "failed", "Failed", err.Error()
	default:
		r.Status, r.Activity, r.Summary = "done", "Done", clip(strings.TrimSpace(got.Text), 2000)
	}
	if len(undo) > 0 {
		raw, werr := json.Marshal(undo)
		if werr == nil {
			werr = os.WriteFile(e.undoFile(r.ID), raw, 0o600)
		}
		if werr != nil {
			e.say("Undo data could not be saved: " + werr.Error())
		}
	}
	e.changed()
}

// Undo restores the files one run changed.
func (e *Engine) Undo(runID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.data.Runs {
		if r.ID != runID {
			continue
		}
		p := e.project(r.Project)
		if p == nil || r.Undone || r.Status == "working" || r.Status == "queued" {
			return errors.New("this run cannot be undone")
		}
		if p.Locked {
			return errors.New("unlock the project first")
		}
		raw, err := os.ReadFile(e.undoFile(r.ID))
		if err != nil {
			return errors.New("there is nothing to undo for this run")
		}
		var files []backup
		if err := json.Unmarshal(raw, &files); err != nil {
			return err
		}
		if err := restore(p.Path, files); err != nil {
			return err
		}
		r.Undone = true
		e.changed()
		return nil
	}
	return errors.New("run not found")
}
