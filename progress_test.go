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
	p := reviewProgress{workers: 2, started: now, total: 5}
	if strings.Contains(p.line(now), "ETA") {
		t.Fatal("estimate before first result")
	}
	p.done, p.samples, p.totalTime = 1, 1, 10*time.Second
	if got := p.line(now); got != "AI 20.0% (1/5) elapsed 0s ETA 20s" {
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

func TestMeanETA(t *testing.T) {
	now := time.Now()
	// Two valid completions and one error. The average is 10 seconds.
	p := reviewProgress{workers: 2, done: 3, total: 8, samples: 2, totalTime: 20 * time.Second,
		active: map[int]time.Time{3: now.Add(-6 * time.Second), 4: now.Add(-2 * time.Second)}}
	// The workers have 4s and 8s left. Three queued batches finish at 14s, 18s and 24s.
	if got := p.eta(now); got != "24s" {
		t.Fatal(got)
	}
	p.lastUpdate = time.Time{}
	p.total = 7
	if got := p.eta(now); got != "18s" {
		t.Fatal(got)
	}
	p.total = 5
	if got := p.eta(now.Add(6 * time.Second)); got != "-- (longest 12s)" {
		t.Fatal(got)
	}
}

func TestOverdueReviewsRaiseQueuedMean(t *testing.T) {
	now := time.Now()
	p := reviewProgress{workers: 2, done: 1, total: 6, samples: 1, totalTime: 10 * time.Second,
		active: map[int]time.Time{1: now.Add(-25 * time.Second), 2: now.Add(-4 * time.Second)}}
	// The 15s overrun adds 5s per queued batch. The first worker takes two.
	if got := p.eta(now); got != "30s" {
		t.Fatal(got)
	}
	// Once completed, the 25s batch counts only in the measured mean.
	delete(p.active, 1)
	p.done++
	p.samples++
	p.totalTime += 25 * time.Second
	p.lastUpdate = time.Time{}
	if got := p.eta(now); got != "35s" {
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
