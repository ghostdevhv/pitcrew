package creds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ghostdevhv/pitcrew/internal/config"
)

// Paths of the agent-only files inside a profile.
type Paths struct {
	Dir, AWSConfig, AWSCredentials, Kubeconfig string
}

// PathsFor returns the agent credential paths for a profile.
func PathsFor(p *config.Profile) Paths {
	d := filepath.Join(p.Dir, "creds")
	return Paths{d, filepath.Join(d, "aws-config"), filepath.Join(d, "aws-credentials"), filepath.Join(d, "kubeconfig")}
}

// Report summarizes a build. It contains names only, never secret values.
type Report struct {
	AWSProfiles, AWSSupporting, AWSSessions []string
	KubeContexts                            []string
	Warnings                                []string
}

func sourceAWSFiles() (string, string) {
	home, _ := os.UserHomeDir()
	cfg := os.Getenv("AWS_CONFIG_FILE")
	if cfg == "" {
		cfg = filepath.Join(home, ".aws", "config")
	}
	cred := os.Getenv("AWS_SHARED_CREDENTIALS_FILE")
	if cred == "" {
		cred = filepath.Join(home, ".aws", "credentials")
	}
	return cfg, cred
}

// Build writes agent-only AWS config/credentials and kubeconfig into <profile>/creds.
// kubectlPath is the real kubectl binary (not the guard wrapper).
func Build(p *config.Profile, kubectlPath string) (Report, error) {
	var rep Report
	paths := PathsFor(p)
	if err := os.MkdirAll(paths.Dir, 0o700); err != nil {
		return rep, err
	}
	_ = os.Chmod(paths.Dir, 0o700)

	// AWS
	if len(p.Guards.AllowedAWSProfiles) > 0 {
		cfgPath, credPath := sourceAWSFiles()
		cfgData, err := os.ReadFile(cfgPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return rep, err
		}
		credData, err := os.ReadFile(credPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return rep, err
		}
		res, err := FilterAWS(string(cfgData), string(credData), p.Guards.AllowedAWSProfiles)
		if err != nil {
			return rep, err
		}
		if hits := blockedInAWS(res.Config+res.Credentials, p.Guards.BlockedPatterns); len(hits) > 0 {
			return rep, fmt.Errorf("refusing to write agent AWS config: kept sections match blocked patterns %v "+
				"(an allowed profile may depend on a production profile via source_profile)", hits)
		}
		if err := writePrivate(paths.AWSConfig, res.Config); err != nil {
			return rep, err
		}
		if err := writePrivate(paths.AWSCredentials, res.Credentials); err != nil {
			return rep, err
		}
		rep.AWSProfiles, rep.AWSSupporting, rep.AWSSessions = res.Profiles, res.Supporting, res.Sessions
		for _, s := range res.Supporting {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf(
				"AWS profile %q was kept because an allowed profile uses it as source_profile; the guard still refuses it by name", s))
		}
	}

	// Kubernetes
	if len(p.Guards.AllowedKubeContexts) > 0 {
		if kubectlPath == "" {
			return rep, errors.New("kubectl not found; cannot build the agent kubeconfig")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, kubectlPath, "config", "view", "--raw", "-o", "json").Output()
		if err != nil {
			return rep, fmt.Errorf("kubectl config view: %w", err)
		}
		res, err := FilterKube(out, p.Guards.AllowedKubeContexts, p.Guards.AllowedAWSProfiles)
		if err != nil {
			return rep, err
		}
		if hits := blockedInKube(res.JSON, p.Guards.BlockedPatterns); len(hits) > 0 {
			return rep, fmt.Errorf("refusing to write agent kubeconfig: kept contexts, clusters or users match blocked patterns %v", hits)
		}
		if err := writePrivate(paths.Kubeconfig, string(res.JSON)); err != nil {
			return rep, err
		}
		rep.KubeContexts = res.Contexts
		rep.Warnings = append(rep.Warnings, res.Warnings...)
	}
	return rep, nil
}

