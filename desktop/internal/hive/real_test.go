package hive

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestRealCLI checks the installed Claude Code accepts how the portal calls it.
// It runs only with HIVE_REAL_CLAUDE=1 and, signed out, costs nothing.
func TestRealCLI(t *testing.T) {
	if os.Getenv("HIVE_REAL_CLAUDE") == "" {
		t.Skip("set HIVE_REAL_CLAUDE=1 to run against the installed Claude Code")
	}
	c := DetectClaude(context.Background())
	t.Logf("state=%s version=%s path=%s detail=%s", c.State, c.Version, c.Path, c.Detail)
	if c.State != "signedout" {
		t.Fatalf("expected a signed-out install, got %s: %s", c.State, c.Detail)
	}
	_, err := run(context.Background(), c.Path, request{
		Model: "haiku", Effort: "low", System: `Quoted "system" prompt.`, Prompt: "hi", Dir: t.TempDir(),
		Tools: "Read,Write,Edit,Glob,Grep", Allow: []string{"Edit(src/client/ui/**)", "Edit(docs/notes/pixel.md)"}, Schema: planSchema(),
	})
	if err == nil {
		t.Fatal("a signed-out call cannot succeed")
	}
	t.Log("signed-out call said:", err)
	low := strings.ToLower(err.Error())
	if !strings.Contains(low, "log") && !strings.Contains(low, "auth") {
		t.Fatal("failed for a reason other than sign-in")
	}
}
