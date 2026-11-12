import type { StandardSchemaV1 } from '@standard-schema/spec'

export async function checkInput(schema: StandardSchemaV1, input: unknown): Promise<unknown> {
  const result = await schema['~standard'].validate(input)
  if (result.issues !== undefined) throw new Error('the input does not match')
  return result.value
}
