import { readFileSync } from 'node:fs'

const own = new URL('../../../package.json', import.meta.url)

/** The exact version of this baori, which a package outside this repository pins to run the suite. */
export const baoriVersion: string = (JSON.parse(readFileSync(own, 'utf8')) as { version: string })
  .version

/**
 * The CI workflow of a package outside this repository: the conformance suite on Node 25 against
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
  '          node-version: 25\n' +
  '      - run: npm install --no-audit --no-fund --ignore-scripts\n' +
  '      - name: The Baori conformance suite, offline on the fake, with no key\n' +
  '        run: npm test\n'
