package models

import (
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestLoadPluginSettingsDefaults(t *testing.T) {
	settings, err := LoadPluginSettings(backend.DataSourceInstanceSettings{
		URL: "  http://localhost:8080  ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if settings.URL != "http://localhost:8080" {
		t.Errorf("URL = %q", settings.URL)
	}
	if settings.AuthType != AuthTypeNone {
		t.Errorf("AuthType = %q, want none", settings.AuthType)
	}
	if settings.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Errorf("TimeoutSeconds = %d, want %d", settings.TimeoutSeconds, DefaultTimeoutSeconds)
	}
	if settings.APIKey != "" || settings.BasicPassword != "" {
		t.Errorf("unexpected secrets: %+v", settings)
	}
	if settings.Timeout() != 30*time.Second {
		t.Errorf("Timeout() = %v", settings.Timeout())
	}
}

func TestLoadPluginSettingsFromJSONAndSecrets(t *testing.T) {
	settings, err := LoadPluginSettings(backend.DataSourceInstanceSettings{
		URL: "https://metrics.example.com/kairox",
		JSONData: []byte(`{
			"authType": "basic",
			"basicUser": "  grafana  ",
			"tlsSkipVerify": true,
			"timeoutSeconds": 45,
			"apiKey": "plain-json-is-not-a-secret"
		}`),
		DecryptedSecureJSONData: map[string]string{
			"apiKey":            "  kx_secret  ",
			"basicAuthPassword": "s3cret",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if settings.AuthType != AuthTypeBasic || settings.BasicUser != "grafana" {
		t.Errorf("auth settings = %+v", settings)
	}
	if !settings.TLSSkipVerify || settings.TimeoutSeconds != 45 {
		t.Errorf("tls/timeout settings = %+v", settings)
	}
	if settings.APIKey != "kx_secret" {
		t.Errorf("APIKey = %q, want secret from secure JSON data", settings.APIKey)
	}
	if settings.BasicPassword != "s3cret" {
		t.Errorf("BasicPassword = %q", settings.BasicPassword)
	}
	if settings.Timeout() != 45*time.Second {
		t.Errorf("Timeout() = %v", settings.Timeout())
	}
}

func TestLoadPluginSettingsRejectsInvalidJSON(t *testing.T) {
	_, err := LoadPluginSettings(backend.DataSourceInstanceSettings{
		URL:      "http://localhost:8080",
		JSONData: []byte(`{"authType": 42}`),
	})
	if err == nil || !strings.Contains(err.Error(), "could not parse data source settings") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate(t *testing.T) {
	valid := func() *PluginSettings {
		return &PluginSettings{
			URL:            "http://localhost:8080",
			AuthType:       AuthTypeNone,
			TimeoutSeconds: DefaultTimeoutSeconds,
		}
	}

	cases := []struct {
		name    string
		mutate  func(*PluginSettings)
		wantErr string
	}{
		{name: "valid none", mutate: func(s *PluginSettings) {}},
		{name: "valid api key", mutate: func(s *PluginSettings) { s.AuthType = AuthTypeAPIKey; s.APIKey = "kx_abc" }},
		{name: "valid basic", mutate: func(s *PluginSettings) { s.AuthType = AuthTypeBasic; s.BasicUser = "u"; s.BasicPassword = "p" }},
		{name: "valid path", mutate: func(s *PluginSettings) { s.URL = "https://example.com/kairox/" }},
		{name: "missing url", mutate: func(s *PluginSettings) { s.URL = "" }, wantErr: "KairoX URL is required"},
		{name: "missing scheme", mutate: func(s *PluginSettings) { s.URL = "localhost:8080" }, wantErr: "is invalid"},
		{name: "wrong scheme", mutate: func(s *PluginSettings) { s.URL = "ftp://localhost:8080" }, wantErr: "is invalid"},
		{name: "missing host", mutate: func(s *PluginSettings) { s.URL = "http://" }, wantErr: "is invalid"},
		{name: "query string", mutate: func(s *PluginSettings) { s.URL = "http://localhost:8080/?x=1" }, wantErr: "must not contain a query string"},
		{name: "fragment", mutate: func(s *PluginSettings) { s.URL = "http://localhost:8080/#frag" }, wantErr: "must not contain a query string"},
		{name: "api key missing", mutate: func(s *PluginSettings) { s.AuthType = AuthTypeAPIKey }, wantErr: "API key is required"},
		{name: "basic user missing", mutate: func(s *PluginSettings) { s.AuthType = AuthTypeBasic; s.BasicPassword = "p" }, wantErr: "username is required"},
		{name: "basic password missing", mutate: func(s *PluginSettings) { s.AuthType = AuthTypeBasic; s.BasicUser = "u" }, wantErr: "password is required"},
		{name: "unknown auth type", mutate: func(s *PluginSettings) { s.AuthType = "oauth" }, wantErr: `unknown authentication type "oauth"`},
		{name: "timeout zero", mutate: func(s *PluginSettings) { s.TimeoutSeconds = 0 }, wantErr: "timeout must be between 1 and 300"},
		{name: "timeout too large", mutate: func(s *PluginSettings) { s.TimeoutSeconds = MaxTimeoutSeconds + 1 }, wantErr: "timeout must be between 1 and 300"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := valid()
			tc.mutate(settings)

			err := settings.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestDefaultTimeZone(t *testing.T) {
	load := func(jsonData string) *PluginSettings {
		t.Helper()
		settings, err := LoadPluginSettings(backend.DataSourceInstanceSettings{
			URL:      "http://localhost:8080",
			JSONData: []byte(jsonData),
		})
		if err != nil {
			t.Fatal(err)
		}
		return settings
	}

	if zone := load(`{"defaultTimeZone":" Asia/Kolkata "}`).DefaultTimeZone; zone != "Asia/Kolkata" {
		t.Errorf("DefaultTimeZone = %q", zone)
	}
	if err := load(`{"defaultTimeZone":"Europe/Berlin"}`).Validate(); err != nil {
		t.Errorf("valid zone rejected: %v", err)
	}
	if err := load(`{}`).Validate(); err != nil {
		t.Errorf("empty zone rejected: %v", err)
	}
	for _, bad := range []string{"Mars/Base", "Local"} {
		if err := load(`{"defaultTimeZone":"` + bad + `"}`).Validate(); err == nil || !strings.Contains(err.Error(), "default time zone") {
			t.Errorf("zone %q: got %v", bad, err)
		}
	}
}
