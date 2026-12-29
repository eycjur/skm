package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSharedReviewContext(t *testing.T) {
	skill := reviewFile{Path: "SKILL.md", Text: doc("sample")}
	files := []reviewFile{skill, {Path: "notes.md", Text: strings.Repeat("x", batchBytes-10)}, {Path: "scripts/lint.py", Text: "print('test')"}}
	if len(splitReview(files[:2])) != 1 {
		t.Fatal("unnecessary split")
	}
	batches := splitReview(files)
	if len(batches) != 2 {
		t.Fatal(len(batches))
	}
	for i, b := range batches {
		if b.Number != i+1 || b.Skill != skill.Text || !slices.Equal(b.Paths, []string{"SKILL.md", "notes.md", "scripts/lint.py"}) || len(b.Files) != 1 || b.Files[0] != files[i+1] {
			t.Fatal("lost shared context or assigned content", i)
		}
	}
}

func TestReviewReport(t *testing.T) {
	var out strings.Builder
	a := &reviewBatch{verdict: "WARN", report: "WARN|cleanup|a.md|check scope"}
	b := &reviewBatch{verdict: "WARN", report: "WARN|cleanup|b.md|same risk"}
	must(t, reportSkill(&out, "demo", nil, []*reviewBatch{a, b}))
	if out.String() != "WARN demo\n  WARN check scope (a.md, b.md)\n" {
		t.Fatal(out.String())
	}
	out.Reset()
	c := &reviewBatch{verdict: "FAIL", report: "FAIL|cleanup|c.py|deletes originals"}
	if reportSkill(&out, "demo", nil, []*reviewBatch{a, b, c}) == nil || out.String() != "FAIL demo\n  FAIL deletes originals (a.md, b.md, c.py)\n" {
		t.Fatal(out.String())
	}
	out.Reset()
	must(t, reportSkill(&out, "demo", nil, []*reviewBatch{{verdict: "PASS", report: "unnecessary details"}}))
	if out.String() != "PASS demo\n" {
		t.Fatal(out.String())
	}
}

func TestWarnDoesNotFail(t *testing.T) {
	setup(t)
	put(t, "~/one/SKILL.md", doc("one"))
	put(t, "~/.config/skm/config.json", `{"aiCommand":["sh","-c","cat >/dev/null; echo WARN; echo 'WARN|cleanup|SKILL.md|review scope'"]}`)
	execute(t, "validate", "--ai", "~/one")
}
