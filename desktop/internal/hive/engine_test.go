package hive

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var fake string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakeclaude")
	if err != nil {
		panic(err)
	}
	fake = filepath.Join(dir, "claude")
	if runtime.GOOS == "windows" {
		fake += ".exe"
	}
	build := exec.Command("go", "build", "-o", fake, "../../cmd/fakeclaude")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type testHost struct{ pick string }

func (h *testHost) PickFolder(done func(string))  { done(h.pick) }
func (h *testHost) Open(string) error             { return nil }
func (h *testHost) Terminal(string, string) error { return nil }
func (h *testHost) Shortcut() error               { return nil }

func knowledge(t *testing.T) *Knowledge {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(`{"entries":[{"t":"DataStore","b":"Save player data with UpdateAsync."},{"t":"TweenService","b":"Animate properties."}]}`))
	z.Close()
	k, err := LoadKnowledge(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func start(t *testing.T) (*Engine, *testHost) {
	t.Setenv("HIVE_CLAUDE", fake)
	host := &testHost{}
	e, err := New(t.TempDir(), t.TempDir(), knowledge(t), host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Shutdown)
	return e, host
}

func call(t *testing.T, e *Engine, method string, a map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(a)
	if _, err := e.Call(method, string(raw)); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func wait(t *testing.T, e *Engine, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		e.mu.Lock()
		done := ok()
		e.mu.Unlock()
		if done {
			return
		}
	}
	t.Fatal("timed out waiting for " + what)
}

func connected(t *testing.T) (*Engine, *testHost, *Project) {
	e, host := start(t)
	call(t, e, "unlock", map[string]any{"code": Code})
	e.CheckClaude()
	wait(t, e, "Claude", func() bool { return e.claude.State == "ready" })
	call(t, e, "createProject", map[string]any{"name": "Test Game"})
	return e, host, e.data.Projects[0]
}

func TestLock(t *testing.T) {
	e, _ := start(t)
	if _, err := e.Call("state", ""); err == nil {
		t.Fatal("state must be locked")
	}
	for i := 0; i < 5; i++ {
		e.Call("unlock", `{"code":"0000"}`)
	}
	got, _ := e.Call("unlock", `{"code":"1103"}`)
	if got.(map[string]any)["ok"] != false {
		t.Fatal("five wrong codes must start a cool-down")
	}
}

func TestSwarmUndoAndExport(t *testing.T) {
	e, _, p := connected(t)
	call(t, e, "plan", map[string]any{"text": "Add saving"})
	wait(t, e, "plan", func() bool { return e.plan != nil })
	if len(e.plan.Tasks) != 3 || e.plan.Tasks[0].Bee != "vault" || e.plan.Tasks[2].Bee != "aegis" {
		t.Fatalf("plan order: %+v", e.plan.Tasks)
	}
	call(t, e, "launch", map[string]any{"id": e.plan.ID, "bees": []string{"vault", "nova", "aegis"}})
	wait(t, e, "mission", func() bool { return e.data.Missions[0].Status == "done" })
	for _, r := range e.data.Runs {
		if r.Status != "done" || len(r.Files) != 1 || r.Files[0].Added != 1 {
			t.Fatalf("run %s: %s %q %+v", r.Bee, r.Status, r.Summary, r.Files)
		}
	}
	vault := filepath.Join(p.Path, "src", "server", "data", "Fake.server.luau")
	if _, err := os.Stat(vault); err != nil {
		t.Fatal("vault file missing")
	}
	if e.data.Missions[0].Report == "" {
		t.Fatal("no Queen report")
	}

	data, n, err := BuildPlace(p.Path)
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	for d := xml.NewDecoder(bytes.NewReader(data)); ; {
		if _, err := d.Token(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal("bad XML: ", err)
		}
	}
	if out := os.Getenv("HIVE_PLACE_OUT"); out != "" {
		os.WriteFile(out, data, 0o644)
	}

	var id string
	for _, r := range e.data.Runs {
		if r.Bee == "vault" {
			id = r.ID
		}
	}
	os.WriteFile(vault, []byte("-- my edit\n"), 0o644)
	if err := e.Undo(id); err == nil {
		t.Fatal("undo must not destroy a later edit")
	}
	os.WriteFile(vault, []byte("print(\"made by a bee\")\n"), 0o644)
	if err := e.Undo(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(vault); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("new file should be removed by undo")
	}
}

func TestLockedProjectAndStop(t *testing.T) {
	e, _, p := connected(t)
	call(t, e, "lockProject", map[string]any{"id": p.ID, "locked": true})
	if err := e.RunBee("nova", "x"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatal("locked project must refuse work: ", err)
	}
	if err := e.Plan("x"); err == nil {
		t.Fatal("locked project must refuse planning")
	}
	call(t, e, "lockProject", map[string]any{"id": p.ID, "locked": false})
	if err := e.RunBee("nova", "SLEEP"); err != nil {
		t.Fatal(err)
	}
	if err := e.RunBee("nova", "again"); err == nil {
		t.Fatal("a bee cannot run twice")
	}
	wait(t, e, "start", func() bool { return e.data.Runs[0].Status == "working" })
	time.Sleep(200 * time.Millisecond)
	e.Stop()
	wait(t, e, "stop", func() bool { return e.data.Runs[0].Status == "stopped" && e.active == 0 })
}

func TestImportedFolderAndState(t *testing.T) {
	e, host, _ := connected(t)
	host.pick = filepath.Join(t.TempDir(), "Old Game")
	os.MkdirAll(host.pick, 0o755)
	call(t, e, "addFolder", nil)
	if p := e.project(e.data.Current); p.Name != "Old Game" || p.Lanes {
		t.Fatalf("imported project: %+v", p)
	}
	home, _ := os.UserHomeDir()
	if !unsafeFolder(home) || unsafeFolder(host.pick) {
		t.Fatal("folder safety check")
	}
	again, err := New(e.dir, e.home, e.know, host)
	if err != nil || len(again.data.Projects) != 2 {
		t.Fatal("state not reloaded", err)
	}
}

func TestPathsAndSearch(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"../x", filepath.Join(dir, "..", "x"), dir} {
		if _, ok := inside(dir, bad); ok {
			t.Fatal("escaped: " + bad)
		}
	}
	if rel, ok := inside(dir, filepath.Join(dir, "src", "a.luau")); !ok || rel != "src/a.luau" {
		t.Fatal(rel)
	}
	if got := knowledge(t).Search("how do I save a DataStore", 1); len(got) != 1 || got[0].Title != "DataStore" {
		t.Fatal(got)
	}
}
