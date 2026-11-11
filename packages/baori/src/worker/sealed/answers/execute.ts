import { connectorAnswer } from '../../../connectors/fakes/answer.js'
import { BuildError } from '../../../errors/BuildError.js'
import { CodeStep } from '../../../steps/CodeStep.js'
import { connectorToolName } from '../../../steps/connector-tool.js'
import { Notification } from '../../../steps/Notification.js'
import { Tool } from '../../../steps/Tool.js'
import type { Schema } from '../../../steps/types.js'
import { answerOf, fakeOf } from '../../../testing/registry.js'
import type { Fields } from '../../messages.js'
import { deniedFailure, isDenied, messageOf, NoAnswer, Stated } from '../failures.js'
import type { PathIndex, StepSlot } from '../path-index.js'
import { checked } from '../validate.js'
import { contextOf, readPure, stepOf } from './request.js'

interface Body {
  readonly name: string
  readonly isWrite: boolean
  readonly output: Schema | undefined
}

async function validInput(
  name: string,
  schema: Schema | undefined,
  input: unknown,
): Promise<unknown> {
  const result = await checked(schema, input)
  if (result.valid) return result.value
  throw new Stated(`${name} was given an input its schema refuses: ${result.why}`, false)
}

function failureOf(body: Body, error: unknown): Error {
  if (isDenied(error)) return deniedFailure(body.name, error)
  if (error instanceof BuildError) return new Stated(error.message, false)
  if (body.isWrite) return new NoAnswer(messageOf(error))
  return new Stated(`${body.name} threw: ${messageOf(error)}`, true)
}

async function validOutput(body: Body, output: unknown): Promise<Fields> {
  const result = await checked(body.output, output)
  if (result.valid) return { output: result.value }
  if (body.isWrite) throw new NoAnswer(result.why)
  throw new Stated(`${body.name} returned an output its schema refuses: ${result.why}`, false)
}

function run(tool: Tool, input: unknown, attempt: Fields): unknown {
  const fake = fakeOf('tool', tool.constructor.name)
  if (fake !== undefined) return answerOf(fake, input)
  const connector = connectorToolName(tool.constructor)
  if (connector !== undefined) {
    return Promise.resolve(connectorAnswer(connector, input)).then(({ output }) => output)
  }
  if (tool.run === undefined) throw new Stated(`${tool.constructor.name} has no run method.`, false)
  return tool.run(input as never, {
    operationId: typeof attempt.operationId === 'string' ? attempt.operationId : undefined,
    attempt: typeof attempt.attempt === 'number' ? attempt.attempt : 1,
  })
}

async function settled(body: Body, work: () => unknown): Promise<Fields> {
  let output: unknown
  try {
    output = await work()
  } catch (error) {
    if (error instanceof Stated) throw error
    throw failureOf(body, error)
  }
  return output === undefined ? {} : validOutput(body, output)
}

async function executeTool(tool: Tool, request: Fields): Promise<Fields> {
  const name = tool.constructor.name
  const input = await validInput(name, tool.input, request.input)
  const body = { name, isWrite: tool.access === 'write', output: tool.output }
  return settled(body, () => run(tool, input, request))
}

function executeCode(step: CodeStep, request: Fields): Promise<Fields> {
  const name = step.constructor.name
  const body = { name, isWrite: false, output: step.output }
  return settled(body, () => {
    if (step.run === undefined) throw new Stated(`${name} has no run method.`, false)
    return step.run(request.input as never)
  })
}

function preview(slot: StepSlot, notification: Notification, request: Fields): Fields {
  const reading = readPure(slot.path, (c) => notification.message?.(c), contextOf(request))
  return typeof reading.value === 'string' ? { preview: reading.value } : {}
}

/** Runs a tool's or a code step's body, or works out a notification's message. */
export async function answerExecute(index: PathIndex, request: Fields): Promise<Fields> {
  const slot = stepOf(index, request)
  const { instance } = slot
  if (instance instanceof Tool) return executeTool(instance, request)
  if (instance instanceof CodeStep) return executeCode(instance, request)
  if (instance instanceof Notification) return preview(slot, instance, request)
  throw new Stated(`${slot.path} is not a step the worker runs.`, false)
}
