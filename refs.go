package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

func (c config) parseSource(arg string) (revision, error) {
	const prefix = "https://github.com/"
	raw := strings.TrimPrefix(arg, prefix)
	source, ref, pinned := strings.Cut(raw, "@")
	source = strings.TrimSuffix(source, ".git")
	if repo.MatchString(source) {
		if pinned && ref == "" {
			return revision{}, errors.New("empty tag or SHA")
		}
		return revision{source, ref}, nil
	}
	if strings.HasPrefix(arg, prefix) {
		return revision{}, errors.New("expected GitHub owner/repo[@TAG|@SHA]")
	}
	p, err := local(arg)
	if err == nil && c.project != "" {
		rel, e := filepath.Rel(c.project, expand(p))
		if e == nil && filepath.IsLocal(rel) {
			p = "./" + rel
		}
	}
	return revision{p, ""}, err
}

func (j revision) commit() (string, error) {
	if j.ref == "" {
		return "", nil
	}
	if sha.MatchString(strings.ToLower(j.ref)) {
		return strings.ToLower(j.ref), nil
	}
	tag := "refs/tags/" + j.ref
	if _, e := git(".", "check-ref-format", tag); e != nil {
		return "", fmt.Errorf("invalid tag: %q", j.ref)
	}
	out, e := git(".", "ls-remote", "--tags", "https://github.com/"+j.source+".git", tag, tag+"^{}")
	if e != nil {
		return "", e
	}
	var id string
	for _, line := range strings.Split(out, "\n") {
		hash, name, _ := strings.Cut(line, "\t")
		if !sha.MatchString(hash) {
			continue
		}
		if name == tag+"^{}" {
			return hash, nil
		}
		if name == tag {
			id = hash
		}
	}
	if id == "" {
		return "", fmt.Errorf("tag not found: %s", j.ref)
	}
	return id, nil
}

func (s skills) preview(args []string) error {
	if len(args) == 0 {
		args = names(s)
	}
	heads := map[revision]*string{}
	for _, n := range args {
		x, ok := s[n]
		if !ok {
			return fmt.Errorf("unknown skill: %s", n)
		}
		if x.Commit != "" {
			heads[revision{x.Source, ""}] = new(string)
		}
	}
	err := parallel(heads, func(j revision) error {
		h, e := remoteHead(j.source)
		*heads[j] = h
		return e
	})
	if err != nil {
		return err
	}
	planned := skills{}
	for _, n := range args {
		x := s[n]
		if head := heads[revision{x.Source, ""}]; head != nil {
			x.Commit = *head
		}
		planned[n] = x
	}
	reports := assess(planned)
	for _, n := range args {
		x := s[n]
		status := "up to date"
		switch {
		case x.Commit == "":
			status = "local"
		case planned[n].Commit != x.Commit:
			status = x.Commit + " -> " + planned[n].Commit
		}
		fmt.Printf("%s\t%s\t%s\n", n, status, reports[n])
	}
	return nil
}
