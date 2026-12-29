package auth

import (
	"testing"
	"time"

	"gnt-cc/config"
)

// integrationLdapConfig points at a seeded osixia/openldap container
// (see TestMain comment). Users: opsuser/opspass (member of gntadmins),
// otheruser/otherpass (no group). Skip when the server is unreachable
// so the suite stays runnable without the container.
func integrationLdapConfig(t *testing.T) config.Config {
	host := "gntcc-openldap"
	if !reachableWithin(host+":389", 2*time.Second) {
		t.Skipf("no LDAP test server at %s:389 (start the osixia/openldap container)", host)
	}
	return config.Config{
		AuthenticationMethod: config.AuthMethodLDAP,
		LDAPConfig: config.LDAPConfig{
			Host:        host,
			Port:        389,
			SkipTLS:     true,
			BaseDN:      "dc=domain,dc=org",
			UserFilter:  "(&(objectClass=posixAccount)(uid=%s))",
			GroupFilter: "(&(objectClass=posixGroup)(cn=gntadmins)(memberUid=%s))",
			// the test server denies anonymous search, so use a service
			// account — the same path deployments with restricted ACLs take
			BindDN:       "cn=admin,dc=domain,dc=org",
			BindPassword: "adminpw",
		},
	}
}

func TestValidateLdapUserAuthorizesGroupMember(t *testing.T) {
	config.SetForTesting(integrationLdapConfig(t))
	if !validateLdapUser("opsuser", "opspass") {
		t.Error("group member with correct password must be authorized")
	}
}

func TestValidateLdapUserRejectsWrongPassword(t *testing.T) {
	config.SetForTesting(integrationLdapConfig(t))
	if validateLdapUser("opsuser", "wrongpass") {
		t.Error("wrong password must be rejected")
	}
}

func TestValidateLdapUserRejectsUserOutsideGroup(t *testing.T) {
	config.SetForTesting(integrationLdapConfig(t))
	if validateLdapUser("otheruser", "otherpass") {
		t.Error("user not in the authorized group must be denied")
	}
}

func TestValidateLdapUserNeutralizesFilterInjection(t *testing.T) {
	c := integrationLdapConfig(t)
	config.SetForTesting(c)
	// otheruser is a real directory user; 'opsuser*' as a crafted name
	// used to widen GroupFilter to match gntadmins. Escaping must make
	// the injected literal a non-match.
	if validateLdapUser("opsuser*", "otherpass") {
		t.Error("filter injection via username must not grant access")
	}
}

func TestValidateLdapUserRejectsEmptyPassword(t *testing.T) {
	config.SetForTesting(integrationLdapConfig(t))
	if validateLdapUser("opsuser", "") {
		t.Error("empty password must be rejected")
	}
}
