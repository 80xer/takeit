package main

import (
	"slices"
	"strings"
	"testing"
)

// One line per transcript shape seen in real Claude Code sessions (v2.1).
// The last line is cut off on purpose: a session can stop mid-write.
const transcript = `{"type":"user","isMeta":true,"message":{"content":"<local-command-caveat>x</local-command-caveat>"}}
{"type":"user","message":{"content":"<command-name>/clear</command-name>\n<command-message>clear</command-message>\n<command-args></command-args>"}}
{"type":"user","timestamp":"2026-01-02T03:04:05.000Z","message":{"content":"add a login page"}}
{"type":"ai-title","aiTitle":"Login page"}
{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"type":"text","text":"API Error: connection lost"}]}}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hmm"},{"type":"text","text":"Editing the form."},{"type":"tool_use","name":"Edit","input":{"file_path":"/repo/app/login.tsx"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}
{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"subagent noise"}]}}
{"type":"user","isCompactSummary":true,"message":{"content":"<system-reminder>\ntools used: Bash\n</system-reminder>\nSummary: building login."}}
{"type":"user","message":{"content":"<command-message>wp-go</command-message>\n<command-name>/wp-go</command-name>\n<command-args>docs/plan.md</command-args>"}}
{"type":"user","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"pnpm test\necho done","description":"Run tests"}},{"type":"tool_use","name":"Read","input":{"file_path":"/repo/a.ts"}},{"type":"tool_use","name":"ToolSearch","input":{"command":{"not":"a string"}}}]}}
{"type":"assistant","isApiErrorMessage":true,"message":{"content":[{"type":"text","text":"You've hit your limit"}]}}
{"type":"assistant","message":{"content":[{"type":"te`

func TestParse(t *testing.T) {
	s, err := parse(strings.NewReader(transcript))
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, got, want any) {
		t.Helper()
		if g, w := got.([]string), want.([]string); !slices.Equal(g, w) {
			t.Errorf("%s = %q, want %q", name, g, w)
		}
	}
	check("Title", []string{s.Title}, []string{"Login page"})
	check("Summary", []string{s.Summary}, []string{"Summary: building login."})
	check("Stop", []string{s.Stop}, []string{"You've hit your limit"}) // the earlier error was followed by work
	check("Last", []string{s.Last}, []string{"2026-01-02T03:04:05.000Z"})
	check("Prompts", s.Prompts, []string{"add a login page", "/wp-go docs/plan.md"})
	check("Said", s.Said, []string{"Editing the form."})
	check("Ran", s.Ran, []string{"Edit: /repo/app/login.tsx", "Bash: Run tests | pnpm test", "Read: /repo/a.ts", "ToolSearch"})
	check("Files", s.Files, []string{"/repo/app/login.tsx"})

	doc := render(s, "/repo", "/t.jsonl", "")
	for _, want := range []string{"stopped with: You've hit your limit", "# Handoff: Login page", "## Original request\nadd a login page", "1. /wp-go docs/plan.md", "- app/login.tsx"} {
		if !strings.Contains(doc, want) {
			t.Errorf("brief lacks %q:\n%s", want, doc)
		}
	}
}

func TestProjectDir(t *testing.T) {
	// Pairs observed in ~/.claude/projects: spaces, "~", "." and Korean all become "-".
	for cwd, want := range map[string]string{
		"/Users/me/dev/alpha-q":            "-Users-me-dev-alpha-q",
		"/Users/me/iCloud~md~obsidian/a b": "-Users-me-iCloud-md-obsidian-a-b",
		"/Users/me/nodev/회사규정":             "-Users-me-nodev-----",
	} {
		if got := projectDir(cwd); got != want {
			t.Errorf("projectDir(%q) = %q, want %q", cwd, got, want)
		}
	}
}

func TestRedact(t *testing.T) {
	in := "export API_KEY=abcd1234efgh; psql postgres://admin:hunter2pw@db.local/app; gh auth ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	out := redact(in)
	for _, secret := range []string{"abcd1234efgh", "hunter2pw", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"} {
		if strings.Contains(out, secret) {
			t.Errorf("%q survived: %s", secret, out)
		}
	}
	if !strings.Contains(out, "postgres://admin:[redacted]@db.local/app") {
		t.Errorf("url shape lost: %s", out)
	}
}
