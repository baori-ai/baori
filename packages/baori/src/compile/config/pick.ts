import type { SignInConfig } from '@baori/contract'

import type { ApproverSpecs } from '../../approvers/define-approvers.js'
import { pickHomesAndSettings, type HomesAndSettings } from './homes-and-settings.js'

/** The approvers, the store, the sign-in, the homes and the settings a config file declared, the last declaration kept. */
export interface Picked extends HomesAndSettings {
  readonly approvers?: ApproverSpecs
  readonly store?: unknown
  readonly signIn?: SignInConfig
}

/** Keeps what a later file declared over what an earlier one did. */
export const pick = (earlier: Picked, loaded: Picked): Picked => {
  const approvers = loaded.approvers ?? earlier.approvers
  const store = loaded.store ?? earlier.store
  const signIn = loaded.signIn ?? earlier.signIn
  return {
    ...(approvers && { approvers }),
    ...(store !== undefined && { store }),
    ...(signIn && { signIn }),
    ...pickHomesAndSettings(earlier, loaded),
  }
}
