package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var repo = regexp.MustCompile(`^[a-zA-Z0-9][\w.-]*/[\w-][\w.-]*$`)
var sha = regexp.MustCompile(`^[0-9a-f]{40}$`)
var validName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func names(s skills) []string { return slices.Sorted(maps.Keys(s)) }
func (s skills) check(c config) error {
	for n, x := range s {
		if !validName.MatchString(n) || !filepath.IsLocal(x.Path) || filepath.Clean(x.Path) != x.Path {
			return fmt.Errorf("invalid skill or path: %q %q", n, x.Path)
		}
		if repo.MatchString(x.Source) {
			if !sha.MatchString(x.Commit) {
				return fmt.Errorf("invalid commit: %s", n)
			}
		} else if x.Commit != "" || !(filepath.IsAbs(expand(x.Source)) || c.project != "" && strings.HasPrefix(x.Source, "./") && filepath.IsLocal(x.Source)) {
			return fmt.Errorf("invalid source: %s", x.Source)
		}
		if err := c.checkAgents(x.Agents); err != nil {
			return err
		}
	}
	return nil
}
func (x skill) dir() string {
	if x.Commit == "" {
		p := expand(x.Source)
		if strings.HasPrefix(x.Source, "./") {
			p, _ = filepath.Abs(p)
		}
		return filepath.Join(p, x.Path)
	}
	return filepath.Join(expand("~/.local/share/skm/repos"), x.Source, x.Commit, x.Path)
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	b, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w %s", args[0], err, b)
	}
	return strings.TrimSpace(string(b)), nil
}

func supportsSparseCheckout(version string) bool {
	var major, minor int
	n, _ := fmt.Sscanf(version, "git version %d.%d", &major, &minor)
	return n == 2 && (major > 2 || major == 2 && minor >= 35)
}

// Probe once across concurrent fetches, only after a cache miss.
var sparseCheckoutAvailable = sync.OnceValues(func() (bool, error) {
	version, err := git(".", "--version")
	return supportsSparseCheckout(version), err
})

