package config

import (
	"errors"
	"fmt"
	"gnt-cc/utils"
	"os"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

type ClusterConfig struct {
	Name        string
	Hostname    string
	Port        int
	Description string
	Username    string
	Password    string
	SSL         bool
}

type UserConfig struct {
	Username string
	Password string
}

type LDAPConfig struct {
	Host                  string
	Port                  int
	SkipCertificateVerify bool
	SkipTLS               bool
	UseSSL                bool
	BaseDN                string
	UserFilter            string
	GroupFilter           string
	BindDN                string
	BindPassword          string
}

type RapiConfig struct {
	SkipCertificateVerify bool
}

type MCPConfig struct {
	Enabled bool
	ApiKey  string
}

type Config struct {
	Bind                 string
	Port                 int
	DevelopmentMode      bool
	PublicUrl            string
	JwtSigningKey        string
	JwtExpire            time.Duration
	AuthenticationMethod string
	Loglevel             string
	Users                []UserConfig
	Clusters             []ClusterConfig
	LDAPConfig           LDAPConfig
	RapiConfig           RapiConfig
	MCP                  MCPConfig `mapstructure:"mcp"`
}

const (
	AuthMethodBuiltin = "builtin"
	AuthMethodLDAP    = "ldap"

	ConfigFileEnv = "GNT_CC_CONFIG"

	// ExampleJwtSigningKey is the placeholder shipped in config.example.yaml.
	ExampleJwtSigningKey = "CHANGE_ME_generate_a_random_secret"

	// ExampleMcpApiKey is the placeholder mcp.apiKey shipped in
	// config.example.yaml.
	ExampleMcpApiKey = "CHANGE_ME_generate_a_random_mcp_api_key"
)

var defaultConfigPaths = [...]string{
	"./config.yaml",
	"/etc/gnt-cc/config.yaml",
}

var c Config

func ClusterExists(clusterName string) bool {
	for _, cluster := range c.Clusters {
		if cluster.Name == clusterName {
			return true
		}
	}
	return false
}

func Get() Config {
	return c
}

// SetForTesting replaces the active config; for tests only.
func SetForTesting(config Config) {
	c = config
}

func Init() {
	path, err := getConfigPath()

	if err != nil {
		panic(err)
	}

	log.Info("Using config file ", path)

	Parse(path)
}

func Parse(configPath string) {
	var config Config

	viper.SetConfigFile(configPath)

	viper.SetDefault("bind", "127.0.0.1")
	viper.SetDefault("port", "8000")
	viper.SetDefault("developmentMode", "false")
	viper.SetDefault("jwtExpire", "1m")
	viper.SetDefault("AuthenticationMethod", "builtin")
	viper.SetDefault("logLevel", "warning")
	// Preserve the pre-v1.4 behavior for configs written before skipTLS
	// existed: plain connections stay plain unless skipTLS is set to false.
	viper.SetDefault("ldapConfig.skipTLS", true)

	err := viper.ReadInConfig()
	if err != nil {
		panic(err)
	}

	err = viper.Unmarshal(&config)
	if err != nil {
		panic(err)
	}

	log.SetLevel(parseLogLevel(config.Loglevel))

	err = validateConfig(&config)

	if err != nil {
		panic(err)
	}

	c = config
}

type clusterNotFoundError struct {
	clusterName string
}

func (e *clusterNotFoundError) Error() string {
	return fmt.Sprintf("Cluster '%s' not found", e.clusterName)
}

func GetClusterConfig(clusterName string) (ClusterConfig, *clusterNotFoundError) {
	for _, cluster := range c.Clusters {
		if cluster.Name == clusterName {
			return cluster, nil
		}
	}

	return ClusterConfig{}, &clusterNotFoundError{clusterName: clusterName}
}

func getConfigDefaultPath() (string, error) {
	for _, path := range defaultConfigPaths {
		if utils.FileExists(path) {
			return path, nil
		}
	}

	looked := strings.Join(defaultConfigPaths[:], "\n")

	return "", fmt.Errorf("cannot find a config file in the following places:\n\n%s", looked)
}

func getConfigPath() (string, error) {
	overridePath, overrideSet := os.LookupEnv(ConfigFileEnv)

	if overrideSet {
		if !utils.FileExists(overridePath) {
			return "", fmt.Errorf("config override specified, but cannot be found: %s", overridePath)
		}

		return overridePath, nil
	}

	return getConfigDefaultPath()
}

func validateConfig(config *Config) error {
	if config.JwtSigningKey == "" {
		return errors.New("No JWT signing key is set")
	}

	if !config.DevelopmentMode {
		if config.JwtSigningKey == ExampleJwtSigningKey {
			return errors.New("jwtSigningKey is still the example value; generate a random secret")
		}
		if config.AuthenticationMethod == AuthMethodBuiltin {
			for _, u := range config.Users {
				if u.Username == "admin" && u.Password == "admin" {
					return errors.New("builtin user 'admin' still has the example password 'admin'; change it or use LDAP auth")
				}
			}
		}
	}

	if config.PublicUrl == "" {
		return errors.New("no public URL specified")
	}

	switch config.AuthenticationMethod {
	case AuthMethodBuiltin:
		if len(config.Users) == 0 {
			return errors.New("Authentication Method has been set to 'builtin' but no user is specified")
		}
	case AuthMethodLDAP:
		if config.LDAPConfig.Host == "" {
			return errors.New("Authentication Method has been set to 'ldap' but no LDAP host is specified")
		}
	default:
		return errors.New(fmt.Sprintf("Invalid authentication method '%s'", config.AuthenticationMethod))
	}

	if len(config.Clusters) == 0 {
		return errors.New("No Ganeti clusters have been specified in the configuration file")
	}

	if config.MCP.Enabled {
		if config.MCP.ApiKey == "" {
			return errors.New("MCP is enabled but no API key is set (mcp.apiKey)")
		}
		if !config.DevelopmentMode && config.MCP.ApiKey == ExampleMcpApiKey {
			return errors.New("mcp.apiKey is still the example value; generate a random secret")
		}
	}

	return nil
}

func parseLogLevel(logLevel string) log.Level {
	switch strings.ToLower(logLevel) {
	case "debug":
		return log.DebugLevel
	case "info":
		return log.InfoLevel
	case "warning":
		return log.WarnLevel
	case "error":
		return log.ErrorLevel
	case "fatal":
		return log.FatalLevel
	}
	log.Warnf("Invalid loglevel given: '%s', falling back to 'warning'", logLevel)
	return log.WarnLevel
}
