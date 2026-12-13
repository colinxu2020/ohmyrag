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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func parsePhase1YAML(t *testing.T, text string) (Phase1Config, error) {
	t.Helper()
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(strings.NewReader(text)); err != nil {
		t.Fatal(err)
	}
	var cfg Config
	err := cfg.parsePhase1Config(v)
	return cfg.GetPhase1Config(), err
}

func TestPhase1ConfigDisabledByDefault(t *testing.T) {
	cfg, err := parsePhase1YAML(t, "api:\n  http_port: 9380\n")
	if err != nil || cfg.Enabled() || cfg.Timeout != 5*time.Second {
		t.Fatalf("default: cfg=%+v err=%v", cfg, err)
	}
}

func TestPhase1ConfigFromFileAndEnvironment(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("svc-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAGFLOW_PHASE1_TIMEOUT_SECONDS", "3")
	cfg, err := parsePhase1YAML(t, "phase1:\n  url: http://phase1-api:8000\n  tenant_id: company\n"+
		"  service_token_file: "+tokenFile+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled() || cfg.URL != "http://phase1-api:8000" || cfg.ServiceToken != "svc-token" ||
		cfg.TenantID != "company" || cfg.Timeout != 3*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestPhase1ConfigRejectsIncompleteSettings(t *testing.T) {
	for name, text := range map[string]string{
		"no token":     "phase1:\n  url: http://p:8000\n  tenant_id: company\n",
		"no tenant":    "phase1:\n  url: http://p:8000\n  service_token: s\n",
		"bad url":      "phase1:\n  url: p:8000\n  service_token: s\n  tenant_id: company\n",
		"bad timeout":  "phase1:\n  timeout_seconds: 0\n",
		"missing file": "phase1:\n  url: http://p:8000\n  tenant_id: c\n  service_token_file: /nonexistent/token\n",
	} {
		if _, err := parsePhase1YAML(t, text); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestCompanyInstallationCannotSelfRegister(t *testing.T) {
	cfg := Config{}
	cfg.phase1.URL = "http://identity"
	allow := true
	cfg.environments.EnableRegister = &allow
	if cfg.EnableRegister() {
		t.Fatal("company users must be provisioned by the identity service")
	}
}
