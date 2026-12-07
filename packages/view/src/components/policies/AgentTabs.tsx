import type { KeyboardEvent, ReactElement } from 'react'

import { choiceAfter } from '../shell/choice-keys.js'

interface AgentTab {
  readonly agent: string
  readonly name: string
}

export interface AgentTabsProps {
  readonly tabs: readonly AgentTab[]
  readonly chosen: string
  readonly panel: string
  readonly onChoose: (agent: string) => void
}

/** One tab per agent whose plan the view holds; arrows, Home and End move between them. */
export const AgentTabs = ({ tabs, chosen, panel, onChoose }: AgentTabsProps): ReactElement => {
  const at = tabs.findIndex(({ agent }) => agent === chosen)
  const onKey = (event: KeyboardEvent<HTMLDivElement>): void => {
    const next = tabs[choiceAfter(event.key, at, tabs.length) ?? -1]
    if (next === undefined) return
    event.preventDefault()
    onChoose(next.agent)
    document.getElementById(`policy-tab-${next.agent}`)?.focus()
  }
  return (
    <div className="policy-tabs" role="tablist" aria-label="Agent" onKeyDown={onKey}>
      {tabs.map(({ agent, name }) => (
        <button
          key={agent}
          id={`policy-tab-${agent}`}
          type="button"
          role="tab"
          aria-selected={agent === chosen}
          aria-controls={panel}
          tabIndex={agent === chosen ? 0 : -1}
          onClick={() => {
            onChoose(agent)
          }}
        >
          {name}
        </button>
      ))}
    </div>
  )
}
