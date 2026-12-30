package main

import (
	"fmt"
	"io"
	"slices"
	"time"
	"unicode/utf8"
)

type reviewProgress struct {
	started     time.Time
	done, total int
	lastUpdate  time.Time
	remaining   time.Duration
}

// Count down the previous estimate before blending the latest prediction.
func (p *reviewProgress) smooth(now time.Time, estimate time.Duration) time.Duration {
	if !p.lastUpdate.IsZero() {
		previous := max(0, p.remaining-now.Sub(p.lastUpdate))
		estimate = previous + (estimate-previous)/5
	}
	p.remaining, p.lastUpdate = estimate, now
	return estimate
}

func (p *reviewProgress) eta(now time.Time) string {
	if p.done == 0 {
		return ""
	}
	if p.done == p.total {
		return "0s"
	}
	remaining := time.Duration(float64(now.Sub(p.started)) * float64(p.total-p.done) / float64(p.done))
	return max(time.Second, p.smooth(now, remaining).Round(time.Second)).String()
}

func (p *reviewProgress) line(now time.Time) string {
	line := fmt.Sprintf("AI %.1f%% (%d/%d) elapsed %s", 100*float64(p.done)/float64(p.total), p.done, p.total, now.Sub(p.started).Truncate(time.Second))
	if eta := p.eta(now); eta != "" {
		line += " ETA " + eta
	}
	return line
}

// Only the execution queue is reordered. Reports keep the original file order.
func reviewQueue(jobs []*reviewBatch) ([]int, []int) {
	order := make([]int, len(jobs))
	sizes := make([]int, len(jobs))
	for i, b := range jobs {
		order[i] = i
		sizes[i] = b.inputChars()
	}
	slices.SortStableFunc(order, func(i, j int) int { return sizes[j] - sizes[i] })
	chars := make([]int, len(jobs))
	for i, index := range order {
		chars[i] = sizes[index]
	}
	return order, chars
}

func runReviews(w io.Writer, jobs []*reviewBatch, command []string, concurrency int, debug bool) {
	if len(jobs) == 0 {
		return
	}
	order, chars := reviewQueue(jobs)
	p := reviewProgress{started: time.Now(), total: len(jobs)}
	var ticks <-chan time.Time
	if debug || isTerminal(w) {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		ticks = ticker.C
	}
	show := func() {
		line := p.line(time.Now())
		if debug || ticks == nil {
			fmt.Fprintln(w, line)
			return
		}
		fmt.Fprintf(w, "\r%-54s", line)
		if p.done == p.total {
			fmt.Fprintln(w)
		}
	}
	show()
	type event struct {
		index    int
		start    time.Time
		duration time.Duration
	}
	events := make(chan event)
	go func() {
		runWorkers(min(concurrency, len(jobs)), len(jobs), func(i int) {
			start := time.Now()
			jobs[order[i]].run(command)
			events <- event{i, start, time.Since(start)}
		})
		close(events)
	}()
	var samples int
	var totalTime time.Duration
	for {
		select {
		case <-ticks:
			show()
		case e, ok := <-events:
			if !ok {
				return
			}
			if debug {
				b := jobs[order[e.index]]
				status := b.verdict
				if b.err != nil {
					status = "ERROR"
				}
				fmt.Fprintf(w, "debug skill=%s batch=%d chars=%d start=%.3fs duration=%.3fs status=%s\n", b.name, b.Number, chars[e.index], e.start.Sub(p.started).Seconds(), e.duration.Seconds(), status)
				if b.err == nil {
					samples++
					totalTime += e.duration
					fmt.Fprintf(w, "debug samples=%d mean=%.3fs\n", samples, totalTime.Seconds()/float64(samples))
				}
			}
			p.done++
			show()
			if p.done == p.total {
				return
			}
		}
	}
}

func (b *reviewBatch) inputChars() int {
	count := utf8.RuneCountInString(reviewPrompt) + utf8.RuneCountInString(b.Skill)
	for _, path := range b.Paths {
		count += utf8.RuneCountInString(path)
	}
	for _, f := range b.Files {
		count += utf8.RuneCountInString(f.Path) + utf8.RuneCountInString(f.Text)
	}
	return count
}
