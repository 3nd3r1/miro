package eval

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSuiteValidationErrors(t *testing.T) {
	cases := []struct {
		name  string
		suite *Suite
	}{
		{name: "nil suite", suite: nil},
		{name: "missing name", suite: &Suite{PassThreshold: 1, Cases: []Case{{Name: "c", Prompt: "hi", Contains: "hi"}}}},
		{name: "zero threshold", suite: &Suite{Name: "s", PassThreshold: 0, Cases: []Case{{Name: "c", Prompt: "hi", Contains: "hi"}}}},
		{name: "threshold above 1", suite: &Suite{Name: "s", PassThreshold: 1.5, Cases: []Case{{Name: "c", Prompt: "hi", Contains: "hi"}}}},
		{name: "no cases", suite: &Suite{Name: "s", PassThreshold: 1}},
		{name: "missing case name", suite: &Suite{Name: "s", PassThreshold: 1, Cases: []Case{{Prompt: "hi", Contains: "hi"}}}},
		{name: "missing prompt", suite: &Suite{Name: "s", PassThreshold: 1, Cases: []Case{{Name: "c", Contains: "hi"}}}},
		{name: "missing matcher", suite: &Suite{Name: "s", PassThreshold: 1, Cases: []Case{{Name: "c", Prompt: "hi"}}}},
		{name: "negative max tokens", suite: &Suite{Name: "s", PassThreshold: 1, Cases: []Case{{Name: "c", Prompt: "hi", Contains: "hi", MaxTokens: -1}}}},
		{name: "invalid regex", suite: &Suite{Name: "s", PassThreshold: 1, Cases: []Case{{Name: "c", Prompt: "hi", Regex: "[unclosed"}}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.suite.Validate()
			if !errors.Is(err, ErrInvalidSuite) {
				t.Fatalf("expected ErrInvalidSuite, got %v", err)
			}
		})
	}
}

func TestSampleEvalSuitesLoadCleanly(t *testing.T) {
	evalsDir := filepath.Join("..", "..", "evals")
	if _, err := os.Stat(evalsDir); errors.Is(err, os.ErrNotExist) {
		t.Skip("evals dir not present in isolated build sandbox")
	}
	for _, name := range []string{"basic.json", "failing.json"} {
		s, err := ReadSuite(filepath.Join(evalsDir, name))
		if err != nil {
			t.Fatalf("ReadSuite %s: %v", name, err)
		}
		if s.Name == "" || len(s.Cases) == 0 {
			t.Fatalf("unexpected sample suite %s: %+v", name, s)
		}
	}
}

func TestHTTPRunnerDeterministicAndThresholds(t *testing.T) {
	var seenTemps []float64
	var seenPaths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		var raw map[string]any
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		temp, ok := raw["temperature"].(float64)
		if !ok {
			http.Error(w, "missing temperature field", http.StatusBadRequest)
			return
		}
		seenTemps = append(seenTemps, temp)

		msgs, _ := raw["messages"].([]any)
		msg0, _ := msgs[0].(map[string]any)
		prompt, _ := msg0["content"].(string)

		reply := "unknown"
		switch {
		case strings.Contains(prompt, "PONG"):
			reply = "pong!"
		case strings.Contains(prompt, "2 + 2"):
			reply = "The answer is 4."
		case strings.Contains(prompt, "capital"):
			reply = "London"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": reply}},
			},
		})
	}))
	defer srv.Close()

	suite := &Suite{
		Name:          "mixed",
		PassThreshold: 0.6,
		Cases: []Case{
			{Name: "pong", Prompt: "Reply PONG", Contains: "PONG", CaseInsensitive: true, MaxTokens: 16},
			{Name: "math", Prompt: "What is 2 + 2?", Regex: `\b4\b`},
			{Name: "capital", Prompt: "What is the capital of France?", Contains: "Paris"},
		},
	}

	runner := HTTPRunner{Client: srv.Client()}
	res, err := runner.Run(context.Background(), srv.URL, suite)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(seenTemps) != 3 {
		t.Fatalf("expected 3 requests, got %d", len(seenTemps))
	}
	for i, temp := range seenTemps {
		if temp != 0 {
			t.Fatalf("request %d used temperature %v, want 0", i, temp)
		}
		if seenPaths[i] != "/v1/chat/completions" {
			t.Fatalf("request %d path %q, want /v1/chat/completions", i, seenPaths[i])
		}
	}
	if !res.Passed || res.PassedCases != 2 || res.TotalCases != 3 {
		t.Fatalf("expected 2/3 pass at 0.6 threshold, got %+v", res)
	}
	if res.Cases[2].Passed || !strings.Contains(res.Cases[2].Reason, "Paris") {
		t.Fatalf("expected case 2 failure reason mentioning Paris, got %+v", res.Cases[2])
	}

	// Raising threshold to 1.0 should fail the same 2/3 result.
	suite.PassThreshold = 1.0
	resFail, err := runner.Run(context.Background(), srv.URL+"/v1/chat/completions", suite)
	if err != nil {
		t.Fatalf("Run high threshold: %v", err)
	}
	if resFail.Passed || resFail.PassedCases != 2 {
		t.Fatalf("expected fail at 1.0 threshold, got %+v", resFail)
	}
}

func TestHTTPRunnerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Mode") == "empty" {
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{}})
			return
		}
		http.Error(w, "model crashed", http.StatusInternalServerError)
	}))
	defer srv.Close()

	suite := &Suite{
		Name:          "err-test",
		PassThreshold: 1.0,
		Cases:         []Case{{Name: "c1", Prompt: "hi", Contains: "hi"}},
	}
	runner := HTTPRunner{Client: srv.Client()}
	if _, err := runner.Run(context.Background(), srv.URL, suite); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP 500 error, got %v", err)
	}
	if _, err := runner.Run(context.Background(), "", suite); err == nil {
		t.Fatalf("expected error for empty baseURL")
	}
}
