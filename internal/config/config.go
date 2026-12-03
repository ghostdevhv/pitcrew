// Package config loads and validates a company profile (pitcrew.toml).
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Tiers are the model tiers roles refer to. Profiles map them to real models per harness.
var Tiers = []string{"deep", "strong", "standard", "fast"}

// DefaultGuardedTools are the CLIs whose calls are checked by the prod guard.
var DefaultGuardedTools = []string{
	"aws", "kubectl", "helm", "argocd", "terraform", "tofu", "eksctl",
	"gcloud", "az", "k9s", "kubectx", "kubens", "stern", "pulumi",
}

// File is the on-disk shape of pitcrew.toml.
type File struct {
	Profile struct {
		Name string `toml:"name"`
	} `toml:"profile"`
	Harness struct {
		Primary   string   `toml:"primary"`
		Fallbacks []string `toml:"fallbacks"`
	} `toml:"harness"`
	Models map[string]map[string]string `toml:"models"`
	Guards struct {
		AllowedAWSProfiles  []string `toml:"allowed_aws_profiles"`
		AllowedKubeContexts []string `toml:"allowed_kube_contexts"`
		BlockedPatterns     []string `toml:"blocked_patterns"`
		GuardedTools        []string `toml:"guarded_tools"`
		AuditLog            string   `toml:"audit_log"`
	} `toml:"guards"`
	LeakGuard struct {
		BlockedTerms []string `toml:"blocked_terms"`
	} `toml:"leak_guard"`
	Context   map[string]any `toml:"context"`
	Tracker   map[string]any `toml:"tracker"`
	Chat      map[string]any `toml:"chat"`
	Approvals map[string]any `toml:"approvals"`
}

// Guards is the validated guard policy.
type Guards struct {
	AllowedAWSProfiles  []string
	AllowedKubeContexts []string
	BlockedPatterns     []*regexp.Regexp
	GuardedTools        []string
	AuditLog            string
}

// Profile is a validated company profile.
type Profile struct {
	Dir    string
	File   File
	Guards Guards
}

// ModelFor resolves a role's tier to a concrete model for a harness.
func (p *Profile) ModelFor(harness, tier string) (string, error) {
	m, ok := p.File.Models[harness][tier]
	if !ok || m == "" {
		return "", fmt.Errorf("no model for tier %q under [models.%s]", tier, harness)
	}
	return m, nil
}

// PointerPath is where `pitcrew init` records the active profile directory.
func PointerPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "pitcrew", "profile")
}

// Expand expands ~ and environment variables in a path.
func Expand(p string) string {
	p = os.ExpandEnv(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

// ResolveDir finds the profile directory from: explicit arg, $PITCREW_PROFILE, or the pointer file.
func ResolveDir(explicit string) (string, error) {
	candidates := []string{explicit, os.Getenv("PITCREW_PROFILE")}
	if b, err := os.ReadFile(PointerPath()); err == nil {
		candidates = append(candidates, strings.TrimSpace(string(b)))
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		d, err := filepath.Abs(Expand(c))
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(filepath.Join(d, "pitcrew.toml")); err != nil {
			return "", fmt.Errorf("no pitcrew.toml in %s", d)
		}
		return d, nil
	}
	return "", errors.New("no profile: pass --profile, set PITCREW_PROFILE, or run `pitcrew init`")
}

// Load reads and validates the profile.
func Load(explicit string) (*Profile, error) {
	dir, err := ResolveDir(explicit)
	if err != nil {
		return nil, err
	}
	var f File
	if _, err := toml.DecodeFile(filepath.Join(dir, "pitcrew.toml"), &f); err != nil {
		return nil, fmt.Errorf("parse pitcrew.toml: %w", err)
	}
	var problems []string
	if f.Profile.Name == "" {
		problems = append(problems, "[profile] name is required")
	}
	if f.Harness.Primary == "" {
		f.Harness.Primary = "claude-code"
	}
	if _, ok := f.Models[f.Harness.Primary]; !ok {
		problems = append(problems, fmt.Sprintf("[models.%s] is required for the primary harness", f.Harness.Primary))
	}
	for h, tiers := range f.Models {
		var missing []string
		for _, t := range Tiers {
			if tiers[t] == "" {
				missing = append(missing, t)
			}
		}
		if len(missing) > 0 {
			problems = append(problems, fmt.Sprintf("[models.%s] missing tiers: %s", h, strings.Join(missing, ", ")))
		}
	}
	g := Guards{
		AllowedAWSProfiles:  f.Guards.AllowedAWSProfiles,
		AllowedKubeContexts: f.Guards.AllowedKubeContexts,
		GuardedTools:        f.Guards.GuardedTools,
		AuditLog:            Expand(f.Guards.AuditLog),
	}
	if len(g.GuardedTools) == 0 {
		g.GuardedTools = DefaultGuardedTools
	}
	if f.Guards.AuditLog == "" {
		g.AuditLog = Expand("~/.local/state/pitcrew/audit.log")
	}
	if len(f.Guards.BlockedPatterns) == 0 {
		problems = append(problems, "[guards] blocked_patterns must list your production identifiers")
	}
	for _, p := range f.Guards.BlockedPatterns {
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			problems = append(problems, fmt.Sprintf("[guards] bad blocked_patterns regex %q: %v", p, err))
			continue
		}
		g.BlockedPatterns = append(g.BlockedPatterns, re)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid profile %s:\n  - %s", dir, strings.Join(problems, "\n  - "))
	}
	return &Profile{Dir: dir, File: f, Guards: g}, nil
}

//go:embed template.toml
var Template []byte

// NewProfileDir writes a starter profile into dir. It refuses to overwrite an existing one.
func NewProfileDir(dir string) error {
	dir = Expand(dir)
	dst := filepath.Join(dir, "pitcrew.toml")
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("%s already exists", dst)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills"), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("build/\ncreds/\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(dst, Template, 0o600)
}
