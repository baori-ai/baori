import { readFileSync } from 'node:fs'
import type { Readable } from 'node:stream'
import { parse } from 'yaml'
import type { ZodType } from 'zod'
import { checkPlan } from '@baori/contract'
import { Agent } from 'baori'
import { explain } from './explain.js'
import type { Options } from '../options.js'

export const parts = [readFileSync, parse, checkPlan, Agent, explain]
export type Parts = [Readable, ZodType, Options]
