package auth

import (
	"crypto/tls"
	"net"
	"strconv"
	"time"

	"gnt-cc/config"

	"github.com/go-ldap/ldap/v3"
	log "github.com/sirupsen/logrus"
)

type User struct {
	Username string
}

func validateUser(userID string, password string) bool {
	switch config.Get().AuthenticationMethod {
	case "builtin":
		return validateLocalUser(userID, password)
	case "ldap":
		return validateLdapUser(userID, password)
	}
	return false
}

func validateLocalUser(userID string, password string) bool {
	for _, el := range config.Get().Users {
		userSet := config.UserConfig(el)
		if userSet.Username == userID &&
			constantTimeCompare(userSet.Password, password) {
			return true
		}
	}
	return false
}

func ldapTLSConfig(cfg config.LDAPConfig) *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: cfg.SkipCertificateVerify, //nolint:gosec // operator-configured
		ServerName:         cfg.Host,
	}
}

func dialLDAP(cfg config.LDAPConfig) (*ldap.Conn, error) {
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	if cfg.UseSSL {
		return ldap.DialURL("ldaps://"+address,
			ldap.DialWithTLSConfig(ldapTLSConfig(cfg)))
	}
	conn, err := ldap.DialURL("ldap://" + address)
	if err != nil {
		return nil, err
	}
	if !cfg.SkipTLS {
		if err := conn.StartTLS(ldapTLSConfig(cfg)); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func validateLdapUser(userID string, password string) bool {
	cfg := config.Get().LDAPConfig
	// Escape all LDAP filter metacharacters in user-controlled input
	// (RFC 4515) before it is formatted into a search filter.
	username := ldap.EscapeFilter(userID)

	conn, err := dialLDAP(cfg)
	if err != nil {
		log.Errorf("Error connecting to LDAP server: %+v", err)
		return false
	}
	defer conn.Close()
	conn.SetTimeout(5 * time.Second)

	if cfg.BindDN != "" {
		if err := conn.Bind(cfg.BindDN, cfg.BindPassword); err != nil {
			log.Errorf("Error binding service account: %+v", err)
			return false
		}
	}

	dn, err := searchUserDN(conn, cfg, username)
	if err != nil {
		log.Errorf("Error searching for user '%s': %+v", userID, err)
		return false
	}

	// Bind as the user to verify the password. An empty password would
	// be treated as an anonymous bind by some servers, so reject it here.
	if password == "" {
		return false
	}
	if err := conn.Bind(dn, password); err != nil {
		log.Warningf("Authentication failed for user '%s'", userID)
		return false
	}

	groups, err := searchGroupsOfUser(conn, cfg, username)
	if err != nil {
		log.Errorf("Error getting groups for user '%s': %+v", userID, err)
		return false
	}

	if len(groups) > 0 {
		log.Debugf("Authentication for user '%s' successful", userID)
		return true
	}

	log.Warningf("User '%s' does not belong to LDAP groups matching the search filter", userID)
	return false
}

func searchUserDN(conn *ldap.Conn, cfg config.LDAPConfig, escapedUsername string) (string, error) {
	searchRequest := ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 1, 10, false,
		formatFilter(cfg.UserFilter, escapedUsername),
		[]string{}, // dn only
		nil,
	)
	sr, err := conn.Search(searchRequest)
	if err != nil {
		return "", err
	}
	if len(sr.Entries) != 1 {
		return "", &noUnambiguousUserError{count: len(sr.Entries)}
	}
	return sr.Entries[0].DN, nil
}

func searchGroupsOfUser(conn *ldap.Conn, cfg config.LDAPConfig, escapedUsername string) ([]string, error) {
	searchRequest := ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		formatFilter(cfg.GroupFilter, escapedUsername),
		[]string{"cn"},
		nil,
	)
	sr, err := conn.Search(searchRequest)
	if err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(sr.Entries))
	for _, entry := range sr.Entries {
		groups = append(groups, entry.GetAttributeValue("cn"))
	}
	return groups, nil
}

// formatFilter substitutes the (already escaped) username into a filter
// template containing a single %s placeholder.
func formatFilter(template string, escapedUsername string) string {
	if pos := indexOfPlaceholder(template); pos >= 0 {
		return template[:pos] + escapedUsername + template[pos+2:]
	}
	return template
}

func indexOfPlaceholder(s string) int {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' && s[i+1] == 's' {
			return i
		}
	}
	return -1
}

type noUnambiguousUserError struct {
	count int
}

func (e *noUnambiguousUserError) Error() string {
	if e.count == 0 {
		return "user does not exist"
	}
	return "too many entries returned"
}
