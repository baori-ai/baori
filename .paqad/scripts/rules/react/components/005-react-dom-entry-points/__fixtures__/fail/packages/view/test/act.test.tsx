import { act } from 'react-dom/test-utils'
import { test } from 'node:test'

void test('acts', () => {
  act(() => {
    document.body.textContent = 'x'
  })
})
