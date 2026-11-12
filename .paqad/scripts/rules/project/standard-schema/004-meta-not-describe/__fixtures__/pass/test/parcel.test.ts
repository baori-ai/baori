import { describe, it } from 'node:test'
import { z } from 'zod'

void describe('parcel', () => {
  void it('parses a code', () => z.string().parse('P1'))
})
