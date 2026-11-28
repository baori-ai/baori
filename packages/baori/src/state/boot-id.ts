import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

/**
 * An id of this boot of the machine: a pid from an earlier boot must not read as alive. Linux has a boot id, macOS
 * a boot time; elsewhere the id is "unknown", which still matches itself and leaves the expiry as the guard.
 */
export function currentBootId(): string {
  try {
    if (process.platform === 'linux')
      return readFileSync('/proc/sys/kernel/random/boot_id', 'utf8').trim().slice(0, 64)
    if (process.platform === 'darwin') {
      const time = execFileSync('sysctl', ['-n', 'kern.boottime'], { encoding: 'utf8' })
      return createHash('sha256').update(time).digest('hex').slice(0, 32)
    }
  } catch {
    return 'unknown'
  }
  return 'unknown'
}
