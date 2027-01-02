// Which areas a change touches (CI plan fix 6), from the files it changes against a base. Shared files run every
// area, and so does anything that cannot be worked out: a missing base, a failed git call or no changed files.
import { spawnSync } from 'node:child_process'

const EVERYTHING = [
  /^package(-lock)?\.json$/u,
  /^tsconfig[^/]*\.json$/u,
  /^packages\/contract\//u,
  /^\.github\//u,
  /^scripts\/checks/u,
  /^lefthook\.yml$/u,
  /^\.paqad\/configs\//u,
  /^runtime\/go\.(mod|sum)$/u,
]
// A Go test holds the policy in the AWS guide to the command that prints it, so the guide needs the Go checks too. Go
// tests hold the connector's copies of the tokens, the fonts and the lockup to their sources, and the browser tests of
// the view open the connector's pages, so those paths need both.
const AREAS = [
  [
    'go',
    /^(runtime\/|docs\/drivers\/aws\.md$|packages\/tokens\/src\/tokens\.css$|packages\/view\/(public\/fonts\/|src\/components\/(shell\/Lockup\.tsx|bao\/logo-paths\.ts)$))/u,
  ],
  ['docker', /^(runtime\/|docker\/|scripts\/(dockerproofs|docker-extra-ca|spike-s14))/u],
  [
    'ts',
    /^(packages|test|scripts|examples|plugins)\/|\.(ts|tsx|mjs|js)$|^(eslint|knip|\.jscpd|\.prettier)|^runtime\/internal\/egret\/(chain|pages|passkey|golive|viewlink)\//u,
  ],
  [
    'release',
    /^((packages|runtime|examples)\/|scripts\/(npm-release|clean-machine|docker-extra-ca|runtime-binaries|runtime-sbom|presence\/sbom|after-release|contract-pack\/tag|deploy-pin\/)|plugins\/build\/)/u,
  ],
  [
    'listing',
    /^(verified-packages\.json|packages\/connector-|packages\/baori\/src\/connector\/|scripts\/listing)/u,
  ],
]
export const ALL_AREAS = ['all', ...AREAS.map(([area]) => area)]

/** The areas the changed files need; every area for a shared file or an empty list. */
export function areasOf(files) {
  if (files.length === 0 || files.some((file) => EVERYTHING.some((shared) => shared.test(file))))
    return new Set(ALL_AREAS)
  const areas = new Set(['all'])
  for (const file of files) for (const [area, path] of AREAS) if (path.test(file)) areas.add(area)
  return areas
}

/** The files changed from base to the working tree, committed or not, or undefined when git cannot say. */
export function changedFiles(base, cwd, run = spawnSync) {
  const lines = (args) => {
    const done = run('git', args, { cwd, encoding: 'utf8' })
    return done.status === 0 ? done.stdout.split('\n').filter(Boolean) : undefined
  }
  const since = lines(['diff', '--name-only', `${base}...HEAD`])
  const open = lines(['diff', '--name-only', 'HEAD'])
  const added = lines(['ls-files', '--others', '--exclude-standard'])
  if (since === undefined || open === undefined || added === undefined) return undefined
  return [...new Set([...since, ...open, ...added])]
}
