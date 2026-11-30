---
id: TASK-19
title: Add deterministic eval suite schema and runner in internal/eval
status: To Do
assignee: []
created_date: '2026-11-30T14:22:00Z'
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
- [ ] #1 internal/eval defines JSON Suite, Case, Result, and CaseResult schemas with validation for suite name, non-empty cases, prompt, expected substring and/or regex matchers, and pass threshold in (0, 1]
- [ ] #2 eval.Runner posts each case to /v1/chat/completions with temperature 0, evaluates substring and regex expectations, computes pass rate against threshold, and returns structured per-case results
- [ ] #3 evals/ includes deterministic sample suites (passing basic suite and failing suite) suitable for offline llama.cpp tests
- [ ] #4 Go unit tests with httptest cover substring matching, regex matching, temperature 0 enforcement, threshold pass/fail, invalid suites, and HTTP errors, and make check passes
<!-- AC:END -->
