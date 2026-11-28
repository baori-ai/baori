import { defineApprovers } from 'baori'

export const approvers = defineApprovers({
  sara: { roles: ['support-lead'], slack: 'U01SUPPORT1' },
  maya: { roles: ['finance'], slack: 'U02FINANCE1' },
})
