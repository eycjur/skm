package main

import (
	"strings"
	"testing"
)

func TestListColumns(t *testing.T) {
	sha := strings.Repeat("a", 40)
	agents := []string{"agents", "claude"}
	s := skills{
		"a":               {Source: "~/local", Agents: agents},
		"very-long-skill": {Source: "test/repo", Commit: sha, Agents: agents},
		"b":               {Source: "test/other", Commit: sha, Agents: agents},
	}
	reports := map[string]report{
		"very-long-skill": {risk: "CRITICAL", signature: "verified", warnings: []string{"report-url"}},
		"b":               {signature: "unverified (bad_email)", audit: "not audited"},
	}
	var out strings.Builder
	printList(&out, s, reports, false)
	lines := strings.Split(out.String(), "\n")
	header := lines[3]
	for i, expected := range [][4]string{{"very-long-skill", "CRITICAL", "verified", "test/repo"}, {"a", "local", "-", "~/local"}, {"b", "not audited", "unverified", "test/other"}} {
		line := lines[i+4]
		for j, col := range strings.Fields(header) {
			if !strings.HasPrefix(line[strings.Index(header, col):], expected[j]) {
				t.Fatal(out.String())
			}
		}
	}
	if strings.Contains(out.String(), sha) || strings.Contains(out.String(), "report-url") || strings.Count(out.String(), "agents, claude") != 1 {
		t.Fatal(out.String())
	}
	out.Reset()
	printList(&out, s, reports, true)
	for _, want := range []string{sha, "report-url", "bad_email"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal(out.String())
		}
	}
}

func TestListDetail(t *testing.T) {
	setup(t)
	mockChecks(t, "fail", "unsigned")
	s := skills{"foo": {Source: "test/repo", Commit: strings.Repeat("f", 40)}, "other": {Source: "~/other"}}
	var out strings.Builder
	must(t, s.list(&out, []string{"foo"}))
	if strings.Contains(out.String(), "other") || !strings.Contains(out.String(), "https://skills.sh/test/repo/foo/security/demo") {
		t.Fatal(out.String())
	}
	if s.list(&out, []string{"missing"}) == nil {
		t.Fatal("expected unknown skill")
	}
}
