/** The one place the signer reads the process environment: the value of one variable, or undefined. */
export const environmentValue = (name: string): string | undefined => process.env[name]
