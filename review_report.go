package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func statusLabel(w io.Writer, status string) string {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" || !isTerminal(w) {
		return status
	}
	switch status {
	case "PASS", "verified", "audited":
		return "\033[32m" + status + "\033[0m"
	case "local":
		return "\033[36m" + status + "\033[0m"
	case "WARN", "MEDIUM", "LOW", "unsigned", "unverified":
		return "\033[33m" + status + "\033[0m"
	case "FAIL", "ERROR", "CRITICAL", "HIGH":
		return "\033[31m" + status + "\033[0m"
	}
	return status
}

type finding struct {
	level, message string
	paths          []string
}

type skillReport struct {
	name, status string
	issues       []*finding
}

var reviewLevels = []string{"FAIL", "ERROR", "WARN", "PASS"}

func findingFields(line string) []string {
	parts := strings.SplitN(strings.TrimSpace(line), "|", 4)
	if len(parts) != 4 || (parts[0] != "FAIL" && parts[0] != "WARN") {
		return nil
	}
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
		if parts[i] == "" {
			return nil
		}
	}
	return parts
}

func summarizeSkill(name string, batches []*reviewBatch) skillReport {
	r := skillReport{name: name, status: "PASS"}
	byID := map[string]*finding{}
	for i, b := range batches {
		if b.err != nil {
			message := fmt.Sprintf("[%d/%d] %v", i+1, len(batches), b.err)
			if b.report != "" {
				message += " " + b.report
			}
			r.issues = append(r.issues, &finding{level: "ERROR", message: message})
			if r.status != "FAIL" {
				r.status = "ERROR"
			}
			continue
		}
		level := b.verdict
		for _, line := range strings.Split(b.report, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := findingFields(line)
			severity, id, path, message := level, line, "", line
			if parts != nil {
				severity, id, path, message = parts[0], parts[1], parts[2], parts[3]
				if severity == "FAIL" || level == "PASS" {
					level = severity
				}
			} else if level == "PASS" {
				continue
			}
			f := byID[id]
			if f == nil {
				f = &finding{level: severity, message: message}
				byID[id] = f
				r.issues = append(r.issues, f)
			} else if severity == "FAIL" && f.level != "FAIL" {
				f.level, f.message = severity, message
				if path != "" {
					f.paths = append([]string{path}, slices.DeleteFunc(f.paths, func(p string) bool { return p == path })...)
				}
			}
			if path != "" && !slices.Contains(f.paths, path) {
				f.paths = append(f.paths, path)
			}
		}
		if level == "FAIL" || level == "WARN" && r.status == "PASS" {
			r.status = level
		}
	}
	return r
}

func printReports(w io.Writer, reports []skillReport) error {
	counts := map[string]int{}
	for _, r := range reports {
		counts[r.status]++
	}
	fmt.Fprintf(w, "%d skills", len(reports))
	for _, level := range reviewLevels {
		fmt.Fprintf(w, "  %s %d", statusLabel(w, level), counts[level])
	}
	fmt.Fprintln(w)
	rank := func(level string) int { return slices.Index(reviewLevels, level) }
	slices.SortStableFunc(reports, func(a, b skillReport) int { return rank(a.status) - rank(b.status) })
	for _, r := range reports {
		if r.status == "PASS" {
			continue
		}
		fmt.Fprintf(w, "%s %s", statusLabel(w, r.status), r.name)
		if len(r.issues) > 0 {
			fmt.Fprintf(w, " (%d)", len(r.issues))
		}
		fmt.Fprintln(w)
		slices.SortStableFunc(r.issues, func(a, b *finding) int { return rank(a.level) - rank(b.level) })
		for _, f := range r.issues {
			fmt.Fprint(w, "  ")
			if f.level != r.status {
				fmt.Fprint(w, statusLabel(w, f.level), " ")
			}
			fmt.Fprint(w, f.message)
			if len(f.paths) > 0 {
				fmt.Fprintf(w, " (%s)", shortPaths(f.paths))
			}
			fmt.Fprintln(w)
		}
	}
	if counts["FAIL"]+counts["ERROR"] > 0 {
		return errors.New("AI review failed or incomplete")
	}
	return nil
}

func shortPaths(paths []string) string {
	if len(paths) > 2 {
		return fmt.Sprintf("%s, %s +%d", paths[0], paths[1], len(paths)-2)
	}
	return strings.Join(paths, ", ")
}
