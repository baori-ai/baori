import { createHash } from 'node:crypto'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const LOCK = '.paqad/capability-lock.json'
const MAP = 'docs/instructions/rules/rule-script-map.yml'
const CLAIM = /\.paqad\/scripts\/rules\/[^\s`'"]+\.mjs/g
const JUDGED = new Set(['deterministic', 'heuristic'])
const COMPILE = 'Run paqad-ai rules compile, then commit the map and the lock.'
const REGISTER =
  "Re-register it through paqad's register-script.mjs, then commit the map and the lock."

/** paqad's computeRuleScriptsDigest is not exported, so this repeats it from what is exported. */
export const ruleScriptsDigest = (paqad, root, map) =>
  createHash('sha256')
    .update(paqad.serializeRuleScriptMap(map))
    .update('\0')
    .update(paqad.scriptFilesHash(root, map))
    .digest('hex')

const lockedDigest = (root) => {
  const path = join(root, LOCK)
  if (!existsSync(path)) return null
  try {
    return JSON.parse(readFileSync(path, 'utf8')).capabilities?.['rule-scripts']?.digest ?? null
  } catch {
    return null
  }
}

const lockProblems = (paqad, root, map) => {
  const locked = lockedDigest(root)
  if (locked === null) return [`${LOCK} holds no rule-scripts digest. ${COMPILE}`]
  if (locked === ruleScriptsDigest(paqad, root, map)) return []
  return [`${LOCK} disagrees with ${MAP} or a registered script. ${COMPILE}`]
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
export const mapProblems = (paqad, root, map) => [
  ...(paqad.isRuleScriptMapStale(root)
    ? [`${MAP} is stale against the rule files. ${COMPILE}`]
    : []),
  ...lockProblems(paqad, root, map),
  ...claimProblems(map),
  ...fixtureFlagProblems(map),
]
