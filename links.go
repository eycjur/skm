package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (c config) agentDir(a string) string {
	switch a {
	case "agents", "claude", "codex", "cursor", "grok":
		if c.project != "" {
			return filepath.Join(c.project, "."+a, "skills")
		}
		return expand("~/." + a + "/skills")
	}
	if c.project != "" {
		return ""
	}
	if strings.HasPrefix(a, "~/") || filepath.IsAbs(a) {
		return expand(a)
	}
	return ""
}
func (c config) checkAgents(list []string) error {
	if len(list) == 0 {
		return errors.New("agents cannot be empty")
	}
	dirs := map[string]bool{}
	for _, a := range list {
		d := c.agentDir(a)
		if d == "" || dirs[d] {
			return fmt.Errorf("unknown or duplicate agent: %s", a)
		}
		if c.project != "" {
			for _, p := range []string{filepath.Dir(d), d} {
				if info, e := os.Lstat(p); e == nil && info.Mode()&os.ModeSymlink != 0 {
					return fmt.Errorf("project agent directory is a link: %s", p)
				}
			}
		}
		dirs[d] = true
	}
	return nil
}
func (c config) needsInstall(n string, x skill) bool {
	if _, err := os.Stat(filepath.Join(x.dir(), "SKILL.md")); err != nil {
		return true
	}
	for _, a := range x.Agents {
		if target, _ := os.Readlink(filepath.Join(c.agentDir(a), n)); target != x.dir() {
			return true
		}
	}
	return false
}

func (s skills) link(c config, state string) error {
	old := map[string]string{}
	if err := read(state, &old); err != nil && !os.IsNotExist(err) {
		return err
	}
	want := map[string]string{}
	for n, x := range s {
		for _, a := range x.Agents {
			want[filepath.Join(c.agentDir(a), n)] = x.dir()
		}
	}
	changes := map[string]string{}
	for dest, target := range want {
		cur, err := os.Readlink(dest)
		if os.IsNotExist(err) {
			changes[dest] = target
			continue
		}
		if err != nil || (cur != old[dest] && cur != target) {
			return fmt.Errorf("unmanaged path: %s", dest)
		}
		if cur != target {
			changes[dest] = target
		}
	}
	for dest, target := range changes {
		dir := filepath.Dir(dest)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		if _, err := os.Lstat(dest); os.IsNotExist(err) {
			if err = os.Symlink(target, dest); err != nil {
				return err
			}
		} else {
			tmp, err := os.MkdirTemp(dir, ".skm-")
			if err != nil {
				return err
			}
			p := filepath.Join(tmp, "link")
			if err = os.Symlink(target, p); err == nil {
				err = os.Rename(p, dest)
			}
			os.RemoveAll(tmp)
			if err != nil {
				return err
			}
		}
		fmt.Println("+", dest)
	}
	for dest, target := range old {
		if _, ok := want[dest]; ok {
			continue
		}
		if cur, err := os.Readlink(dest); err == nil && cur == target {
			if err = os.Remove(dest); err != nil {
				return err
			}
			fmt.Println("-", dest)
		}
	}
	return write(state, want)
}
