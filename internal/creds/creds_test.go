package creds

import (
	"encoding/json"
	"strings"
	"testing"
)

const awsConfig = `
[default]
region = us-west-2

[profile acme-staging]
sso_session = acme
sso_account_id = acct-staging
sso_role_name = Dev
region = us-east-2

[profile acme-prod]
sso_session = acme
sso_account_id = acct-prod
sso_role_name = Admin

[profile acme-predeploy]
role_arn = arn:aws:iam::acct-predeploy:role/deploy
source_profile = acme-base

[profile acme-base]
region = us-east-2

[sso-session acme]
sso_start_url = https://acme.awsapps.example/start
sso_region = us-east-1

[sso-session other]
sso_start_url = https://other.example/start
`

const awsCreds = `
[acme-base]
aws_access_key_id = fake-base-key-id
aws_secret_access_key = secretbase

[acme-prod]
aws_access_key_id = fake-prod-key-id
aws_secret_access_key = secretprod
`

func TestFilterAWS(t *testing.T) {
	res, err := FilterAWS(awsConfig, awsCreds, []string{"acme-staging", "acme-predeploy"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[profile acme-staging]", "[profile acme-predeploy]", "[profile acme-base]", "[sso-session acme]"} {
		if !strings.Contains(res.Config, want) {
			t.Errorf("config missing %s", want)
		}
	}
	for _, bad := range []string{"acme-prod", "[default]", "sso-session other", "acct-prod"} {
		if strings.Contains(res.Config, bad) || strings.Contains(res.Credentials, bad) {
			t.Errorf("output must not contain %q", bad)
		}
	}
	if !strings.Contains(res.Credentials, "[acme-base]") || strings.Contains(res.Credentials, "secretprod") {
		t.Errorf("credentials filtered wrong:\n%s", res.Credentials)
	}
	if len(res.Supporting) != 1 || res.Supporting[0] != "acme-base" {
		t.Errorf("supporting = %v, want [acme-base]", res.Supporting)
	}
}

func TestFilterAWSNoneAllowed(t *testing.T) {
	if _, err := FilterAWS(awsConfig, awsCreds, []string{"nope-*"}); err == nil {
		t.Fatal("expected an error when no allowed profile exists")
	}
}

const kubeJSON = `{
  "current-context": "production-east",
  "contexts": [
    {"name": "staging-east", "context": {"cluster": "c-staging", "user": "u-staging"}},
    {"name": "production-east", "context": {"cluster": "c-prod", "user": "u-prod"}}
  ],
  "clusters": [
    {"name": "c-staging", "cluster": {"server": "https://staging.example", "certificate-authority-data": "Q0E="}},
    {"name": "c-prod", "cluster": {"server": "https://prod.example", "certificate-authority-data": "Q0E="}}
  ],
  "users": [
    {"name": "u-staging", "user": {"exec": {"command": "aws", "args": ["eks", "get-token", "--profile", "acme-staging"]}}},
    {"name": "u-prod", "user": {"token": "secret-prod-token"}}
  ]
}`

func TestFilterKube(t *testing.T) {
	res, err := FilterKube([]byte(kubeJSON), []string{"staging-*"}, []string{"acme-staging"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(res.JSON)
	for _, bad := range []string{"production-east", "c-prod", "u-prod", "secret-prod-token", "prod.example"} {
		if strings.Contains(s, bad) {
			t.Errorf("kubeconfig must not contain %q", bad)
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(res.JSON, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["current-context"] != "staging-east" {
		t.Errorf("current-context = %v, want staging-east", doc["current-context"])
	}
	if len(res.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", res.Warnings)
	}
}

func TestFilterKubeWarnsOnDisallowedExecProfile(t *testing.T) {
	res, err := FilterKube([]byte(kubeJSON), []string{"staging-*"}, []string{"something-else"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 {
		t.Errorf("want 1 warning, got %v", res.Warnings)
	}
}
