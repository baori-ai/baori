/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */

export type Risk = 'low' | 'medium' | 'high'

export interface Widget {
  name: string
  risk?: Risk
}
