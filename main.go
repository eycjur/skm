package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const help = `skm — agent skill manager
  skm add SOURCE... [-s NAME]...   GitHub owner/repo or local directory
  skm remove|delete NAME...
  skm list
  skm find QUERY
  skm update [NAME...]
  skm validate [--ai] [NAME|PATH...]
  skm install                       restore locked commits and agents
  skm sync                          also reconcile configured agents
  skm import OLD_LOCK [LOCAL_ROOT]  convert npx skills lock only
Config: ~/.config/skm/config.json   Lock: ~/.skm-lock.json (lockFile)`

type config struct {
	LockFile string   `json:"lockFile"`
	Agents   []string `json:"agents"`
	AI       []string `json:"aiCommand"`
}
type skill struct {
	Source string   `json:"source"`
	Commit string   `json:"commit,omitempty"`
	Path   string   `json:"path"`
	Agents []string `json:"agents"`
}
type skills map[string]skill
type lock struct {
	Version int    `json:"version"`
	Skills  skills `json:"skills"`
}

func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(os.Getenv("HOME"), p[1:])
	}
	return filepath.Clean(p)
}
func local(p string) (string, error) {
	abs, err := filepath.Abs(expand(p))
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(os.Getenv("HOME"), abs); err == nil && filepath.IsLocal(rel) {
		return filepath.Join("~", rel), nil
	}
	return abs, nil
}
func read(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if _, ok := v.(*config); ok {
		if err = stripComments(b); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if err = json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
func write(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if old, e := os.ReadFile(path); e == nil && string(old) == string(b) {
		return nil
	}
	if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSymlink != 0 {
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".skm-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "skm:", err)
		os.Exit(1)
	}
}
func run(argv []string) error {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" {
		fmt.Println(help)
		return nil
	}
	cmd, args := argv[0], argv[1:]
	if cmd == "find" {
		return find(strings.Join(args, " "))
	}
	if !filepath.IsAbs(os.Getenv("HOME")) {
		return errors.New("HOME must be absolute")
	}
	c := config{LockFile: "~/.skm-lock.json", Agents: []string{"agents", "claude", "codex"}}
	if err := read(expand("~/.config/skm/config.json"), &c); err != nil && !os.IsNotExist(err) {
		return err
	}
	c.LockFile = expand(c.LockFile)
	if !filepath.IsAbs(c.LockFile) {
		return errors.New("lockFile must start with ~/ or /")
	}
	if err := checkAgents(c.Agents); err != nil {
		return err
	}
	data := expand("~/.local/share/skm")
	if err := os.MkdirAll(data, 0755); err != nil {
		return err
	}
	guard, err := os.OpenFile(filepath.Join(data, "mutex"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err = syscall.Flock(int(guard.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	l := lock{}
	err = read(c.LockFile, &l)
	if os.IsNotExist(err) && (cmd == "add" || cmd == "import" || cmd == "validate" || cmd == "list") {
		l = lock{1, skills{}}
	} else if err != nil {
		return err
	} else if cmd == "import" {
		return fmt.Errorf("%s already exists", c.LockFile)
	}
	if l.Version != 1 || l.Skills == nil {
		return errors.New("invalid .skm-lock.json")
	}
	s := l.Skills
	if err = s.check(); err != nil {
		return err
	}
	switch cmd {
	case "list":
		if len(args) != 0 {
			return errors.New(help)
		}
		for _, n := range names(s) {
			x := s[n]
			fmt.Printf("%s\t%s\t%s\t%s\n", n, x.Source, x.Commit, strings.Join(x.Agents, ","))
		}
		return nil
	case "import":
		if err = c.convert(args, s); err != nil {
			return err
		}
		if err = s.check(); err != nil {
			return err
		}
		return write(c.LockFile, l)
	case "validate":
		return c.validate(args, s)
	case "add", "update":
		if err = c.resolve(cmd, args, s); err != nil {
			return err
		}
	case "delete", "remove":
		if len(args) == 0 {
			return errors.New(help)
		}
		for _, n := range args {
			if _, ok := s[n]; !ok {
				return fmt.Errorf("unknown skill: %s", n)
			}
			delete(s, n)
		}
	case "install", "sync":
		if len(args) > 0 {
			return errors.New(help)
		}
		if cmd == "sync" {
			for n, x := range s {
				x.Agents = slices.Clone(c.Agents)
				s[n] = x
			}
		}
	default:
		return errors.New(help)
	}
	if err = s.check(); err != nil {
		return err
	}
	if err = s.restore(); err != nil {
		return err
	}
	if len(s) == 0 && (cmd == "install" || cmd == "sync") {
		for _, a := range c.Agents {
			if err = os.MkdirAll(agentDir(a), 0755); err != nil {
				return err
			}
		}
	}
	if err = s.link(filepath.Join(data, "links.json")); err != nil {
		return err
	}
	if cmd == "install" {
		return nil
	}
	return write(c.LockFile, l)
}
