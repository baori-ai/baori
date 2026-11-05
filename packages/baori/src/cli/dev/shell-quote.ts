/** One shell word holding exactly this text: a quote or $( in it reaches the program as data. */
export const shellQuote = (text: string): string => `'${text.replaceAll("'", `'\\''`)}'`
