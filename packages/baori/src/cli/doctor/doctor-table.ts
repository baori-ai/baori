import type { Health } from '../../connections/health.js'
import type { DoctorReport } from './doctor-report.js'

const heads = {
  live: 'Connections, judged for live mode:',
  fakes: 'Connections, for information only: this runs on fakes, so a grey row stops nothing.',
} as const

function rowOf({ name, driver, state, granted, missing, fix, note }: Health): string[] {
  const dot = state === 'green' ? '●' : '○'
  const used = granted ? `${driver}, granted` : `${driver}, not granted`
  const said = missing.length === 0 ? (note ?? 'ready') : missing.join(', ')
  const label = state === 'green' ? 'Next' : 'Fix'
  return [
    `${dot} ${state}  ${name} (${used}): ${said}`,
    ...(fix === null ? [] : [`  ${label}: ${fix}`]),
  ]
}

/** The doctor's table: one dotted row per connection, a fix line under each grey one and a next action under a green one that has one. */
export function doctorLines(report: DoctorReport): string[] {
  if (report.connections.length === 0) return ['No connections are declared in config/.']
  const rows = report.connections.flatMap(rowOf)
  const end = report.ready ? [] : ['A granted connection is grey, so live mode is not ready.']
  return [heads[report.mode], ...rows, ...end]
}
