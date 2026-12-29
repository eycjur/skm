package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var securityClient = &http.Client{Timeout: 8 * time.Second}

var errRateLimited = errors.New("rate limited")

const githubLimit = "rate limited (GitHub)"
const auditLimit = "rate limited (skills.sh)"

func lookup(url string, v any) (int, error) {
	resp, err := securityClient.Get(url)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return resp.StatusCode, errRateLimited
	}
	if resp.StatusCode == http.StatusForbidden && strings.HasPrefix(url, "https://api.github.com/") {
		var body struct{ Message string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&body)
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" || strings.Contains(strings.ToLower(body.Message), "rate limit") {
			return resp.StatusCode, errRateLimited
		}
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(v)
}

type report struct {
	signature, audit, risk string
	warnings               []string
}

func (r report) String() string {
	if r.signature == "" {
		return "local (no external checks)"
	}
	return "signature=" + r.signature + " audit=" + r.audit
}

func githubSignature(j revision) string {
	var result struct {
		SHA    string
		Commit struct {
			Verification struct {
				Verified bool
				Reason   string
			}
		}
	}
	_, err := lookup("https://api.github.com/repos/"+j.source+"/commits/"+j.ref, &result)
	if err == errRateLimited {
		return githubLimit
	}
	if err != nil || result.SHA != j.ref {
		return "unknown"
	}
	v := result.Commit.Verification
	switch {
	case v.Verified:
		return "verified"
	case v.Reason == "unsigned":
		return "unsigned"
	case v.Reason == "" || v.Reason == "unavailable" || v.Reason == "gpgverify_unavailable" || v.Reason == "gpgverify_error":
		return "unknown"
	default:
		return "unverified (" + v.Reason + ")"
	}
}

func (r *report) checkAudit(source, name string) {
	var result struct {
		Source, Slug string
		Audits       []struct{ Provider, Slug, Status, RiskLevel string }
	}
	code, err := lookup("https://www.skills.sh/api/v1/skills/audit/"+source+"/"+name, &result)
	if err == errRateLimited {
		r.audit = auditLimit
		return
	}
	if code == 404 {
		r.audit = "not audited"
		return
	}
	if err != nil || !strings.EqualFold(result.Source, source) || result.Slug != name || result.Audits == nil {
		r.audit = "unavailable"
		return
	}
	r.audit = "not audited"
	for _, a := range result.Audits {
		status, risk := strings.ToLower(a.Status), strings.ToLower(a.RiskLevel)
		switch {
		case status == "warn" || status == "warning" || status == "fail" || status == "failed" || risk == "medium" || risk == "high" || risk == "critical":
			link := "https://skills.sh/" + source + "/" + name
			if validName.MatchString(a.Slug) {
				link += "/security/" + a.Slug
			}
			level := strings.ToUpper(risk)
			switch level {
			case "CRITICAL", "HIGH", "MEDIUM", "LOW":
			default:
				level = "WARN"
				if status == "fail" || status == "failed" {
					level = "FAIL"
				}
			}
			if r.risk == "" || auditRank(level) < auditRank(r.risk) {
				r.risk = level
			}
			r.warnings = append(r.warnings, fmt.Sprintf("%q %s %s", a.Provider, strings.TrimSpace(status+" "+strings.ToUpper(risk)), link))
		case status == "pass":
			if r.audit != "unavailable" {
				r.audit = "audited"
			}
		default:
			r.audit = "unavailable"
		}
	}
	if len(r.warnings) > 0 {
		r.audit = "WARNING " + strings.Join(r.warnings, ", ")
	}
}

// Do not disclose private repository or skill names to the audit service.
// Lookup failures differ from an explicit "not audited" result.
func assess(s skills) map[string]report {
	repos := map[string]bool{}
	revisions := map[revision]*string{}
	for _, x := range s {
		if x.Commit == "" {
			continue
		}
		repos[x.Source] = true
		revisions[revision{x.Source, x.Commit}] = new(string)
	}
	type visibility struct{ Visibility string }
	public := map[string]*visibility{}
	var tasks []func()
	for source := range repos {
		v := new(visibility)
		public[source] = v
		tasks = append(tasks, func() {
			code, err := lookup("https://api.github.com/repos/"+source, v)
			if err == errRateLimited {
				v.Visibility = githubLimit
			} else if code == 404 {
				v.Visibility = "not public"
			} else if err != nil {
				v.Visibility = ""
			}
		})
	}
	for j, sig := range revisions {
		tasks = append(tasks, func() { *sig = githubSignature(j) })
	}
	runWorkers(12, len(tasks), func(i int) { tasks[i]() })
	out := map[string]report{}
	tasks = nil
	results := map[string]*report{}
	for n, x := range s {
		if x.Commit == "" {
			continue
		}
		r := &report{signature: *revisions[revision{x.Source, x.Commit}]}
		results[n] = r
		switch public[x.Source].Visibility {
		case githubLimit:
			r.audit = githubLimit
		case "public":
			tasks = append(tasks, func() { r.checkAudit(x.Source, n) })
		case "private", "internal", "not public":
			r.audit = "not checked (private or missing)"
		default:
			r.audit = "unavailable (visibility unknown)"
		}
	}
	runWorkers(12, len(tasks), func(i int) { tasks[i]() })
	for n, r := range results {
		out[n] = *r
	}
	return out
}