// mergeCheckout adds missing paths without following symlinks in either tree.
// Both trees are from the same immutable commit.
func mergeCheckout(src, dst string) error {
	info, err := os.Lstat(dst)
	if os.IsNotExist(err) {
		return os.Rename(src, dst)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := mergeCheckout(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func remoteHead(source string) (string, error) {
	head, err := git(".", "ls-remote", "https://github.com/"+source+".git", "HEAD")
	if err != nil {
		return "", err
	}
	id, _, _ := strings.Cut(head, "\t")
	if !sha.MatchString(id) {
		return "", errors.New("invalid remote HEAD")
	}
	return id, nil
}

// Prefer the locked directory, then common layouts. An unknown layout
// needs discovery by front matter instead of guessing from folder names.
func preferredPaths(hints map[string]string, exists func(string) bool) map[string]string {
	selected := map[string]string{}
	for n, old := range hints {
		for _, p := range []string{old, "skills/" + n, "plugins/" + n, n} {
			if p != "" && exists(p) {
				selected[n] = p
				break
			}
		}
	}
	return selected
}

func fetch(source, ref string, paths []string, hints map[string]string) (skill, error) {
	x := skill{Source: source, Commit: ref, Path: "."}
	if !repo.MatchString(source) {
		return x, nil
	}
	remote := "https://github.com/" + source + ".git"
	if ref == "" {
		if _, err := os.Stat(filepath.Join(expand("~/.local/share/skm/repos"), source)); err == nil {
			ref, err = remoteHead(source)
			if err != nil {
				return x, err
			}
			x.Commit = ref
		}
	}
	if slices.Contains(paths, ".") {
		paths = nil
	}
	if ref != "" {
		if info, e := os.Stat(x.dir()); e == nil && info.IsDir() {
			if _, e := os.Stat(x.dir() + ".partial"); os.IsNotExist(e) {
				return x, nil
			} else if e != nil {
				return x, e
			}
			if len(hints) > 0 {
				for n := range cachedMatches(x, hints) {
					delete(hints, n)
				}
				if len(hints) == 0 {
					return x, nil
				}
			}
			if len(paths) > 0 {
				paths = slices.DeleteFunc(paths, func(p string) bool {
					_, e := os.Stat(filepath.Join(x.dir(), p, "SKILL.md"))
					return e == nil
				})
				if len(paths) == 0 {
					return x, nil
				}
			}
		}
	} else {
		ref = "HEAD"
	}
	parent := filepath.Join(expand("~/.local/share/skm/repos"), source)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return x, err
	}
	tmp, err := os.MkdirTemp(parent, ".fetch-")
	if err != nil {
		return x, err
	}
	defer os.RemoveAll(tmp)
	if _, err = git(tmp, "init", "-q"); err != nil {
		return x, err
	}
	sparse, err := sparseCheckoutAvailable()
	if err != nil {
		return x, err
	}
	args := []string{"fetch", "-q", "--depth=1", "--no-tags"}
	if !sparse {
		// Older Git defaults to protocol v0, which may reject a pinned
		// commit that is no longer a branch tip.
		args = append([]string{"-c", "protocol.version=2"}, args...)
		paths = nil
		hints = nil
	} else if len(paths) > 0 || len(hints) > 0 {
		// A named promisor remote lets Git batch the selected blobs during checkout.
		if _, err = git(tmp, "remote", "add", "origin", remote); err != nil {
			return x, err
		}
		args = append(args, "--filter=blob:none")
		remote = "origin"
	}
	if _, err = git(tmp, append(args, remote, ref)...); err != nil {
		return x, err
	}
	id, err := git(tmp, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return x, err
	}
	if !sha.MatchString(id) || x.Commit != "" && id != x.Commit {
		return x, errors.New("commit mismatch")
	}
	x.Commit = id
	var selected map[string]string
	if len(hints) > 0 {
		// ls-tree reads only tree objects, without downloading file contents.
		files, e := git(tmp, "ls-tree", "-rz", "--name-only", id)
		if e != nil {
			return x, e
		}
		dirs := map[string]bool{}
		for _, file := range strings.Split(files, "\x00") {
			if filepath.Base(file) == "SKILL.md" {
				dirs[filepath.Dir(file)] = true
			}
		}
		selected = preferredPaths(hints, func(p string) bool { return dirs[p] })
		if len(selected) == len(hints) {
			paths = slices.Collect(maps.Values(selected))
			if slices.Contains(paths, ".") {
				paths = nil
			}
		}
	}
	if len(paths) > 0 {
		args := []string{"sparse-checkout", "set", "--no-cone", "--"}
		for _, p := range paths {
			if strings.ContainsAny(p, "\r\n") {
				return x, fmt.Errorf("invalid sparse path: %q", p)
			}
			args = append(args, "/"+regexp.QuoteMeta(p)+"/")
		}
		if _, err = git(tmp, args...); err != nil {
			return x, err
		}
	}
	if _, err = git(tmp, "checkout", "-q", "--detach", id); err != nil {
		return x, err
	}
	if len(paths) > 0 && len(selected) > 0 {
		for n, p := range selected {
			actual, _, e := inspect(filepath.Join(tmp, p))
			if e != nil || actual != n {
				if _, err = git(tmp, "sparse-checkout", "disable"); err != nil {
					return x, err
				}
				paths = nil
				break
			}
		}
	}
	if err = os.RemoveAll(filepath.Join(tmp, ".git")); err != nil {
		return x, err
	}
	marker := x.dir() + ".partial"
	for _, p := range paths {
		if _, err = os.Stat(filepath.Join(tmp, p, "SKILL.md")); err != nil {
			return x, err
		}
	}
	// Keep the marker outside the checkout until a full tree is available.
	if err = os.WriteFile(marker, nil, 0600); err != nil {
		return x, err
	}
	if err = mergeCheckout(tmp, x.dir()); err != nil {
		return x, err
	}
	if len(paths) == 0 {
		err = os.Remove(marker)
	}
	return x, err
}

type revision struct{ source, ref string }

func parallel[T any](jobs map[revision]T, work func(revision) error) error {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 12)
	failures := make(chan error, len(jobs))
	for j := range jobs {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if err := work(j); err != nil {
				failures <- fmt.Errorf("%s: %w", j.source, err)
			}
		}()
	}
	wg.Wait()
	close(failures)
	var errs []error
	for e := range failures {
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}
func (s skills) restore() error {
	paths := map[revision][]string{}
	for _, x := range s {
		if x.Commit != "" {
			j := revision{x.Source, x.Commit}
			paths[j] = append(paths[j], x.Path)
		}
	}
	if err := parallel(paths, func(j revision) error {
		_, e := fetch(j.source, j.ref, paths[j], nil)
		return e
	}); err != nil {
		return err
	}
	for n, x := range s {
		if x.Commit != "" {
			root := x
			root.Path = "."
			resolved, err := filepath.EvalSymlinks(filepath.Join(x.dir(), "SKILL.md"))
			if err != nil {
				return err
			}
			base, err := filepath.EvalSymlinks(root.dir())
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(base, resolved)
			if err != nil || !filepath.IsLocal(rel) {
				return fmt.Errorf("outside repository: %s", n)
			}
		}
		actual, _, err := inspect(x.dir())
		if err != nil {
			return err
		}
		if actual != n {
			return fmt.Errorf("%s: expected %s, found %s", x.dir(), n, actual)
		}
	}
	return nil
}

func scan(root skill, only []string) (skills, error) {
	out := skills{}
	err := filepath.WalkDir(root.dir(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return fs.SkipDir
		}
		if d.Name() != "SKILL.md" || !d.Type().IsRegular() {
			return nil
		}
		dir := filepath.Dir(path)
		n, _, e := inspect(dir)
		if e != nil {
			if len(only) > 0 && !slices.Contains(only, filepath.Base(dir)) {
				return nil
			}
			return e
		}
		if len(only) > 0 && !slices.Contains(only, n) {
			return nil
		}
		if _, exists := out[n]; exists {
			return fmt.Errorf("duplicate skill: %s", n)
		}
		x := root
		x.Path, err = filepath.Rel(root.dir(), dir)
		out[n] = x
		return err
	})
	return out, err
}
func cachedMatches(root skill, hints map[string]string) skills {
	out := skills{}
	paths := preferredPaths(hints, func(p string) bool {
		_, err := os.Stat(filepath.Join(root.dir(), p, "SKILL.md"))
		return err == nil
	})
	for n, p := range paths {
		item := root
		item.Path = p
		if actual, _, err := inspect(item.dir()); err == nil && actual == n {
			out[n] = item
		}
	}
	return out
}

