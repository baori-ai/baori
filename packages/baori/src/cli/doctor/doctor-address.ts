/** An address as it may be printed: with no user and no password, also when it cannot be read as an address. */
export const withoutUser = (address: string): string =>
  URL.canParse(address)
    ? address.replace(/^([a-z][a-z0-9+.-]*:\/*)[^/?#]*@/iu, '$1')
    : address.replace(/^([a-z][a-z0-9+.-]*:\/\/)?.*@/iu, '$1')
