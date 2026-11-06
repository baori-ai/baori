import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const LOCK = '.paqad/capability-lock.json'
const MAP = 'docs/instructions/rules/rule-script-map.yml'
const CLAIM = /\.paqad\/scripts\/rules\/[^\s`'"]+\.mjs/g
const JUDGED = new Set(['deterministic', 'heuristic'])
const COMPILE = 'Run paqad-ai rules compile, then commit the map and the lock.'
const REGISTER =
  'Re-register it through ~/.paqad-ai/current/base/skills/rule-script-generator/scripts/register-script.mjs, then commit the map and the lock.'

const lockedDigest = (root) => {
  const path = join(root, LOCK)
  if (!existsSync(path)) return null
  try {
    return JSON.parse(readFileSync(path, 'utf8')).capabilities?.['rule-scripts']?.digest ?? null
  } catch {
    return null
  }
}

const UNREACHED =
  "paqad-ai's computeRuleScriptsDigest cannot be reached, so the lock was not compared"
const REACH_FIX =
  'Fix: point loadPaqadDigest in scripts/find-paqad.mjs at where this paqad-ai keeps it, or install a paqad-ai that has it.'

const digestNow = (digestOf, root) => {
  if (digestOf === null) return { why: `${UNREACHED}. ${REACH_FIX}` }
  try {
    return { digest: digestOf(root) }
  } catch (error) {
    return { why: `${UNREACHED}: ${String(error)}. ${REACH_FIX}` }
  }
}

const lockProblems = (digestOf, root) => {
  const { digest, why } = digestNow(digestOf, root)
  if (why !== undefined) return [why]
  const locked = lockedDigest(root)
  if (locked === null) return [`${LOCK} holds no rule-scripts digest. ${COMPILE}`]
  if (locked === digest) return []
  return [
    `${LOCK} disagrees with paqad-ai's own digest of ${MAP} and the registered scripts: one of them changed, or this paqad-ai computes the digest differently from the one that wrote the lock. Either way, run paqad-ai rules compile with this paqad-ai, then commit the map and the lock.`,
  ]
}

const claimsOf = (rule) => [
  ...new Set([
    ...(rule.text.match(CLAIM) ?? []),
    ...(rule.enforced_by ?? []).filter((one) => one.match(CLAIM)),
  ]),
]

const unregisteredClaims = (rule) => {
  const registered = rule.scripts.map((script) => script.path)
  return claimsOf(rule)
    .filter((path) => !registered.includes(path))
    .map((path) => `${rule.id} claims ${path}, which the map does not register for it. ${REGISTER}`)
}

const claimProblems = (map) =>
  map.rules.filter((rule) => JUDGED.has(rule.verifiability?.kind)).flatMap(unregisteredClaims)

const fixtureFlagProblems = (map) =>
  map.rules.flatMap((rule) =>
    rule.scripts
      .filter((script) => script.fixtures_passed !== true)
      .map((script) => `${rule.id} records fixtures_passed false for ${script.path}. ${REGISTER}`),
  )

/** What leaves a rule unjudged while every script still passes: a map or lock out of step. */
export const mapProblems = (paqad, root, { map, digestOf }) => [
  ...(paqad.isRuleScriptMapStale(root)
    ? [`${MAP} is stale against the rule files. ${COMPILE}`]
    : []),
  ...lockProblems(digestOf, root),
  ...claimProblems(map),
  ...fixtureFlagProblems(map),
]
