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
	case "PASS":
		return "\033[32mPASS\033[0m"
	case "WARN":
		return "\033[33mWARN\033[0m"
	case "FAIL", "ERROR":
		return "\033[31m" + status + "\033[0m"
	}
	return status
}

type finding struct {
	level, message string
	paths          []string
}

// Keep the strongest verdict for each cause, in input order.
func reportSkill(w io.Writer, name string, files []reviewFile, batches []*reviewBatch) (string, error) {
	var failures []error
	var findings []*finding
	byID := map[string]*finding{}
	status := "PASS"
	for i, b := range batches {
		if b.err != nil {
			failures = append(failures, fmt.Errorf("%s [%d/%d]: %w", name, i+1, len(batches), b.err))
			if b.report != "" {
				fmt.Fprintf(w, "%s %s [%d/%d] %s\n", statusLabel(w, "ERROR"), name, i+1, len(batches), b.report)
			}
			continue
		}
		level := b.verdict
		for _, line := range strings.Split(b.report, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "|", 4)
			severity, id, path, message := level, line, "", line
			if len(parts) == 4 && (parts[0] == "FAIL" || parts[0] == "WARN") && strings.TrimSpace(parts[1]) != "" {
				severity, id, path, message = parts[0], strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), strings.TrimSpace(parts[3])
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
				findings = append(findings, f)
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
		if level == "FAIL" {
			if status != "FAIL" {
				failures = append(failures, fmt.Errorf("%s [%d/%d]: AI review did not pass", name, i+1, len(batches)))
			}
			status = "FAIL"
		} else if level == "WARN" && status == "PASS" {
			status = "WARN"
		}
	}
	var binaries []string
	for _, f := range files {
		if f.Binary {
			binaries = append(binaries, fmt.Sprintf("%q", f.Path))
		}
	}
	if len(binaries) > 0 {
		failures = append(failures, fmt.Errorf("%s: unreviewed binaries (%d) %s", name, len(binaries), shortPaths(binaries)))
	}
	if len(failures) > 0 && status != "FAIL" {
		status = "ERROR"
	}
	if status != "PASS" {
		fmt.Fprintf(w, "%s %s\n", statusLabel(w, status), name)
	}
	for _, f := range findings {
		fmt.Fprintf(w, "  %s %s", statusLabel(w, f.level), f.message)
		if len(f.paths) > 0 {
			fmt.Fprintf(w, " (%s)", shortPaths(f.paths))
		}
		fmt.Fprintln(w)
	}
	return status, errors.Join(failures...)
}

func shortPaths(paths []string) string {
	if len(paths) > 2 {
		return fmt.Sprintf("%s, %s +%d", paths[0], paths[1], len(paths)-2)
	}
	return strings.Join(paths, ", ")
}
