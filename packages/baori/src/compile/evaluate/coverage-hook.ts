import { Session } from 'node:inspector'

const marker = 'BAORI_COVERAGE '
const source = new URL('../../', import.meta.url).href
const isOwn = (script: { readonly url: string }): boolean => script.url.startsWith(source)
const session = new Session()
session.connect()
session.post('Profiler.enable')
session.post('Profiler.startPreciseCoverage', { callCount: true, detailed: true })

process.once('beforeExit', () => {
  session.post('Profiler.takePreciseCoverage', (error, taken) => {
    const result = error === null ? taken.result.filter(isOwn) : []
    process.stderr.write(`${marker}${JSON.stringify(result)}\n`)
  })
})
