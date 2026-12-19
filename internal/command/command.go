// Package command reads the user's own key bar commands from ~/.gitter.yaml
// and runs them in a repository.
package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"
)

// FileName is the configuration file in the home folder.
const FileName = ".gitter.yaml"

// Command is one entry of the key bar the user added.
type Command struct {
	Name string `yaml:"name"` // the key bar label
	Run  string `yaml:"run"`  // a shell command line, run in the selected repository
	Key  string `yaml:"key"`  // shift+f9, f11, ctrl+t…
	// Confirm makes the first press only ask; a second press of the same
	// key runs it. For commands that push, tag or deploy.
	Confirm bool `yaml:"confirm"`
}

// Config is the content of ~/.gitter.yaml.
type Config struct {
	Commands []Command `yaml:"commands"`
}

// Path returns ~/.gitter.yaml.
func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, FileName), nil
}

// Load reads and checks the configuration at path; a missing file is an
// empty configuration. reserved lists the keys gitter itself uses.
func Load(path string, reserved []string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) { // io.EOF: an empty file
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	taken := make(map[string]string)
	for _, k := range reserved {
		taken[k] = "gitter"
	}
	for i := range c.Commands {
		cmd := &c.Commands[i]
		cmd.Name = strings.TrimSpace(cmd.Name)
		cmd.Key = strings.ToLower(strings.TrimSpace(cmd.Key))
		switch {
		case cmd.Name == "":
			return Config{}, fmt.Errorf("%s: command %d has no name", path, i+1)
		case strings.TrimSpace(cmd.Run) == "":
			return Config{}, fmt.Errorf("%s: %s has no run", path, cmd.Name)
		case cmd.Key == "":
			return Config{}, fmt.Errorf("%s: %s has no key", path, cmd.Name)
		}
		for _, k := range cmd.Keys() {
			if owner, ok := taken[k]; ok {
				return Config{}, fmt.Errorf("%s: %s: key %s is taken by %s", path, cmd.Name, cmd.Key, owner)
			}
			taken[k] = cmd.Name
		}
	}
	return c, nil
}

var shiftF = regexp.MustCompile(`^shift\+f(\d+)$`)

// Keys returns the key names that run the command: the configured one and,
// for Shift+F5…F12, the legacy F13…F20 that Terminal.app sends instead
// (Shift+F6 arrives as F14).
func (c Command) Keys() []string {
	keys := []string{c.Key}
	if m := shiftF.FindStringSubmatch(c.Key); m != nil {
		if n, _ := strconv.Atoi(m[1]); n >= 5 && n <= 12 {
			keys = append(keys, "f"+strconv.Itoa(n+8))
		}
	}
	return keys
}

// Label is the key as the key bar shows it: "⇧F9", "⌃T".
func (c Command) Label() string {
	parts := strings.Split(c.Key, "+")
	var b strings.Builder
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "shift":
			b.WriteString("⇧")
		case "ctrl":
			b.WriteString("⌃")
		case "alt":
			b.WriteString("⌥")
		default:
			b.WriteString(p + "+")
		}
	}
	b.WriteString(strings.ToUpper(parts[len(parts)-1]))
	return b.String()
}

// Shell runs commands with /bin/sh in a repository.
type Shell struct{}

// Run runs line with `sh -c` in dir and returns its output without colours.
// It gets no terminal: stdin is empty and there is no controlling tty, so a
// command that would ask something fails instead of waiting.
func (Shell) Run(ctx context.Context, dir, line string) (string, error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "NO_COLOR=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(ansi.Strip(string(out)))
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return text, err
}
