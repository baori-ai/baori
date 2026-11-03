import { join } from 'path'
import { readFile } from 'fs/promises'

export async function load(dir: string, name: string): Promise<string> {
  return readFile(join(dir, name), 'utf8')
}
