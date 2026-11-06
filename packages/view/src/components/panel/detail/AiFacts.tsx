import type { ReactElement } from 'react'

import { Fact } from './Fact.js'

export interface AiFactsProps {
  readonly model?: string | undefined
  readonly prompt?: string | undefined
}

export const AiFacts = ({ model, prompt }: AiFactsProps): ReactElement => (
  <>
    <Fact label="Model" value={model ?? 'no model named'} mono />
    <Fact label="Prompt file" value={prompt ?? 'no prompt file named'} mono />
  </>
)
