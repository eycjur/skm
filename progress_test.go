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

func TestReviewModel(t *testing.T) {
	var samples []reviewSample
	for i := 1; i <= 12; i++ {
		samples = append(samples, reviewSample{100 * i, time.Duration(10+2*i) * time.Second})
	}
	if base, slope := fitReviewTime(samples[:3]); base != float64(10*time.Second) || slope != float64(20*time.Millisecond) {
		t.Fatal(base, slope)
	}
	if base, slope := fitReviewTime(samples); base != float64(10*time.Second) || slope != float64(20*time.Millisecond) {
		t.Fatal(base, slope)
	}
	for i := range samples {
		samples[i].chars = 1
	}
	if base, slope := fitReviewTime(samples); base != float64(23*time.Second) || slope != 0 {
		t.Fatal(base, slope)
	}
}

func TestSmoothedETA(t *testing.T) {
	now := time.Now()
	p := reviewProgress{workers: 8, started: now, total: 5, chars: []int{-1, -1, -1, 1000, 500}, active: map[int]time.Time{3: now, 4: now}}
	for i := 1; i <= 3; i++ {
		if strings.Contains(p.line(now), "ETA") {
			t.Fatal("early estimate", p.done)
		}
		p.done++
		p.samples = append(p.samples, reviewSample{i * 100, time.Duration(10+2*i) * time.Second})
	}
	if got := p.line(now); got != "AI 60.0% (3/5) elapsed 0s ETA 30s" {
		t.Fatal(got)
	}
	if got := p.eta(now.Add(time.Second)); got != "29s" {
		t.Fatal(got)
	}
	if got := p.smooth(now.Add(2*time.Second), 48*time.Second); got != 32*time.Second {
		t.Fatal(got)
	}
	p.done = p.total
	if p.eta(now) != "0s" {
		t.Fatal("stale estimate")
	}
}

func TestQueuedAndOverdueReviews(t *testing.T) {
	now := time.Now()
	p := reviewProgress{workers: 8, done: 3, total: 16, chars: []int{-1, -1, -1, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 100}, samples: []reviewSample{{100, 10 * time.Second}, {200, 20 * time.Second}, {300, 30 * time.Second}}}
	if got := p.eta(now); got != "1m0s" {
		t.Fatal(got)
	}
	p.workers = defaultAIConcurrency
	p.lastUpdate = time.Time{}
	if got := p.eta(now); got != "40s" {
		t.Fatal(got)
	}
	p.done = 15
	p.active = map[int]time.Time{15: now.Add(-32 * time.Second)}
	if got := p.eta(now); got != "-- (longest 32s)" {
		t.Fatal(got)
	}
}

func TestActiveReviewsCorrectEarlyETA(t *testing.T) {
	now := time.Now()
	// Three short completions, eight active jobs, and sixteen queued.
	p := reviewProgress{workers: 8, total: 27, done: 3, chars: make([]int, 27), samples: []reviewSample{{100, 10 * time.Second}, {100, 10 * time.Second}, {100, 10 * time.Second}}, active: map[int]time.Time{}}
	p.chars[0], p.chars[1], p.chars[2] = -1, -1, -1
	for i := 3; i < p.total; i++ {
		p.chars[i] = 100
		if i < 3+p.workers {
			p.active[i] = now.Add(-20 * time.Second)
		}
	}
	// 80s of excess over 110s of modeled work raises each of two queued
	// waves to 17.27s, plus one tick for still-busy workers.
	if got := p.eta(now); got != "36s" {
		t.Fatalf("unexpected estimate: %s", got)
	}
	p.lastUpdate = time.Time{}
	if got := p.eta(now.Add(-15 * time.Second)); got != "25s" {
		t.Fatalf("early jobs distorted forecast: %s", got)
	}
	if len(p.samples) != 3 {
		t.Fatal("recorded active jobs as completed")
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
	for _, want := range []string{"duration=", "status=WARN", "samples=3 intercept=", "slope=", "s/char", "ETA 0s"} {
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
