package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func mockChecks(t *testing.T, status, reason string) {
	t.Helper()
	old := securityClient
	t.Cleanup(func() { securityClient = old })
	securityClient = &http.Client{Transport: mockTransport(func(r *http.Request) (*http.Response, error) {
		code, body := 200, `{"visibility":"public"}`
		if status == "private" {
			body = `{"visibility":"private"}`
			if r.URL.Host == "www.skills.sh" {
				t.Error("disclosed private repo")
			}
		}
		p := r.URL.Path
		if strings.Contains(p, "/commits/") {
			body = fmt.Sprintf(`{"sha":%q,"commit":{"verification":{"verified":%t,"reason":%q}}}`, filepath.Base(p), reason == "valid", reason)
		} else if r.URL.Host == "www.skills.sh" {
			switch status {
			case "fail":
				body = `{"source":"test/repo","slug":"foo","audits":[{"provider":"demo","slug":"demo","status":"fail","riskLevel":"critical"}]}`
			case "missing":
				code = 404
				body = `{"error":"not_found"}`
			case "offline":
				code = 503
			default:
				body = fmt.Sprintf(`{"source":"test/repo","slug":%q,"audits":[{"provider":"demo","status":%q}]}`, filepath.Base(p), status)
			}
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func TestScopes(t *testing.T) {
	setup(t)
	put(t, "src/one/SKILL.md", doc("one"))
	must(t, run([]string{"add", "./src"}))
	local := load(t, ".skm-lock.json")["one"]
	if local.Source != "./src" {
		t.Fatal(local)
	}
	execute(t, "add", "./src")
	for _, p := range []string{"~/.agents/skills/one", ".agents/skills/one"} {
		_, e := os.Stat(expand(p))
		must(t, e)
	}
	must(t, run([]string{"remove", "one"}))
	if _, e := os.Lstat(".agents/skills/one"); !os.IsNotExist(e) {
		t.Fatal("project link retained")
	}
	_, e := os.Stat(expand("~/.agents/skills/one"))
	must(t, e)
}

func TestTagSHAAndPreview(t *testing.T) {
	setup(t)
	mockChecks(t, "fail", "unsigned")
	dir := expand("~/repo")
	put(t, "~/.gitconfig", "[url \"file://"+dir+"\"]\n insteadOf = https://github.com/test/repo.git\n[user]\n name = test\n email = test@example.org\n")
	put(t, dir+"/skills/foo/SKILL.md", doc("foo"))
	g := func(args ...string) string { out, e := git(dir, args...); must(t, e); return out }
	g("init", "-q")
	g("config", "uploadpack.allowFilter", "true")
	g("add", ".")
	g("commit", "-qm", "one")
	g("tag", "-a", "v1", "-m", "release")
	g("tag", "release/one")
	old := g("rev-parse", "HEAD")
	g("commit", "--allow-empty", "-qm", "two")
	head := g("rev-parse", "HEAD")
	const lockPath = ".skm-lock.json"
	for _, ref := range []string{"v1", "release/one", old} {
		must(t, run([]string{"add", "test/repo@" + ref, "-s", "foo"}))
		if load(t, lockPath)["foo"].Commit != old {
			t.Fatal(ref)
		}
		must(t, run([]string{"install"}))
		must(t, run([]string{"update", "--dry-run", "foo"}))
		if load(t, lockPath)["foo"].Commit != old {
			t.Fatal("preview changed lock")
		}
		dest, e := os.Readlink(".agents/skills/foo")
		must(t, e)
		if !strings.Contains(dest, old) {
			t.Fatal(dest)
		}
		must(t, run([]string{"update", "foo"}))
		if load(t, lockPath)["foo"].Commit != head {
			t.Fatal("did not advance", ref)
		}
	}
	for _, args := range [][]string{{"add", "test/repo@missing"}, {"update", "--dry-run", "absent"}, {"install", "--dry-run"}} {
		if run(args) == nil {
			t.Fatal(args)
		}
	}
}
func TestReports(t *testing.T) {
	s := skills{"foo": {Source: "test/repo", Commit: strings.Repeat("a", 40)}}
	for _, tc := range []struct{ status, reason, want string }{
		{"pass", "valid", "signature=verified audit=audited"},
		{"missing", "unsigned", "signature=unsigned audit=not audited"},
		{"offline", "gpgverify_error", "signature=unknown audit=unavailable"},
		{"fail", "bad_email", "signature=unverified (bad_email) audit=WARNING \"demo\" fail CRITICAL https://skills.sh/test/repo/foo/security/demo"},
		{"private", "valid", "signature=verified audit=not checked (private or missing)"},
	} {
		mockChecks(t, tc.status, tc.reason)
		if got := assess(s)["foo"].String(); got != tc.want {
			t.Errorf("%s: %s", tc.status, got)
		}
	}
}
func TestReviewProgress(t *testing.T) {
	var out strings.Builder
	jobs := []*reviewBatch{{}, {}}
	runReviews(&out, jobs, []string{"sh", "-c", "cat >/dev/null; echo FAIL; echo review-reason"})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "AI 0.0% (0/2) elapsed 0s ETA --") || !strings.HasPrefix(lines[1], "AI 50.0% (1/2) elapsed ") || !strings.HasSuffix(lines[2], "ETA 0s") {
		t.Fatal(out.String())
	}
	for _, b := range jobs {
		if b.err != nil || b.verdict != "FAIL" || b.report != "review-reason" {
			t.Fatal("missing final report", b)
		}
	}
}

func TestDefaultGlobal(t *testing.T) {
	setup(t)
	put(t, "~/.config/skm/config.json", `{"defaultGlobal":true,"lockFile":"~/dotfiles/.skm-lock.json"}`)
	put(t, "src/one/SKILL.md", doc("one"))
	put(t, "src/two/SKILL.md", doc("two"))
	must(t, run([]string{"add", "./src/one"}))
	must(t, run([]string{"add", "--local", "./src/two"}))
	if err := run([]string{"-g", "remove", "--local", "one"}); err == nil {
		t.Fatal("accepted conflicting flags")
	}
	for path, name := range map[string]string{"~/dotfiles/.skm-lock.json": "one", ".skm-lock.json": "two"} {
		if s := load(t, path); len(s) != 1 || s[name].Source == "" {
			t.Fatal(path, s)
		}
	}
	for _, link := range []string{"~/.agents/skills/one", ".agents/skills/two"} {
		_, err := os.Stat(expand(link))
		must(t, err)
	}
}

func TestReviewETA(t *testing.T) {
	start := time.Now()
	p := reviewProgress{started: start, done: 1, total: 3, chars: []int{-1, 10, 10}, samples: []reviewSample{{10, 10 * time.Second}}, active: map[int]time.Time{1: start, 2: start.Add(3 * time.Second)}}
	for seconds, want := range map[int]string{7: "6s", 8: "5s", 9: "4s", 11: "-- (longest 11s)"} {
		if got := p.eta(start.Add(time.Duration(seconds) * time.Second)); got != want {
			t.Errorf("at %ds: got %s, want %s", seconds, got, want)
		}
	}
	p.total = 1 + reviewWorkers + 1
	p.chars = append(p.chars, make([]int, p.total-len(p.chars))...)
	if got := p.eta(start.Add(5 * time.Second)); got != "15s" {
		t.Fatal(got)
	}
	p.done = p.total
	if p.eta(start) != "0s" {
		t.Fatal("not finished")
	}
}
func TestReviewCommandFailure(t *testing.T) {
	var out strings.Builder
	b := &reviewBatch{}
	runReviews(&out, []*reviewBatch{b}, []string{"sh", "-c", "cat >/dev/null; echo rate-limit >&2; exit 2"})
	if b.err == nil || b.err.Error() != "exit status 2" || b.report != "rate-limit" || strings.Contains(out.String(), "rate-limit") {
		t.Fatal(out.String())
	}
}

func TestReviewSlowTail(t *testing.T) {
	start := time.Now()
	p := reviewProgress{started: start, done: 4, total: 5, chars: []int{-1, -1, -1, -1, 10},
		samples: []reviewSample{{10, 10 * time.Second}, {10, 10 * time.Second}, {10, 40 * time.Second}, {10, 60 * time.Second}},
		active:  map[int]time.Time{4: start}}
	for elapsed, want := range map[int]string{35: "15s", 36: "14s", 45: "15s", 59: "1s", 61: "-- (longest 1m1s)"} {
		if got := p.eta(start.Add(time.Duration(elapsed) * time.Second)); got != want {
			t.Errorf("at %ds got %s, want %s", elapsed, got, want)
		}
	}
}

func TestLinearReviewETA(t *testing.T) {
	start := time.Now()
	samples := []reviewSample{{100, 12 * time.Second}, {200, 14 * time.Second}, {300, 16 * time.Second}}
	intercept, slope := fitReviewTime(samples)
	if intercept != float64(10*time.Second) || slope != float64(20*time.Millisecond) {
		t.Fatal(intercept, slope)
	}
	p := reviewProgress{done: 3, total: 5, chars: []int{-1, -1, -1, 500, 1000}, samples: samples, active: map[int]time.Time{3: start, 4: start}}
	if got := p.eta(start.Add(18 * time.Second)); got != "12s" {
		t.Fatal(got)
	}
	delete(p.active, 4)
	if got := p.eta(start.Add(18 * time.Second)); got != "30s" {
		t.Fatal(got)
	}
	samples[0].duration = 20 * time.Second
	if _, slope := fitReviewTime(samples); slope != 0 {
		t.Fatal("expected mean for negative slope")
	}
	a := reviewBatch{Skill: "あ", Files: []reviewFile{{Text: "漢字"}}}
	if a.inputChars() != utf8.RuneCountInString(reviewPrompt)+3 {
		t.Fatal("expected characters, not bytes")
	}
}
