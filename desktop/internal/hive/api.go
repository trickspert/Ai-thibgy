package hive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type args struct {
	Code    string   `json:"code"`
	ID      string   `json:"id"`
	Bee     string   `json:"bee"`
	Text    string   `json:"text"`
	Name    string   `json:"name"`
	Model   string   `json:"model"`
	URL     string   `json:"url"`
	Bees    []string `json:"bees"`
	Locked  bool     `json:"locked"`
	Number  int      `json:"number"`
	Enabled bool     `json:"enabled"`
	Rev     int      `json:"rev"`
}

// Call is the single entry point used by the UI.
func (e *Engine) Call(method, payload string) (any, error) {
	var a args
	if payload != "" {
		if err := json.Unmarshal([]byte(payload), &a); err != nil {
			return nil, errors.New("bad request")
		}
	}
	e.mu.Lock()
	unlocked := e.unlocked
	e.mu.Unlock()
	if method == "unlock" {
		return e.unlock(a.Code), nil
	}
	if !unlocked {
		return nil, errors.New("locked")
	}
	ok := map[string]bool{"ok": true}
	switch method {
	case "state":
		return e.state(a.Rev), nil
	case "lock":
		e.mu.Lock()
		e.unlocked = false
		e.mu.Unlock()
		return ok, nil
	case "checkClaude":
		e.CheckClaude()
		return ok, nil
	case "install", "signIn", "update":
		e.mu.Lock()
		path := e.claude.Path
		e.mu.Unlock()
		arg := map[string]string{"signIn": "auth login", "update": "update"}[method]
		if method != "install" && path == "" {
			return nil, errors.New("install Claude Code first")
		}
		if method == "install" {
			path = ""
		}
		return ok, e.host.Terminal(path, arg)
	case "createProject":
		return ok, e.createProject(a.Name)
	case "addFolder":
		e.host.PickFolder(func(path string) {
			if err := e.addFolder(path); err != nil {
				e.mu.Lock()
				e.say(err.Error())
				e.mu.Unlock()
			}
		})
		return ok, nil
	case "selectProject", "lockProject", "removeProject", "openProject", "exportStudio":
		return ok, e.projectAction(method, a)
	case "setModel":
		return ok, e.setModel(a.Bee, a.Model)
	case "setParallel", "setReview":
		e.mu.Lock()
		defer e.mu.Unlock()
		if method == "setReview" {
			e.data.Settings.Review = a.Enabled
		} else {
			e.data.Settings.Parallel = max(1, min(5, a.Number))
		}
		e.changed()
		return ok, nil
	case "chat":
		return ok, e.Chat(a.Text)
	case "clearChat":
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.data.Chats, e.data.Current)
		e.changed()
		return ok, nil
	case "plan":
		return ok, e.Plan(a.Text)
	case "discardPlan":
		e.mu.Lock()
		defer e.mu.Unlock()
		e.plan = nil
		e.rev++
		return ok, nil
	case "launch":
		return ok, e.Launch(a.ID, a.Bees)
	case "runBee":
		return ok, e.RunBee(a.Bee, a.Text)
	case "stop":
		e.Stop()
		return ok, nil
	case "undo":
		return ok, e.Undo(a.ID)
	case "entry":
		if a.Number < 0 || a.Number >= len(e.know.Entries) {
			return nil, errors.New("no such entry")
		}
		return e.know.Entries[a.Number], nil
	case "openURL":
		if !strings.HasPrefix(a.URL, "https://") {
			return nil, errors.New("only https links can be opened")
		}
		return ok, e.host.Open(a.URL)
	case "shortcut":
		return ok, e.host.Shortcut()
	}
	return nil, errors.New("unknown request")
}

func (e *Engine) unlock(code string) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	if wait := time.Until(e.until); wait > 0 {
		return map[string]any{"ok": false, "message": fmt.Sprintf("Too many tries. Wait %d seconds", int(wait.Seconds())+1)}
	}
	if code != Code {
		e.fails++
		if e.fails >= 5 {
			e.fails, e.until = 0, time.Now().Add(30*time.Second)
		}
		return map[string]any{"ok": false, "message": "Wrong code"}
	}
	e.unlocked, e.fails = true, 0
	return map[string]any{"ok": true}
}

// state returns everything the UI draws, or just the revision if unchanged.
func (e *Engine) state(rev int) any {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rev == e.rev {
		return map[string]any{"rev": e.rev}
	}
	type beeView struct {
		Bee
		Model string `json:"model"`
	}
	var bees []beeView
	for _, b := range Bees {
		bees = append(bees, beeView{b, e.model(b)})
	}
	// Marshal here, under the lock, because runs keep changing afterwards.
	raw, _ := json.Marshal(map[string]any{
		"rev": e.rev, "claude": e.claude, "bees": bees,
		"queen":    map[string]any{"state": e.queen, "activity": e.queenNow, "model": e.data.Settings.Queen},
		"settings": e.data.Settings, "projects": e.data.Projects, "current": e.data.Current,
		"runs": e.data.Runs, "missions": e.data.Missions, "chat": e.data.Chats[e.data.Current],
		"plan": e.plan, "limit": e.limit,
		"notice": map[string]any{"n": e.noticeN, "text": e.notice},
	})
	return json.RawMessage(raw)
}

