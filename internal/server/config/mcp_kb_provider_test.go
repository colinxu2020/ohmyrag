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

import "testing"

func TestMCPKBProvider(t *testing.T) {
	for text, want := range map[string]string{
		"mcp:\n  kb_provider: deepseek\n":     "deepseek",
		"mcp:\n  kb_provider: \" OpenAI \"\n": "openai",
		"mcp:\n  port: 9382\n":                "",
	} {
		cfg, err := parseMCPYAML(t, text)
		if err != nil || cfg.KBProvider != want {
			t.Errorf("%q: KBProvider=%q err=%v, want %q", text, cfg.KBProvider, err, want)
		}
	}
	if _, err := parseMCPYAML(t, "mcp:\n  kb_provider: kimi\n"); err == nil {
		t.Error("an unknown provider must be rejected")
	}
}
