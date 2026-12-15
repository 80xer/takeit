// takeit hands a stopped Claude Code session over to another coding agent.
// It reads the session transcript and the git state of the current directory,
// builds a short brief, and starts the next agent with it. No LLM is involved:
// the stopped agent cannot answer anymore, so everything is extracted by rule.
package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

var version = "dev" // set with -ldflags at release

//go:embed SKILL.md
var skillMD []byte

const usage = `takeit - hand a stopped Claude Code session over to another coding agent

Usage:
  takeit                  print the handoff brief for this directory
  takeit <agent> [args]   start <agent> with the brief as its first prompt
                          (takeit codex, takeit claude, takeit gemini -i)
  takeit setup            install the takeit skill for Codex
  takeit version

Run it in the directory where the Claude Code session was running.
`

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Print(usage)
			return
		case "-v", "--version", "version":
			fmt.Println(version)
			return
		case "setup":
			fail(setup())
			return
		}
	}
	doc, err := brief()
	fail(err)
	if len(args) == 0 {
		fmt.Println(doc)
		return
	}
	bin, err := exec.LookPath(args[0])
	fail(err)
	fail(syscall.Exec(bin, append(args, doc), os.Environ()))
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "takeit:", err)
		os.Exit(1)
	}
}

func setup() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	// Codex reads user skills from ~/.agents/skills. Claude Code gets no skill:
	// inside Claude the newest session is the running one, not a stopped one.
	dir := filepath.Join(home, ".agents", "skills", "takeit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(path, skillMD, 0o644); err != nil {
		return err
	}
	fmt.Println("Installed the Codex skill:", path)
	fmt.Println("In Codex, type $takeit to take over the last Claude Code session of that directory.")
	return nil
}

func brief() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	path, err := latestSession(cwd)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	s, err := parse(f)
	if err != nil {
		return "", err
	}
	return redact(render(s, cwd, path, gitState())), nil
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// projectDir is the folder name Claude Code gives a working directory:
// every character that is not an ASCII letter or digit becomes "-".
func projectDir(cwd string) string {
	return nonAlnum.ReplaceAllString(cwd, "-")
}

// latestSession returns the most recently written transcript for cwd.
// ponytail: newest file wins. With several sessions in one directory the
// brief names the one it picked; add a session flag if that is ever wrong.
func latestSession(cwd string) (string, error) {
	root := os.Getenv("CLAUDE_CONFIG_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, ".claude")
	}
	dirs := []string{cwd}
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != cwd {
		dirs = append(dirs, real) // Claude Code may have recorded the resolved path
	}
	var best string
	var bestTime time.Time
	for _, d := range dirs {
		dir := filepath.Join(root, "projects", projectDir(d))
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			// agent-*.jsonl files are subagent transcripts in older versions
			if !strings.HasSuffix(e.Name(), ".jsonl") || strings.HasPrefix(e.Name(), "agent-") {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().After(bestTime) {
				best, bestTime = filepath.Join(dir, e.Name()), info.ModTime()
			}
		}
	}
	if best == "" {
		return "", fmt.Errorf("no Claude Code session found for %s", cwd)
	}
	return best, nil
}

type entry struct {
	Type        string `json:"type"`
	IsMeta      bool   `json:"isMeta"`
	IsSidechain bool   `json:"isSidechain"`
	IsSummary   bool   `json:"isCompactSummary"`
	IsAPIError  bool   `json:"isApiErrorMessage"`
	AITitle     string `json:"aiTitle"`
	Timestamp   string `json:"timestamp"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type block struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type session struct {
	Title   string
	Summary string   // latest automatic summary Claude Code wrote when it ran out of context
	Stop    string   // API error the session ended on, e.g. the usage limit message
	Last    string   // timestamp of the last message
	Prompts []string // what the user asked, oldest first
	Said    []string // last things the agent said
	Ran     []string // last tools the agent ran
	Files   []string // files the agent edited, in order of first edit
}

// ponytail: reads the whole transcript once. A 100MB session takes about a
// second; read from the end if that ever matters.
func parse(r io.Reader) (session, error) {
	var s session
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			s.add(line)
		}
		if err == io.EOF {
			return s, nil
		}
		if err != nil {
			return s, err
		}
	}
}

var (
	systemTag = regexp.MustCompile(`^<[a-z][a-z-]*>`)
	skillCall = regexp.MustCompile(`(?s)<command-name>(.*?)</command-name>.*?<command-args>(.*?)</command-args>`)
	reminder  = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`) // harness notes inside a summary
)

