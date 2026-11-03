import Anthropic from '@anthropic-ai/sdk'

const client = new Anthropic()

export async function summarise(text: string): Promise<string> {
  const reply = await client.messages.create({ model: 'x', max_tokens: 10, messages: [] })
  return String(reply.id) + text
}
