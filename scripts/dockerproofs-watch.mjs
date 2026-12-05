// A usage watch for the Docker proofs: when BAORI_DOCKERPROOFS_WATCH names a number of seconds, every that many seconds
// it prints the machine's memory, each container's memory and the five processes holding the most, each line marked [usage], so a CI runner that is shut
// down mid-run leaves its last reading in the log (TD-01M8XZ01TXYGHKHQ04ZW59DYAS).
import { spawnSync } from 'node:child_process'
import process from 'node:process'
import { clearInterval, setInterval } from 'node:timers'

const lines = (command, args) => {
  const ran = spawnSync(command, args, { encoding: 'utf8' })
  return ran.status === 0
    ? ran.stdout.split('\n').filter((one) => one !== '')
    : [`${command} failed`]
}

/** One reading: the memory row of free -m, docker stats per container and the five largest processes by RSS (KiB). */
export const reading = (run = lines) => [
  ...run('free', ['-m']).filter((one) => one.startsWith('Mem:')),
  ...run('docker', ['stats', '--no-stream', '--format', '{{.Name}} {{.MemUsage}}']),
  ...run('ps', ['-eo', 'rss=,comm=', '--sort=-rss'])
    .slice(0, 5)
    .map((one) => `rss ${one.trim()}`),
]

/** Starts the watch when the setting names whole seconds, and returns how to stop it. */
export function startWatch(
  env = process.env,
  write = (line) => process.stdout.write(`[usage] ${line}\n`),
) {
  const seconds = Number(env.BAORI_DOCKERPROOFS_WATCH ?? '')
  if (!Number.isInteger(seconds) || seconds <= 0) return () => undefined
  const timer = setInterval(() => {
    for (const line of reading()) write(line)
  }, seconds * 1000)
  timer.unref()
  return () => {
    clearInterval(timer)
  }
}
