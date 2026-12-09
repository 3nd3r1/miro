---
id: TASK-32
title: Create GitHub social preview card and repository metadata
status: To Do
assignee: []
created_date: '2026-12-09T10:56:00Z'
labels:
  - marketing
  - design
milestone: m-8
dependencies: []
priority: low
type: chore
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When the repository URL is shared on Hacker News, Lobsters, Discord, or social platforms, a blank default GitHub card fails to communicate what miro does. A clean social preview image matching the repo aesthetic plus a tight description and topic list makes every shared link self-explanatory.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A 1280x640 OpenGraph social preview image is saved under `docs/assets/social-preview.png` matching the existing logo and dark dashboard palette
- [ ] #2 The rendered image is visually inspected to confirm legible text, clean margins, and no clipping at thumbnail scale
- [ ] #3 A one-line GitHub repository description and curated topic tags are prepared for the user to apply (or applied if authorized)
<!-- AC:END -->
