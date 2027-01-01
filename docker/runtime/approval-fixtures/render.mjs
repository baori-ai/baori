// Writes an approvers file for the approval fixture, with the subjects of three real test people, for tests only:
//
//   node render.mjs <file> maya=<subject> sara=<subject> tomas=<subject>
//
// The roles stay those of approvers.json beside it; only the subject each person has at the issuer named egret changes.
// The guard reads the written file as it reads any approvers file and takes no subject from its environment.
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'

const NAMES = ['maya', 'sara', 'tomas']

const refuse = (sentence) => {
  process.stderr.write(`${sentence}\n`)
  process.exit(2)
}

const subjectsOf = (given) => {
  const subjects = new Map()
  for (const pair of given) {
    const at = pair.indexOf('=')
    const name = pair.slice(0, Math.max(at, 0))
    if (!NAMES.includes(name)) refuse(`Give each subject as maya=, sara= or tomas=, not ${pair}.`)
    if (subjects.has(name)) refuse(`${name} is given twice.`)
    subjects.set(name, pair.slice(at + 1).trim())
  }
  return subjects
}

const check = (subjects) => {
  for (const name of NAMES) {
    const subject = subjects.get(name) ?? ''
    if (subject === '') refuse(`${name} has no subject. Give ${NAMES.join(', ')} one each.`)
    if (subject.includes('@'))
      refuse(`The subject of ${name} holds an @. Give the subject id, never an email.`)
  }
  if (new Set(subjects.values()).size !== NAMES.length)
    refuse('Two people have the same subject. Each approver must be a different person.')
}

const [file, ...given] = process.argv.slice(2)
if (file === undefined || file.includes('='))
  refuse('Name the file to write first, then the three subjects.')
const subjects = subjectsOf(given)
check(subjects)

const approvers = JSON.parse(readFileSync(join(import.meta.dirname, 'approvers.json'), 'utf8'))
for (const [name, subject] of subjects) approvers.people[name].users.egret = subject
writeFileSync(file, `${JSON.stringify(approvers, null, 2)}\n`)
