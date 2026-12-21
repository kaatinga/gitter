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
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"
)

// FileName is the configuration file in the home folder.
const FileName = ".gitter.yaml"

// Command is one entry of the key bar the user added.
type Command struct {
	Name string `yaml:"name"` // the key bar label
	Run  string `yaml:"run"`  // a shell command line, run in the selected repository
	// Key is shift+f9, f11, ctrl+t…, or a list of keys that all run the
	// command; the key bar shows the first.
	Key KeyList `yaml:"key"`
	// Confirm makes the first press only ask; a second press of the same
	// key runs it. For commands that push, tag or deploy.
	Confirm bool `yaml:"confirm"`
	// NeedsChanges keeps the command off while the selected repository has
	// no uncommitted changes, as for a commit.
	NeedsChanges bool `yaml:"needs_changes"`
	// Timeout stops the command after this long, such as 30m;
	// DefaultTimeout when empty.
	Timeout time.Duration `yaml:"timeout"`
}

// DefaultTimeout bounds a command without a timeout of its own: the commit
// tool asks an AI model for the message and may push over the network.
const DefaultTimeout = 3 * time.Minute

// KeyList is one key or several; in YAML a string or a list of strings.
type KeyList []string

// UnmarshalYAML accepts `key: f9` as well as `key: [shift+f7, f7]`.
func (k *KeyList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*k = KeyList{n.Value}
		return nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return err
	}
	*k = list
	return nil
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
		for j, k := range cmd.Key {
			cmd.Key[j] = strings.ToLower(strings.TrimSpace(k))
		}
		switch {
		case cmd.Name == "":
			return Config{}, fmt.Errorf("%s: command %d has no name", path, i+1)
		case strings.TrimSpace(cmd.Run) == "":
			return Config{}, fmt.Errorf("%s: %s has no run", path, cmd.Name)
		case len(cmd.Key) == 0 || slices.Contains(cmd.Key, ""):
			return Config{}, fmt.Errorf("%s: %s has no key", path, cmd.Name)
		case cmd.Timeout < 0:
			return Config{}, fmt.Errorf("%s: %s: negative timeout", path, cmd.Name)
		case cmd.Timeout == 0:
			cmd.Timeout = DefaultTimeout
		}
		for _, k := range cmd.Keys() {
			if owner, ok := taken[k]; ok {
				return Config{}, fmt.Errorf("%s: %s: key %s is taken by %s", path, cmd.Name, k, owner)
			}
			taken[k] = cmd.Name
		}
	}
	return c, nil
}

var shiftF = regexp.MustCompile(`^shift\+f(\d+)$`)

// Keys returns the key names that run the command: the configured ones and,
// for Shift+F5…F12, the legacy F13…F20 that Terminal.app sends instead
// (Shift+F6 arrives as F14).
func (c Command) Keys() []string {
	var keys []string
	for _, k := range c.Key {
		keys = append(keys, k)
		if m := shiftF.FindStringSubmatch(k); m != nil {
			if n, _ := strconv.Atoi(m[1]); n >= 5 && n <= 12 {
				keys = append(keys, "f"+strconv.Itoa(n+8))
			}
		}
	}
	return keys
}

// Label is the first key as the key bar shows it: "⇧F9", "⌃T".
func (c Command) Label() string {
	if len(c.Key) == 0 {
		return ""
	}
	parts := strings.Split(c.Key[0], "+")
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

// Summary picks the line of a command's output worth showing: the commit
// message after "Added commit:" (printed by the commit tool), else the last
// non-empty line.
func Summary(out string) string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if strings.Contains(l, "Added commit:") {
			for _, next := range lines[i+1:] {
				if s := strings.TrimSpace(next); s != "" {
					return s
				}
			}
		}
	}
	for _, l := range slices.Backward(lines) {
		if s := strings.TrimSpace(l); s != "" {
			return s
		}
	}
	return ""
}
