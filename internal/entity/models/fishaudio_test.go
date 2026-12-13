//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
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

package models

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newFishAudioForListModelsTest(baseURL string) *FishAudioModel {
	return NewFishAudioModel(map[string]string{"default": baseURL}, URLSuffix{})
}

func TestFishAudioListModels(t *testing.T) {
	withSSRFBypass(t)
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method=%s, want GET", r.Method)
		}
		if r.URL.Path != "/wallet/self/api-credit" {
			t.Errorf("path=%s, want /wallet/self/api-credit", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization=%q, want Bearer test-key", got)
		}
		_, _ = io.WriteString(w, "{}")
	}))
	defer srv.Close()

	apiKey := "test-key"
	models, err := newFishAudioForListModelsTest(srv.URL).ListModels(ctx, &APIConfig{ApiKey: &apiKey})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 1 || models[0].Name != "transcribe-1" || len(models[0].ModelTypes) != 1 || models[0].ModelTypes[0] != modelTypeASR {
		t.Fatalf("unexpected transcription models: %v", models)
	}
}

func TestFishAudioListModelsRequiresAPIKey(t *testing.T) {
	withSSRFBypass(t)
	ctx := t.Context()
	if _, err := newFishAudioForListModelsTest("http://unused").ListModels(ctx, &APIConfig{}); err == nil {
		t.Fatal("ListModels: expected error for missing api key, got nil")
	}
}

func TestFishAudioListModelsRejectsHTTPError(t *testing.T) {
	withSSRFBypass(t)
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
	}))
	defer srv.Close()

	apiKey := "bad-key"
	if _, err := newFishAudioForListModelsTest(srv.URL).ListModels(ctx, &APIConfig{ApiKey: &apiKey}); err == nil {
		t.Fatal("ListModels: expected error for HTTP 401, got nil")
	}
}
