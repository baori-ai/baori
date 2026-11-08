export const liveCardRun = (state: string, pendingApprovals: number): boolean =>
  pendingApprovals > 0 || state === 'waiting' || state === 'parked' || state === 'running'
