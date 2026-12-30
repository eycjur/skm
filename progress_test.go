package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReviewQueue(t *testing.T) {
	jobs := []*reviewBatch{{Skill: "あ"}, {Skill: "abc"}, {Skill: "日本語"}, {Skill: "a", Files: []reviewFile{{Path: "file", Text: "test"}}}}
	order, chars := reviewQueue(jobs)
	if !slices.Equal(order, []int{3, 1, 2, 0}) || chars[1] != chars[2] || chars[1]-chars[3] != 2 || jobs[0].Skill != "あ" {
		t.Fatal(order, chars)
	}
}

func TestSmoothedETA(t *testing.T) {
	now := time.Now()
	p := reviewProgress{started: now.Add(-5 * time.Second), total: 5}
	if strings.Contains(p.line(now), "ETA") {
		t.Fatal("estimate before first result")
	}
	p.done = 1
	if got := p.line(now); got != "AI 20.0% (1/5) elapsed 5s ETA 20s" {
		t.Fatal(got)
	}
	if got := p.smooth(now.Add(time.Second), 29*time.Second); got != 21*time.Second {
		t.Fatal(got)
	}
	p.done = p.total
	if p.eta(now) != "0s" {
		t.Fatal("stale estimate")
	}
}

func TestCountETA(t *testing.T) {
	now := time.Now()
	p := reviewProgress{started: now.Add(-30 * time.Second), done: 10, total: 43}
	if got := p.eta(now); got != "1m39s" {
		t.Fatal(got)
	}
	// Without another completion, elapsed time increases the projection.
	if got := p.eta(now.Add(10 * time.Second)); got != "1m38s" {
		t.Fatal(got)
	}
	p = reviewProgress{started: now.Add(-84 * time.Second), done: 42, total: 43}
	if got := p.eta(now); got != "2s" {
		t.Fatal(got)
	}
}

func TestDebugReviewLog(t *testing.T) {
	var out strings.Builder
	var jobs []*reviewBatch
	for i := 1; i <= 4; i++ {
		jobs = append(jobs, &reviewBatch{name: "demo", Number: i, Skill: strings.Repeat("private-content", i), Paths: []string{"private-path"}})
	}
	runReviews(&out, jobs, []string{"sh", "-c", "cat >/dev/null; echo WARN; echo private-report"}, 2, true)
	log := out.String()
	for _, b := range jobs {
		want := fmt.Sprintf("debug skill=demo batch=%d chars=%d start=", b.Number, b.inputChars())
		if strings.Count(log, want) != 1 {
			t.Fatal(log)
		}
	}
	for _, want := range []string{"duration=", "status=WARN", "samples=1 mean=", "samples=4 mean=", "ETA 0s"} {
		if !strings.Contains(log, want) {
			t.Fatal(log)
		}
	}
	if strings.Contains(log, "private-") || strings.Contains(log, "\r") {
		t.Fatal(log)
	}
}

func TestDebugRequiresAI(t *testing.T) {
	if err := (config{}).validate([]string{"--debug"}, nil); err == nil || !strings.Contains(err.Error(), "--debug requires") {
		t.Fatal(err)
	}
}
