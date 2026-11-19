---
id: "TD-01M7SR5YHD3XT3NHVAT7SNSKKD"
title: "A sync run reads its source whole: no per-document loop with checkpoints yet (section 8.5, acceptance 20)"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/knowledge/source.go"
  - "runtime/internal/knowledge/syncs/run.go"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T11:13:29.594Z"
reopened_at: null
issue: null
closed_reason: "Built: a sync reads its sources page by page from a bookmark and applies one item per document through the loop driver with batched checkpoints, and a sync run found running after a restart resumes from its bookmark; acceptance 20 and AC-6 are proved."
---

## What

Section 8.5 is built in part: a sync is a recorded run of agent knowledge:<set> with a built-in plan of one for each step, its own knowledge:<set> line in the month spend table, a visible failure, and a sentence naming the running run when it is started twice. Left out: a source read page by page from a bookmark through connector/pages per document (s85-01), the per-document loop through the loop driver with checkpoints and the slice policy, and acceptance test 20 (a large source in slices with checkpoints surviving a forced restart).

## Why it stays open

The last development dispatch of this change built B17 and kept this part as debt rather than finish it half way. Closing it means three moves that touch every source and the sync apply path at once: `knowledge.Reader` reading page by page from a bookmark (a folder as pages of files, a connection source through `connector/pages`), the applied sync driven as one item per document through the loop driver so the checkpoint book keeps its bookmark, and the source's resume marker kept only when the whole sync is applied. Acceptance 20 and criterion AC-6 (a sync interrupted part way resumes from its bookmark with the same knowledge and no item written twice) prove that move and wait with it. A sync is already a recorded run with its own budget line, drawn on the living view.
