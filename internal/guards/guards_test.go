package guards

import (
	"regexp"
	"testing"

	"github.com/ghostdevhv/pitcrew/internal/config"
)

func testChecker(currentCtx string, envProfile string) *Checker {
	g := config.Guards{
		AllowedAWSProfiles:  []string{"acme-staging", "acme-predeploy"},
		AllowedKubeContexts: []string{"staging-*", "predeploy-*"},
		BlockedPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\bprod\b`),
			regexp.MustCompile(`(?i)production`),
			regexp.MustCompile(`(?i)acme-prod-`),
		},
		GuardedTools: config.DefaultGuardedTools,
	}
	return &Checker{
		G:                  g,
		CurrentKubeContext: func(map[string]string) string { return currentCtx },
		Getenv: func(k string) string {
			if k == "AWS_PROFILE" {
				return envProfile
			}
			return ""
		},
	}
}

func TestCheckCommand(t *testing.T) {
	cases := []struct {
		name, cmd, currentCtx, envProfile string
		want                              bool
	}{
		// allowed
		{"aws allowed profile flag", "aws s3 ls --profile acme-staging", "", "", true},
		{"aws allowed profile =", "aws s3 ls --profile=acme-predeploy", "", "", true},
		{"aws inline env", "AWS_PROFILE=acme-staging aws sts get-caller-identity", "", "", true},
		{"aws process env", "aws sts get-caller-identity", "", "acme-staging", true},
		{"kubectl allowed context", "kubectl --context staging-east get pods", "", "", true},
		{"kubectl current ctx allowed", "kubectl get pods -A", "predeploy-west", "", true},
		{"non-guarded mentions prod", `git commit -m "fix prod alert"`, "", "", true},
		{"grep prod in code", "grep -rn production src/", "", "", true},
		{"product is not prod", "aws s3 ls --profile acme-staging --query product", "", "", true},
		{"aws version needs no profile", "aws --version", "", "", true},
		{"kubectl help needs no context", "kubectl --help", "", "", true},
		{"aws s3 help still needs profile", "aws s3 help", "", "", false},

		// blocked
		{"aws no profile", "aws s3 ls", "", "", false},
		{"aws unlisted profile", "aws s3 ls --profile acme-devbox", "", "", false},
		{"aws prod profile", "aws s3 ls --profile acme-prod-main", "", "", false},
		{"aws env overrides to prod", "AWS_PROFILE=acme-prod-main aws s3 ls", "", "acme-staging", false},
		{"kubectl prod context", "kubectl --context production-east get pods", "", "", false},
		{"kubectl current ctx prod", "kubectl delete pod x", "production-east", "", false},
		{"kubectl unknown ctx", "kubectl get pods", "", "", false},
		{"helm kube-context", "helm list --kube-context production-east", "", "", false},
		{"chained second cmd", "echo hi && kubectl --context production-east get ns", "", "", false},
		{"piped", "cat x | kubectl --context=production-east apply -f -", "", "", false},
		{"sudo prefix", "sudo -E kubectl --context production-east get ns", "", "", false},
		{"env prefix", "env AWS_PROFILE=acme-prod-main aws s3 ls", "", "", false},
		{"bash -c nested", `bash -c "kubectl --context production-east get ns"`, "", "", false},
		{"full path binary", "/usr/local/bin/kubectl --context production-east get ns", "", "", false},
		{"multiline", "ls\nkubectl --context production-east get ns", "", "", false},
		{"terraform prod workspace", "terraform workspace select prod", "", "", false},
		{"argocd prod", "argocd app sync myapp --server argocd.production.acme.internal", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := testChecker(tc.currentCtx, tc.envProfile).CheckCommand(tc.cmd)
			if d.Allowed != tc.want {
				t.Errorf("CheckCommand(%q) = %v (%s), want allowed=%v", tc.cmd, d.Allowed, d.Reason, tc.want)
			}
		})
	}
}

func TestTokenize(t *testing.T) {
	got := segments(tokenize(`A=1 kubectl get "pods x" && echo 'a;b' | wc`))
	want := [][]string{{"A=1", "kubectl", "get", "pods x"}, {"echo", "a;b"}, {"wc"}}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if len(got[i]) != len(want[i]) {
			t.Fatalf("segment %d: got %v want %v", i, got[i], want[i])
		}
		for j := range want[i] {
			if got[i][j] != want[i][j] {
				t.Fatalf("segment %d: got %v want %v", i, got[i], want[i])
			}
		}
	}
}
