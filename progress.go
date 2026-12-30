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
	samples     int
	totalTime   time.Duration
	lastUpdate  time.Time
	remaining   time.Duration
}

func (p *reviewProgress) mean() time.Duration {
	return p.totalTime / time.Duration(p.samples)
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
	if p.samples == 0 {
		return ""
	}
	if p.done == p.total {
		return "0s"
	}
	mean := p.mean()
	slots := make([]time.Duration, p.workers)
	queued := p.total - p.done - len(p.active)
	var longest, excess time.Duration
	i := 0
	for _, start := range p.active {
		elapsed := now.Sub(start)
		longest = max(longest, elapsed)
		excess += max(0, elapsed-mean)
		slots[i] = max(0, mean-elapsed)
		i++
	}
	if queued == 0 && longest >= mean {
		p.lastUpdate = time.Time{}
		if longest < time.Second {
			return "--"
		}
		return fmt.Sprintf("-- (longest %s)", longest.Truncate(time.Second))
	}
	// Active batches contribute at least the mean or their elapsed time,
	// whichever is greater. Only queued work uses this adjusted average.
	queuedMean := mean + excess/time.Duration(p.samples+len(p.active))
	// Each full round adds one average batch per worker. The earliest
	// available workers take the remaining batches.
	slices.Sort(slots)
	remaining := slots[len(slots)-1] + time.Duration(queued/p.workers)*queuedMean
	if extra := queued % p.workers; extra > 0 {
		remaining = slots[extra-1] + time.Duration(queued/p.workers+1)*queuedMean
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
	p := reviewProgress{workers: min(concurrency, len(jobs)), started: time.Now(), active: map[int]time.Time{}, total: len(jobs)}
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
				p.samples++
				p.totalTime += duration
			}
			if debug {
				status := b.verdict
				if b.err != nil {
					status = "ERROR"
				}
				fmt.Fprintf(w, "debug skill=%s batch=%d chars=%d start=%.3fs duration=%.3fs status=%s\n", b.name, b.Number, chars[e.index], p.active[e.index].Sub(p.started).Seconds(), duration.Seconds(), status)
				if b.err == nil {
					fmt.Fprintf(w, "debug samples=%d mean=%.3fs\n", p.samples, p.mean().Seconds())
				}
			}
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
