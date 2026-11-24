// The sweep plan: from the resources tagged baori:sandbox=nightly, the kept data of each finished environment, one whose
// function is gone and whose newest piece is older than the minimum age. Remove keeps data on purpose; this deletes it.
import { ENVIRONMENT_TAG, LOG_PREFIX, PREFIX, SECRET_PREFIX, TAG_KEY, TAG_VALUE } from './names.mjs'

const SHAPES = {
  table: /^arn:aws:dynamodb:[a-z0-9-]+:[0-9]{12}:table\/([^/]+)$/u,
  bucket: /^arn:aws:s3:::([^/]+)$/u,
  secret: /^arn:aws:secretsmanager:[a-z0-9-]+:[0-9]{12}:secret:(.+)$/u,
}
const PREFIXES = { table: PREFIX, bucket: PREFIX, secret: SECRET_PREFIX }

/** Reads one listed resource: its kind and name when it is a baori- table or bucket or a baori/ secret. */
const pieceOf = (arn) => {
  for (const [kind, shape] of Object.entries(SHAPES)) {
    const name = shape.exec(arn)?.[1]
    if (name !== undefined && name.startsWith(PREFIXES[kind])) return { kind, name, arn }
  }
  return undefined
}

const tagOf = (mapping, key) => mapping.Tags?.find((tag) => tag.Key === key)?.Value

/** Groups the tagged pieces by environment; a piece with no environment tag (the A5 and A6 fixtures) is skipped. */
export const environmentsOf = (listing) => {
  const found = new Map()
  for (const mapping of listing) {
    const environment = tagOf(mapping, ENVIRONMENT_TAG)
    const piece = pieceOf(mapping.ResourceARN)
    if (tagOf(mapping, TAG_KEY) !== TAG_VALUE || environment === undefined || piece === undefined) {
      continue
    }
    if (!environment.startsWith(PREFIX)) continue
    found.set(environment, [...(found.get(environment) ?? []), piece])
  }
  return found
}

/** Old enough: every piece's creation is known and the newest is at least minAgeMs ago; a min age of 0 takes all. */
const oldEnough = (pieces, { created, now, minAgeMs }) => {
  if (minAgeMs <= 0) return true
  const times = pieces.map((piece) => created.get(piece.arn))
  if (times.some((time) => time === undefined)) return false
  return now - Math.max(...times) >= minAgeMs
}

const deletes = (inputs, piece) => {
  const region = ['--region', inputs.region]
  const resource = `${piece.kind} ${piece.name}`
  const gone = (argv) => ({ resource, argv: ['aws', ...argv, ...region], missingOk: true })
  if (piece.kind === 'table')
    return [gone(['dynamodb', 'delete-table', '--table-name', piece.name])]
  if (piece.kind === 'bucket') {
    return [
      { resource, kind: 'empty-bucket', bucket: piece.name, missingOk: true },
      gone(['s3api', 'delete-bucket', '--bucket', piece.name]),
    ]
  }
  const secret = ['secretsmanager', 'delete-secret', '--secret-id', piece.arn]
  return [gone([...secret, '--force-delete-without-recovery'])]
}

/** Lambda makes its log groups untagged, so they are never deleted: one with no retention gets a short one. */
const retentionSteps = (inputs, groups) =>
  groups
    .filter((group) => group.logGroupName.startsWith(LOG_PREFIX))
    .filter((group) => group.retentionInDays === undefined)
    .map((group) => ({
      resource: `log group ${group.logGroupName}`,
      argv: ['aws', 'logs', 'put-retention-policy', '--log-group-name', group.logGroupName].concat([
        '--retention-in-days',
        String(inputs.retentionDays),
        '--region',
        inputs.region,
      ]),
    }))

/**
 * Every call sweep makes, given what discovery read: the tagged listing, the environments whose function is still
 * there, each piece's creation time and the log groups. Nothing of a live or young environment is touched.
 */
export const planSweep = (inputs, seen) => {
  const steps = []
  for (const [environment, pieces] of environmentsOf(seen.listing)) {
    if (seen.live.has(environment)) continue
    if (!oldEnough(pieces, { created: seen.created, now: seen.now, minAgeMs: inputs.minAgeMs })) {
      continue
    }
    steps.push(...pieces.flatMap((piece) => deletes(inputs, piece)))
  }
  return [...steps, ...retentionSteps(inputs, seen.logGroups)]
}
