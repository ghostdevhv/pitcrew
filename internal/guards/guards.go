// Package guards is the harness-independent prod protection.
//
// Policy (allow-list):
//  1. A command that uses a guarded tool (aws, kubectl, helm, ...) and mentions any
//     blocked pattern is refused.
//  2. aws: the profile (--profile or AWS_PROFILE) must be allowed. No profile at all is
//     refused, so the "default" profile is never used by accident.
//  3. kubectl / helm / k9s / stern / kubectx / kubens: the context (--context,
//     --kube-context, or the kubeconfig's current-context) must be allowed.
package guards

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ghostdevhv/pitcrew/internal/config"
)

// Decision is the outcome of a check.
type Decision struct {
	Allowed bool
	Reason  string
}

var allow = Decision{true, "ok"}

func deny(format string, args ...any) Decision {
	return Decision{false, fmt.Sprintf(format, args...)}
}

var kubeTools = map[string]bool{"kubectl": true, "helm": true, "k9s": true, "stern": true, "kubectx": true, "kubens": true}

var infoOnly = map[string]bool{"--version": true, "-v": true, "help": true, "--help": true, "-h": true}

var prefixCmds = map[string]bool{
	"sudo": true, "env": true, "time": true, "nice": true, "nohup": true, "exec": true,
	"command": true, "xargs": true, "watch": true, "timeout": true,
}

// Checker evaluates commands against a guard policy.
type Checker struct {
	G config.Guards
	// CurrentKubeContext returns the kubeconfig's current context. Replaceable in tests.
	CurrentKubeContext func(env map[string]string) string
	// Getenv reads the process environment. Replaceable in tests.
	Getenv func(string) string
}

// New returns a Checker using the real environment and kubectl.
func New(g config.Guards) *Checker {
	return &Checker{G: g, CurrentKubeContext: realCurrentKubeContext, Getenv: os.Getenv}
}

