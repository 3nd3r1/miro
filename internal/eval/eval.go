package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	defaultMaxTokens   = 32
	maxOutputSnippet   = 200
	defaultHTTPTimeout = 30 * time.Second
)

// ErrInvalidSuite indicates an eval suite JSON file failed schema validation.
var ErrInvalidSuite = errors.New("invalid eval suite")

// Suite defines a deterministic set of prompt/expectation checks and a pass threshold.
type Suite struct {
	Name          string  `json:"name"`
	PassThreshold float64 `json:"pass_threshold"`
	Cases         []Case  `json:"cases"`
}

// Case defines a single deterministic prompt and expected output matcher.
type Case struct {
	Name            string `json:"name"`
	Prompt          string `json:"prompt"`
	Contains        string `json:"contains,omitempty"`
	Regex           string `json:"regex,omitempty"`
	CaseInsensitive bool   `json:"case_insensitive,omitempty"`
	MaxTokens       int    `json:"max_tokens,omitempty"`
}

// CaseResult records the outcome of a single eval case.
type CaseResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Output string `json:"output,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Result summarizes an eval suite execution against a local inference endpoint.
type Result struct {
	Suite         string       `json:"suite"`
	Passed        bool         `json:"passed"`
	PassedCases   int          `json:"passed_cases"`
	TotalCases    int          `json:"total_cases"`
	PassRate      float64      `json:"pass_rate"`
	PassThreshold float64      `json:"pass_threshold"`
	Cases         []CaseResult `json:"cases,omitempty"`
}

// Runner executes an eval suite against an OpenAI-compatible inference server.
type Runner interface {
	Run(ctx context.Context, baseURL string, suite *Suite) (*Result, error)
}

// HTTPRunner executes eval suites via HTTP POST to /v1/chat/completions at temperature 0.
type HTTPRunner struct {
	Client *http.Client
}

// Validate checks suite invariants and compiles case regular expressions.
func (s *Suite) Validate() error {
	if s == nil {
		return fmt.Errorf("%w: nil suite", ErrInvalidSuite)
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("%w: missing suite name", ErrInvalidSuite)
	}
	if s.PassThreshold <= 0 || s.PassThreshold > 1 {
		return fmt.Errorf("%w: pass_threshold %v must be in (0, 1]", ErrInvalidSuite, s.PassThreshold)
	}
	if len(s.Cases) == 0 {
		return fmt.Errorf("%w: suite must contain at least one case", ErrInvalidSuite)
	}
	for i, c := range s.Cases {
		if err := validateCase(i, c); err != nil {
			return err
		}
	}
	return nil
}

func validateCase(idx int, c Case) error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("%w: cases[%d] missing name", ErrInvalidSuite, idx)
	}
	if strings.TrimSpace(c.Prompt) == "" {
		return fmt.Errorf("%w: cases[%d] missing prompt", ErrInvalidSuite, idx)
	}
	if c.Contains == "" && c.Regex == "" {
		return fmt.Errorf("%w: cases[%d] must specify contains or regex", ErrInvalidSuite, idx)
	}
	if c.MaxTokens < 0 {
		return fmt.Errorf("%w: cases[%d] has negative max_tokens %d", ErrInvalidSuite, idx, c.MaxTokens)
	}
	if c.Regex != "" {
		if _, err := compileCaseRegex(c); err != nil {
			return fmt.Errorf("%w: cases[%d] invalid regex: %w", ErrInvalidSuite, idx, err)
		}
	}
	return nil
}

// ReadSuite reads, parses, and validates an eval suite JSON file.
func ReadSuite(path string) (*Suite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read eval suite: %w", err)
	}
	var s Suite
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%w: parse json: %w", ErrInvalidSuite, err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Run executes every case in suite deterministically (temperature 0) against baseURL.
func (r HTTPRunner) Run(ctx context.Context, baseURL string, suite *Suite) (*Result, error) {
	if err := suite.Validate(); err != nil {
		return nil, err
	}
	endpoint := completionsURL(baseURL)
	if endpoint == "" {
		return nil, errors.New("inference base URL is required")
	}

	res := &Result{
		Suite:         suite.Name,
		TotalCases:    len(suite.Cases),
		PassThreshold: suite.PassThreshold,
		Cases:         make([]CaseResult, 0, len(suite.Cases)),
	}

	for _, c := range suite.Cases {
		cr, err := r.runCase(ctx, endpoint, c)
		if err != nil {
			return nil, fmt.Errorf("eval case %q: %w", c.Name, err)
		}
		if cr.Passed {
			res.PassedCases++
		}
		res.Cases = append(res.Cases, cr)
	}

	res.PassRate = float64(res.PassedCases) / float64(res.TotalCases)
	res.Passed = res.PassRate >= res.PassThreshold
	return res, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func (r HTTPRunner) runCase(ctx context.Context, endpoint string, c Case) (CaseResult, error) {
	maxTokens := c.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	reqBody, err := json.Marshal(chatRequest{
		Messages:    []chatMessage{{Role: "user", Content: c.Prompt}},
		Temperature: 0,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		return CaseResult{}, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return CaseResult{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return CaseResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return CaseResult{}, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CaseResult{}, fmt.Errorf("inference endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return CaseResult{}, fmt.Errorf("parse chat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return CaseResult{}, errors.New("chat response contained no choices")
	}

	output := strings.TrimSpace(parsed.Choices[0].Message.Content)
	passed, reason := evaluateOutput(c, output)
	return CaseResult{
		Name:   c.Name,
		Passed: passed,
		Output: truncateSnippet(output),
		Reason: reason,
	}, nil
}

func evaluateOutput(c Case, output string) (bool, string) {
	if c.Contains != "" {
		haystack, needle := output, c.Contains
		if c.CaseInsensitive {
			haystack = strings.ToLower(haystack)
			needle = strings.ToLower(needle)
		}
		if !strings.Contains(haystack, needle) {
			return false, fmt.Sprintf("output did not contain %q", c.Contains)
		}
	}
	if c.Regex != "" {
		re, err := compileCaseRegex(c)
		if err != nil {
			return false, fmt.Sprintf("invalid regex: %v", err)
		}
		if !re.MatchString(output) {
			return false, fmt.Sprintf("output did not match regex %q", c.Regex)
		}
	}
	return true, ""
}

func compileCaseRegex(c Case) (*regexp.Regexp, error) {
	pattern := c.Regex
	if c.CaseInsensitive && !strings.HasPrefix(pattern, "(?i)") {
		pattern = "(?i)" + pattern
	}
	return regexp.Compile(pattern)
}

func completionsURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return ""
	}
	if strings.HasSuffix(trimmed, "/v1/chat/completions") {
		return trimmed
	}
	return trimmed + "/v1/chat/completions"
}

func truncateSnippet(s string) string {
	if len(s) <= maxOutputSnippet {
		return s
	}
	return s[:maxOutputSnippet] + "..."
}
