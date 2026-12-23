package hive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

func (e *Engine) roster() string {
	var b strings.Builder
	for _, bee := range Bees {
		fmt.Fprintf(&b, "- %s: %s. %s Writes: %s\n", bee.ID, bee.Role, bee.About, strings.Join(bee.Lanes, ", "))
	}
	return b.String()
}

// startQueen reserves the Queen for one job. Caller holds the lock.
func (e *Engine) startQueen(state, activity string) (context.Context, error) {
	if e.queen != "idle" {
		return nil, errors.New("the Queen is busy. Wait a moment or press Stop")
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.queen, e.queenNow, e.queenEnd = state, activity, cancel
	return ctx, nil
}

func (e *Engine) restQueen() {
	if e.queenEnd != nil {
		e.queenEnd()
	}
	e.queen, e.queenNow, e.queenEnd = "idle", "", nil
}

func (e *Engine) queenTool(dir string) func(string, string) {
	return func(tool, target string) {
		e.mu.Lock()
		e.queenNow = describe(tool, target, dir)
		e.rev++
		e.mu.Unlock()
	}
}

func planSchema() string {
	var ids []string
	for _, b := range Bees {
		ids = append(ids, b.ID)
	}
	enum, _ := json.Marshal(ids)
	return `{"type":"object","properties":{"summary":{"type":"string"},"tasks":{"type":"array","items":{"type":"object","properties":{"bee":{"type":"string","enum":` +
		string(enum) + `},"task":{"type":"string"},"wave":{"type":"integer"}},"required":["bee","task","wave"],"additionalProperties":false}}},"required":["summary","tasks"],"additionalProperties":false}`
}

// parsePlan keeps valid tasks, one per bee, in wave order.
func parsePlan(got reply) (string, []Task, error) {
	raw := []byte(got.Structured)
	if len(raw) == 0 || string(raw) == "null" {
		a, b := strings.Index(got.Text, "{"), strings.LastIndex(got.Text, "}")
		if a < 0 || b <= a {
			return "", nil, errors.New("the Queen did not return a plan. Try again")
		}
		raw = []byte(got.Text[a : b+1])
	}
	var plan struct {
		Summary string `json:"summary"`
		Tasks   []Task `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return "", nil, fmt.Errorf("unreadable plan: %w", err)
	}
	at := map[string]int{}
	var tasks []Task
	for _, t := range plan.Tasks {
		if _, ok := beeByID(t.Bee); !ok || strings.TrimSpace(t.Task) == "" {
			continue
		}
		t.Wave = max(1, min(3, t.Wave))
		if i, dup := at[t.Bee]; dup {
			tasks[i].Task += " Also: " + t.Task
			continue
		}
		at[t.Bee] = len(tasks)
		tasks = append(tasks, t)
	}
	if len(tasks) == 0 {
		return "", nil, errors.New("the plan had no usable tasks. Try a more specific request")
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Wave < tasks[j].Wave })
	return plan.Summary, tasks, nil
}

// Plan asks the Queen to split a brief into bee tasks. Nothing is written yet.
func (e *Engine) Plan(brief string) error {
	brief = strings.TrimSpace(brief)
	if brief == "" {
		return errors.New("tell the Queen what you want first")
	}
	brief = clip(brief, 6000)
	e.mu.Lock()
	defer e.mu.Unlock()
	p, err := e.ready(true)
	if err != nil {
		return err
	}
	ctx, err := e.startQueen("planning", "Planning the swarm")
	if err != nil {
		return err
	}
	project, path, model := *p, e.claude.Path, e.data.Settings.Queen
	e.plan = nil
	e.say("The Queen is planning…")
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		_, names := snapshot(project.Path)
		prompt := layout(&project, names) + "\nThe bees:\n" + e.roster()
		if refs := e.know.refs(brief, 3); refs != "" {
			prompt += "\nReference notes:\n" + refs
		}
		prompt += "\nRequest from the developer:\n" + brief + "\n"
		got, err := run(ctx, path, request{
			Model: model, Effort: "medium", Dir: project.Path, Prompt: prompt, Schema: planSchema(), OnLimit: e.onLimit,
			System: "You are the Queen of a Roblox development swarm. Split the request into tasks. Use only the bees that are needed, at most one task each. Each task must be self-contained and name the files or module interfaces it shares with others. Wave 1 runs first (shared contracts, data), then 2, then 3 (review, polish). Tasks in one wave run at the same time.",
		})
		var summary string
		var tasks []Task
		if err == nil {
			summary, tasks, err = parsePlan(got)
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		e.restQueen()
		switch {
		case errors.Is(err, context.Canceled):
			e.say("Planning stopped")
		case err != nil:
			e.say("Planning failed: " + err.Error())
		default:
			e.plan = &Plan{ID: e.id("p"), Project: project.ID, Brief: brief, Summary: summary, Tasks: tasks}
			e.say("The plan is ready")
		}
	}()
	return nil
}

// Launch releases the chosen tasks of the pending plan, wave by wave.
func (e *Engine) Launch(planID string, chosen []string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	plan := e.plan
	if plan == nil || plan.ID != planID {
		return errors.New("that plan is gone. Ask the Queen again")
	}
	p, err := e.ready(true)
	if err != nil {
		return err
	}
	if p.ID != plan.Project {
		return errors.New("switch back to the project this plan was made for")
	}
	want := map[string]bool{}
	for _, id := range chosen {
		want[id] = true
	}
	var tasks []Task
	for _, t := range plan.Tasks {
		if !want[t.Bee] {
			continue
		}
		if e.busy(t.Bee) {
			bee, _ := beeByID(t.Bee)
			return fmt.Errorf("%s is still working", bee.Name)
		}
		tasks = append(tasks, t)
	}
	if len(tasks) == 0 {
		return errors.New("pick at least one bee")
	}
	m := &Mission{ID: e.id("m"), Project: p.ID, Brief: plan.Brief, Plan: plan.Summary, Status: "working", Started: time.Now()}
	e.data.Missions = append(e.data.Missions, m)
	team := "Request: " + plan.Brief + "\n"
	var runs []*Run
	for _, t := range tasks {
		bee, _ := beeByID(t.Bee)
		runs = append(runs, e.queue(p, bee, t.Task, m.ID, t.Wave))
		team += fmt.Sprintf("- %s (%s): %s\n", bee.Name, bee.Role, clip(t.Task, 300))
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancels[m.ID] = cancel
	e.plan = nil
	e.wg.Add(1)
	go e.fly(ctx, cancel, m, runs, team)
	e.changed()
	return nil
}

// limited reports whether a failure means the Claude usage limit was hit.
func limited(text string) bool {
	t := strings.ToLower(text)
	return strings.Contains(t, "usage limit") || strings.Contains(t, "rate limit") || strings.Contains(t, "hit your limit") || strings.Contains(t, "session limit")
}

func (e *Engine) fly(ctx context.Context, cancel context.CancelFunc, m *Mission, runs []*Run, team string) {
	defer e.wg.Done()
	defer cancel()
	stop := false
	for wave := 1; wave <= 3; wave++ {
		var wg sync.WaitGroup
		for _, r := range runs {
			if r.Wave != wave {
				continue
			}
			if stop || ctx.Err() != nil {
				e.finish(r, reply{}, nil, nil, context.Canceled)
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.work(ctx, r, team)
			}()
		}
		wg.Wait()
		e.mu.Lock()
		for _, r := range runs {
			if r.Status == "failed" && limited(r.Summary) {
				stop = true
			}
		}
		e.mu.Unlock()
	}
	if stop {
		e.mu.Lock()
		e.say("Your Claude usage limit was reached, so the swarm landed.")
		e.mu.Unlock()
	}
	e.review(ctx, m, runs, stop)
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.cancels, m.ID)
	if ctx.Err() != nil || stop {
		m.Status = "stopped"
	} else {
		m.Status = "done"
	}
	e.changed()
}

// review has the Queen check what each bee reported against what it was asked.
func (e *Engine) review(ctx context.Context, m *Mission, runs []*Run, skip bool) {
	e.mu.Lock()
	var b strings.Builder
	done := 0
	for _, r := range runs {
		bee, _ := beeByID(r.Bee)
		var files []string
		for _, f := range r.Files {
			files = append(files, fmt.Sprintf("%s (+%d -%d)", f.Path, f.Added, f.Removed))
		}
		if r.Status == "done" {
			done++
		}
		fmt.Fprintf(&b, "%s [%s]\nTask: %s\nReport: %s\nChanged: %s\nRefused writes: %s\n\n", bee.Name, r.Status,
			clip(r.Task, 400), clip(r.Summary, 500), strings.Join(files, ", "), strings.Join(r.Denied, ", "))
	}
	if skip || ctx.Err() != nil || !e.data.Settings.Review || done == 0 || e.queen != "idle" {
		if !skip && done > 0 && e.data.Settings.Review && e.queen != "idle" {
			m.Report = "Review skipped: the Queen was busy with something else."
		}
		e.mu.Unlock()
		return
	}
	// Stop cancels the mission context, which also ends the review.
	e.queen, e.queenNow, m.Status = "reviewing", "Checking the bees' work", "reviewing"
	path, model, dir := e.claude.Path, e.data.Settings.Queen, ""
	if p := e.project(m.Project); p != nil {
		dir = p.Path
	}
	e.changed()
	e.mu.Unlock()
	got, err := run(ctx, path, request{
		Model: model, Effort: "low", Dir: dir, OnLimit: e.onLimit,
		System: "You are the Queen. Judge each bee: did it do its own task and stay on it? Reply with one short line per bee, then 'Next:' with at most three concrete follow-ups. Under 150 words. You have only the reports below, so do not claim the code was tested.",
		Prompt: "Mission: " + m.Brief + "\n\n" + b.String(),
	})
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queen, e.queenNow = "idle", ""
	if err == nil {
		m.Report = clip(strings.TrimSpace(got.Text), 2500)
	} else if !errors.Is(err, context.Canceled) {
		m.Report = "Review failed: " + err.Error()
	}
	e.rev++
}

// Chat asks the Queen a question. She can read the project but not change it.
func (e *Engine) Chat(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("type a message first")
	}
	text = clip(text, 6000)
	e.mu.Lock()
	defer e.mu.Unlock()
	p, err := e.ready(false)
	if err != nil {
		return err
	}
	ctx, err := e.startQueen("answering", "Thinking")
	if err != nil {
		return err
	}
	project, path, model := *p, e.claude.Path, e.data.Settings.Queen
	var history strings.Builder
	old := e.data.Chats[project.ID]
	for _, msg := range old[max(0, len(old)-8):] {
		if msg.Role != "error" {
			fmt.Fprintf(&history, "%s: %s\n\n", msg.Role, clip(msg.Text, 1200))
		}
	}
	e.addChat(project.ID, "you", text)
	e.changed()
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		_, names := snapshot(project.Path)
		prompt := layout(&project, names)
		if refs := e.know.refs(text, 4); refs != "" {
			prompt += "\nReference notes:\n" + refs
		}
		if history.Len() > 0 {
			prompt += "\nConversation so far:\n" + history.String()
		}
		prompt += "\nDeveloper: " + text + "\n"
		got, err := run(ctx, path, request{
			Model: model, Effort: "low", Dir: project.Path, Prompt: prompt, Tools: "Read,Glob,Grep",
			OnTool: e.queenTool(project.Path), OnLimit: e.onLimit,
			System: "You are the Queen of a Roblox development swarm, talking with the developer. Answer directly and briefly. You can read the project but not change it; for changes, tell them to switch to Build. Say when you are unsure.",
		})
		e.mu.Lock()
		defer e.mu.Unlock()
		e.restQueen()
		switch {
		case errors.Is(err, context.Canceled):
			e.addChat(project.ID, "error", "Stopped")
		case err != nil:
			e.addChat(project.ID, "error", err.Error())
		default:
			e.addChat(project.ID, "queen", got.Text)
		}
		e.changed()
	}()
	return nil
}

func (e *Engine) addChat(project, role, text string) {
	list := append(e.data.Chats[project], Message{role, clip(text, 12000), time.Now()})
	e.data.Chats[project] = list[max(0, len(list)-40):]
}