func (e *Engine) setModel(bee, model string) error {
	if !models[model] {
		return errors.New("unknown model")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if bee == "queen" {
		e.data.Settings.Queen = model
	} else if _, ok := beeByID(bee); ok {
		e.data.Settings.Models[bee] = model
	} else {
		return errors.New("unknown bee")
	}
	e.changed()
	return nil
}

var projectFile = `{
  "name": %s,
  "tree": {
    "$className": "DataModel",
    "ReplicatedStorage": { "Shared": { "$path": "src/shared" } },
    "ServerScriptService": { "Server": { "$path": "src/server" } },
    "StarterPlayer": { "StarterPlayerScripts": { "Client": { "$path": "src/client" } } }
  }
}
`

func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	return strings.Trim(clip(strings.TrimSpace(name), 60), ". ")
}

func (e *Engine) createProject(name string) error {
	name = cleanName(name)
	if name == "" {
		return errors.New("give the project a name")
	}
	dir := filepath.Join(e.home, name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("a folder with that name already exists. Use Add folder for %s", dir)
	}
	for _, sub := range []string{"src/shared", "src/server", "src/client", "docs"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(sub)), 0o755); err != nil {
			return err
		}
	}
	quoted, _ := json.Marshal(name)
	if err := os.WriteFile(filepath.Join(dir, "default.project.json"), []byte(fmt.Sprintf(projectFile, quoted)), 0o644); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.register(name, dir, true)
	return nil
}

// register adds and selects a project. Caller holds the lock.
func (e *Engine) register(name, dir string, lanes bool) {
	p := &Project{ID: e.id("j"), Name: name, Path: dir, Lanes: lanes}
	e.data.Projects = append(e.data.Projects, p)
	e.data.Current = p.ID
	e.plan = nil
	e.changed()
}

// unsafeFolder rejects folders too broad to hand to the bees.
func unsafeFolder(dir string) bool {
	dir = filepath.Clean(dir)
	if filepath.Dir(dir) == dir {
		return true // drive or filesystem root
	}
	home, _ := os.UserHomeDir()
	for _, bad := range []string{home, filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"), filepath.Join(home, "Downloads"), os.Getenv("SystemRoot"), os.Getenv("ProgramFiles")} {
		if bad != "" && strings.EqualFold(dir, filepath.Clean(bad)) {
			return true
		}
	}
	return false
}

func (e *Engine) addFolder(dir string) error {
	if dir == "" {
		return nil // picker cancelled
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || !filepath.IsAbs(dir) {
		return errors.New("that folder cannot be opened")
	}
	if unsafeFolder(dir) {
		return errors.New("pick the game's own folder, not your whole drive, Desktop or Documents")
	}
	dir = filepath.Clean(dir)
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, p := range e.data.Projects {
		if strings.EqualFold(p.Path, dir) {
			e.data.Current = p.ID
			e.changed()
			return nil
		}
	}
	e.register(filepath.Base(dir), dir, false)
	return nil
}

func (e *Engine) projectAction(method string, a args) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.project(a.ID)
	if p == nil {
		return errors.New("project not found")
	}
	running := func() (ids []string) {
		for _, r := range e.data.Runs {
			if r.Project == p.ID && (r.Status == "working" || r.Status == "queued") {
				ids = append(ids, r.ID, r.Mission)
			}
		}
		return
	}
	switch method {
	case "selectProject":
		e.data.Current = p.ID
		e.plan = nil
	case "lockProject":
		p.Locked = a.Locked
		if p.Locked {
			for _, id := range running() {
				if cancel := e.cancels[id]; cancel != nil {
					cancel()
				}
			}
		}
	case "removeProject":
		if len(running()) > 0 {
			return errors.New("stop the bees on this project first")
		}
		for i, q := range e.data.Projects {
			if q == p {
				e.data.Projects = append(e.data.Projects[:i], e.data.Projects[i+1:]...)
				break
			}
		}
		delete(e.data.Chats, p.ID)
		if e.data.Current == p.ID {
			e.data.Current, e.plan = "", nil
			if len(e.data.Projects) > 0 {
				e.data.Current = e.data.Projects[0].ID
			}
		}
	case "openProject":
		return e.host.Open(p.Path)
	case "exportStudio":
		data, n, err := BuildPlace(p.Path)
		if err != nil {
			return err
		}
		out := filepath.Join(e.dir, "places")
		if err := os.MkdirAll(out, 0o700); err != nil {
			return err
		}
		file := filepath.Join(out, fmt.Sprintf("%s-%s.rbxlx", cleanName(p.Name), time.Now().Format("0102-150405")))
		if err := os.WriteFile(file, data, 0o600); err != nil {
			return err
		}
		e.say(fmt.Sprintf("Opening %d scripts in Roblox Studio", n))
		return e.host.Open(file)
	}
	e.changed()
	return nil
}
