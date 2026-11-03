export interface Step {
  id: string
  title: string
}

export const titleOf = (step: Step): string => step.title
