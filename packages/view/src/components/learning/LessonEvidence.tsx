import { useId, type ReactElement } from 'react'

import { EVIDENCE_WORDS, lessonEvidence, peopleText } from '../../state/learning/lesson-evidence.js'
import { EvidenceList } from './EvidenceList.js'

export interface LessonEvidenceProps {
  readonly shows: Readonly<Record<string, unknown>>
}

/** The evidence of a lesson approval, drawn before its answer buttons: reason, rationale, data, confidence and roles. */
export const LessonEvidence = ({ shows }: LessonEvidenceProps): ReactElement => {
  const title = useId()
  const evidence = lessonEvidence(shows)
  return (
    <section className="lesson-evidence" aria-labelledby={title} data-lesson-evidence="yes">
      <h3 id={title} className="lesson-evidence-title">
        {EVIDENCE_WORDS.title}
      </h3>
      {evidence === undefined ? (
        <p role="alert">{EVIDENCE_WORDS.missing}</p>
      ) : (
        <dl className="values lesson-values">
          <dt>{EVIDENCE_WORDS.reason}</dt>
          <dd data-evidence="reason">{evidence.reason}</dd>
          <dt>{EVIDENCE_WORDS.rationale}</dt>
          <dd data-evidence="rationale">{evidence.rationale}</dd>
          <dt>{EVIDENCE_WORDS.confidence}</dt>
          <dd data-evidence="confidence">{evidence.confidence}</dd>
          <dt>{EVIDENCE_WORDS.data}</dt>
          <dd data-evidence="data">
            <EvidenceList
              items={evidence.data.map(([name, value]) => `${name}: ${value}`)}
              none={EVIDENCE_WORDS.noData}
            />
          </dd>
          <dt>{EVIDENCE_WORDS.roles}</dt>
          <dd data-evidence="roles">
            <EvidenceList
              items={evidence.roles.map(({ role, people }) => `${role}: ${peopleText(people)}`)}
              none={EVIDENCE_WORDS.noRoles}
            />
          </dd>
        </dl>
      )}
    </section>
  )
}
