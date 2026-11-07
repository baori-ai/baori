import type { ReactElement } from 'react'

export interface CommentFieldProps {
  readonly value: string
  readonly onChange: (value: string) => void
}

export const CommentField = ({ value, onChange }: CommentFieldProps): ReactElement => (
  <div className="field">
    <label htmlFor="answer-comment">Comment, if you want one</label>
    <input
      id="answer-comment"
      type="text"
      autoComplete="off"
      value={value}
      onChange={(event) => {
        onChange(event.target.value)
      }}
    />
  </div>
)
