// Package leakcheck stops secrets and company content from being committed to the core repo.
package leakcheck

import (
	"bufio"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var secretPatterns = map[string]*regexp.Regexp{
	"AWS access key":       regexp.MustCompile(`\b(AKIA|ASIA|AGPA|AIDA|AROA)[A-Z0-9]{16}\b`),
	"private key":          regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
	"GitHub token":         regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36}\b|\bgithub_pat_[A-Za-z0-9_]{60,}\b`),
	"Slack token":          regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}\b`),
	"Anthropic key":        regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}\b`),
	"OpenAI key":           regexp.MustCompile(`\bsk-(proj-)?[A-Za-z0-9_-]{32,}\b`),
	"Google API key":       regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`),
	"JWT":                  regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
	"AWS account ID (12d)": regexp.MustCompile(`\b\d{12}\b`),
}

// Finding is one problem in the staged diff.
type Finding struct {
	File, Kind, Line string
}

// Staged scans added lines of the staged diff in repoDir.
func Staged(repoDir string, terms []string) ([]Finding, error) {
	out, err := exec.Command("git", "-C", repoDir, "diff", "--cached", "-U0", "--no-color").Output()
	if err != nil {
		return nil, fmt.Errorf("git diff: %w", err)
	}
	return Scan(string(out), terms), nil
}

// Scan checks the added lines of a unified diff.
func Scan(diff string, terms []string) []Finding {
	var findings []Finding
	file := ""
	sc := bufio.NewScanner(strings.NewReader(diff))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		l := sc.Text()
		if strings.HasPrefix(l, "+++ ") {
			file = strings.TrimPrefix(strings.TrimPrefix(l, "+++ "), "b/")
			continue
		}
		if !strings.HasPrefix(l, "+") || strings.HasPrefix(l, "+++") {
			continue
		}
		added := l[1:]
		if strings.HasSuffix(file, "go.sum") {
			continue // hashes, not secrets
		}
		for kind, re := range secretPatterns {
			if re.MatchString(added) {
				findings = append(findings, Finding{file, kind, trim(added)})
			}
		}
		low := strings.ToLower(added)
		for _, t := range terms {
			if t != "" && strings.Contains(low, strings.ToLower(t)) {
				findings = append(findings, Finding{file, "company term", trim(added)})
				break
			}
		}
	}
	return findings
}

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 100 {
		return s[:100] + "…"
	}
	return s
}
