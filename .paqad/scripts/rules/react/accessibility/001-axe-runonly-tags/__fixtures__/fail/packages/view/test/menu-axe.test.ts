import { test } from 'node:test'

declare const axe: { run: (o: object) => Promise<unknown> }

void test('the menu passes axe', async () => {
  // runOnly wcag2a wcag2aa written only in a comment does not count
  await axe.run({ runOnly: ['wcag2a', 'wcag2aa'] })
})
