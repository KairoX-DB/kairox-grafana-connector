package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// AuthType is how the plugin authenticates to KairoX.
type AuthType string

const (
	AuthTypeNone   AuthType = "none"
	AuthTypeAPIKey AuthType = "apiKey"
	AuthTypeBasic  AuthType = "basic"
)

const (
	// DefaultTimeoutSeconds is used when no timeout is configured.
	DefaultTimeoutSeconds = 30
	// MaxTimeoutSeconds is the largest accepted request timeout.
	MaxTimeoutSeconds = 300
)

// PluginSettings is the parsed data source configuration. Secret fields are
// never read from JSONData; they only come from DecryptedSecureJSONData.
type PluginSettings struct {
	URL            string
	AuthType       AuthType
	BasicUser      string
	TLSSkipVerify  bool
	TimeoutSeconds int
	APIKey         string
	BasicPassword  string
}

type jsonData struct {
	AuthType       AuthType `json:"authType"`
	BasicUser      string   `json:"basicUser"`
	TLSSkipVerify  bool     `json:"tlsSkipVerify"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
}

// LoadPluginSettings merges non-secret JSONData with the decrypted secrets.
func LoadPluginSettings(source backend.DataSourceInstanceSettings) (*PluginSettings, error) {
	data := jsonData{
		AuthType:       AuthTypeNone,
		TimeoutSeconds: DefaultTimeoutSeconds,
	}

	if len(source.JSONData) > 0 {
		if err := json.Unmarshal(source.JSONData, &data); err != nil {
			return nil, fmt.Errorf("could not parse data source settings: %w", err)
		}
	}

	if data.AuthType == "" {
		data.AuthType = AuthTypeNone
	}
	if data.TimeoutSeconds == 0 {
		data.TimeoutSeconds = DefaultTimeoutSeconds
	}

	secrets := source.DecryptedSecureJSONData

	return &PluginSettings{
		URL:            strings.TrimSpace(source.URL),
		AuthType:       data.AuthType,
		BasicUser:      strings.TrimSpace(data.BasicUser),
		TLSSkipVerify:  data.TLSSkipVerify,
		TimeoutSeconds: data.TimeoutSeconds,
		APIKey:         strings.TrimSpace(secrets["apiKey"]),
		BasicPassword:  secrets["basicAuthPassword"],
	}, nil
}

// Validate checks that the settings can be used to talk to KairoX.
func (s *PluginSettings) Validate() error {
	if s.URL == "" {
		return errors.New("KairoX URL is required")
	}

	parsed, err := url.Parse(s.URL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf(
			"KairoX URL %q is invalid: enter a full http:// or https:// URL, for example http://localhost:8080",
			s.URL,
		)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("KairoX URL must not contain a query string or fragment")
	}

	switch s.AuthType {
	case AuthTypeNone:
	case AuthTypeAPIKey:
		if s.APIKey == "" {
			return errors.New("API key is required when authentication is set to API key")
		}
	case AuthTypeBasic:
		if s.BasicUser == "" {
			return errors.New("username is required when authentication is set to Basic auth")
		}
		if s.BasicPassword == "" {
			return errors.New("password is required when authentication is set to Basic auth (use the API key as the password if you have one)")
		}
	default:
		return fmt.Errorf("unknown authentication type %q", s.AuthType)
	}

	if s.TimeoutSeconds < 1 || s.TimeoutSeconds > MaxTimeoutSeconds {
		return fmt.Errorf("timeout must be between 1 and %d seconds", MaxTimeoutSeconds)
	}

	return nil
}

// Timeout returns the configured request timeout.
func (s *PluginSettings) Timeout() time.Duration {
	return time.Duration(s.TimeoutSeconds) * time.Second
}