func matchAny(name string, patterns []string) bool {
	if name == "" {
		return false
	}
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

func flagValue(args []string, names ...string) string {
	for i, a := range args {
		for _, n := range names {
			if a == n && i+1 < len(args) {
				return args[i+1]
			}
			if strings.HasPrefix(a, n+"=") {
				return strings.SplitN(a, "=", 2)[1]
			}
		}
	}
	return ""
}

// CheckInvocation checks one tool call: tool name, its arguments, and inline env assignments.
func (c *Checker) CheckInvocation(tool string, args []string, env map[string]string) Decision {
	parts := append([]string{tool}, args...)
	for k, v := range env {
		parts = append(parts, k+"="+v)
	}
	joined := strings.Join(parts, " ")
	for _, re := range c.G.BlockedPatterns {
		if re.MatchString(joined) {
			return deny("'%s' command matches blocked pattern /%s/", tool, strings.TrimPrefix(re.String(), "(?i)"))
		}
	}
	if len(args) == 1 && infoOnly[args[0]] {
		return allow // `kubectl version`, `aws --version`, `helm help`: no account or cluster touched
	}
	if tool == "aws" {
		profile := flagValue(args, "--profile")
		if profile == "" {
			profile = env["AWS_PROFILE"]
		}
		if profile == "" {
			profile = c.Getenv("AWS_PROFILE")
		}
		if profile == "" {
			return deny("aws needs an explicit allowed profile (--profile or AWS_PROFILE); the default profile is never used")
		}
		if !matchAny(profile, c.G.AllowedAWSProfiles) {
			return deny("aws profile '%s' is not in allowed_aws_profiles", profile)
		}
	}
	if kubeTools[tool] {
		ctx := flagValue(args, "--context", "--kube-context")
		if ctx == "" {
			ctx = c.CurrentKubeContext(env)
		}
		if ctx == "" {
			return deny("%s: could not determine the kube context; pass --context", tool)
		}
		if !matchAny(ctx, c.G.AllowedKubeContexts) {
			return deny("kube context '%s' is not in allowed_kube_contexts", ctx)
		}
	}
	return allow
}

// CheckCommand checks a full shell command string, as a harness would run it.
func (c *Checker) CheckCommand(command string) Decision {
	guarded := map[string]bool{}
	for _, t := range c.G.GuardedTools {
		guarded[t] = true
	}
	foundTool := false
	for _, seg := range segments(tokenize(command)) {
		env, tool, args := splitSegment(seg)
		if guarded[tool] {
			foundTool = true
			if d := c.CheckInvocation(tool, args, env); !d.Allowed {
				return d
			}
		}
	}
	// Nested forms (bash -c "...", scripts piped to sh): if a guarded tool name appears
	// anywhere together with a blocked pattern, refuse.
	mentions := foundTool
	if !mentions {
		for _, w := range strings.FieldsFunc(command, func(r rune) bool {
			return strings.ContainsRune(" \t\n'\"`;&|()$<>{}", r)
		}) {
			if guarded[filepath.Base(w)] {
				mentions = true
				break
			}
		}
	}
	if mentions {
		for _, re := range c.G.BlockedPatterns {
			if re.MatchString(command) {
				return deny("command mentions a guarded tool and matches /%s/", strings.TrimPrefix(re.String(), "(?i)"))
			}
		}
	}
	return allow
}

// --- shell parsing (deliberately simple; the nested-form check above is the backstop) ---

type token struct {
	text string
	op   bool
}

func tokenize(s string) []token {
	s = strings.ReplaceAll(s, "\\\n", " ")
	var toks []token
	var cur strings.Builder
	inTok := false
	flush := func() {
		if inTok {
			toks = append(toks, token{cur.String(), false})
			cur.Reset()
			inTok = false
		}
	}
	quote := rune(0)
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\\' && quote == '"' && i+1 < len(rs) {
				i++
				cur.WriteRune(rs[i])
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inTok = r, true
		case r == '\\' && i+1 < len(rs):
			i++
			cur.WriteRune(rs[i])
			inTok = true
		case r == ' ' || r == '\t':
			flush()
		case strings.ContainsRune(";&|()\n", r):
			flush()
			op := string(r)
			for i+1 < len(rs) && strings.ContainsRune(";&|", rs[i+1]) {
				i++
				op += string(rs[i])
			}
			toks = append(toks, token{op, true})
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	flush()
	return toks
}

func segments(toks []token) [][]string {
	var segs [][]string
	var cur []string
	for _, t := range toks {
		if t.op {
			if len(cur) > 0 {
				segs = append(segs, cur)
			}
			cur = nil
			continue
		}
		cur = append(cur, t.text)
	}
	if len(cur) > 0 {
		segs = append(segs, cur)
	}
	return segs
}

func isAssignment(t string) bool {
	k, _, ok := strings.Cut(t, "=")
	if !ok || k == "" || strings.HasPrefix(t, "-") {
		return false
	}
	for i, r := range k {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func splitSegment(seg []string) (map[string]string, string, []string) {
	env := map[string]string{}
	for i := 0; i < len(seg); i++ {
		t := seg[i]
		switch {
		case isAssignment(t):
			k, v, _ := strings.Cut(t, "=")
			env[k] = v
		case prefixCmds[filepath.Base(t)]:
			for i+1 < len(seg) && strings.HasPrefix(seg[i+1], "-") {
				i++
			}
		default:
			return env, filepath.Base(t), seg[i+1:]
		}
	}
	return env, "", nil
}

// --- real environment helpers ---

// GuardsDir is <repo>/guards/bin, derived from the running binary at <repo>/bin/pitcrew.
func GuardsDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "guards", "bin")
}

// RealBinary finds the real tool on PATH, skipping the guards directory.
func RealBinary(tool string) string {
	gdir := GuardsDir()
	if r, err := filepath.EvalSymlinks(gdir); err == nil {
		gdir = r
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		rd := dir
		if r, err := filepath.EvalSymlinks(dir); err == nil {
			rd = r
		}
		if rd == gdir {
			continue
		}
		p := filepath.Join(dir, tool)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

func realCurrentKubeContext(env map[string]string) string {
	kubectl := RealBinary("kubectl")
	if kubectl == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, kubectl, "config", "current-context")
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
