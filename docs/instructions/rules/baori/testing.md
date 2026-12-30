# Testing

What a Baori test looks like and the bar it must reach. "Done" is always a test passing, never a model saying so. Tests use what the platform ships: Node's test runner with `node:assert/strict` for TypeScript, the `testing` package for Go.

<!-- trigger: ** -->

- Coverage is at least 95% for lines, branches and functions in every package. TypeScript runs `node --test --experimental-test-coverage --test-coverage-lines=95 --test-coverage-branches=95 --test-coverage-functions=95 --test-coverage-include='src/**'` (Node 22.8 or later); Go runs `go test -race -covermode=atomic -coverprofile` and the gate fails when `go tool cover -func` reports a package below 95%. Generated files, examples, scripts and Go `main()` functions are excluded. By the owner's ruling, `packages/view` gates `src/state`, `src/diagram` and `src/data` only and leaves out `src/components`, `src/hooks` and `src/main.tsx`, which get render tests and the browser walk with no number. The floor never goes down. <!-- @rule RL-0b2d -->
- TypeScript tests use `node:test` and `node:assert/strict`; Go tests use `testing`. MUST NOT add a third-party test runner, assertion library or mocking library. <!-- @rule RL-eff2 -->
- Framework code (the repo root and `packages/`) keeps its TypeScript tests in `test/` as `<subject>.test.ts`; an application under `examples/<p>/agents/` keeps them in `tests/` or `tests/<module>/`; a Go test lives next to its code as `<file>_test.go`. <!-- @rule RL-8fca -->
- A test's name is a sentence about behaviour (`refuses a write without access`). MUST NOT start it with "should" or "test". <!-- @rule RL-1095 -->
- One behaviour per test. <!-- @rule RL-253a -->
- MUST NOT commit `.only`, `.skip`, `todo` or `t.Skip`. One exception, by exact path, allowed by the owner on 30 December 2026: a test in `test/presence-helper-linux.test.ts` or `test/presence-helper-mac.test.ts` may take the option `{ skip }`, set once in that file to `false` on the right platform and to a written reason on any other. `.only`, `todo` and every other form of skip stay forbidden there too, and the CI job of each platform fails when one of these tests cannot run. <!-- @rule RL-fc32 -->
- Mock only at a boundary: the store, a notifier, a connector, a model adapter, the clock. MUST NOT mock a module of the package under test. <!-- @rule RL-b815 -->
- Time is faked: `mock.timers` in `node:test`, `testing/synctest` in Go. MUST NOT sleep in a test. <!-- @rule RL-7fa3 -->
- Snapshots are used only for a compiled plan and an event stream, stored as readable JSON. <!-- @rule RL-6f9d -->
- Fixtures are synthetic and short, never copied from real customer data. <!-- @rule RL-2dc2 -->
- A fake system behaves like the real one for every case the tests use and records every call it receives, so a test can assert what was sent. <!-- @rule RL-dd28 -->
- Once Acme Shop runs, the milestone is an end-to-end test in the gate: `npm run dev`, play the 140 EUR refund with no key, approve with 120, the run finishes with 120, and the first step starts within 60 seconds. <!-- @rule RL-ab82 -->
- The hot paths (compiling a plan, reducing the event stream, the guard's proxy) each have a benchmark, and a regression of more than 10% fails. The demo plan compiles in under 200 ms and the view renders 1,000 events in under 100 ms. <!-- @rule RL-a5f1 -->
- An acceptance criterion proved by a Go test has a root TypeScript test with a literal title that runs that Go test, because the acceptance check cannot read _test.go files. <!-- @rule RL-07da discovered:rd-20261112-100935 -->
- Tests act and read through Locator methods (locator.click/fill/textContent/getAttribute) and never the selector-taking Page shortcuts page.click, page.fill, page.textContent or page.getAttribute. <!-- @rule RL-9062 discovered:rd-20261116-025342 -->
- Page tests wait with web assertions or locator.waitFor, not page.waitForSelector. <!-- @rule RL-4f20 discovered:rd-20261112-100935 -->
- Page tests read the DOM through locator.evaluate or locator.evaluateAll, not page.$eval or page.$$eval. <!-- @rule RL-4803 discovered:rd-20261112-100935 -->
- A new locator in packages/view/test targets the page by role and accessible name (getByRole, getByLabel) or an explicit data- attribute, never by a CSS class or id selector such as locator('.approve'). <!-- @rule RL-bb34 discovered:rd-20261116-025342 -->
- The shared page opener in packages/view/test/page-support.ts records a Playwright trace (context.tracing.start with screenshots and snapshots) and keeps it only when the test fails. <!-- @rule RL-5cf5 discovered:rd-20261116-025342 -->
