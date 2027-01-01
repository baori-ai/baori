import type { ReactElement } from 'react'

import { Notice } from './Notice.js'

export interface DisclosureProps {
  readonly sentence: string | undefined
}

/** That this is an AI agent, on the first run of a conversation only. */
export const Disclosure = ({ sentence }: DisclosureProps): ReactElement | null =>
  sentence === undefined ? null : <Notice tone="info" text={sentence} />
