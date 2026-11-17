package redact

import (
	"strings"
	"testing"
)

func TestTextMasksSecrets(t *testing.T) {
	cases := []struct {
		name, in, secret, kind string
	}{
		{"github", "token is ghp_abcdefghijklmnopqrstuvwxyz0123456789 ok", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "github-token"},
		{"anthropic", "export ANTHROPIC=sk-ant-api03-abcdefghijklmnopqrstuvwx", "sk-ant-api03-abcdefghijklmnopqrstuvwx", "anthropic-key"},
		{"aws", "id AKIAIOSFODNN7EXAMPLE here", "AKIAIOSFODNN7EXAMPLE", "aws-access-key"},
		{"slack", "xoxb-123456789012-abcdefghij", "xoxb-123456789012-abcdefghij", "slack-token"},
		{"bearer", "Authorization: Bearer abcdefghijklmnopqrstuvwxyz123456", "abcdefghijklmnopqrstuvwxyz123456", "bearer"},
		{"url", "postgres://mnemo:hunter2secret@192.168.1.30:5432/db", "hunter2secret", "url-password"},
		{"assignment", `DB_PASSWORD="correct-horse-battery"`, "correct-horse-battery", "assignment"},
		{"short url password", "redis://default:pw@cache:6379", "pw", "url-password"},
		{"suffixed key", "API_KEY_PROD=0123456789abcdef", "0123456789abcdef", "assignment"},
		{"yaml", "api_key: 0123456789abcdef", "0123456789abcdef", "assignment"},
		{"pem", "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\n-----END OPENSSH PRIVATE KEY-----", "b3BlbnNzaC1rZXk", "private-key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, n := Text(c.in)
			if strings.Contains(got, c.secret) {
				t.Fatalf("secret still present: %q", got)
			}
			if n == 0 || !strings.Contains(got, "[REDACTED:"+c.kind+"]") {
				t.Fatalf("want a %s mask, got %q (n=%d)", c.kind, got, n)
			}
		})
	}
}

func TestTextKeepsOrdinaryText(t *testing.T) {
	for _, in := range []string{
		"Le mot de passe du wifi est à changer. token count: 42. See https://example.com/a:b@c",
		"PWD=/home/user/project",
		"tokenizer = pdb.simple('stemmer=french')",
		"max_tokens: 100000000",
		"http://localhost:3000/@fs/index.html",
	} {
		if got, n := Text(in); got != in || n != 0 {
			t.Errorf("unexpected redaction (n=%d): %q", n, got)
		}
	}
}
