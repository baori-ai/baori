---
id: "TD-01MBA5SZJAZDXTH0MQQBE8JF89"
title: "Dropping one installation's schema takes the vectors of another in the same Postgres database"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "runtime/internal/store/postgres/meaning.go"
found_in:
  change: "01MB879AMNYRFANMV0HW81BQHZ"
  issue: "199"
  stage: "development"
found_by: "paqad-development"
session: "7ca487cc-502d-4921-b4d9-552e017b8927"
created_at: "2027-01-02T03:06:33.863Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`runtime/internal/store/postgres/meaning.go` runs `CREATE EXTENSION IF NOT EXISTS vector` with the search_path of the store's url. On a database without the extension, it lands in the first schema of that path.

When two installations use two schemas of one database, the one that starts first owns the extension and the other uses it from there (`meaning` finds it by name). Dropping the first schema with `DROP SCHEMA ... CASCADE`, for example to remove that installation, also drops the extension and with it the `embedding` column of `knowledge_vectors` in the other schema. Its vectors are gone and storing a document fails with SQLSTATE 42703. A restart does not help, as the store makes the table only when it is missing and the table still stands, without its column. Nothing warns of it.

Seen on pgvector/pgvector:pg16 with two schemas, and in the CI job go-race 2/3, where the tests share one database. The tests now put the extension in `public` first (`runtime/internal/store/conformance/harness.go`). The product is unchanged. Two installations in two databases, and one installation in `public`, are not touched by this.

Options: create the extension in `public` when the user may, or say in the docs to create it in a lasting schema before the first start.
