// Command pitcrew is the pitcrew CLI. It is also a multi-call binary: when invoked as
// a guarded tool name (aws, kubectl, ...) through a link in guards/bin, it checks the
// call against the prod guard and then runs the real tool.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ghostdevhv/pitcrew/internal/audit"
	"github.com/ghostdevhv/pitcrew/internal/config"
	"github.com/ghostdevhv/pitcrew/internal/generate"
	"github.com/ghostdevhv/pitcrew/internal/guards"
	"github.com/ghostdevhv/pitcrew/internal/leakcheck"
)

const version = "0.1.0"

func main() {
	name := filepath.Base(os.Args[0])
	if name != "pitcrew" && isGuardedName(name) {
		os.Exit(runWrapper(name, os.Args[1:]))
	}
	if len(os.Args) < 2 {
		usage()
		os.Exit(64)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var code int
	switch cmd {
	case "init":
		code = cmdInit(args)
	case "generate":
		code = cmdGenerate(args)
	case "profile":
		code = cmdProfile(args)
	case "check":
		code = cmdCheck(args)
	case "hook":
		code = cmdHook()
	case "leakcheck":
		code = cmdLeakcheck(args)
	case "doctor":
		code = cmdDoctor(args)
	case "version", "--version":
		fmt.Println("pitcrew", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "pitcrew: unknown command %q\n", cmd)
		usage()
		code = 64
	}
	os.Exit(code)
}

func usage() {
	fmt.Fprint(os.Stderr, `pitcrew `+version+`

Usage:
  pitcrew profile new <dir>        create a starter profile (company config) to edit
  pitcrew init --profile <dir>     validate a profile, make it active, link guards, generate files
  pitcrew generate [--profile <dir>] [--out <dir>]
                                generate Claude Code files (default: <profile>/build/claude-code)
  pitcrew check "<command>"        dry-run the prod guard against a shell command
  pitcrew doctor                   check tools, profile, guards and hooks
  pitcrew leakcheck                scan staged changes for secrets and company terms (pre-commit)
  pitcrew hook                     Claude Code PreToolUse hook (reads JSON on stdin)
  pitcrew version
`)
}

// coreRoot is the repo root: the binary lives at <root>/bin/pitcrew.
func coreRoot() string {
	exe, err := os.Executable()
	if err != nil {
		fail("cannot locate binary: %v", err)
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(filepath.Dir(exe))
}

func crewBinary() string { return filepath.Join(coreRoot(), "bin", "pitcrew") }

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "pitcrew: "+format+"\n", args...)
	os.Exit(1)
}

func isGuardedName(name string) bool {
	for _, t := range config.DefaultGuardedTools {
		if t == name {
			return true
		}
	}
	return false
}

// --- guard entry points ---

func runWrapper(tool string, args []string) int {
	cmdline := strings.Join(append([]string{tool}, args...), " ")
	p, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "pitcrew guard: %v; refusing to run %s\n", err, tool)
		return 126
	}
	d := guards.New(p.Guards).CheckInvocation(tool, args, map[string]string{})
	audit.Write(p.Guards.AuditLog, "wrapper", cmdline, d.Allowed, d.Reason)
	if !d.Allowed {
		fmt.Fprintf(os.Stderr, "pitcrew guard: refused: %s\n", d.Reason)
		return 126
	}
	real := guards.RealBinary(tool)
	if real == "" {
		fmt.Fprintf(os.Stderr, "pitcrew guard: real %q not found on PATH\n", tool)
		return 127
	}
	if err := syscall.Exec(real, append([]string{real}, args...), os.Environ()); err != nil {
		fmt.Fprintf(os.Stderr, "pitcrew guard: exec %s: %v\n", real, err)
		return 126
	}
	return 0
}

func cmdHook() int {
	var payload struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&payload); err != nil {
		fmt.Fprintln(os.Stderr, "pitcrew guard: could not parse hook input; blocking to be safe")
		return 2
	}
	if payload.ToolName != "Bash" {
		return 0
	}
	p, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "pitcrew guard: %v; blocking to be safe\n", err)
		return 2
	}
	d := guards.New(p.Guards).CheckCommand(payload.ToolInput.Command)
	audit.Write(p.Guards.AuditLog, "hook", payload.ToolInput.Command, d.Allowed, d.Reason)
	if !d.Allowed {
		fmt.Fprintf(os.Stderr, "Blocked by pitcrew prod guard: %s. Do not retry or work around this; "+
			"escalate to the owner if the task needs it.\n", d.Reason)
		return 2
	}
	return 0
}

func cmdCheck(args []string) int {
	if len(args) == 0 {
		fail(`usage: pitcrew check "<command>"`)
	}
	p, err := config.Load("")
	if err != nil {
		fail("%v", err)
	}
	d := guards.New(p.Guards).CheckCommand(strings.Join(args, " "))
	if d.Allowed {
		fmt.Println("ALLOW")
		return 0
	}
	fmt.Println("BLOCK:", d.Reason)
	return 1
}

