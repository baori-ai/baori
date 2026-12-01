// Reads Paqad's release notes and plans the Baori release that includes them.
const LEVELS = ['patch', 'minor', 'major']
const SEMVER = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/

export const isStrictSemver = (version) => typeof version === 'string' && SEMVER.test(version)

/** The `Release type: major|minor|patch` line of Paqad's release notes. Throws a sentence when it is missing or unknown. */
export function releaseType(notes) {
  const found = /^\s*Release type:\s*(\S+)\s*$/im.exec(typeof notes === 'string' ? notes : '')
  if (found === null) {
    throw new Error(
      'the Paqad release notes have no "Release type: major|minor|patch" line: add it to the Paqad release notes and dispatch again.',
    )
  }
  const level = found[1].toLowerCase()
  if (!LEVELS.includes(level)) {
    throw new Error(
      `the Paqad release type "${found[1]}" is not major, minor or patch: correct the Release type line in the Paqad release notes and dispatch again.`,
    )
  }
  return level
}

/** The bigger of two release levels. */
export const biggest = (a, b) => (LEVELS.indexOf(a) >= LEVELS.indexOf(b) ? a : b)

/** The version after a bump of the given level. */
export function bump(version, level) {
  if (!isStrictSemver(version)) {
    throw new Error(`${String(version)} is not a strict semver: fix the version in package.json.`)
  }
  const [major, minor, patch] = version.split('.').map(Number)
  if (level === 'major') return `${major + 1}.0.0`
  if (level === 'minor') return `${major}.${minor + 1}.0`
  return `${major}.${minor}.${patch + 1}`
}

export const releaseNote = (paqadVersion, level) =>
  `Includes Paqad ${paqadVersion}, ${level} changes`

/** The Baori release a Paqad release leads to: its level is the bigger of Paqad's and Baori's own change. */
export function planRelease({ baoriVersion, paqadVersion, notes, ownLevel = 'patch' }) {
  const paqadLevel = releaseType(notes)
  const level = biggest(paqadLevel, ownLevel)
  return {
    level,
    paqadLevel,
    next: bump(baoriVersion, level),
    note: releaseNote(paqadVersion, paqadLevel),
  }
}
