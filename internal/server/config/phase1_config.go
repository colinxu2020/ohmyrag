//
//  Copyright 2026 The ohmyrag Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Phase1Config connects ohmyrag to phase1-server, the company identity service.
// When URL is set, employees authenticate with their phase1-server session
// token; each one gets a shadow ohmyrag user in the company tenant.
type Phase1Config struct {
	// URL of phase1-server, e.g. http://phase1-api:8000. Empty disables employee sign-in.
	URL string
	// ServiceToken is this service's phase1-server token (scope `authz`).
	ServiceToken string
	// TenantID is the ohmyrag tenant every employee joins as a normal member.
	TenantID string
	// Timeout bounds each call to phase1-server.
	Timeout time.Duration
	// RetrievalAuditDays is how long employee search audit rows (which hold
	// the question text) are kept.
	RetrievalAuditDays int
}

// Enabled reports whether employee sign-in through phase1-server is configured.
func (c Phase1Config) Enabled() bool { return c.URL != "" }

// parsePhase1Config reads the `phase1:` section. RAGFLOW_PHASE1_<KEY> overrides
// the file; the service token can come from a file (service_token_file /
// RAGFLOW_PHASE1_SERVICE_TOKEN_FILE) so it stays out of the config itself.
func (c *Config) parsePhase1Config(v *viper.Viper) error {
	value := func(key, fallback string) string {
		if value, ok := os.LookupEnv("RAGFLOW_PHASE1_" + strings.ToUpper(key)); ok {
			return value
		}
		if v.IsSet("phase1." + key) {
			return v.GetString("phase1." + key)
		}
		return fallback
	}
	cfg := Phase1Config{
		URL:          strings.TrimSpace(value("url", "")),
		ServiceToken: strings.TrimSpace(value("service_token", "")),
		TenantID:     strings.TrimSpace(value("tenant_id", "")),
	}
	if path := strings.TrimSpace(value("service_token_file", "")); path != "" {
		token, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read phase1 service token file: %w", err)
		}
		cfg.ServiceToken = strings.TrimSpace(string(token))
	}
	seconds, err := strconv.Atoi(value("timeout_seconds", "5"))
	if err != nil || seconds <= 0 {
		return fmt.Errorf("invalid phase1 timeout_seconds: %s", value("timeout_seconds", "5"))
	}
	cfg.Timeout = time.Duration(seconds) * time.Second
	days, err := strconv.Atoi(value("retrieval_audit_days", "30"))
	if err != nil || days <= 0 {
		return fmt.Errorf("invalid phase1 retrieval_audit_days: %s", value("retrieval_audit_days", "30"))
	}
	cfg.RetrievalAuditDays = days
	if cfg.Enabled() {
		if !strings.HasPrefix(cfg.URL, "http://") && !strings.HasPrefix(cfg.URL, "https://") {
			return fmt.Errorf("invalid phase1 url: %s", cfg.URL)
		}
		if cfg.ServiceToken == "" {
			return fmt.Errorf("phase1.url is set but no service token (phase1.service_token or service_token_file)")
		}
		if cfg.TenantID == "" {
			return fmt.Errorf("phase1.url is set but phase1.tenant_id (the company tenant) is not")
		}
	}
	c.phase1 = cfg
	return nil
}

// GetPhase1Config returns the phase1-server connection settings.
func (c *Config) GetPhase1Config() Phase1Config {
	return c.phase1
}
