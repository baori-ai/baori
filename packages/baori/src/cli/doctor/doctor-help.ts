import type { ConnectorPackage } from '../../connectors/package/registry.js'
import type { HealthInputs } from '../../connections/health.js'
import { type ModelDriver, runsHere } from '../../models/registry.js'

/** What a package says of its key or its address: a connector's by driver and by package name, a model's by driver. */
export function helpsOf(
  packages: readonly ConnectorPackage[],
  models: readonly ModelDriver[],
): Required<Pick<HealthInputs, 'helps' | 'starts'>> {
  const helps = new Map<string, string>()
  const starts = new Map<string, string>()
  for (const { name, block } of packages)
    for (const key of [block.driver, name])
      if (block.test_key_help !== undefined) helps.set(key, block.test_key_help)
  for (const model of models)
    if (model.test_key_help !== undefined)
      (runsHere(model) ? starts : helps).set(model.driver, model.test_key_help)
  return { helps, starts }
}
