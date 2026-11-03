// A second trigger file in a sub-directory.
// The check reads the root .gitignore, not one next to this file.
export const marker = 'nested'
export const reason = 'any changed file runs the check'
export const count = 2
