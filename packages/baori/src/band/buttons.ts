/**
 * The band's buttons (AF-D79). A button runs exactly the MCP tool of that name and nothing else; none signs
 * (a prompt opens only on a person's click, I25). Names follow the MCP tool standard (AF-D166).
 */
export interface BandButton {
  readonly label: string
  readonly tool:
    | 'project_status'
    | 'release_propose'
    | 'release_rollback_propose'
    | 'fix_propose'
    | 'fix_try_list'
    | 'run_log_list'
}

/** Every button the band can offer. No label says "Release" (AF-D101 item 3). */
export const BAND_BUTTONS: readonly BandButton[] = [
  { label: 'Refresh', tool: 'project_status' },
  { label: 'Ship to staging', tool: 'release_propose' },
  { label: 'Roll back', tool: 'release_rollback_propose' },
  { label: 'Fix it', tool: 'fix_propose' },
  { label: 'Fix tries', tool: 'fix_try_list' },
  { label: 'Run log', tool: 'run_log_list' },
]

/** The buttons that make sense in a chapter, and whether something needs a fix. */
export function buttonsFor(chapter: string, needsFix: boolean): readonly BandButton[] {
  const wanted = new Set<BandButton['tool']>(['project_status', 'run_log_list'])
  if (chapter === 'see' || chapter === 'ship') wanted.add('release_propose')
  if (chapter === 'ship' || chapter === 'live') wanted.add('release_rollback_propose')
  if (needsFix) for (const tool of ['fix_propose', 'fix_try_list'] as const) wanted.add(tool)
  return BAND_BUTTONS.filter((button) => wanted.has(button.tool))
}