func (s skills) discover(j revision, cmd string, only []string) (skills, error) {
	source := j.source
	if !repo.MatchString(source) {
		return scan(skill{Source: source, Path: "."}, only)
	}
	hints := map[string]string{}
	for _, n := range only {
		if !validName.MatchString(n) {
			return nil, fmt.Errorf("invalid skill name: %q", n)
		}
		if cmd == "update" && s[n].Source != source {
			continue
		}
		if s[n].Source == source {
			hints[n] = s[n].Path
		} else {
			hints[n] = ""
		}
	}
	ref, err := j.commit()
	if err != nil {
		return nil, err
	}
	if cmd == "update" {
		head, e := remoteHead(source)
		if e != nil {
			return nil, e
		}
		ref = head
		unchanged := skills{}
		for n := range hints {
			if s[n].Commit == head {
				unchanged[n] = s[n]
			}
		}
		if len(unchanged) == len(hints) {
			return unchanged, nil
		}
	}
	root, e := fetch(source, ref, nil, maps.Clone(hints))
	if e != nil {
		return nil, e
	}
	if len(hints) > 0 {
		if matches := cachedMatches(root, hints); len(matches) == len(hints) {
			return matches, nil
		}
		only = slices.Collect(maps.Keys(hints))
	}
	return scan(root, only)
}

func (c config) resolve(cmd string, args []string, s skills) error {
	sources := map[revision]bool{}
	var only []string
	if cmd == "update" {
		if len(args) == 0 {
			args = names(s)
		}
		for _, n := range args {
			x, ok := s[n]
			if !ok {
				return fmt.Errorf("unknown skill: %s", n)
			}
			if x.Commit == "" {
				fmt.Printf("%s\tskipped (%s)\n", n, x.Source)
				continue
			}
			sources[revision{x.Source, ""}] = true
			only = append(only, n)
		}
	} else {
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "-s" || a == "--skill" {
				i++
				if i == len(args) {
					return errors.New(help)
				}
				only = append(only, args[i])
				continue
			}
			if strings.HasPrefix(a, "-") {
				return errors.New(help)
			}
			source, e := c.parseSource(a)
			if e != nil {
				return e
			}
			for prev := range sources {
				if prev.source == source.source && prev.ref != source.ref {
					return fmt.Errorf("multiple revisions for %s: add separately", source.source)
				}
			}
			sources[source] = true
		}
		if len(sources) == 0 {
			return errors.New(help)
		}
	}
	var mu sync.Mutex
	found := skills{}
	err := parallel(sources, func(j revision) error {
		items, e := s.discover(j, cmd, only)
		if e != nil {
			return e
		}
		if len(items) == 0 {
			return errors.New("no matching SKILL.md")
		}
		mu.Lock()
		defer mu.Unlock()
		for n, item := range items {
			old, exists := s[n]
			if cmd == "update" && old.Source != j.source {
				continue
			}
			if _, dup := found[n]; dup || exists && old.Source != item.Source {
				return fmt.Errorf("name conflict: %s", n)
			}
			item.Agents = c.Agents
			if cmd == "update" {
				item.Agents = old.Agents
			}
			found[n] = item
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, n := range only {
		if _, ok := found[n]; !ok {
			return fmt.Errorf("skill not found: %s", n)
		}
	}
	maps.Copy(s, found)
	return nil
}
