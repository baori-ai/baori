import type { BeatKind } from './beat-kind.js'
import type { Template } from './caption-context.js'
import { budget, raised } from '../budget/captions.js'
import { answer, decision, expired, finish, skipped } from './caption-decide.js'
import { creditsCaption, titleCaption } from './frame/frame-captions.js'
import {
  dive,
  enter,
  fallback,
  gate,
  notify,
  parallel,
  step,
  surface,
  wait,
  write,
} from './caption-flow.js'

const TEMPLATES: Readonly<Record<BeatKind, Template>> = {
  title: ({ plan }) => titleCaption(plan),
  enter,
  step,
  gate,
  parallel,
  dive,
  inner: step,
  surface,
  decision,
  skipped,
  answer,
  expired,
  budget,
  raised,
  wait,
  write,
  fallback,
  notify,
  finish,
  credits: ({ plan }) => creditsCaption(plan),
}

/** The one caption of a beat, from its captions.md template. No model writes any of it. */
export const captionOf: Template = (context, beat) => TEMPLATES[beat.kind](context, beat)
