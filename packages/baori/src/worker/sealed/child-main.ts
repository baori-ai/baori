import { join } from 'node:path'
import type { Plan } from '@baori/contract'

import { keepOnlyInEnvironment } from '../../config.js'
import { useAnswers } from '../../connectors/fakes/answer.js'
import { compiledTools } from '../../connectors/tools-file.js'
import { setToolTable } from '../../connectors/tool-table.js'
import { BuildError } from '../../errors/BuildError.js'
import { notAnAgent } from '../../errors/declarations.js'
import { workerStartFailed } from '../../errors/worker.js'
import { loadModule, loadProject, type Project } from '../../project/load-project.js'
import { Agent } from '../../steps/Agent.js'
import { applyFakes } from '../../testing/registry.js'
import { hostFakes } from '../fakehost/host-main.js'
import { fakeLine, proxiesOf, type FakeLine } from '../fakehost/proxy.js'
import type { CallMessage, StartMessage, StartingMessage } from '../messages.js'
import { answerCall, type PathIndexes } from './answers/index.js'
import { captureChannel, type SealedChannel } from './channel.js'
import { loadFakes, useFakes } from './connections.js'
import { messageOf } from './failures.js'
import { importFromSnapshot } from './origin-imports.js'
import { buildIndex } from './path-index.js'
import { refuseCopies } from './refuse-copies.js'

/** How long the process may take to wind down once its channel has closed. */
const windDownMs = 1_000

async function loadAgent(project: Project, plan: Plan): Promise<Agent> {
  const file = project.classFile(plan.agent)
  const loaded = await loadModule(join(project.root, file))
  const cls = loaded.default
  const agent: unknown = typeof cls === 'function' ? Reflect.construct(cls, []) : undefined
  if (!(agent instanceof Agent)) throw notAnAgent('default', file)
  return agent
}

/**
 * Loads the project, every plan's agent, then its fake files. Their AI and other fakes answer here;
 * each connection is a proxy the fake host answers, so this process holds no fake state.
 */
async function loadAgents(
  root: string,
  plans: readonly Plan[],
  line: FakeLine,
): Promise<PathIndexes> {
  const project = await loadProject(root)
  setToolTable(compiledTools(project.root))
  useAnswers(project.root)
  const loaded: { plan: Plan; agent: Agent }[] = []
  for (const plan of plans) loaded.push({ plan, agent: await loadAgent(project, plan) })
  useFakes(proxiesOf(await loadFakes(project), line))
  return new Map(loaded.map(({ plan, agent }) => [plan.agent, buildIndex(plan, agent)]))
}

function refusalOf(error: unknown): StartingMessage {
  const stopped = error instanceof BuildError ? error : workerStartFailed(messageOf(error))
  return { refused: { code: stopped.code, message: stopped.message } }
}

/** Answers the one call this process is given, and hears the fake host's answers through the front. */
async function serveOneCall(
  { root, plans, fakes }: StartMessage['start'],
  channel: SealedChannel,
): Promise<void> {
  const line = fakeLine(channel.send)
  const indexes = await loadAgents(root, plans, line)
  applyFakes(fakes)
  let answered = false
  channel.onMessage((message) => {
    if (line.hear(message) || answered) return
    answered = true
    void answerCall(indexes, message as CallMessage).then(channel.send)
  })
}

async function start(begin: StartMessage['start'], channel: SealedChannel): Promise<void> {
  try {
    if (begin.origin !== undefined) importFromSnapshot(begin.root, begin.origin)
    if (begin.host === true) await hostFakes(begin.root, begin.fakes, channel)
    else await serveOneCall(begin, channel)
    channel.send({ ready: true } satisfies StartingMessage)
  } catch (error) {
    channel.send(refusalOf(error))
  }
}

/** The sealed process: it takes the channel out of reach first, then loads project code when told. */
export function runSealed(): void {
  const channel = captureChannel()
  refuseCopies()
  keepOnlyInEnvironment('TMPDIR')
  process.once('disconnect', () => {
    setTimeout(() => process.exit(0), windDownMs).unref()
  })
  channel.onMessage((message) => {
    channel.send({ heard: true } satisfies StartingMessage)
    void start((message as StartMessage).start, channel)
  })
  channel.send({ hello: true } satisfies StartingMessage)
}
