// fakeclaude imitates the parts of the Claude Code CLI the portal uses, so
// tests run without an account or usage. It is never shipped.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func emit(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}

func main() {
	args := strings.Join(os.Args[1:], " ")
	switch {
	case args == "--version":
		fmt.Println("9.9.9 (fake)")
		return
	case args == "--help":
		fmt.Println("--restricted --permission-mode --strict-mcp-config --tools --system-prompt --json-schema --no-session-persistence --disable-slash-commands --effort")
		return
	case args == "auth status":
		fmt.Println(`{"loggedIn":true,"subscriptionType":"test"}`)
		return
	}
	in, _ := io.ReadAll(os.Stdin)
	prompt := string(in)
	if strings.Contains(prompt, "SLEEP") {
		time.Sleep(time.Minute)
	}
	result := map[string]any{"type": "result", "is_error": false, "result": "Improved: fake work finished.",
		"usage": map[string]int{"input_tokens": 100, "output_tokens": 20}}
	if strings.Contains(args, "--json-schema") {
		result["structured_output"] = map[string]any{"summary": "Three bees.", "tasks": []any{
			map[string]any{"bee": "aegis", "task": "Review the work.", "wave": 3},
			map[string]any{"bee": "vault", "task": "Save data.", "wave": 1},
			map[string]any{"bee": "nova", "task": "Build the mechanic.", "wave": 2},
		}}
	} else if m := regexp.MustCompile(`Edit\((src/[a-z/]+)/\*\*\)`).FindStringSubmatch(args); m != nil {
		time.Sleep(300 * time.Millisecond)
		file, _ := filepath.Abs(filepath.FromSlash(m[1] + "/Fake.server.luau"))
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte("print(\"made by a bee\")\n"), 0o644)
		emit(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "name": "Write", "input": map[string]string{"file_path": file}},
		}}})
	}
	emit(result)
}
