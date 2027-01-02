/** Help for the commands of a server, of keys, of people's data and of proof, and for those the plugin alone runs. */
import { usage as crypto } from '../crypto/crypto-command.js'
import { usage as exportKeys } from '../crypto/export-keys-command.js'
import { deployUsage } from '../deploy/deploy-flags.js'
import { usage as eraseCase } from '../erase/erase-command.js'
import { usage as eraseSubject } from '../erase/erase-subject.js'
import { gateUsage } from '../gate/gate-flags.js'
import { usage as presence } from '../key/presence-command.js'
import { keyUsages } from '../keys/key-flags.js'
import { usage as leave } from '../leave/leave-command.js'
import { usage as logs } from '../logs/logs-flags.js'
import { usage as removeLimits } from '../policy/remove-limits-command.js'
import { sendUsage } from '../policy/send-address.js'
import { pullUsage } from '../pull/pull-flags.js'
import { releaseUsage } from '../release/release-flags.js'
import { rollbackUsage } from '../rollback/rollback-flags.js'
import { usageOf as subjectUsage } from '../subject/subject-command.js'
import { correctUsage } from '../subject/subject-correct.js'
import { type HelpEntries, shown } from './entry.js'

const server: HelpEntries = [
  shown('gate', 'Run the checks of a release, for a CI job', gateUsage),
  shown('release', 'Check, build and sign a release', releaseUsage),
  shown('deploy', 'Set up the server or the cloud a release runs on', deployUsage),
  shown('rollback', 'Go back to an earlier release', rollbackUsage),
  shown('logs', 'Read the runs of your server from the last 7 days', logs),
  shown('pull', 'Ask your server to fetch an approved release', pullUsage),
  shown('policy:send', 'Send the signed trust policy to your server', sendUsage),
  shown('policy:remove-limits', 'Take the plan limits off your server', removeLimits),
]

const keys: HelpEntries = [
  shown('key:create', 'Make a key for a program and show it once', keyUsages.create),
  shown('key:list', 'List the keys of this project', keyUsages.list),
  shown('key:revoke', 'Take a key back', keyUsages.revoke),
  shown('key:presence', 'Save the public key of this device', presence),
  shown('crypto', 'Show what protects your server', crypto),
  shown('crypto:export-keys', 'Export the keys of your server for a move', exportKeys),
]

const people: HelpEntries = [
  shown('subject:show', 'Show what is kept about one person', subjectUsage('show')),
  shown('subject:correct', 'Correct one thing kept about a person', correctUsage),
  shown('subject:erase', 'Erase what the local guard keeps about a person', subjectUsage('erase')),
  shown('erase', 'Erase a case here or a person on your server', eraseCase, eraseSubject),
]

const proof: HelpEntries = [
  shown('receipt', 'Write the receipt of this session', 'baori receipt [--share-details]'),
  shown('risk', 'Say the risk of a release in a sentence', 'baori risk --facts <file>'),
  shown(
    'trust-card',
    'Draw the trust card of a release',
    'baori trust-card --facts <file> [--untick <name>] [--make]',
  ),
]

const rest: HelpEntries = [
  shown('preview', 'Show the newest receipt as a page, offline', 'baori preview'),
  shown('band', 'Print where this project stands', 'baori band'),
  shown('leave', 'Set Baori aside in this project', leave),
]

const waitsForHost = 'The Baori plugin runs it: it waits for the message of a host on stdin.'

const pluginOnly: HelpEntries = [
  [
    'hook:scrub',
    { words: 'Scrub a message', usage: ['baori hook:scrub', waitsForHost], hidden: waitsForHost },
  ],
  [
    'hook:app-guard',
    {
      words: 'Judge a tool call',
      usage: ['baori hook:app-guard claude-code|codex', waitsForHost],
      hidden: waitsForHost,
    },
  ],
  [
    'sandbox:check',
    {
      words: 'Check the sandbox settings',
      usage: [
        'baori sandbox:check',
        'The Baori plugin runs it when a session starts. Run baori doctor to check a project yourself.',
      ],
      hidden:
        'The Baori plugin runs it when a session starts; baori doctor is the check for a person.',
    },
  ],
]

export const serverEntries: HelpEntries = [
  ...server,
  ...keys,
  ...people,
  ...proof,
  ...rest,
  ...pluginOnly,
]
