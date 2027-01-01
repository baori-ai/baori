import type { Health } from '../../connections/health.js'
import type { DoctorReport } from './doctor-report.js'
import { signInRows } from './doctor-signins.js'
import { driverRows, storeRow } from './doctor-store.js'
import { toolRows } from './doctor-tools.js'
import { webhookRows } from './doctor-webhooks.js'

const heads = {
  live: 'Connections, judged for live mode:',
  fakes: 'Connections, for information only: this runs on fakes, so a grey row stops nothing.',
} as const

/** Where to get a test key, or how to start a local model, under the fix of a grey row. */
const helpRows = ({ state, fix, help, start }: Health): string[] => {
  if (state === 'green' || fix === null) return []
  if (start !== undefined) return [`  Local model: ${start}`]
  return help === undefined ? [] : [`  Test key: ${help}`]
}

function rowOf(row: Health): string[] {
  const { name, driver, state, granted, missing, fix, note } = row
  const dot = state === 'green' ? '●' : '○'
  const used = granted ? `${driver}, granted` : `${driver}, not granted`
  const said = missing.length === 0 ? (note ?? 'ready') : missing.join(', ')
  const label = state === 'green' ? 'Next' : 'Fix'
  return [
    `${dot} ${state}  ${name} (${used}): ${said}`,
    ...(fix === null ? [] : [`  ${label}: ${fix}`]),
    ...helpRows(row),
  ]
}

const greyLine = 'A granted connection is grey, so live mode is not ready.'
const storeLine = 'The store is not ready, so live mode is not ready.'

/** The doctor's table: one dotted row per connection, a fix line under each grey one and a next action under a green one that has one. */
export function doctorLines(report: DoctorReport): string[] {
  const store = [
    ...(report.store === undefined
      ? []
      : [...storeRow(report.store), ...driverRows(report.store, report.mode)]),
    ...(report.tools === undefined ? [] : toolRows(report.tools)),
    ...(report.signIns === undefined ? [] : signInRows(report.signIns)),
    ...(report.webhooks === undefined ? [] : webhookRows(report.webhooks)),
  ]
  if (report.connections.length === 0) return ['No connections are declared in config/.', ...store]
  const rows = report.connections.flatMap(rowOf)
  const grey = report.connections.some((row) => row.granted && row.state === 'grey')
  const end = report.ready ? [] : [grey ? greyLine : storeLine]
  return [heads[report.mode], ...rows, ...store, ...end]
}
