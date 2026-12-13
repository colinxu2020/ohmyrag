package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ragflow/internal/common"
)

func configuredGPUStackForTest(t *testing.T, baseURL string) ModelDriver {
	t.Helper()
	var config struct {
		URLSuffix URLSuffix `json:"url_suffix"`
	}
	if err := json.Unmarshal(readProviderConfig(t, "gpustack.json"), &config); err != nil {
		t.Fatal(err)
	}
	driver, err := NewModelFactory().CreateModelDriver("GPUStack", map[string]string{"default": baseURL}, config.URLSuffix)
	if err != nil {
		t.Fatal(err)
	}
	return driver.NewInstance(map[string]string{"default": baseURL})
}

func TestGPUStackRerank(t *testing.T) {
	withSSRFBypass(t)
	for _, tc := range []struct {
		name     string
		basePath string
		config   *RerankConfig
		topN     int
	}{
		{"default", "", nil, 3},
		{"versioned base", "/v1/", &RerankConfig{}, 3},
		{"top n", "/v1", &RerankConfig{TopN: 2}, 2},
		{"clamped top n", "/", &RerankConfig{TopN: 10}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newGPUStackServer(t, "/v1/rerank", func(t *testing.T, body map[string]interface{}, w http.ResponseWriter) {
				if body["model"] != "qwen3-vl-reranker-2b" || body["query"] != "query" || body["top_n"] != float64(tc.topN) {
					t.Errorf("unexpected rerank request: %v", body)
				}
				if !reflect.DeepEqual(body["documents"], []interface{}{"first", "second", "third"}) {
					t.Errorf("documents=%v", body["documents"])
				}
				io.WriteString(w, `{"id":"rank-1","results":[{"index":2,"relevance_score":0.9},{"index":0,"relevance_score":0.1}],"usage":{"prompt_tokens":7,"total_tokens":7}}`)
			})
			defer srv.Close()
			model, key := "qwen3-vl-reranker-2b", "test-key"
			usage := &common.ModelUsage{}
			response, err := configuredGPUStackForTest(t, srv.URL+tc.basePath).Rerank(t.Context(), &model,
				RerankRequest{Query: "query", Documents: []string{"first", "second", "third"}}, &APIConfig{ApiKey: &key}, tc.config, usage)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(response.Data, []RerankResult{{Index: 2, RelevanceScore: 0.9}, {Index: 0, RelevanceScore: 0.1}}) {
				t.Fatalf("results=%+v", response.Data)
			}
			if usage.InputTokens != 7 || usage.TotalTokens != 7 || usage.Type != "rerank" || usage.RequestID != "rank-1" {
				t.Fatalf("usage=%+v", usage)
			}
		})
	}
}

func TestGPUStackRerankRejectsInvalidResponses(t *testing.T) {
	withSSRFBypass(t)
	for _, tc := range []struct{ name, body, message string }{
		{"invalid JSON", `{`, "failed to parse"},
		{"missing results", `{}`, "missing rerank results"},
		{"missing index", `{"results":[{"relevance_score":0.5}]}`, "requires index"},
		{"missing score", `{"results":[{"index":0}]}`, "relevance_score"},
		{"negative index", `{"results":[{"index":-1,"relevance_score":0.5}]}`, "out of range"},
		{"large index", `{"results":[{"index":2,"relevance_score":0.5}]}`, "out of range"},
		{"duplicate index", `{"results":[{"index":0,"relevance_score":0.5},{"index":0,"relevance_score":0.2}]}`, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newGPUStackServer(t, "/v1/rerank", func(t *testing.T, body map[string]interface{}, w http.ResponseWriter) { io.WriteString(w, tc.body) })
			defer srv.Close()
			model, key := "reranker", "test-key"
			_, err := configuredGPUStackForTest(t, srv.URL).Rerank(t.Context(), &model, RerankRequest{Documents: []string{"a", "b"}}, &APIConfig{ApiKey: &key}, nil, nil)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%v, want %q", err, tc.message)
			}
		})
	}
}

