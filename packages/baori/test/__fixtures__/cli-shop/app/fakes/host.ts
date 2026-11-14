process.stdout.write(`fakes-pid=${String(process.pid)}\n`)

/** Says which process holds the fakes: the fake host loads this file before any call's process. */
export const host = { pid: (): number => process.pid }
