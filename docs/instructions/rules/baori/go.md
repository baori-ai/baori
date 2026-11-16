# Go

The rules for the guard under `runtime/`. The runtime is standard library plus the two store modules RL-cc7d names, so the rules lean on what the standard library and the toolchain give: `gofmt`, `go vet`, `log/slog`, `testing/synctest`, `sync.WaitGroup.Go`. Lint is `golangci-lint`, installed as a tool on the machine and in CI, never as a module dependency.

<!-- trigger: runtime/** -->

- Code is formatted with `gofumpt` and `goimports`, and passes `go vet` and `golangci-lint` with `errcheck`, `govet`, `staticcheck`, `unused`, `ineffassign`, `gosec`, `errorlint`, `exhaustive`, `nilerr`, `bodyclose`, `noctx`, `gocritic`, `revive`, `gocyclo`, `gocognit`, `funlen`, `nestif`, `lll`, `misspell`, `nolintlint`, `depguard`, `forbidigo`, `nakedret`, `thelper`, `tparallel`, `dupl`, `goconst`, `gochecknoinits`, `gochecknoglobals` and `musttag` enabled. <!-- @rule RL-0abb -->
- Development tools are installed outside the module. MUST NOT add a `tool` directive to `runtime/go.mod`; it adds `require` lines beyond the two store modules RL-cc7d allows. <!-- @rule RL-ea87 -->
- MUST NOT `panic`; return an error. <!-- @rule RL-ff3b -->
- `os.Exit` and `log.Fatal` appear only in `main()`, once; `main()` calls `run(args []string) error` and holds no other logic. <!-- @rule RL-7083 -->
- Wrap an error with `fmt.Errorf("...: %w", err)` and match it with `errors.Is` or `errors.As`. MUST NOT compare error strings. <!-- @rule RL-c817 -->
- An error string is lowercase, has no trailing punctuation, does not start with "failed to" or "unable to", and does not repeat what the wrapped error already says. <!-- @rule RL-d3c6 -->
- A sentinel error is `var ErrName = errors.New(...)`; a custom error type's name ends in `Error`. <!-- @rule RL-271f -->
- Handle an error once: log it or return it, never both. <!-- @rule RL-a426 -->
- MUST NOT write `init()` functions or mutable package-level variables; pass dependencies in. <!-- @rule RL-48e8 -->
- A function that does I/O or can block takes `context.Context` as its first parameter. MUST NOT store a context in a struct. <!-- @rule RL-2f91 -->
- Every goroutine has an owner that can stop it and wait for it, started with `sync.WaitGroup.Go` or an equivalent owner. MUST NOT start a goroutine nobody waits for. <!-- @rule RL-8b4c -->
- A channel is unbuffered or has size one, unless its size is a named constant whose reason is in the module doc. <!-- @rule RL-22dd -->
- A mutex is a named, non-pointer field, never embedded and never copied; slices and maps are copied when they cross an API boundary. <!-- @rule RL-41a3 -->
- A package name is short, lowercase and singular, never `util`, `common`, `helpers`, `shared`, `lib` or `misc`. Names do not repeat their package (`plan.Plan` is fine, `plan.PlanStep` is not), and getters have no `Get` prefix. <!-- @rule RL-c408 -->
- Imports are in two groups: the standard library, then the module's own packages. <!-- @rule RL-05d4 -->
- Logging uses `log/slog` with structured attributes; every record inside a run carries `runId` and, inside a step, `stepId`. <!-- @rule RL-2deb -->
- Every `http.Server` sets `ReadHeaderTimeout`; a streaming handler (the event stream over SSE) sets its deadlines per request through `http.ResponseController`. Every outbound request is built with `http.NewRequestWithContext`, and every response body is closed. <!-- @rule RL-095c -->
- A struct that is marshalled to JSON has a tag on every field. <!-- @rule RL-50dc -->
- A duration is a `time.Duration` and an instant is a `time.Time`; MUST NOT hold time in a bare integer. <!-- @rule RL-c789 -->
- Tests are table-driven with named cases, call `t.Helper()` in helpers and report `got` and `want`. MUST NOT import an assertion library. <!-- @rule RL-4a81 -->
- Tests never sleep: time and concurrency are tested inside `testing/synctest`. <!-- @rule RL-d225 -->
- Every Go package, including the Postgres store, reaches 95% coverage with offline tests, and test:go -race runs before every push and in CI within a 5-minute budget on a developer machine. <!-- @rule RL-f26f discovered:rd-20261116-025342 -->
- A seam only tests need lives in a test file or behind a build tag, so the shipped binary carries none. <!-- @rule RL-fd77 discovered:rd-20261112-100935 -->
- Keep github.com/jackc/pgx/v5 at >= v5.13.0 in runtime/go.mod (no downgrade below the release that fixed the Rows.Values panic and the simple-protocol batch SQL injection). <!-- @rule RL-064b discovered:rd-20261116-025342 -->
- After pgx.ParseConfig of an environment-supplied URL, reject or override config.DefaultQueryExecMode when it is QueryExecModeSimpleProtocol, so a url parameter can never switch the store or statement executor to the simple protocol. <!-- @rule RL-785f discovered:rd-20261116-025342 -->
- Every loop over *sql.Rows (pgx stdlib or sqlite) defers rows.Close() and checks rows.Err() after the loop; the error from rows.Close() is not a substitute for rows.Err(). <!-- @rule RL-5b7b discovered:rd-20261116-025342 -->
- All database calls on *sql.DB/*sql.Conn/*sql.Tx use the Context variants (QueryContext, ExecContext, QueryRowContext, BeginTx, PingContext); no bare Query/Exec/QueryRow/Begin/Ping calls in runtime/. <!-- @rule RL-4efa discovered:rd-20261116-025342 -->
- The long-lived Postgres store *sql.DB from stdlib.OpenDB sets explicit pool bounds (SetMaxOpenConns, plus SetConnMaxIdleTime/SetConnMaxLifetime) instead of relying on database/sql's unlimited default. <!-- @rule RL-4cf8 discovered:rd-20261116-025342 -->
- Every sql.Open of the modernc sqlite driver is followed by db.SetMaxOpenConns(n) (n=1 for the writer store). <!-- @rule RL-c595 discovered:rd-20261116-025342 -->
- Per-connection PRAGMAs (busy_timeout, foreign_keys, journal_mode, synchronous) are set in the DSN via _pragma or the validated shorthand keys, never by a one-off db.ExecContext("PRAGMA ...") on a pooled *sql.DB. <!-- @rule RL-e722 discovered:rd-20261116-025342 -->
- Every modernc sqlite DSN, including read-only inspection opens (mode=ro), sets a busy timeout (_pragma=busy_timeout(N) or _busy_timeout=N). <!-- @rule RL-a7f8 discovered:rd-20261116-025342 -->
- Transactions that write to the sqlite store begin IMMEDIATE (DSN _txlock=immediate or explicit BEGIN IMMEDIATE) rather than the default deferred mode. <!-- @rule RL-00da discovered:rd-20261116-025342 -->
- _pragma DSN values are built only from code constants, never from configuration or user input (optionally enforce with sqlite.StrictPragmas(true)). <!-- @rule RL-2152 discovered:rd-20261116-025342 -->
