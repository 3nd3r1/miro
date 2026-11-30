---
id: TASK-19
title: Add deterministic eval suite schema and runner in internal/eval
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T14:22:00Z'
updated_date: '2026-11-30T14:23:00Z'
labels: []
milestone: m-4
dependencies: []
priority: high
type: feature
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Air-gapped sites need a self-contained, deterministic (temperature 0) eval runner to validate the local OpenAI-compatible llama.cpp endpoint after activation before committing a rollout. Keep the implementation stdlib-only using JSON eval suites.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/eval defines JSON Suite, Case, Result, and CaseResult schemas with validation for suite name, non-empty cases, prompt, expected substring and/or regex matchers, and pass threshold in (0, 1]
- [x] #2 eval.Runner posts each case to /v1/chat/completions with temperature 0, evaluates substring and regex expectations, computes pass rate against threshold, and returns structured per-case results
- [x] #3 evals/ includes deterministic sample suites (passing basic suite and failing suite) suitable for offline llama.cpp tests
- [x] #4 Go unit tests with httptest cover substring matching, regex matching, temperature 0 enforcement, threshold pass/fail, invalid suites, and HTTP errors, and make check passes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create internal/eval/eval.go with Suite, Case, Result, and CaseResult JSON schemas, ReadSuite/Validate functions, and HTTPRunner targeting OpenAI-compatible /v1/chat/completions with temperature=0.
2. Support expected substring (contains), regex (regex), optional case-insensitive matching, max_tokens, and pass_threshold in (0, 1].
3. Add deterministic sample eval suites evals/basic.json and evals/failing.json for offline llama.cpp testing.
4. Add unit tests in internal/eval/eval_test.go using httptest.Server covering substring, regex, temperature=0 request verification, threshold pass/fail, invalid suites, and HTTP/decode errors.
5. Verify with make check.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added stdlib-only deterministic eval suite schema and HTTP runner in internal/eval (Suite, Case, Result, CaseResult, ReadSuite, Validate, HTTPRunner enforcing temperature=0 against /v1/chat/completions with substring and regex matchers and pass_threshold). Added sample suites evals/basic.json and evals/failing.json and unit tests verified with make check (0 lint issues).
<!-- SECTION:FINAL_SUMMARY:END -->
