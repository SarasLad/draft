// draft is a small TUI for managing Astro Markdown posts.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

var repo = flag.String("repo", ".", "path to the portfolio repo")
var dir = flag.String("dir", "src/pages/field-notes", "posts folder inside the repo")

type model struct {
	posts       []string
	cursor      int
	mode, input string // mode: "", "new", "delete", "publish"
	status      string
}

type done struct{ err error }

func full(name string) string { return filepath.Join(*repo, *dir, name) }

func (m *model) load() {
	m.posts = nil
	files, _ := filepath.Glob(full("*.md"))
	for _, f := range files {
		m.posts = append(m.posts, filepath.Base(f))
	}
	m.cursor = max(0, min(m.cursor, len(m.posts)-1))
}

func edit(path string) tea.Cmd {
	args := strings.Fields(os.Getenv("EDITOR"))
	if len(args) == 0 {
		args = []string{"nano"}
		if os.PathSeparator == '\\' {
			args = []string{"notepad"}
		}
	}
	c := exec.Command(args[0], append(args[1:], path)...)
	return tea.ExecProcess(c, func(err error) tea.Msg { return done{err} })
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9]+`)

// create writes a new post as a draft (leading underscore).
func create(title string) (string, error) {
	slug := strings.Trim(unsafeChars.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if slug == "" {
		return "", fmt.Errorf("title needs a letter a-z or a number")
	}
	if _, err := os.Stat(full(slug + ".md")); err == nil {
		return "", fmt.Errorf("a published post already uses that name")
	}
	path := full("_" + slug + ".md")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "---\nlayout: ../../layouts/Post.astro\ntitle: %s\ndate: \"%s\"\ndescription: \"\"\n---\n\n",
		strconv.Quote(title), time.Now().Format("2006-01-02"))
	return path, err
}

func git(args ...string) error {
	c := exec.Command("git", append([]string{"-C", *repo}, args...)...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(out)))
	}
	return nil
}

func publish() tea.Msg {
	out, err := exec.Command("git", "-C", *repo, "branch", "--show-current").Output()
	if err != nil || strings.TrimSpace(string(out)) != "main" {
		return done{fmt.Errorf("switch the repo to main first")}
	}
	spec := *dir + "/*.md"
	// git add fails on a pattern that matches nothing, so check first.
	files, err := exec.Command("git", "-C", *repo, "ls-files", "-co", "--", spec).Output()
	if err != nil {
		return done{fmt.Errorf("git ls-files: %w", err)}
	}
	if len(files) > 0 {
		if err := git("add", "-A", "--", spec); err != nil {
			return done{err}
		}
		if git("diff", "--cached", "--quiet", "--", spec) != nil {
			if err := git("commit", "-m", "field notes: update posts", "--", spec); err != nil {
				return done{err}
			}
		}
	}
	if err := git("pull", "--rebase", "--autostash"); err != nil {
		return done{err}
	}
	return done{git("push")}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case done:
		m.status = "Done."
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		m.load()
	case tea.PasteMsg:
		if m.mode == "new" {
			m.input += msg.Content
		}
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case "new":
			switch key {
			case "esc":
				m.mode = ""
			case "backspace":
				if r := []rune(m.input); len(r) > 0 {
					m.input = string(r[:len(r)-1])
				}
			case "enter":
				m.mode = ""
				path, err := create(m.input)
				if err != nil {
					m.status = err.Error()
					return m, nil
				}
				m.load()
				return m, edit(path)
			default:
				m.input += msg.Text
			}
			return m, nil
		case "delete":
			m.mode = ""
			if key == "y" {
				if err := os.Remove(full(m.posts[m.cursor])); err != nil {
					m.status = err.Error()
				}
				m.load()
			}
			return m, nil
		case "publish":
			m.mode = ""
			if key == "y" {
				m.status = "Publishing..."
				return m, publish
			}
			return m, nil
		}
		m.status = ""
		has := len(m.posts) > 0
		switch key {
		case "q":
			return m, tea.Quit
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = max(0, min(len(m.posts)-1, m.cursor+1))
		case "n":
			m.mode, m.input = "new", ""
		case "p":
			m.mode = "publish"
		case "e", "enter":
			if has {
				return m, edit(full(m.posts[m.cursor]))
			}
		case "x":
			if has {
				m.mode = "delete"
			}
		case "d":
			if has {
				old := m.posts[m.cursor]
				name := "_" + old
				if strings.HasPrefix(old, "_") {
					name = old[1:]
				}
				if _, err := os.Stat(full(name)); err == nil {
					m.status = name + " already exists"
				} else if err := os.Rename(full(old), full(name)); err != nil {
					m.status = err.Error()
				}
				m.load()
			}
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	s := "DRAFT · field notes\n\n"
	for i, p := range m.posts {
		mark, state := "  ", "live "
		if i == m.cursor {
			mark = "> "
		}
		if strings.HasPrefix(p, "_") {
			state = "draft"
		}
		s += fmt.Sprintf("%s%s  %s\n", mark, state, strings.TrimPrefix(p, "_"))
	}
	switch m.mode {
	case "new":
		s += "\nTitle: " + m.input + "_\n"
	case "delete":
		s += "\nDelete " + m.posts[m.cursor] + "? (y/n)\n"
	case "publish":
		s += "\nCommit and push all post changes? (y/n)\n"
	default:
		s += "\nn new  e edit  d draft/live  x delete  p publish  q quit\n"
	}
	v := tea.NewView(s + m.status + "\n")
	v.AltScreen = true
	return v
}

func main() {
	flag.Parse()
	if info, err := os.Stat(full("")); err != nil || !info.IsDir() {
		fmt.Fprintln(os.Stderr, "posts folder not found; pass -repo /path/to/portfolio")
		os.Exit(1)
	}
	m := model{}
	m.load()
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
