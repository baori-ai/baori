import { takeBrain } from '../../brain/define-brain.js'
import { takeLearning } from '../../learning/define-learning.js'
import { takeUsage, type UsageDeclared } from '../../usage/define-usage.js'

/** What config/knowledge.ts, config/memory.ts, config/learning.ts and config/brain.ts declared. */
export interface HomesAndSettings {
  /** What config/knowledge.ts and config/memory.ts declared, compiled to .baori/usage.json. */
  readonly usage?: UsageDeclared
  /** What config/learning.ts declared, compiled to .baori/learning.json. */
  readonly learning?: unknown
  /** What config/brain.ts declared, compiled to .baori/brain.json. */
  readonly brain?: unknown
}

/** The homes and settings one config file declared, each only when present. */
export function takeHomesAndSettings(file: string): HomesAndSettings {
  const usage = takeUsage(file)
  const learning = takeLearning(file)
  const brain = takeBrain(file)
  return {
    ...(usage && { usage }),
    ...(learning !== undefined && { learning }),
    ...(brain !== undefined && { brain }),
  }
}

/** Keeps the later file's learning and Brain settings, and merges the homes of both files. */
export function pickHomesAndSettings(
  earlier: HomesAndSettings,
  loaded: HomesAndSettings,
): HomesAndSettings {
  const usage = loaded.usage === undefined ? earlier.usage : { ...earlier.usage, ...loaded.usage }
  const learning = loaded.learning ?? earlier.learning
  const brain = loaded.brain ?? earlier.brain
  return {
    ...(usage && { usage }),
    ...(learning !== undefined && { learning }),
    ...(brain !== undefined && { brain }),
  }
}
