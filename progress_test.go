package main

import (
	"slices"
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
	if base, slope := fitReviewTime(samples[:11]); base != 0 || slope != float64(22*time.Second)/600 {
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
	p := reviewProgress{total: 3, chars: []int{-1, 300, 200}, active: map[int]time.Time{1: now, 2: now}}
	if p.eta(now) != "--" {
		t.Fatal("estimate before first result")
	}
	p.done = 1
	p.samples = []reviewSample{{100, 10 * time.Second}}
	if got := p.eta(now); got != "30s" {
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
	p := reviewProgress{done: 1, total: 14, chars: []int{-1, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 300, 100}, samples: []reviewSample{{100, 10 * time.Second}}}
	if got := p.eta(now); got != "40s" {
		t.Fatal(got)
	}
	p.done = 13
	p.active = map[int]time.Time{13: now.Add(-12 * time.Second)}
	if got := p.eta(now); got != "-- (longest 12s)" {
		t.Fatal(got)
	}
}
