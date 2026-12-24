package main

// Rule-based Markdown formatting. It changes layout and symbols, not wording,
// and leaves front matter and fenced code alone.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	bullet   = regexp.MustCompile(`^(\s*)[•◦▪‣●–]\s*`)
	numbered = regexp.MustCompile(`^(\s*\d{1,3})\)\s+`)
	hashes   = regexp.MustCompile(`^(#{2,6})([^#\s])`)
	listItem = regexp.MustCompile(`^\s*([-*+]|\d{1,3}\.)\s`)
	command  = regexp.MustCompile(`^(\$ .+|git (add|clone|commit|push|pull|init|status|checkout)\b.*|go (run|build|install|mod|test|get)\b.*|npm (install|run|i|ci)\b.*|docker (run|build|compose|pull)\b.*)$`)
)

// isHeading reports whether a line standing alone reads like a section title.
func isHeading(line string) bool {
	first, _ := utf8.DecodeRuneInString(line)
	last, _ := utf8.DecodeLastRuneInString(line)
	words := len(strings.Fields(line))
	return unicode.IsUpper(first) && words <= 8 && utf8.RuneCountInString(line) <= 60 &&
		(unicode.IsLetter(last) || unicode.IsDigit(last) || last == '?' && words > 1) &&
		!strings.ContainsAny(line, "|<>[]`") && !strings.Contains(line, "://") && !command.MatchString(line)
}

// split separates the front matter from the body.
func split(text string) (string, string) {
	if strings.HasPrefix(text, "---\n") {
		if i := strings.Index(text[4:], "\n---\n"); i >= 0 {
			return text[:i+9], text[i+9:]
		}
	}
	return "", text
}

// format returns the post with tidier Markdown.
func format(text string) string {
	front, body := split(strings.ReplaceAll(text, "\r\n", "\n"))
	lines := strings.Split(strings.Trim(body, "\n"), "\n")

	var out []string
	blank := func() {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
	}
	empty := func(i int) bool { return i < 0 || i >= len(lines) || strings.TrimSpace(lines[i]) == "" }
	indented := func(s string) bool { return strings.HasPrefix(s, "    ") || strings.HasPrefix(s, "\t") }
	inList := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Copy fenced code exactly as written.
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence := trimmed[:3]
			out = append(out, line)
			for i++; i < len(lines); i++ {
				out = append(out, lines[i])
				if strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
					break
				}
			}
			continue
		}
		if trimmed == "" {
			blank()
			continue
		}

		// An unindented line after a blank one ends the list.
		if empty(i-1) && line == strings.TrimLeft(line, " \t") && !listItem.MatchString(bullet.ReplaceAllString(line, "- ")) {
			inList = false
		}

		// An indented block, or a block made only of commands, becomes fenced code.
		if empty(i-1) && !inList {
			end, language := i, ""
			if indented(line) && !listItem.MatchString(bullet.ReplaceAllString(line, "- ")) {
				for end < len(lines) && indented(lines[end]) {
					end++
				}
			} else {
				for end < len(lines) && command.MatchString(strings.TrimSpace(lines[end])) {
					end++
				}
				if !empty(end) {
					end = i
				}
				language = "bash"
			}
			if end > i {
				out = append(out, "```"+language)
				for _, code := range lines[i:end] {
					if language == "bash" {
						code = strings.TrimPrefix(strings.TrimSpace(code), "$ ")
					} else if rest, ok := strings.CutPrefix(code, "\t"); ok {
						code = rest
					} else {
						code = strings.TrimPrefix(code, "    ")
					}
					out = append(out, code)
				}
				out = append(out, "```")
				blank()
				i = end - 1
				continue
			}
		}

		hardBreak := strings.HasSuffix(line, "  ")
		line = strings.TrimRight(line, " \t")
		line = bullet.ReplaceAllString(line, "${1}- ")
		line = numbered.ReplaceAllString(line, "${1}. ")
		line = hashes.ReplaceAllString(line, "$1 $2")

		isItem := listItem.MatchString(line)
		if isItem && !inList {
			blank()
		}
		if isItem {
			inList = true
		} else if line == strings.TrimLeft(line, " \t") {
			inList = false
		}

		if !inList && empty(i-1) && empty(i+1) && i+1 < len(lines) && isHeading(line) {
			line = "## " + line
		}
		if strings.HasPrefix(line, "#") {
			blank()
			out = append(out, line)
			blank()
			continue
		}
		if hardBreak {
			line += "  "
		}
		out = append(out, line)
	}
	return front + "\n" + strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

// changes lists the lines that differ: "- " is removed and "+ " is added.
func changes(before, after string) []string {
	a := strings.Split(strings.ReplaceAll(before, "\r\n", "\n"), "\n")
	b := strings.Split(after, "\n")
	// same[i][j] is the longest common run of lines from a[i:] and b[j:].
	same := make([][]int, len(a)+1)
	for i := range same {
		same[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				same[i][j] = same[i+1][j+1] + 1
			} else {
				same[i][j] = max(same[i+1][j], same[i][j+1])
			}
		}
	}
	var out []string
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && same[i+1][j] >= same[i][j+1]:
			out = append(out, "- "+a[i])
			i++
		default:
			out = append(out, "+ "+b[j])
			j++
		}
	}
	return out
}