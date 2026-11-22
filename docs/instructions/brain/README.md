# The Business Brain

The Brain holds a picture of the business in the environment's run database and shows it on the See board in the console. The module page is [Brain](../../modules/brain/index/summary.md); the journey is [the See board](../../site-map/journeys/brain-see-board.md).

## The tools

The Brain's tools are on the built-in `baori` connection. Their names are kebab-case because a grant name must match `^[a-z][a-z0-9-]*`.

| Tool                      | What it does                                            | Offered to       |
| ------------------------- | ------------------------------------------------------- | ---------------- |
| `baori/picture-take`      | takes queued happenings                                 | the Brain agents |
| `baori/picture-file`      | files a happening on a thing (the only write; `intake`) | `intake` only    |
| `baori/picture-read`      | reads things and their happenings                       | the Brain agents |
| `baori/picture-stuck`     | flags things held past their kind's stuck age           | the Brain agents |
| `baori/picture-unhandled` | lists happenings no agent handles, with counts          | the Brain agents |
| `baori/picture-measures`  | reads the picture's measures                            | the Brain agents |

A customer agent cannot list a `baori` tool: the build stops it (`connector-builtin-customer`), and the guard refuses a call from an agent the tool is not offered to.

## The board JSON

`runtime/internal/brain/board/shapes.go` holds the shapes. A `Board` has `empty`, `groups` (all eight, always), `kinds` (each with its group, count and the count per state), `stuck` (id, kind, group, state and days), `stuckAll`, `unhandled` (kind, what and count), `joinFlags` and `queued`. A `ThingsPage` lists things and hides personal key values. The status Egret sees is `{installed, version, health, counts}`, and `health` holds only these codes with a count: `thing-stuck`, `happening-unhandled`, `join-flagged`, `happening-queued` and `picture-unreadable`.

## Retention and scale

Happenings follow the run record retention sweep, and each entry keeps its last 10 versions. Intake takes up to 5,000 happenings a tick in pages of 500 and skips a tick when nothing is queued.
