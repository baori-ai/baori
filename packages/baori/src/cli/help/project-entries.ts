/** Help for the commands of a project on a developer's own machine: start, build and run, make, connect and test. */
import { usage as addCase } from '../case/case-add-command.js'
import { usage as captureEval } from '../case/eval-capture-command.js'
import { usage as acceptTools } from '../connections/accept-command.js'
import { usage as connect } from '../connections/connect-command.js'
import { usage as acceptInto } from '../connections/into-package.js'
import { usage as recordAnswer } from '../connections/record-command.js'
import { usage as create } from '../create/create-command.js'
import { usage as syncKnowledge } from '../knowledge/sync-command.js'
import { usageOf as classUsage } from '../make/classes/class-command.js'
import { usageOf as storeUsage } from '../make/class-files.js'
import { usage as makeConnector } from '../make/connector-command.js'
import { mcpUsage } from '../make/connector-mcp.js'
import { usage as makeEval } from '../make/eval-command.js'
import { usageOf as packageUsage } from '../make/packages/write-package.js'
import { usage as publishStubs } from '../make/project/stub-publish-command.js'
import { usage as makeSkill } from '../make/skill-command.js'
import { doctorHelp, storyUsage, usages } from '../parse-flags.js'
import { usage as testUsage } from '../test/test-flags.js'
import { type HelpEntries, shown } from './entry.js'

const start: HelpEntries = [
  shown('create', 'Make a new project, or add Baori to a repository', create),
  shown('doctor', 'Check the connections, the store and the sign-ins', ...doctorHelp),
]

const buildAndRun: HelpEntries = [
  shown('build', 'Check the project and write the plan of each agent', usages.build),
  shown('dev', 'Run the project here, with the view', usages.dev),
  shown('explain', 'Say in plain words what an agent does', usages.explain),
  shown('entries:list', 'List the addresses a run can start from', 'baori entries:list [--json]'),
  shown('story', 'Save a finished run as one file to open offline', storyUsage),
]

const make: HelpEntries = [
  shown('make:agent', 'Write a new agent', classUsage('agent')),
  shown('make:step', 'Write a new step', classUsage('step')),
  shown('make:tool', 'Write a new tool', classUsage('tool')),
  shown('make:approval', 'Write a step that a person approves', classUsage('approval')),
  shown('make:notification', 'Write a new notification', classUsage('notification')),
  shown('make:event', 'Write an event that starts a run', classUsage('event')),
  shown('make:memory', 'Write a memory an agent keeps', storeUsage('memory')),
  shown('make:knowledge', 'Write a knowledge set an agent reads', storeUsage('knowledge')),
  shown('make:channel', 'Write a package that sends messages', packageUsage('make:channel')),
  shown('make:skill', 'Write a new skill', makeSkill),
  shown('make:eval', 'Write the first eval case of an agent', makeEval),
  shown('make:connector', 'Write a new connector package', makeConnector, mcpUsage),
  shown('make:package', 'Write a package with steps to share', packageUsage('make:package')),
  shown('stub:publish', 'Copy the make templates here to change them', publishStubs),
]

const connecting: HelpEntries = [
  shown('connect', 'Sign in to a connection', connect),
  shown('connections:accept', 'Accept the tools an MCP server offers', acceptTools, acceptInto),
  shown('connections:record', 'Record one answer of a tool for the fakes', recordAnswer),
  shown('knowledge:sync', 'Read the documents of a knowledge set again', syncKnowledge),
]

const testing: HelpEntries = [
  shown('test', 'Run the case tests, the evals or the scale test', testUsage),
  shown('case:add', 'Save the made-up copy of a case', addCase),
  shown('eval:capture', 'Turn a failed run into an eval case', captureEval),
]

export const projectEntries: HelpEntries = [
  ...start,
  ...buildAndRun,
  ...make,
  ...connecting,
  ...testing,
]
