export interface ToolStep {
  kind: 'tool'
  tool: string
}

export const isTool = (step: { kind: string }): step is ToolStep => step.kind === 'tool'
