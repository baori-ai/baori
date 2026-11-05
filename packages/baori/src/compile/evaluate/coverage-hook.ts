import { Session } from 'node:inspector'

const marker = 'BAORI_COVERAGE '
const own = /\/(compile\/evaluate\/(child-entry|resolve-hook)|worker\/sealed\/.+)\.(ts|js)$/
const isOwn = (script: { readonly url: string }): boolean => own.test(script.url)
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
