package auth

import (
	"testing"

	"github.com/go-ldap/ldap/v3"
)

func TestFormatFilterEscapesInjection(t *testing.T) {
	tests := []struct {
		name     string
		template string
		username string
		want     string
	}{
		{
			name:     "normal username",
			template: "(&(objectClass=posixAccount)(uid=%s))",
			username: "jdoe",
			want:     "(&(objectClass=posixAccount)(uid=jdoe))",
		},
		{
			name:     "filter injection attempt",
			template: "(&(objectClass=posixAccount)(uid=%s))",
			username: "*)(objectClass=*",
			want:     "(&(objectClass=posixAccount)(uid=\\2a\\29\\28objectClass=\\2a))",
		},
		{
			name:     "backslash and NUL injection",
			template: "(&(objectClass=posixGroup)(memberUid=%s))",
			username: `a\b` + "\x00",
			want:     "(&(objectClass=posixGroup)(memberUid=a\\5cb\\00))",
		},
		{
			name:     "template without placeholder",
			template: "(objectClass=posixAccount)",
			username: "jdoe",
			want:     "(objectClass=posixAccount)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			escaped := ldap.EscapeFilter(tt.username)
			if got := formatFilter(tt.template, escaped); got != tt.want {
				t.Errorf("formatFilter() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEscapeFilterNeutralizesAllMetaCharacters(t *testing.T) {
	// Every RFC 4515 filter metacharacter must survive a round trip as data.
	for _, raw := range []string{"*", "(", ")", "\\", "\x00"} {
		escaped := ldap.EscapeFilter(raw)
		if escaped == raw {
			t.Errorf("character %q was not escaped", raw)
		}
	}
}
