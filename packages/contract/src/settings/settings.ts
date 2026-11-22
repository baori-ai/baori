import type { ValidateFunction } from 'ajv/dist/2020.js'

import { loadSchema, run, validator, type Checked } from '../validate.js'
import type * as T from '../types.js'

export type {
  LearningRecord,
  LearningSettings,
  BrainSettings,
  PictureRecord,
  UsageChoice,
  Signal,
  RoleCount,
  Evidence,
  Lesson,
  ProposalCard,
  Refused,
  Brief,
  HealthReport,
  Thing,
  Happening,
  ThingKey,
  Holder,
  DocumentHome,
} from '../types.js'

/** The raw JSON Schemas of Momo's records and settings, the Brain's settings and picture, and the usage homes. */
export const settingsSchemas: {
  readonly learning: Record<string, unknown>
  readonly learningSettings: Record<string, unknown>
  readonly brain: Record<string, unknown>
  readonly picture: Record<string, unknown>
  readonly usage: Record<string, unknown>
} = {
  learning: loadSchema('learning.json'),
  learningSettings: loadSchema('learning-settings.json'),
  brain: loadSchema('brain.json'),
  picture: loadSchema('picture.json'),
  usage: loadSchema('usage.json'),
} as const

/** The learning settings format version the build writes and the guard reads. */
export const learningFormat = 1

/** The Brain settings format version the build writes and the guard reads. */
export const brainFormat = 1

/** The usage format version the build writes and the guard reads. */
export const usageFormat = 1

/** The eight groups a kind of thing sits under. */
export const brainGroups = [
  'market',
  'offer',
  'customers',
  'work',
  'money',
  'people',
  'numbers',
  'rules',
] as const

/** The stuck age of a kind of thing, in days, when its kind says nothing. */
export const defaultStuckDays = 7

/** The records of learning.json, each checked on its own. */
export const learningRecords = [
  'signal',
  'roleCount',
  'evidence',
  'lesson',
  'proposalCard',
  'refused',
  'brief',
  'healthReport',
] as const
export type LearningRecordName = (typeof learningRecords)[number]

/** The records of picture.json, each checked on its own. */
export const pictureRecords = ['thing', 'happening'] as const
export type PictureRecordName = (typeof pictureRecords)[number]

const ofDef = (id: unknown, name: string) => validator({ $ref: `${String(id)}#/$defs/${name}` })

const validators = {
  learning: validator<T.LearningRecord>(settingsSchemas.learning),
  learningSettings: validator<T.LearningSettings>(settingsSchemas.learningSettings),
  brain: validator<T.BrainSettings>(settingsSchemas.brain),
  picture: validator<T.PictureRecord>(settingsSchemas.picture),
  usage: validator<T.UsageChoice>(settingsSchemas.usage),
}

const learningDefs = Object.fromEntries(
  learningRecords.map((name) => [name, ofDef(settingsSchemas.learning.$id, name)]),
) as Record<LearningRecordName, ValidateFunction>
const pictureDefs = Object.fromEntries(
  pictureRecords.map((name) => [name, ofDef(settingsSchemas.picture.$id, name)]),
) as Record<PictureRecordName, ValidateFunction>

/** Checks one record of learning.json by its name: a signal, evidence, a lesson, a proposal card and so on. */
export function checkLearning(name: LearningRecordName, value: unknown): Checked<unknown> {
  return run(learningDefs[name], value)
}

/** Checks a value that is any one record of learning.json. */
export function checkLearningRecord(value: unknown): Checked<T.LearningRecord> {
  return run(validators.learning, value)
}

/** Checks a compiled .baori/learning.json. */
export function checkLearningSettings(value: unknown): Checked<T.LearningSettings> {
  return run(validators.learningSettings, value)
}

/** Checks a compiled .baori/brain.json. */
export function checkBrain(value: unknown): Checked<T.BrainSettings> {
  return run(validators.brain, value)
}

/** Checks one record of picture.json by its name: a thing or a happening. */
export function checkPicture(name: PictureRecordName, value: unknown): Checked<unknown> {
  return run(pictureDefs[name], value)
}

/** Checks a value that is a thing or a happening of picture.json. */
export function checkPictureRecord(value: unknown): Checked<T.PictureRecord> {
  return run(validators.picture, value)
}

/** Checks a compiled .baori/usage.json. */
export function checkUsage(value: unknown): Checked<T.UsageChoice> {
  return run(validators.usage, value)
}
