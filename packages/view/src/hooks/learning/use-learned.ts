import { useCallback, useEffect, useReducer, type Dispatch } from 'react'

import type { LearningApi } from '../../data/learning/learning-api.js'
import {
  initialLearned,
  reduceLearned,
  type EntryAction,
  type LearnedEvent,
  type LearnedState,
} from '../../state/learning/learned.js'

/** What the learned list screen draws and does. */
export interface Learned {
  readonly state: LearnedState
  readonly more: () => void
  readonly toggleVersions: (id: string) => void
  readonly change: (id: string, action: EntryAction) => void
}

const sentenceOf = (error: unknown): string =>
  error instanceof Error ? error.message : 'The guard did not answer.'

const usePage = (api: LearningApi, dispatch: Dispatch<LearnedEvent>, set?: string) =>
  useCallback(
    (cursor: string): void => {
      dispatch({ type: 'more' })
      api.learned(cursor, set).then(
        ({ entries, cursor: next }) => {
          dispatch({ type: 'loaded', rows: entries, cursor: next })
        },
        () => {
          dispatch({ type: 'failed' })
        },
      )
    },
    [api, dispatch, set],
  )

const useVersions = (api: LearningApi, dispatch: Dispatch<LearnedEvent>) =>
  useCallback(
    (id: string): void => {
      dispatch({ type: 'versions', id })
      api.versions(id).then(
        (rows) => {
          dispatch({ type: 'versionsLoaded', id, rows })
        },
        () => {
          dispatch({ type: 'versionsFailed', id })
        },
      )
    },
    [api, dispatch],
  )

/**
 * runChange runs one change through the API, whose transport asks for step-up: when it passes the new version is
 * live, and when it fails or expires the refusal is kept and the entry's versions are read again. It ends when the
 * change has settled.
 */
export const runChange = async (
  api: LearningApi,
  dispatch: Dispatch<LearnedEvent>,
  change: {
    readonly id: string
    readonly action: EntryAction
    readonly versions: (id: string) => void
  },
): Promise<void> => {
  const { id, action } = change
  dispatch({ type: 'changing', id, action })
  try {
    dispatch({ type: 'changed', id, action, row: await api.change(id, action) })
  } catch (error: unknown) {
    dispatch({ type: 'refused', id, action, sentence: sentenceOf(error) })
    change.versions(id)
  }
}

const useChange = (
  api: LearningApi,
  dispatch: Dispatch<LearnedEvent>,
  versions: (id: string) => void,
) =>
  useCallback(
    (id: string, action: EntryAction): void => {
      void runChange(api, dispatch, { id, action, versions })
    },
    [api, dispatch, versions],
  )

/** useLearned loads the learned list page by page, and runs each change through the API's step-up. */
export const useLearned = (api: LearningApi, set?: string): Learned => {
  const [state, dispatch] = useReducer(reduceLearned, initialLearned)
  const page = usePage(api, dispatch, set)
  const versions = useVersions(api, dispatch)
  const change = useChange(api, dispatch, versions)
  useEffect(() => {
    page('')
  }, [page])
  const open = state.versions?.id
  return {
    state,
    more: () => {
      page(state.cursor)
    },
    toggleVersions: (id) => {
      if (open === id) dispatch({ type: 'closeVersions' })
      else versions(id)
    },
    change,
  }
}
