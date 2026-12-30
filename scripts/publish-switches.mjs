#!/usr/bin/env node
// Says which jobs of plugin-publish.yml are on, as step outputs. A repository variable turns its job on only at exactly
// "on": GitHub compares text without case in an if, so the comparison is made here. A job that is off is skipped.
import { appendFileSync } from 'node:fs'
import process from 'node:process'

const SWITCHES = {
  plugin: 'BAORI_PLUGIN_PUBLISH',
  homebrew: 'BAORI_HOMEBREW_PUBLISH',
  marketplace: 'BAORI_MARKETPLACE_PUBLISH',
}

for (const [job, variable] of Object.entries(SWITCHES)) {
  const on = process.env[variable] === 'on'
  process.stdout.write(`${variable} is ${on ? 'on' : 'off'}.\n`)
  if (process.env.GITHUB_OUTPUT !== undefined)
    appendFileSync(process.env.GITHUB_OUTPUT, `${job}=${String(on)}\n`)
}
