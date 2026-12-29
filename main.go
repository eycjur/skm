package main

import (
	"crypto/sha256"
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
  skm [-g|--global|--local] COMMAND   override the default scope
  skm add SOURCE... [-s NAME]...   owner/repo[@TAG|@SHA] or local directory
  skm remove|delete NAME...
  skm list
  skm update [--dry-run] [NAME...]
  skm self-update|upgrade           update the skm executable
  skm validate [--ai] [NAME|PATH...]
  skm install                       restore locked commits and agents
  skm sync                          also reconcile configured agents
Config: ~/.config/skm/config.json   Global lock: ~/.skm-lock.json (lockFile)`

type config struct {
	DefaultGlobal bool `json:"defaultGlobal"`
	project       string
	LockFile      string   `json:"lockFile"`
	Agents        []string `json:"agents"`
	AI            []string `json:"aiCommand"`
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
	var global, project, dry bool
	var positional []string
	for _, a := range argv {
		switch a {
		case "-g", "--global":
			global = true
		case "--local":
			project = true
		case "--dry-run":
			dry = true
		default:
			positional = append(positional, a)
		}
	}
	argv = positional
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" {
		fmt.Println(help)
		return nil
	}
	cmd, args := argv[0], argv[1:]
	if global && project {
		return errors.New("--global and --local cannot be combined")
	}
	if dry && cmd != "update" {
		return errors.New("--dry-run requires update")
	}
	if cmd == "self-update" || cmd == "upgrade" {
		if len(args) != 0 {
			return errors.New(help)
		}
		return selfUpdate()
	}
	if !filepath.IsAbs(os.Getenv("HOME")) {
		return errors.New("HOME must be absolute")
	}
	c := config{LockFile: "~/.skm-lock.json", Agents: []string{"agents", "claude", "codex"}}
	if err := read(expand("~/.config/skm/config.json"), &c); err != nil && !os.IsNotExist(err) {
		return err
	}
	data := expand("~/.local/share/skm")
	state := filepath.Join(data, "links.json")
	if global || (c.DefaultGlobal && !project) {
		c.LockFile = expand(c.LockFile)
	} else {
		cwd, e := os.Getwd()
		if e != nil {
			return e
		}
		c.project, e = filepath.EvalSymlinks(cwd)
		if e != nil {
			return e
		}
		projectLock := filepath.Join(c.project, ".skm-lock.json")
		if projectLock == expand(c.LockFile) || c.project == os.Getenv("HOME") {
			return errors.New("project overlaps global scope: use -g or change directory")
		}
		if info, err := os.Lstat(projectLock); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return errors.New("project lockfile cannot be a symlink")
		}
		c.LockFile = projectLock
		state = filepath.Join(data, "projects", fmt.Sprintf("%x.json", sha256.Sum256([]byte(c.project))))
	}
	if !filepath.IsAbs(c.LockFile) {
		return errors.New("lockFile must start with ~/ or /")
	}
	if err := c.checkAgents(c.Agents); err != nil {
		return err
	}
	if !dry && cmd != "list" && cmd != "validate" {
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
	}
	l := lock{}
	err := read(c.LockFile, &l)
	if os.IsNotExist(err) && (cmd == "add" || cmd == "validate" || cmd == "list") {
		l = lock{1, skills{}}
	} else if err != nil {
		return err
	}
	if l.Version != 1 || l.Skills == nil {
		return errors.New("invalid .skm-lock.json")
	}
	s := l.Skills
	if err = s.check(c); err != nil {
		return err
	}

	switch cmd {
	case "list":
		if len(args) != 0 {
			return errors.New(help)
		}
		reports := assess(s)
		for _, n := range names(s) {
			x := s[n]
			fmt.Printf("%s\t%s\t%s\t%s\t%s\n", n, x.Source, x.Commit, strings.Join(x.Agents, ","), reports[n])
		}
		return nil
	case "validate":
		return c.validate(args, s)
	case "add", "update":
		if dry {
			return s.preview(args)
		}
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
	if err = s.check(c); err != nil {
		return err
	}
	pending := skills{}
	for n, x := range s {
		if x.Commit != "" && c.needsInstall(n, x) {
			pending[n] = x
		}
	}
	restored := make(chan error, 1)
	go func() { restored <- s.restore() }()
	reports := assess(pending)
	for _, n := range names(pending) {
		fmt.Fprintf(os.Stderr, "%s\t%s\n", n, reports[n])
	}
	if err = <-restored; err != nil {
		return err
	}
	if len(s) == 0 && (cmd == "install" || cmd == "sync") {
		for _, a := range c.Agents {
			if err = os.MkdirAll(c.agentDir(a), 0755); err != nil {
				return err
			}
		}
	}
	if err = s.link(c, state); err != nil {
		return err
	}
	if cmd == "install" {
		return nil
	}
	return write(c.LockFile, l)
}
