import * as zod from 'zod'

const tone = zod.enum(['warm', 'plain'])

export const Tone = tone.describe('how the reply sounds')
