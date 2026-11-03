// The guard, not this file, ever reaches api.openai.com.
import { parse } from 'yaml'
import { tierOf } from './ai'

export function modelTier(source: string): string {
  const doc = parse(source) as { model: string }
  return tierOf(doc.model)
}
