package main

// Choosing which site draft works on: a folder, or a Git URL it downloads.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func isURL(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "git@")
}

func settings() (string, error) {
	config, err := os.UserConfigDir()
	return filepath.Join(config, "draft"), err
}

// download clones the site into draft's settings folder, or updates that copy.
func download(url string) (string, error) {
	base, err := settings()
	if err != nil {
		return "", err
	}
	_, name, found := strings.Cut(url, "://")
	if !found {
		name = strings.TrimPrefix(url, "git@")
	}
	name = strings.TrimSuffix(strings.TrimRight(name, "/"), ".git")
	name = strings.Trim(unsafeChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	path := filepath.Join(base, "sites", name)

	args := []string{"clone", "--", url, path}
	if isDir(filepath.Join(path, ".git")) {
		args = []string{"-C", path, "pull", "--ff-only"}
	}
	c := exec.Command("git", args...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := c.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git %s", strings.TrimSpace(string(out)))
	}
	return path, nil
}

// openSite turns a folder or URL into a site and its posts folder, and saves
// both so later runs work from anywhere. An empty folder means "find it".
func openSite(input, folder string) (string, string, error) {
	path := strings.TrimSpace(input)
	var err error
	if isURL(path) {
		path, err = download(path)
	} else if path = clean(path); path != "" {
		path, err = filepath.Abs(path)
	}
	if err != nil {
		return "", "", err
	}
	if path == "" || !isDir(path) {
		return "", "", fmt.Errorf("no folder at %q", input)
	}
	if folder == "" {
		folder = postsDir(path)
	}
	if folder == "" || !isDir(filepath.Join(path, folder)) {
		return "", "", fmt.Errorf("no posts found in %s", path)
	}
	base, err := settings()
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", "", err
	}
	return path, folder, os.WriteFile(filepath.Join(base, "repo"), []byte(path+"\n"+folder), 0o600)
}

// findRepo picks the site at startup: -repo, the saved one, the current
// folder, or whatever the person types when asked.
func findRepo() error {
	base, err := settings()
	if err != nil {
		return err
	}
	saved, _ := os.ReadFile(filepath.Join(base, "repo"))
	savedRepo, savedDir, _ := strings.Cut(strings.TrimSpace(string(saved)), "\n")

	input, folder := *repo, *dir
	if input == "" {
		switch {
		case isDir(savedRepo):
			input = savedRepo
		case isDir(filepath.Join("src", "pages")):
			input = "."
		default:
			fmt.Print("Your site (folder or Git URL): ")
			input = ask()
		}
	}
	if folder == "" && input == savedRepo && isDir(filepath.Join(input, savedDir)) {
		folder = savedDir
	}
	*repo, *dir, err = openSite(input, folder)
	return err
}