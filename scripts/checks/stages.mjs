// The one definition of Baori's checks (CI plan sections 2 and 3). The pre-push hook, Paqad's checks stage and CI all
// run these stages through scripts/checks.mjs, in this order: a stage starts only when the one before it is green, the
// checks inside a stage run side by side, and the first failure stops the rest. Each check runs in one stage only.
// area says which changes need it (scripts/checks/scope.mjs): ts, go, docker or listing; all runs on every change.
// needs names what a laptop must have; a check whose need is missing is skipped there with the reason, never on CI.
// Checks that share a serial key run one after another on a laptop: the Docker proofs share host ports and one compose
// project, and they, the framework and the view suites start real servers whose time limits starve when they share
// the CPU. CI runs each in a job of its own. Build, typecheck and lint share a key on every machine:
// typecheck writes the same outputs build does, and lint's type-aware rules read the built types, which a fresh
// checkout has only once build has run.

/** @typedef {{ name: string, run: string, area: string, needs?: string, serial?: string, env?: Record<string, string> }} Check */

/** @type {readonly { name: string, checks: readonly Check[] }[]} */
export const STAGES = [
  {
    name: 'static',
    checks: [
      { name: 'format', run: 'npm run format:check', area: 'all' },
      { name: 'build', run: 'npm run build', area: 'all', serial: 'build' },
      { name: 'typecheck', run: 'npm run typecheck', area: 'ts', serial: 'build' },
      // Type-aware lint over the whole tree needs more than Node's default heap (it ran out at 4 GB).
      {
        name: 'lint',
        run: 'npm run lint',
        area: 'ts',
        serial: 'build',
        env: { NODE_OPTIONS: '--max-old-space-size=8192' },
      },
      { name: 'lint-go', run: 'npm run lint:go', area: 'go', needs: 'golangci-lint' },
      { name: 'rules', run: 'npm run rules', area: 'all' },
      { name: 'private-key-scan', run: 'node scripts/deploy-pin.mjs scan', area: 'all' },
    ],
  },
  {
    name: 'fast',
    checks: [
      { name: 'workspaces', run: 'node scripts/test-workspaces.mjs rest', area: 'ts' },
      { name: 'knip', run: 'npm run knip', area: 'ts' },
      { name: 'duplicates', run: 'npm run duplicates', area: 'all' },
    ],
  },
  {
    name: 'heavy',
    checks: [
      { name: 'tooling', run: 'npm run test:tooling', area: 'all' },
      {
        name: 'framework',
        run: 'node scripts/test-workspaces.mjs framework',
        area: 'ts',
        serial: 'dev-server',
      },
      {
        name: 'view',
        run: 'node scripts/test-workspaces.mjs view',
        area: 'ts',
        serial: 'dev-server',
      },
      { name: 'go-race', run: 'npm run test:go', area: 'go' },
      { name: 'listing', run: 'npm run listing:check', area: 'listing' },
      {
        name: 'dockerproofs-rest',
        run: 'npm run test:dockerproofs',
        area: 'docker',
        needs: 'docker',
        serial: 'dev-server',
        env: { BAORI_DOCKERPROOFS_ROUND: 'rest' },
      },
      {
        name: 'dockerproofs-connector',
        run: 'npm run test:dockerproofs',
        area: 'docker',
        needs: 'docker',
        serial: 'dev-server',
        env: { BAORI_DOCKERPROOFS_ROUND: 'connector' },
      },
      {
        name: 'builder-sandbox',
        run: 'cd runtime && go test -race -tags dockerproofs -count=1 -timeout 30m ./internal/egret/builder/...',
        area: 'docker',
        needs: 'runsc',
        serial: 'dev-server',
        env: {
          BAORI_TEST_BUILDER_RUNTIME: 'runsc',
          BAORI_TEST_BUILDER_IMAGE: 'baori-builder',
          BAORI_TEST_PROXY_IMAGE: 'baori-connector',
        },
      },
    ],
  },
]
