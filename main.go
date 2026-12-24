// draft is a small TUI for managing Astro Markdown posts.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var repo = flag.String("repo", "", "path to your site repo (remembered after the first run)")
var dir = flag.String("dir", "", "posts folder inside the repo (found automatically)")

type model struct {
	posts       []post
	cursor      int
	mode, input string // mode: "", "new", "delete", "publish"
	status      string
	busy        bool // a publish is running
	w, h        int

	before, after string // format preview
	diff          []string
	offset        int
}

type done struct{ err error }

type published struct{}

func full(name string) string { return filepath.Join(*repo, *dir, name) }

type post struct {
	file, title, date string
	desc, layout      string
	words             int
	draft, changed    bool // changed: not committed yet
}

// field returns a value from a post's front matter.
func field(text, key string) string {
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if i > 0 && line == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			v = strings.TrimSpace(v)
			if u, err := strconv.Unquote(v); err == nil {
				return u
			}
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// countWords counts the words after the front matter.
func countWords(text string) int {
	if parts := strings.SplitN(text, "---", 3); len(parts) == 3 && parts[0] == "" {
		text = parts[2]
	}
	return len(strings.Fields(text))
}

// load reads the posts, newest first.
func (m *model) load() {
	m.posts = nil
	status, _ := exec.Command("git", "-C", *repo, "status", "--porcelain", "-uall", "--", *dir).Output()
	changed := map[string]bool{}
	for _, line := range strings.Split(string(status), "\n") {
		if len(line) > 3 {
			changed[filepath.Base(strings.Trim(line[3:], `"`))] = true
		}
	}
	files, _ := filepath.Glob(full("*.md"))
	for _, f := range files {
		name := filepath.Base(f)
		text, _ := os.ReadFile(f)
		p := post{
			file:    name,
			title:   field(string(text), "title"),
			date:    field(string(text), "date"),
			desc:    field(string(text), "description"),
			layout:  field(string(text), "layout"),
			words:   countWords(string(text)),
			draft:   strings.HasPrefix(name, "_"),
			changed: changed[name],
		}
		if p.title == "" {
			p.title = strings.TrimSuffix(strings.TrimPrefix(name, "_"), ".md")
		}
		m.posts = append(m.posts, p)
	}
	slices.SortStableFunc(m.posts, func(a, b post) int {
		if a.draft != b.draft {
			if a.draft {
				return -1
			}
			return 1
		}
		return strings.Compare(b.date, a.date)
	})
	m.cursor = max(0, min(m.cursor, len(m.posts)-1))
}

// layout is the one the newest post uses, so new posts look like the rest.
func (m model) layout() string {
	for _, p := range m.posts {
		if p.layout != "" {
			return p.layout
		}
	}
	return "../../layouts/Post.astro"
}

// selectFile moves the cursor to the named post.
func (m *model) selectFile(name string) {
	if i := slices.IndexFunc(m.posts, func(p post) bool { return p.file == name }); i >= 0 {
		m.cursor = i
	}
}

// edit opens a post in VS Code, or Notepad (nano outside Windows) without it.
func edit(path string) tea.Cmd {
	editor, err := exec.LookPath("code")
	if err != nil {
		editor = "nano"
		if runtime.GOOS == "windows" {
			editor = "notepad"
		}
	}
	c := exec.Command(editor, path)
	return tea.ExecProcess(c, func(err error) tea.Msg { return done{err} })
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9]+`)

// create writes a new post as a draft (leading underscore).
func create(title, layout string) (string, error) {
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
	_, err = fmt.Fprintf(f, "---\nlayout: %s\ntitle: %s\ndate: \"%s\"\ndescription: \"\"\n---\n\n",
		layout, strconv.Quote(title), time.Now().Format("2006-01-02"))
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
			if err := git("commit", "-m", filepath.Base(*dir)+": update posts", "--", spec); err != nil {
				return done{err}
			}
		}
	}
	if err := git("pull", "--rebase", "--autostash"); err != nil {
		return done{err}
	}
	if err := git("push"); err != nil {
		return done{err}
	}
	return published{}
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case published:
		m.busy = false
		m.status = "Published. Your site updates once your host rebuilds."
		m.load()
	case done:
		m.busy = false
		m.status = ""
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
		if m.busy {
			return m, nil
		}
		switch m.mode {
		case "format":
			switch key {
			case "up", "k":
				m.offset = max(0, m.offset-1)
			case "down", "j":
				m.offset = max(0, min(len(m.diff)-m.rows(), m.offset+1))
			case "y":
				m.mode = ""
				path := full(m.posts[m.cursor].file)
				now, err := os.ReadFile(path)
				switch {
				case err != nil:
					m.status = err.Error()
				case string(now) != m.before:
					m.status = "The post changed since the preview. Press f again."
				default:
					if err := os.WriteFile(path, []byte(m.after), 0o644); err != nil {
						m.status = err.Error()
					} else {
						m.status = "Formatted."
					}
				}
				m.load()
			case "n", "esc":
				m.mode = ""
			}
			return m, nil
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
				path, err := create(m.input, m.layout())
				if err != nil {
					m.status = err.Error()
					return m, nil
				}
				m.load()
				m.selectFile(filepath.Base(path))
				m.status = "Write, save, then come back here."
				return m, edit(path)
			default:
				m.input += msg.Text
			}
			return m, nil
		case "delete":
			m.mode = ""
			if key == "y" {
				if err := os.Remove(full(m.posts[m.cursor].file)); err != nil {
					m.status = err.Error()
				}
				m.load()
			}
			return m, nil
		case "publish":
			m.mode = ""
			if key == "y" {
				m.status, m.busy = "Publishing...", true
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
		case "f":
			if has {
				text, err := os.ReadFile(full(m.posts[m.cursor].file))
				if err != nil {
					m.status = err.Error()
					return m, nil
				}
				m.before, m.after = string(text), format(string(text))
				m.diff = changes(m.before, m.after)
				if strings.ReplaceAll(m.before, "\r\n", "\n") == m.after {
					m.status = "Already tidy."
				} else {
					m.mode, m.offset = "format", 0
				}
			}
		case "e", "enter":
			if has {
				return m, edit(full(m.posts[m.cursor].file))
			}
		case "x":
			if has {
				m.mode = "delete"
			}
		case "d":
			if has {
				old := m.posts[m.cursor].file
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
				m.selectFile(name)
			}
		}
	}
	return m, nil
}

// The theme is a manuscript: ink for what is live, pencil for drafts and
// amber lamplight for whatever needs your attention.
var (
	bold   = lipgloss.NewStyle().Bold(true)
	pencil = lipgloss.NewStyle().Foreground(lipgloss.Color("#8c8c8c"))
	note   = pencil.Italic(true)
	amber  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d9a860")).Bold(true)
)

const wordmark = `     _            __ _
  __| |_ __ __ _ / _| |_
 / _` + "`" + ` | '__/ _` + "`" + ` | |_| __|
| (_| | | | (_| |  _| |_
 \__,_|_|  \__,_|_|  \__|`

// entry is one line of the contents page: title, leader dots and date.
func (m model) entry(i, width int) string {
	p := m.posts[i]
	date := ""
	if t, err := time.Parse("2006-01-02", p.date); err == nil {
		date = t.Format("02 Jan 2006")
	}
	mark, ink := "   ", lipgloss.NewStyle()
	if p.draft {
		ink = note
	}
	if i == m.cursor {
		mark, ink = amber.Render(" ✎ "), amber
	}
	change := " "
	if p.changed {
		change = amber.Render("*")
	}
	title := lipgloss.NewStyle().MaxWidth(width - 20).Render(p.title)
	dots := max(2, width-lipgloss.Width(title)-len(date)-7)
	line := mark + ink.Render(title) + change + pencil.Render(strings.Repeat("·", dots)+" "+date)
	if i != m.cursor {
		return line
	}
	desc := p.desc
	if desc == "" {
		desc = "no description yet"
	}
	words := fmt.Sprintf("%d words", p.words)
	desc = lipgloss.NewStyle().MaxWidth(max(1, width-len(words)-8)).Render(desc)
	return line + "\n   " + amber.Render("│ ") + note.Render(desc) + pencil.Render("  "+words)
}

// contents lists drafts and published posts, scrolled to keep the cursor visible.
func (m model) contents(width, visible int) string {
	if len(m.posts) == 0 {
		return note.Render("   The page is blank. Press n to start writing.")
	}
	start := max(0, m.cursor-visible+1)
	end := min(len(m.posts), start+visible)

	var rows []string
	for i := start; i < end; i++ {
		if i == start || m.posts[i].draft != m.posts[i-1].draft {
			heading := "PUBLISHED"
			if m.posts[i].draft {
				heading = "ON THE DESK"
			}
			if i > start {
				rows = append(rows, "")
			}
			rows = append(rows, "   "+bold.Render(heading), "")
		}
		if i > start && m.posts[i].draft == m.posts[i-1].draft {
			rows = append(rows, "") // space between titles
		}
		rows = append(rows, m.entry(i, width))
	}
	if len(m.posts) > visible {
		rows = append(rows, "", pencil.Render(fmt.Sprintf("   ↑ %d more   ↓ %d more", start, len(m.posts)-end)))
	}
	return strings.Join(rows, "\n")
}

func keys(pairs ...string) string {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, amber.Render(pairs[i])+" "+pencil.Render(pairs[i+1]))
	}
	return strings.Join(out, pencil.Render("   "))
}

// rows is how many changed lines fit on the preview screen.
func (m model) rows() int {
	if m.h == 0 {
		return 20
	}
	return max(3, m.h-8)
}

// preview shows what formatting would change, before anything is saved.
func (m model) preview() tea.View {
	width := 68
	if m.w > 0 {
		width = max(24, min(width, m.w-4))
	}
	fit := lipgloss.NewStyle().MaxWidth(width)
	lines := []string{bold.Render("Proofread: " + m.posts[m.cursor].title), ""}
	end := min(len(m.diff), m.offset+m.rows())
	for _, line := range m.diff[m.offset:end] {
		style := pencil
		if strings.HasPrefix(line, "+") {
			style = amber
		}
		lines = append(lines, fit.Render(style.Render(line)))
	}
	lines = append(lines, "", note.Render(fmt.Sprintf("%d changed lines, %d below", len(m.diff), len(m.diff)-end)),
		keys("y", "save", "n", "cancel", "↑↓", "scroll"))
	page := lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
	if m.w > 0 && m.h > 0 {
		page = lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, page)
	}
	v := tea.NewView(page)
	v.AltScreen = true
	return v
}

func (m model) View() tea.View {
	if m.mode == "format" {
		return m.preview()
	}
	width := 68
	if m.w > 0 {
		width = max(24, min(width, m.w-4))
	}
	centre := lipgloss.NewStyle().Width(width).Align(lipgloss.Center)

	head := amber.Render("D  R  A  F  T")
	if m.h == 0 || m.h >= 28 {
		head = bold.Render(wordmark)
	}
	section := strings.NewReplacer("-", " ", "_", " ").Replace(filepath.Base(*dir))
	stroke := amber.Render(strings.Repeat("━", 26) + "╸✎")

	var foot string
	switch m.mode {
	case "new":
		foot = bold.Render("Title: ") + m.input + amber.Render("▏") + "\n\n" + keys("enter", "create", "esc", "cancel")
	case "delete":
		foot = bold.Render("Tear out “"+m.posts[m.cursor].title+"”?") + "\n\n" + keys("y", "delete", "n", "keep")
	case "publish":
		foot = bold.Render("Send your changes to print?") + "\n\n" + keys("y", "publish", "n", "cancel")
	default:
		toggle := "make live"
		if len(m.posts) > 0 && !m.posts[m.cursor].draft {
			toggle = "unpublish"
		}
		foot = keys("n", "new", "enter", "edit", "d", toggle, "f", "format", "p", "publish", "x", "delete", "q", "quit")
	}

	legend := " "
	if slices.ContainsFunc(m.posts, func(p post) bool { return p.changed }) {
		legend = amber.Render("*") + note.Render(" not pushed yet")
	}

	// Show as many titles as fit; each takes two rows.
	visible := len(m.posts)
	if m.h > 0 {
		visible = max(1, (m.h-lipgloss.Height(head)-18)/2)
	}

	page := strings.Join([]string{
		centre.Render(lipgloss.JoinVertical(lipgloss.Center, head, stroke, note.Render(section))),
		"", "",
		lipgloss.NewStyle().Width(width).Render(m.contents(width, visible)),
		"",
		centre.Render(legend),
		pencil.Render(strings.Repeat("─", width)),
		centre.Render(foot),
		centre.Render(note.Render(m.status)),
	}, "\n")
	if m.w > 0 && m.h > 0 {
		page = lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, page)
	}
	v := tea.NewView(page)
	v.AltScreen = true
	return v
}

// clean turns what someone types or pastes into a usable path.
func clean(path string) string {
	path = strings.Trim(strings.TrimSpace(path), `"'`)
	if rest, ok := strings.CutPrefix(path, "~"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			path = home + rest
		}
	}
	// Git Bash writes C:\ as /c/, which Windows programs don't understand.
	if runtime.GOOS == "windows" && len(path) > 2 && path[0] == '/' && path[2] == '/' {
		path = path[1:2] + ":" + path[2:]
	}
	return path
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// postsDir picks the folder under src/pages that holds the most Markdown.
func postsDir(site string) string {
	count := map[string]int{}
	filepath.WalkDir(filepath.Join(site, "src", "pages"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".md" {
			if rel, err := filepath.Rel(site, filepath.Dir(path)); err == nil {
				count[filepath.ToSlash(rel)]++
			}
		}
		return nil
	})
	best := ""
	for folder, n := range count {
		if n > count[best] || n == count[best] && folder < best {
			best = folder
		}
	}
	return best
}

// findRepo sets *repo from -repo, the saved setting, the current folder,
// or by asking, and saves it so later runs work from anywhere.
func findRepo() error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	file := filepath.Join(config, "draft", "repo")
	saved, _ := os.ReadFile(file)
	savedRepo, savedDir, _ := strings.Cut(strings.TrimSpace(string(saved)), "\n")

	path := clean(*repo)
	if path == "" {
		path = savedRepo
		if !isDir(path) {
			path = "."
			if !isDir(filepath.Join(path, "src", "pages")) {
				fmt.Print("Path to your site repo: ")
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				path = clean(line)
			}
		}
	}
	if path == "" || !isDir(path) {
		return fmt.Errorf("no folder at %q", path)
	}
	if path, err = filepath.Abs(path); err != nil {
		return err
	}
	if *dir == "" && path == savedRepo && isDir(filepath.Join(path, savedDir)) {
		*dir = savedDir
	}
	if *dir == "" {
		*dir = postsDir(path)
	}
	if *dir == "" || !isDir(filepath.Join(path, *dir)) {
		return fmt.Errorf("no posts found in %s; pass -dir, such as -dir src/pages/blog", path)
	}
	*repo = path
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(*repo+"\n"+*dir), 0o600)
}

func main() {
	flag.Parse()
	if err := findRepo(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	m := model{}
	m.load()
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}