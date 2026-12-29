package main

import (
	"fmt"
	"io"
	"slices"
	"time"
	"unicode/utf8"
)

type reviewProgress struct {
	workers     int
	started     time.Time
	active      map[int]time.Time
	done, total int
	chars       []int // negative once the batch is complete
	samples     []reviewSample
	lastUpdate  time.Time
	remaining   time.Duration
}

type reviewSample struct {
	chars    int
	duration time.Duration
}

// Fit duration = intercept + slope * input characters for this run only.
func fitReviewTime(samples []reviewSample) (intercept, slope float64) {
	var x, y float64
	for _, s := range samples {
		x += float64(s.chars)
		y += float64(s.duration)
	}
	x /= float64(len(samples))
	y /= float64(len(samples))
	var xx, xy float64
	for _, s := range samples {
		dx := float64(s.chars) - x
		xx += dx * dx
		xy += dx * (float64(s.duration) - y)
	}
	if xx == 0 || xy <= 0 {
		return y, 0
	}
	slope = xy / xx
	intercept = y - slope*x
	if intercept < 0 {
		return y, 0
	}
	return intercept, slope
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
	if len(p.samples) < 3 {
		return ""
	}
	if p.done == p.total {
		return "0s"
	}
	base, slope := fitReviewTime(p.samples)
	predict := func(i int) time.Duration { return time.Duration(base + slope*float64(p.chars[i])) }
	slots := make([]time.Duration, p.workers)
	queued := p.total - p.done - len(p.active)
	// An unfinished job gives a lower bound, not a completed measurement.
	// Adjust the predicted workload only while there are jobs left to start.
	scale := 1.0
	if queued > 0 {
		var expected, excess time.Duration
		for _, s := range p.samples {
			expected += s.duration
		}
		for index, start := range p.active {
			prediction := predict(index)
			expected += prediction
			excess += max(0, now.Sub(start)-prediction)
		}
		if expected > 0 {
			scale += float64(excess) / float64(expected)
		}
	}
	adjusted := func(index int) time.Duration { return time.Duration(float64(predict(index)) * scale) }
	var longest time.Duration
	overrun := false
	i := 0
	for index, start := range p.active {
		elapsed := now.Sub(start)
		longest = max(longest, elapsed)
		slots[i] = max(0, adjusted(index)-elapsed)
		if slots[i] == 0 || (queued == 0 && slope == 0) {
			// When no estimate remains, compare with jobs that lasted longer.
			var sum, count time.Duration
			for _, s := range p.samples {
				if s.duration > elapsed {
					sum += s.duration - elapsed
					count++
				}
			}
			if count > 0 {
				slots[i] = sum / count
			} else if queued > 0 {
				// No longer sample yet. Keep this worker busy until the next tick.
				slots[i] = time.Second
			} else {
				overrun = true
			}
		}
		i++
	}
	if overrun {
		p.lastUpdate = time.Time{}
		if longest < time.Second {
			return "--"
		}
		return fmt.Sprintf("-- (longest %s)", longest.Truncate(time.Second))
	}
	// Simulate the FIFO queue on the next available worker.
	for index, size := range p.chars {
		if _, active := p.active[index]; active || size < 0 {
			continue
		}
		next := 0
		for k := 1; k < len(slots); k++ {
			if slots[k] < slots[next] {
				next = k
			}
		}
		slots[next] += adjusted(index)
	}
	remaining := slices.Max(slots)
	if remaining <= 0 {
		return "--"
	}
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
	p := reviewProgress{workers: min(concurrency, len(jobs)), started: time.Now(), active: map[int]time.Time{}, total: len(jobs), chars: chars}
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
		at       time.Time
		finished bool
	}
	events := make(chan event)
	go func() {
		runWorkers(p.workers, len(jobs), func(i int) {
			events <- event{i, time.Now(), false}
			jobs[order[i]].run(command)
			events <- event{i, time.Now(), true}
		})
		close(events)
	}()
	for {
		select {
		case <-ticks:
			show()
		case e, ok := <-events:
			if !ok {
				return
			}
			if !e.finished {
				p.active[e.index] = e.at
				continue
			}
			duration := e.at.Sub(p.active[e.index])
			b := jobs[order[e.index]]
			if b.err == nil {
				p.samples = append(p.samples, reviewSample{p.chars[e.index], duration})
			}
			if debug {
				status := b.verdict
				if b.err != nil {
					status = "ERROR"
				}
				fmt.Fprintf(w, "debug skill=%s batch=%d chars=%d start=%.3fs duration=%.3fs status=%s\n", b.name, b.Number, p.chars[e.index], p.active[e.index].Sub(p.started).Seconds(), duration.Seconds(), status)
				if b.err == nil && len(p.samples) >= 3 {
					base, slope := fitReviewTime(p.samples)
					model := "linear"
					if slope == 0 {
						model = "mean"
					}
					fmt.Fprintf(w, "debug model=%s samples=%d intercept=%.6fs slope=%.9fs/char\n", model, len(p.samples), base/float64(time.Second), slope/float64(time.Second))
				}
			}
			p.chars[e.index] = -1
			delete(p.active, e.index)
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
