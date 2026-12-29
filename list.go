package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

func auditRank(level string) int {
	switch level {
	case "CRITICAL":
		return 0
	case "HIGH":
		return 1
	case "FAIL":
		return 2
	case "MEDIUM":
		return 3
	case "WARN":
		return 4
	case "LOW":
		return 5
	}
	return 6
}

func (s skills) list(w io.Writer, args []string) error {
	if len(args) > 1 {
		return errors.New(help)
	}
	if len(args) == 1 && args[0] != "-v" && args[0] != "--verbose" {
		name := args[0]
		x, ok := s[name]
		if !ok {
			return fmt.Errorf("unknown skill: %s", name)
		}
		s = skills{name: x}
	}
	printList(w, s, assess(s), len(args) > 0)
	return nil
}

func printList(w io.Writer, s skills, reports map[string]report, verbose bool) {
	order := names(s)
	if len(order) == 0 {
		fmt.Fprintln(w, "No skills installed.")
		return
	}
	slices.SortStableFunc(order, func(a, b string) int {
		return auditRank(reports[a].risk) - auditRank(reports[b].risk)
	})
	if verbose {
		for i, n := range order {
			if i > 0 {
				fmt.Fprintln(w)
			}
			x, r := s[n], reports[n]
			fmt.Fprintf(w, "%s\n  Source     %s\n  Agents     %s\n", n, x.Source, strings.Join(x.Agents, ", "))
			if x.Commit == "" {
				fmt.Fprintln(w, "  Local source (no external checks)")
				continue
			}
			fmt.Fprintf(w, "  Commit     %s\n  Signature  %s\n", x.Commit, statusLabel(w, r.signature))
			if len(r.warnings) == 0 {
				fmt.Fprintf(w, "  Audit      %s\n", statusLabel(w, r.audit))
				continue
			}
			fmt.Fprintf(w, "  Audit      %s\n", statusLabel(w, r.risk))
			for _, warning := range r.warnings {
				fmt.Fprintf(w, "    %s\n", warning)
			}
		}
		return
	}
	rows := [][4]string{{"SKILL", "AUDIT", "SIGNATURE", "SOURCE"}}
	agents := s[order[0]].Agents
	warnings, limited := 0, 0
	var github, skillsSH bool
	for _, n := range order {
		x, r := s[n], reports[n]
		if r.signature == githubLimit || r.audit == githubLimit || r.audit == auditLimit {
			limited++
			github = github || r.signature == githubLimit || r.audit == githubLimit
			skillsSH = skillsSH || r.audit == auditLimit
		}
		if !slices.Equal(agents, x.Agents) {
			agents = nil
		}
		audit, _, _ := strings.Cut(r.audit, " (")
		sig, _, _ := strings.Cut(r.signature, " (")
		if r.risk != "" {
			audit = r.risk
			warnings++
		}
		if x.Commit == "" {
			audit, sig = "local", "-"
		}
		rows = append(rows, [4]string{n, audit, sig, x.Source})
	}
	fmt.Fprintf(w, "%d skills", len(s))
	if warnings > 0 || limited == 0 {
		fmt.Fprintf(w, "  ·  %d with warnings", warnings)
	}
	if limited > 0 {
		var services []string
		if github {
			services = append(services, "GitHub")
		}
		if skillsSH {
			services = append(services, "skills.sh")
		}
		fmt.Fprintf(w, "  ·  %d rate limited (%s)", limited, strings.Join(services, ", "))
	}
	fmt.Fprintln(w)
	if len(agents) > 0 {
		fmt.Fprintln(w, "Agents:", strings.Join(agents, ", "))
	}
	fmt.Fprintln(w)
	// The first three columns are ASCII. Measure before adding terminal colors.
	var widths [3]int
	for _, row := range rows {
		for i := range widths {
			widths[i] = max(widths[i], len(row[i]))
		}
	}
	for _, row := range rows {
		for i, width := range widths {
			value := row[i]
			if i > 0 {
				value = statusLabel(w, value)
			}
			fmt.Fprint(w, value, strings.Repeat(" ", width-len(row[i])+2))
		}
		fmt.Fprintln(w, row[3])
	}
	fmt.Fprintln(w, "\nDetails: skm list NAME or skm list --verbose")
}
