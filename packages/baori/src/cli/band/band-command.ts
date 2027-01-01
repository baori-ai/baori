import { currentBootId } from '../../state/boot-id.js'
import { readBand, renderBand } from '../../band/band.js'
import type { Io } from '../io.js'

const alive = (pid: number): boolean => {
  try {
    process.kill(pid, 0)
    return true
  } catch (error) {
    return (error as { code?: unknown }).code === 'EPERM'
  }
}

/** baori band: prints the band once, as text. Nothing in a project file runs or opens from here. */
export async function bandCommand(io: Io, now: () => Date = () => new Date()): Promise<number> {
  const view = await readBand({ root: io.cwd, now: now(), bootId: currentBootId(), isAlive: alive })
  for (const line of renderBand(view)) io.out(line)
  return 0
}
