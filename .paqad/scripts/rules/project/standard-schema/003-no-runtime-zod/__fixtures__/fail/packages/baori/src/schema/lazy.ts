export async function loadZod(): Promise<unknown> {
  const zod = await import('zod/v4')
  const made = zod.z.string()
  return made
}
