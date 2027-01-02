import { readFileSync } from 'node:fs'

const own = new URL('../../../package.json', import.meta.url)

const manifest = JSON.parse(readFileSync(own, 'utf8')) as {
  readonly version: string
  readonly dependencies: Readonly<Record<string, string>>
}

/** The exact version of this baori, which a package outside this repository pins to run the suite. */
export const baoriVersion: string = manifest.version

const inRepository = '*'
const contractRange = manifest.dependencies['@baori/contract'] ?? inRepository

/**
 * What a new package asks for of Baori. A published baori names the exact contract it depends on itself, so the package
 * gets that one and this baori. In this repository the ranges are "*", kept for a workspace package and replaced by
 * this version for a package outside.
 */
export function rangesFor({ outside }: { readonly outside?: boolean }): {
  readonly contract: string
  readonly baori: string
} {
  if (contractRange !== inRepository) return { contract: contractRange, baori: baoriVersion }
  const range = outside === true ? baoriVersion : inRepository
  return { contract: range, baori: range }
}

/**
 * The CI workflow of a package outside this repository: the conformance suite on Node 26 against
 * the package's own fake, with no vendor key and no secret, on every push and pull request.
 */
export const suiteWorkflow: string =
  'name: baori-suite\n\n' +
  'on:\n  push:\n  pull_request:\n\n' +
  'permissions:\n  contents: read\n\n' +
  'jobs:\n' +
  '  conformance:\n' +
  '    runs-on: ubuntu-latest\n' +
  '    steps:\n' +
  '      - uses: actions/checkout@v4\n' +
  '        with:\n' +
  '          persist-credentials: false\n' +
  '      - uses: actions/setup-node@v4\n' +
  '        with:\n' +
  '          node-version: 26\n' +
  '      - run: npm install --no-audit --no-fund --ignore-scripts\n' +
  '      - name: The Baori conformance suite, offline on the fake, with no key\n' +
  '        run: npm test\n'