// --- setup commands ---

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	profile := fs.String("profile", "", "profile directory (contains pitcrew.toml)")
	_ = fs.Parse(args)
	if *profile == "" {
		fail("init needs --profile <dir>")
	}
	p, err := config.Load(*profile)
	if err != nil {
		fail("%v", err)
	}
	fmt.Printf("✓ profile %q is valid (%s)\n", p.File.Profile.Name, p.Dir)

	ptr := config.PointerPath()
	if err := os.MkdirAll(filepath.Dir(ptr), 0o700); err != nil {
		fail("%v", err)
	}
	if err := os.WriteFile(ptr, []byte(p.Dir+"\n"), 0o600); err != nil {
		fail("%v", err)
	}
	fmt.Printf("✓ active profile recorded in %s\n", ptr)

	gdir := filepath.Join(coreRoot(), "guards", "bin")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		fail("%v", err)
	}
	for _, t := range p.Guards.GuardedTools {
		link := filepath.Join(gdir, t)
		_ = os.Remove(link)
		if err := os.Symlink(filepath.Join("..", "..", "bin", "pitcrew"), link); err != nil {
			fail("link %s: %v", link, err)
		}
	}
	fmt.Printf("✓ guard links for %d tools in %s\n", len(p.Guards.GuardedTools), gdir)

	if out, err := exec.Command("git", "-C", coreRoot(), "config", "core.hooksPath", "hooks").CombinedOutput(); err != nil {
		fmt.Printf("! could not set the core repo's pre-commit hook: %s\n", strings.TrimSpace(string(out)))
	} else {
		fmt.Println("✓ leak-check pre-commit hook enabled for the core repo")
	}

	return cmdGenerate([]string{"--profile", p.Dir})
}

func cmdGenerate(args []string) int {
	fs := flag.NewFlagSet("generate", flag.ExitOnError)
	profile := fs.String("profile", "", "profile directory")
	out := fs.String("out", "", "output directory (default <profile>/build/claude-code)")
	_ = fs.Parse(args)
	p, err := config.Load(*profile)
	if err != nil {
		fail("%v", err)
	}
	dst := *out
	if dst == "" {
		dst = filepath.Join(p.Dir, "build", "claude-code")
	}
	files, err := generate.ClaudeCode(coreRoot(), p, dst, crewBinary())
	if err != nil {
		fail("generate: %v", err)
	}
	fmt.Printf("✓ generated %d Claude Code files in %s\n", len(files), dst)
	return 0
}

func cmdLeakcheck(args []string) int {
	var terms []string
	if p, err := config.Load(""); err == nil {
		terms = p.File.LeakGuard.BlockedTerms
	} else {
		fmt.Fprintln(os.Stderr, "pitcrew leakcheck: no active profile; checking secrets only, not company terms")
	}
	findings, err := leakcheck.Staged(coreRoot(), terms)
	if err != nil {
		fail("%v", err)
	}
	if len(findings) == 0 {
		return 0
	}
	fmt.Fprintln(os.Stderr, "✗ commit blocked: possible secrets or company content in the core repo:")
	for _, f := range findings {
		fmt.Fprintf(os.Stderr, "  %s  [%s]  %s\n", f.File, f.Kind, f.Line)
	}
	fmt.Fprintln(os.Stderr, "Move company-specific content to the profile. Bypass only if you are sure: git commit --no-verify")
	return 1
}

func cmdDoctor(args []string) int {
	ok := true
	check := func(good bool, msg string) {
		mark := "✓"
		if !good {
			mark, ok = "✗", false
		}
		fmt.Printf("%s %s\n", mark, msg)
	}
	p, err := config.Load("")
	check(err == nil, fmt.Sprintf("profile: %v", errOr(err, func() string { return p.Dir })))
	for _, t := range []string{"git", "gh", "claude"} {
		_, lerr := exec.LookPath(t)
		check(lerr == nil, "tool on PATH: "+t)
	}
	for _, t := range []string{"opencode", "codex"} {
		if _, lerr := exec.LookPath(t); lerr == nil {
			fmt.Println("✓ optional tool on PATH:", t)
		} else {
			fmt.Println("- optional tool not installed:", t)
		}
	}
	if p != nil {
		c := guards.New(p.Guards)
		probe := "kubectl --context __pitcrew_selftest_unlisted__ get ns"
		check(!c.CheckCommand(probe).Allowed, "guard blocks an unlisted kube context")
		check(!c.CheckCommand("aws s3 ls --profile __pitcrew_selftest_unlisted__").Allowed, "guard blocks an unlisted AWS profile")
		gdir := filepath.Join(coreRoot(), "guards", "bin")
		_, lerr := os.Lstat(filepath.Join(gdir, "kubectl"))
		check(lerr == nil, "guard links present in "+gdir)
		_, serr := os.Stat(filepath.Join(p.Dir, "build", "claude-code", ".claude", "settings.json"))
		check(serr == nil, "generated Claude Code files present")
	}
	hp, _ := exec.Command("git", "-C", coreRoot(), "config", "core.hooksPath").Output()
	check(strings.TrimSpace(string(hp)) == "hooks", "leak-check pre-commit hook enabled in the core repo")
	if !ok {
		return 1
	}
	return 0
}

func errOr(err error, f func() string) string {
	if err != nil {
		return err.Error()
	}
	return f()
}

func cmdProfile(args []string) int {
	if len(args) != 2 || args[0] != "new" {
		fail("usage: pitcrew profile new <dir>")
	}
	if err := config.NewProfileDir(args[1]); err != nil {
		fail("%v", err)
	}
	dir := config.Expand(args[1])
	fmt.Printf("✓ created %s/pitcrew.toml\n", dir)
	fmt.Println("Next:")
	fmt.Println("  1. Edit it: allow-list your non-production AWS profiles and kube contexts,")
	fmt.Println("     list production patterns, and add your company's leak-check terms.")
	fmt.Printf("  2. pitcrew init --profile %s\n", dir)
	fmt.Println("  3. pitcrew doctor")
	return 0
}
