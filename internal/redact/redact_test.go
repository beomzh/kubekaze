package redact

import (
	"strings"
	"testing"
)

const fake36 = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"

func TestLineIsStable(t *testing.T) {
	for _, s := range []string{`password="x y"`, "DB_PASS=hunter2", "redis://:pw@h", "--token abc"} {
		if once := Line(s); Line(once) != once {
			t.Errorf("masking twice changed %q: %q", once, Line(once))
		}
	}
}

func TestAllMasksNestedStrings(t *testing.T) {
	type inner struct{ Message string }
	type report struct {
		Rows []inner
		Ptr  *inner
		M    map[string]string
		hid  string
	}
	r := &report{Rows: []inner{{"password=a1"}}, Ptr: &inner{"password=b2"}, M: map[string]string{"k": "password=c3"}, hid: "password=d4"}
	All(r)
	for _, got := range []string{r.Rows[0].Message, r.Ptr.Message, r.M["k"]} {
		if got != "password="+mask {
			t.Errorf("got %q", got)
		}
	}
	if r.hid != "password=d4" {
		t.Error("unexported fields are left alone")
	}
}

func TestLineMasksSecrets(t *testing.T) {
	secrets := map[string]string{
		"DB_PASSWORD=hunter2 started":                           "hunter2",
		`{"api_key": "abc123def456"}`:                           "abc123def456",
		"token: s3cr3tvalue":                                    "s3cr3tvalue",
		"Authorization: Bearer abcdef0123456789abcdef":          "abcdef0123456789abcdef",
		"using AKIAIOSFODNN7EXAMPLE for s3":                     "AKIAIOSFODNN7EXAMPLE",
		"postgres://admin:p4ssw0rd@db:5432/app":                 "p4ssw0rd",
		"jwt eyJhbGciOiJIUzI1.eyJzdWIiOiIxMjM0NTY.SflKxwRJSMeK": "eyJhbGciOiJIUzI1",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789":              "ghp_abcdefghijklmnopqrstuvwxyz0123456789",

		"DB_PASS=hunter2":                     "hunter2",
		"mysql --password hunter2 -h db":      "hunter2",
		`login --token "a b c" now`:           "a b c",
		"redis://:hunter2@cache:6379":         "hunter2",
		"postgres://app:p@ssw0rd@db:5432/x":   "ssw0rd",
		"Authorization: Token abc123def456":   "abc123def456",
		"oc login --token=sha256~" + fake36:   fake36,
		"token sha256~" + fake36:              fake36,
		"github_pat_" + fake36:                fake36,
		"key sk-ant-api03-" + fake36:          fake36,
		"slack xoxb-1111-2222-abcdefghij":     "abcdefghij",
		`password="two words here"`:           "words",
		`{"password" : "hunter2"}`:            "hunter2",
		`client_secret: 'p w'`:                "p w",
		"could not log in, password: hunter2": "hunter2",
	}
	for in, secret := range secrets {
		got := Line(in)
		if strings.Contains(got, secret) {
			t.Errorf("secret %q leaked: %q -> %q", secret, in, got)
		}
		if !strings.Contains(got, "[REDACTED]") {
			t.Errorf("no mask in %q", got)
		}
	}
}

func TestLineKeepsOrdinaryText(t *testing.T) {
	for _, s := range []string{
		"Back-off restarting failed container",
		"listening on :8080",
		"user logged in from 10.0.0.1",
		"password policy loaded", // word without assignment
		`MountVolume.SetUp failed for volume "api-token" : secret "db" not found`,
		`volume "kube-api-access-token" : configmap references non-existent config key: ca.crt`,
		`secret "db" not found`,
		`couldn't find key password in Secret shop/db`,
		"FailedToRetrieveImagePullSecret: Unable to retrieve some image pull secrets (regcred)",
		"error validating token: signature is invalid",
		"failed to fetch token: Post https://auth.example.com: timeout",
		"the flag --token is required",
		"bypass=true compass: north",
		"Pulling image docker.io/library/redis@sha256:" + fake36,
	} {
		if got := Line(s); got != s {
			t.Errorf("Line(%q) changed to %q", s, got)
		}
	}
}