func writePrivate(path, data string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(data), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var secretKey = regexp.MustCompile(`(?i)^\s*(aws_secret_access_key|aws_session_token|aws_security_token|aws_access_key_id)\s*=`)

// blockedInAWS checks the kept AWS text, ignoring secret values.
func blockedInAWS(text string, patterns []*regexp.Regexp) []string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if !secretKey.MatchString(l) {
			lines = append(lines, l)
		}
	}
	return matches(strings.Join(lines, "\n"), patterns)
}

// blockedInKube checks names, server URLs and exec arguments, not certificate or token data.
func blockedInKube(kubeJSON []byte, patterns []*regexp.Regexp) []string {
	var doc struct {
		Contexts []struct {
			Name    string `json:"name"`
			Context struct {
				Cluster, User, Namespace string
			} `json:"context"`
		} `json:"contexts"`
		Clusters []struct {
			Name    string `json:"name"`
			Cluster struct {
				Server string `json:"server"`
			} `json:"cluster"`
		} `json:"clusters"`
		Users []struct {
			Name string `json:"name"`
			User struct {
				Exec *struct {
					Command string   `json:"command"`
					Args    []string `json:"args"`
					Env     []struct{ Name, Value string }
				} `json:"exec"`
			} `json:"user"`
		} `json:"users"`
	}
	_ = json.Unmarshal(kubeJSON, &doc)
	var parts []string
	for _, c := range doc.Contexts {
		parts = append(parts, c.Name, c.Context.Cluster, c.Context.User, c.Context.Namespace)
	}
	for _, c := range doc.Clusters {
		parts = append(parts, c.Name, c.Cluster.Server)
	}
	for _, u := range doc.Users {
		parts = append(parts, u.Name)
		if u.User.Exec != nil {
			parts = append(parts, u.User.Exec.Command)
			parts = append(parts, u.User.Exec.Args...)
			for _, e := range u.User.Exec.Env {
				parts = append(parts, e.Name+"="+e.Value)
			}
		}
	}
	return matches(strings.Join(parts, "\n"), patterns)
}

func matches(text string, patterns []*regexp.Regexp) []string {
	var hits []string
	for _, p := range patterns {
		if p.MatchString(text) {
			hits = append(hits, strings.TrimPrefix(p.String(), "(?i)"))
		}
	}
	return hits
}

// stripped are variables removed from an agent's environment: ambient credentials and
// pointers to the owner's full config.
var stripped = []string{
	"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN",
	"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE",
	"KUBECONFIG", "PITCREW_PROFILE",
}

// AgentEnv returns the environment an agent should run with.
func AgentEnv(p *config.Profile, guardsDir string, base []string) ([]string, error) {
	paths := PathsFor(p)
	var env []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, s := range stripped {
			if k == s {
				drop = true
				break
			}
		}
		if k == "PATH" {
			continue
		}
		if !drop {
			env = append(env, kv)
		}
	}
	env = append(env, "PATH="+guardsDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	env = append(env, "PITCREW_PROFILE="+p.Dir)
	if len(p.Guards.AllowedAWSProfiles) > 0 {
		if _, err := os.Stat(paths.AWSConfig); err != nil {
			return nil, errors.New("agent AWS config missing; run `pitcrew creds`")
		}
		env = append(env, "AWS_CONFIG_FILE="+paths.AWSConfig, "AWS_SHARED_CREDENTIALS_FILE="+paths.AWSCredentials)
	} else {
		env = append(env, "AWS_CONFIG_FILE=/dev/null", "AWS_SHARED_CREDENTIALS_FILE=/dev/null")
	}
	if len(p.Guards.AllowedKubeContexts) > 0 {
		if _, err := os.Stat(paths.Kubeconfig); err != nil {
			return nil, errors.New("agent kubeconfig missing; run `pitcrew creds`")
		}
		env = append(env, "KUBECONFIG="+paths.Kubeconfig)
	} else {
		env = append(env, "KUBECONFIG=/dev/null")
	}
	return env, nil
}
