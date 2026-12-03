package creds

import (
	"encoding/json"
	"fmt"
	"sort"
)

// KubeResult describes what was kept.
type KubeResult struct {
	JSON     []byte
	Contexts []string
	Warnings []string
}

// FilterKube keeps only allowed contexts (and the clusters and users they reference) from a
// kubeconfig, given as JSON (`kubectl config view --raw -o json`). The output is a valid
// kubeconfig in JSON form.
func FilterKube(kubeJSON []byte, allowed []string, allowedAWSProfiles []string) (KubeResult, error) {
	var res KubeResult
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(kubeJSON, &doc); err != nil {
		return res, fmt.Errorf("parse kubeconfig: %w", err)
	}
	list := func(key string) ([]map[string]json.RawMessage, error) {
		var items []map[string]json.RawMessage
		if raw, ok := doc[key]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
		}
		return items, nil
	}
	nameOf := func(m map[string]json.RawMessage) string {
		var n string
		_ = json.Unmarshal(m["name"], &n)
		return n
	}
	contexts, err := list("contexts")
	if err != nil {
		return res, err
	}
	clusters, err := list("clusters")
	if err != nil {
		return res, err
	}
	users, err := list("users")
	if err != nil {
		return res, err
	}

	needCluster, needUser := map[string]bool{}, map[string]bool{}
	var keptCtx []map[string]json.RawMessage
	for _, c := range contexts {
		n := nameOf(c)
		if !globAny(n, allowed) {
			continue
		}
		var body struct {
			Cluster string `json:"cluster"`
			User    string `json:"user"`
		}
		_ = json.Unmarshal(c["context"], &body)
		needCluster[body.Cluster], needUser[body.User] = true, true
		keptCtx = append(keptCtx, c)
		res.Contexts = append(res.Contexts, n)
	}
	if len(keptCtx) == 0 {
		return res, fmt.Errorf("none of the allowed kube contexts %v exist in your kubeconfig", allowed)
	}
	filter := func(items []map[string]json.RawMessage, need map[string]bool) []map[string]json.RawMessage {
		var out []map[string]json.RawMessage
		for _, it := range items {
			if need[nameOf(it)] {
				out = append(out, it)
			}
		}
		return out
	}
	keptClusters := filter(clusters, needCluster)
	keptUsers := filter(users, needUser)

	// Warn when a kept user authenticates through an AWS profile that is not allowed.
	// That user will simply fail (the profile is absent from the agent AWS config), which is safe.
	for _, u := range keptUsers {
		var body struct {
			User struct {
				Exec *struct {
					Args []string `json:"args"`
					Env  []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"env"`
				} `json:"exec"`
			} `json:"user"`
		}
		_ = json.Unmarshal(u["user"], &body.User)
		if body.User.Exec == nil {
			continue
		}
		var profiles []string
		for i, a := range body.User.Exec.Args {
			if a == "--profile" && i+1 < len(body.User.Exec.Args) {
				profiles = append(profiles, body.User.Exec.Args[i+1])
			}
		}
		for _, e := range body.User.Exec.Env {
			if e.Name == "AWS_PROFILE" {
				profiles = append(profiles, e.Value)
			}
		}
		for _, p := range profiles {
			if !globAny(p, allowedAWSProfiles) {
				res.Warnings = append(res.Warnings, fmt.Sprintf(
					"kube user %q authenticates with AWS profile %q, which is not allowed; that context will fail to authenticate",
					nameOf(u), p))
			}
		}
	}

	current := ""
	var cur string
	_ = json.Unmarshal(doc["current-context"], &cur)
	if globAny(cur, allowed) {
		current = cur
	} else {
		sort.Strings(res.Contexts)
		current = res.Contexts[0]
	}

	out := map[string]any{
		"apiVersion":      "v1",
		"kind":            "Config",
		"preferences":     map[string]any{},
		"current-context": current,
		"contexts":        keptCtx,
		"clusters":        keptClusters,
		"users":           keptUsers,
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return res, err
	}
	res.JSON = b
	sort.Strings(res.Contexts)
	return res, nil
}
