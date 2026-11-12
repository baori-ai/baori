import * as React from 'react'

// useEffect(() => {}) in a comment is not a call
export function useTitle(title: string): void {
  React.useEffect(() => {
    document.title = title
  }, [title])
}
