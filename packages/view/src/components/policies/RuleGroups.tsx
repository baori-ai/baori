import type { ReactElement } from 'react'

import type { GroupId, PolicyGroup } from '../../state/policies/policy-rules.js'
import { Icon, type IconName } from '../player/Icon.js'

const ICONS: Readonly<Record<GroupId, IconName>> = {
  never: 'ban',
  asks: 'user-check',
  spend: 'coin',
  use: 'key',
  data: 'lock',
}

export interface RuleGroupsProps {
  readonly groups: readonly PolicyGroup[]
}

/** The calm rule list: one row per group the plan carries, each with its lines. */
export const RuleGroups = ({ groups }: RuleGroupsProps): ReactElement => (
  <>
    {groups.map(({ id, title, lines }) => (
      <div key={id} className="rule-group" data-group={id}>
        <h3>
          <Icon name={ICONS[id]} className="policy-icon" />
          {title}
        </h3>
        <ul aria-label={title}>
          {lines.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      </div>
    ))}
  </>
)
