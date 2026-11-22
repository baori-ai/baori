/** The verbs of a schedule, as entry.schedule(Agent) hands them back. */
export interface Verbs {
  everyMinutes(n: number): Verbs
  daily(): Verbs
  mondays(): Verbs
  at(hour: number, minute?: number): Verbs
  in(zone: string): Verbs
}

/** How often each Brain agent runs: intake every 15 minutes, watch daily, brief weekly on Monday. */
export const brainSchedules = {
  intake: { cadence: 'everyMinutes', every: 15 },
  watch: { cadence: 'daily', hour: 6 },
  brief: { cadence: 'mondays', hour: 8 },
} as const

type Agents = Readonly<Record<keyof typeof brainSchedules, new () => object>>

/** Registers the schedule of intake, watch and brief with the entry API of the project's entries file. */
export function scheduleBrain(
  entry: { schedule: (agent: never) => Verbs },
  agents: Agents,
  zone?: string,
): void {
  const place = (verbs: Verbs): Verbs => (zone === undefined ? verbs : verbs.in(zone))
  const { intake, watch, brief } = brainSchedules
  const start = entry.schedule as (agent: object) => Verbs
  start(agents.intake).everyMinutes(intake.every)
  place(start(agents.watch).daily().at(watch.hour))
  place(start(agents.brief).mondays().at(brief.hour))
}
