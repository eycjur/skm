package main

import (
	"errors"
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
	c := &reviewBatch{verdict: "CRITICAL", report: "WARN|extra|f.md|secondary\nCRITICAL|cleanup|c.py|deletes originals"}
	reports := []skillReport{
		summarizeSkill("safe", []*reviewBatch{{verdict: "PASS", report: "unnecessary details"}}),
		summarizeSkill("demo", []*reviewBatch{a, b}),
		summarizeSkill("bad", []*reviewBatch{a, b, c}),
		summarizeSkill("broken", []*reviewBatch{{err: errors.New("offline")}}),
	}
	if printReports(&out, reports, false) == nil {
		t.Fatal("expected failure")
	}
	want := `4 skills  CRITICAL 1  WARN 1  INFO 0  PASS 1  ERROR 1
CRITICAL bad (1)
  deletes originals (c.py, a.md +1)
ERROR broken (1)
  [1/1] offline
WARN demo (1)
  check scope (a.md, b.md)
WARN bad (1)
  secondary (f.md)
`
	if out.String() != want {
		t.Fatal(out.String())
	}
}

func TestFindingOnlyResponse(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"INFO|cost|guide.md|minor fee", "INFO"},
		{"INFO|cost|guide.md|minor fee\nWARN|loss|a.md|lost files", "WARN"},
		{"WARN|package:secrets|check.md|review files", "WARN"},
		{"WARN|a|a.md|review\nCRITICAL|b|b.md|stop", "CRITICAL"},
		{"WARN|a||no path", ""},
		{"WARN|a|a.md|review\ninvalid", ""},
	} {
		b := &reviewBatch{}
		b.run([]string{"sh", "-c", `cat >/dev/null; echo "$1"`, "sh", tc.body})
		if tc.want == "" {
			if b.err == nil {
				t.Fatal(tc.body)
			}
			continue
		}
		if b.err != nil || b.verdict != tc.want || b.report != tc.body {
			t.Fatal(tc, b)
		}
	}
}

func TestWarnDoesNotFail(t *testing.T) {
	setup(t)
	put(t, "~/one/SKILL.md", doc("one"))
	put(t, "~/.config/skm/config.json", `{"aiCommand":["sh","-c","cat >/dev/null; echo WARN; echo 'WARN|cleanup|SKILL.md|review scope'"]}`)
	execute(t, "validate", "--ai", "~/one")
}

func TestSeparateFindingCounts(t *testing.T) {
	var out strings.Builder
	r := summarizeSkill("treg", []*reviewBatch{{verdict: "CRITICAL", report: "CRITICAL|a|SKILL.md|one\nWARN|b|SKILL.md|two\nWARN|c|SKILL.md|three\nWARN|d|SKILL.md|four\nWARN|e|SKILL.md|five"}})
	if printReports(&out, []skillReport{r}, false) == nil {
		t.Fatal("expected failure")
	}
	if !strings.Contains(out.String(), "CRITICAL treg (1)\n  one (SKILL.md)\nWARN treg (4)\n  two (SKILL.md)") {
		t.Fatal(out.String())
	}
}

func TestReviewOutcomeMessages(t *testing.T) {
	fail := &reviewBatch{verdict: "CRITICAL"}
	broken := &reviewBatch{err: errors.New("offline")}
	for _, tc := range []struct {
		batches []*reviewBatch
		want    string
	}{
		{[]*reviewBatch{fail}, "AI review failed"},
		{[]*reviewBatch{broken}, "AI review incomplete"},
		{[]*reviewBatch{fail, broken}, "AI review failed and some checks could not complete"},
		{[]*reviewBatch{broken, fail}, "AI review failed and some checks could not complete"},
	} {
		var out strings.Builder
		err := printReports(&out, []skillReport{summarizeSkill("demo", tc.batches)}, false)
		if err == nil || err.Error() != tc.want {
			t.Errorf("got %v, want %s", err, tc.want)
		}
	}
}

func TestInfoVisibilityAndPromotion(t *testing.T) {
	info := &reviewBatch{verdict: "INFO", report: "INFO|cost|a.md|small fee"}
	warn := &reviewBatch{verdict: "WARN", report: "WARN|cost|b.md|large fee\nINFO|network|b.md|extra request"}
	reports := []skillReport{
		summarizeSkill("minor", []*reviewBatch{info}),
		summarizeSkill("mixed", []*reviewBatch{info, warn, info}),
	}
	var out strings.Builder
	if err := printReports(&out, reports, false); err != nil {
		t.Fatal(err)
	}
	want := "2 skills  CRITICAL 0  WARN 1  INFO 1  PASS 0  ERROR 0\nWARN mixed (1)\n  large fee (b.md, a.md)\n"
	if out.String() != want {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := printReports(&out, reports, true); err != nil {
		t.Fatal(err)
	}
	if out.String() != want+"INFO minor (1)\n  small fee (a.md)\nINFO mixed (1)\n  extra request (b.md)\n" {
		t.Fatal(out.String())
	}
}

func TestVerboseReview(t *testing.T) {
	setup(t)
	put(t, "~/one/SKILL.md", doc("one"))
	put(t, "~/.config/skm/config.json", `{"aiCommand":["sh","-c","cat >/dev/null; echo INFO; echo 'INFO|cost|SKILL.md|small fee'"]}`)
	for _, flag := range []string{"--verbose", "-v"} {
		execute(t, "validate", "--ai", flag, "~/one")
	}
}
