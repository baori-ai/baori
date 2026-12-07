import { checkPeopleDocument, type PeopleDocument } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { mismatch, utc } from './text.ts'
import type { BuiltPeopleDocument, PolicyInput } from './types.ts'

/** One people document per environment, validated, with its exact bytes and digest. */
export function peopleDocumentsOf(input: PolicyInput): BuiltPeopleDocument[] {
  return input.environments.map((environment) => {
    const document: PeopleDocument = {
      project: input.project,
      environment: environment.name,
      people: [...environment.reach.people],
      issued_at: utc(input.issuedAt),
      contract_version: '1',
    }
    const checked = checkPeopleDocument(document)
    if (!checked.ok) throw mismatch(`the people of ${environment.name}`, checked.problems)
    const bytes = new TextEncoder().encode(JSON.stringify(document))
    return { environment: environment.name, digest: digestOf(bytes), bytes }
  })
}