func TestGPUStackRerankValidation(t *testing.T) {
	model, blank := "reranker", " "
	for _, tc := range []struct {
		name      string
		model     *string
		documents []string
		suffix    string
		message   string
	}{
		{"empty documents", &model, nil, "v1/rerank", ""},
		{"missing model", nil, []string{"a"}, "v1/rerank", "model name"},
		{"blank model", &blank, []string{"a"}, "v1/rerank", "model name"},
		{"missing suffix", &model, []string{"a"}, "", "URL suffix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			driver := NewGPUStackModel(nil, URLSuffix{Rerank: tc.suffix})
			result, err := driver.Rerank(t.Context(), tc.model, RerankRequest{Documents: tc.documents}, nil, nil, nil)
			if tc.message == "" {
				if err != nil || result == nil || len(result.Data) != 0 {
					t.Fatalf("result=%v, error=%v", result, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%v, want %s", err, tc.message)
			}
		})
	}
}

func TestGPUStackTranscribeAudio(t *testing.T) {
	withSSRFBypass(t)
	path := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(path, []byte("audio-data"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"json", "stream-json", "stream-sse"} {
		for _, authenticated := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/auth=%t", mode, authenticated), func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodPost || r.URL.Path != "/v1/audio/transcriptions" {
						t.Errorf("request=%s %s", r.Method, r.URL.Path)
					}
					wantAuth := ""
					if authenticated {
						wantAuth = "Bearer test-key"
					}
					if r.Header.Get("Authorization") != wantAuth {
						t.Errorf("auth=%q", r.Header.Get("Authorization"))
					}
					if err := r.ParseMultipartForm(1 << 20); err != nil {
						t.Error(err)
						return
					}
					defer r.MultipartForm.RemoveAll()
					file, header, err := r.FormFile("file")
					if err != nil {
						t.Error(err)
						return
					}
					defer file.Close()
					data, err := io.ReadAll(file)
					if err != nil || string(data) != "audio-data" || header.Filename != "sample.wav" {
						t.Errorf("audio=%q, filename=%s, error=%v", data, header.Filename, err)
					}
					if r.FormValue("model") != "whisper" || r.FormValue("language") != "zh" || r.FormValue("response_format") != "json" {
						t.Errorf("form=%v", r.Form)
					}
					if mode != "json" && r.FormValue("stream") != "true" {
						t.Error("stream field missing")
					}
					if mode == "stream-sse" {
						w.Header().Set("Content-Type", "text/event-stream")
						io.WriteString(w, "data: {\"type\":\"transcript.text.delta\",\"delta\":\"你好\"}\n\ndata: {\"type\":\"transcript.text.done\",\"text\":\"你好\"}\n\n")
					} else {
						w.Header().Set("Content-Type", "application/json")
						io.WriteString(w, `{"text":"你好"}`)
					}
				}))
				defer srv.Close()
				var apiConfig *APIConfig
				if authenticated {
					key := "test-key"
					apiConfig = &APIConfig{ApiKey: &key}
				}
				driver := configuredGPUStackForTest(t, srv.URL+"/v1/")
				model := "whisper"
				config := &ASRConfig{Params: map[string]interface{}{"language": "zh", "response_format": "json"}}
				if mode == "json" {
					response, err := driver.TranscribeAudio(t.Context(), &model, &path, apiConfig, config, nil)
					if err != nil {
						t.Fatal(err)
					}
					if response.Text != "你好" {
						t.Fatalf("text=%q", response.Text)
					}
				} else {
					var chunks []string
					err := driver.TranscribeAudioWithSender(t.Context(), &model, &path, apiConfig, config, nil, func(content, _ *string) error {
						if content != nil {
							chunks = append(chunks, *content)
						}
						return nil
					})
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(chunks, []string{"你好", "[DONE]"}) {
						t.Fatalf("chunks=%v", chunks)
					}
				}
			})
		}
	}
}

func TestGPUStackInferenceErrors(t *testing.T) {
	withSSRFBypass(t)
	path := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(path, []byte("audio-data"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected authorization")
		}
		http.Error(w, "backend unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	driver := configuredGPUStackForTest(t, srv.URL)
	model := "model"
	sender := func(*string, *string) error { t.Error("sender called for failed response"); return nil }
	for name, call := range map[string]func() error{
		"rerank": func() error {
			_, err := driver.Rerank(t.Context(), &model, RerankRequest{Documents: []string{"a"}}, nil, nil, nil)
			return err
		},
		"asr": func() error { _, err := driver.TranscribeAudio(t.Context(), &model, &path, nil, nil, nil); return err },
		"asr stream": func() error {
			return driver.TranscribeAudioWithSender(t.Context(), &model, &path, nil, nil, nil, sender)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "backend unavailable") {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestGPUStackAudioSenderErrors(t *testing.T) {
	withSSRFBypass(t)
	path := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(path, []byte("audio-data"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/transcriptions") {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"text":"hello"}`)
		} else {
			io.WriteString(w, "audio")
		}
	}))
	defer srv.Close()
	driver := configuredGPUStackForTest(t, srv.URL)
	model := "model"
	want := errors.New("receiver stopped")
	sender := func(*string, *string) error { return want }
	for _, err := range []error{
		driver.TranscribeAudioWithSender(t.Context(), &model, &path, nil, nil, nil, sender),
	} {
		if !errors.Is(err, want) {
			t.Errorf("error=%v, want %v", err, want)
		}
	}
}

func TestGPUStackAudioSurfacesEmbeddedErrors(t *testing.T) {
	withSSRFBypass(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"status_code":500,"detail":"Transcription failed","headers":null}`))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	driver := configuredGPUStackForTest(t, srv.URL)
	model, apiKey := "m", "test-key"
	config := &APIConfig{ApiKey: &apiKey}
	sender := func(*string, *string) error { return nil }
	for name, call := range map[string]func() error{
		"asr": func() error {
			_, err := driver.TranscribeAudio(t.Context(), &model, &path, config, nil, nil)
			return err
		},
		"asr stream": func() error {
			return driver.TranscribeAudioWithSender(t.Context(), &model, &path, config, nil, nil, sender)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); err == nil || !strings.Contains(err.Error(), "Transcription failed") {
				t.Errorf("err=%v, want the embedded failure", err)
			}
		})
	}
}