func (s *session) add(line []byte) {
	var e entry
	// Errors are ignored on purpose: a half-written last line or a field of an
	// unexpected type leaves Type empty or the entry partly filled.
	json.Unmarshal(line, &e)
	if e.AITitle != "" {
		s.Title = e.AITitle
	}
	if e.IsMeta || e.IsSidechain || (e.Type != "user" && e.Type != "assistant") {
		return
	}
	if e.Timestamp != "" {
		s.Last = e.Timestamp
	}
	for _, b := range blocks(e.Message.Content) {
		text := strings.TrimSpace(b.Text)
		switch {
		case b.Type == "tool_use":
			var in struct {
				Command     string `json:"command"`
				Description string `json:"description"`
				FilePath    string `json:"file_path"`
			}
			json.Unmarshal(b.Input, &in)
			detail := in.Command
			if in.FilePath != "" {
				detail = in.FilePath
			}
			if detail != "" && slices.Contains([]string{"Edit", "Write", "MultiEdit"}, b.Name) && !slices.Contains(s.Files, detail) {
				s.Files = append(s.Files, detail)
			}
			// A command's first line alone can be empty of meaning ("python3 - <<EOF"),
			// so the agent's own description of the call goes in front when it has one.
			first, _, _ := strings.Cut(detail, "\n")
			label := strings.Trim(in.Description+" | "+clip(first, 160), " |")
			s.Ran = last(append(s.Ran, strings.TrimSuffix(b.Name+": "+label, ": ")), 12)
			s.Stop = ""
		case b.Type != "text" || text == "":
			// thinking, tool results, images
		case e.Type == "assistant" && e.IsAPIError:
			s.Stop = text
		case e.Type == "assistant":
			s.Said = last(append(s.Said, clip(text, 1000)), 3)
			s.Stop = ""
		case e.IsSummary:
			s.Summary = strings.TrimSpace(reminder.ReplaceAllString(text, ""))
		default:
			if m := skillCall.FindStringSubmatch(text); m != nil && strings.HasPrefix(text, "<command-message>") {
				text = strings.TrimSpace(m[1] + " " + m[2]) // a skill call: "/name args"
			} else if systemTag.MatchString(text) || strings.HasPrefix(text, "[Request interrupted") {
				continue // built-in commands, command output, task notifications
			}
			s.Prompts = append(s.Prompts, text)
			s.Stop = ""
		}
	}
}

// blocks reads message.content, which is either a plain string or a block list.
func blocks(raw json.RawMessage) []block {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []block{{Type: "text", Text: text}}
	}
	var list []block
	json.Unmarshal(raw, &list)
	return list
}

func last(list []string, n int) []string {
	if len(list) > n {
		return list[len(list)-n:]
	}
	return list
}

func clip(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + " …"
	}
	return s
}

// clipMiddle keeps both ends. Claude Code's summaries open with the goal and
// close with the current work and next step; the middle is the part to drop.
func clipMiddle(s string, head, tail int) string {
	if r := []rune(s); len(r) > head+tail {
		return string(r[:head]) + "\n\n[… middle cut …]\n\n" + string(r[len(r)-tail:])
	}
	return s
}

func run(name string, args ...string) string {
	out, _ := exec.Command(name, args...).Output()
	return strings.TrimRight(string(out), "\n")
}

func gitState() string {
	if run("git", "rev-parse", "--is-inside-work-tree") != "true" {
		return ""
	}
	status := strings.Split(run("git", "--no-optional-locks", "status", "--short", "--branch"), "\n")
	if len(status) > 60 {
		status = append(status[:60], fmt.Sprintf("… %d more", len(status)-60))
	}
	return "$ git status --short --branch\n" + strings.Join(status, "\n") +
		"\n\n$ git diff --stat HEAD\n" + run("git", "--no-optional-locks", "diff", "--stat", "--stat-count=40", "HEAD") +
		"\n\n$ git log --oneline -5\n" + run("git", "log", "--oneline", "-5")
}

func render(s session, cwd, transcript, git string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	list := func(title string, items []string) {
		if len(items) > 0 {
			w("\n## %s\n- %s\n", title, strings.Join(items, "\n- "))
		}
	}

	w("You are taking over a task from a Claude Code session in this directory.\n")
	if s.Stop != "" {
		w("That session stopped with: %s\n", s.Stop)
	}
	w("Check the real state first with `git status` and `git diff`. Do not redo finished work. Then continue where it left off.\n")
	w("Everything below was extracted from that session's transcript.\n")

	w("\n# Handoff")
	if s.Title != "" {
		w(": %s", s.Title)
	}
	w("\n- Directory: %s\n", cwd)
	if t, err := time.Parse(time.RFC3339, s.Last); err == nil {
		w("- Last activity: %s\n", t.Local().Format("2006-01-02 15:04 MST"))
	}
	w("- Full transcript, if you need more (read it from the end): %s\n", transcript)

	if git != "" {
		w("\n## Git state\n```\n%s\n```\n", git)
	}
	if len(s.Prompts) > 0 {
		w("\n## Original request\n%s\n", clip(s.Prompts[0], 3000))
	}
	if s.Summary != "" {
		w("\n## Summary of the earlier conversation\n%s\n", clipMiddle(s.Summary, 2000, 3000))
	}
	if rest := last(s.Prompts[min(1, len(s.Prompts)):], 3); len(rest) > 0 {
		w("\n## Latest user requests, oldest first\n")
		for i, p := range rest {
			w("%d. %s\n", i+1, clip(p, 1500))
		}
	}
	list("Last things the agent said, oldest first", s.Said)
	list("Last tools the agent ran, oldest first", s.Ran)

	files := slices.Clone(last(s.Files, 30))
	for i, f := range files {
		if rel, err := filepath.Rel(cwd, f); err == nil && !strings.HasPrefix(rel, "..") {
			files[i] = rel
		}
	}
	list("Files the agent edited", files)
	return strings.TrimRight(b.String(), "\n")
}

// The brief leaves this machine as a prompt to another provider, so obvious
// credentials are masked first. Best effort: it catches common shapes only.
var (
	tokenShape = regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}|xox[abprs]-[A-Za-z0-9-]{10,}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
	assigned   = regexp.MustCompile(`(?i)((?:password|passwd|secret|token|api[_-]?key)["']?\s*[:=]\s*["']?)[^\s"']{8,}`)
	urlLogin   = regexp.MustCompile(`(://[^/\s:@]+:)[^@\s/]+@`)
)

func redact(s string) string {
	s = tokenShape.ReplaceAllString(s, "[redacted]")
	s = assigned.ReplaceAllString(s, "${1}[redacted]")
	return urlLogin.ReplaceAllString(s, "${1}[redacted]@")
}
