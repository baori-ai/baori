# The guard command: technical

**Source:** `runtime/cmd/guard/main.go`, package `main`.

## Behaviour

| Arguments | Output | Exit |
| --- | --- | --- |
| `version` | `baori guard 0.1.0` on stdout | 0 |
| anything else, or none | "baori guard 0.1.0: the guard is not built yet, only `guard version` works" on stderr | 1 |

`main` passes `os.Args[1:]` to `run(args []string) error`; a returned error is printed to stderr and exits 1. The version is the constant `version` in the same file.

## Tests

None yet. `go test ./...` passes with no test files.
