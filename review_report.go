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
	case "INFO":
		return "\033[34m" + status + "\033[0m"
	case "local":
		return "\033[36m" + status + "\033[0m"
	case "WARN", "MEDIUM", "LOW", "unsigned", "unverified", "rate limited":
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

var reviewRank = map[string]int{"PASS": 0, "INFO": 1, "WARN": 2, "ERROR": 3, "CRITICAL": 4}

func findingFields(line string) []string {
	parts := strings.SplitN(strings.TrimSpace(line), "|", 4)
	if len(parts) != 4 || (parts[0] != "CRITICAL" && parts[0] != "WARN" && parts[0] != "INFO") {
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
			if r.status != "CRITICAL" {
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
				if reviewRank[severity] > reviewRank[level] {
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
			} else if reviewRank[severity] > reviewRank[f.level] {
				f.level, f.message = severity, message
				if path != "" {
					f.paths = append([]string{path}, slices.DeleteFunc(f.paths, func(p string) bool { return p == path })...)
				}
			}
			if path != "" && !slices.Contains(f.paths, path) {
				f.paths = append(f.paths, path)
			}
		}
		if reviewRank[level] > reviewRank[r.status] {
			r.status = level
		}
	}
	return r
}

func printReports(w io.Writer, reports []skillReport, verbose bool) error {
	counts := map[string]int{}
	incomplete := false
	for _, r := range reports {
		counts[r.status]++
		// The highest verdict can hide an error in a different batch of the same skill.
		if r.status == "ERROR" || slices.ContainsFunc(r.issues, func(f *finding) bool { return f.level == "ERROR" }) {
			incomplete = true
		}
	}
	fmt.Fprintf(w, "%d skills", len(reports))
	for _, level := range []string{"CRITICAL", "WARN", "INFO", "PASS", "ERROR"} {
		fmt.Fprintf(w, "  %s %d", statusLabel(w, level), counts[level])
	}
	fmt.Fprintln(w)
	levels := []string{"CRITICAL", "ERROR", "WARN"}
	if verbose {
		levels = append(levels, "INFO")
	}
	for _, level := range levels {
		for _, r := range reports {
			var issues []*finding
			for _, f := range r.issues {
				if f.level == level {
					issues = append(issues, f)
				}
			}
			// Keep a bare verdict visible even when the model omitted the details.
			if len(issues) == 0 && r.status != level {
				continue
			}
			fmt.Fprintf(w, "%s %s", statusLabel(w, level), r.name)
			if len(issues) > 0 {
				fmt.Fprintf(w, " (%d)", len(issues))
			}
			fmt.Fprintln(w)
			for _, f := range issues {
				fmt.Fprint(w, "  ", f.message)
				if len(f.paths) > 0 {
					fmt.Fprintf(w, " (%s)", shortPaths(f.paths))
				}
				fmt.Fprintln(w)
			}
		}
	}
	switch {
	case counts["CRITICAL"] > 0 && incomplete:
		return errors.New("AI review failed and some checks could not complete")
	case counts["CRITICAL"] > 0:
		return errors.New("AI review failed")
	case incomplete:
		return errors.New("AI review incomplete")
	}
	return nil
}

func shortPaths(paths []string) string {
	if len(paths) > 2 {
		return fmt.Sprintf("%s, %s +%d", paths[0], paths[1], len(paths)-2)
	}
	return strings.Join(paths, ", ")
}
