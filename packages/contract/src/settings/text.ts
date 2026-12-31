// What a text of a settings document holds. Every expression here reads a text in time that grows with its length alone.
/** A scheme is known by its last letter and what follows it up to ://, so no text is read twice from its start. */
const addressLike =
  /@|[a-z][0-9+.-]*:\/\/|^www\.|\+\d[\d\s().-]{6,}\d|(^|\D)\d{3}[\s.-]\d{3,4}[\s.-]\d{3,4}(\D|$)/i
const tokenLike =
  /sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|xox[abp]-[A-Za-z0-9-]{10,}|\b(AKIA|ASIA)[0-9A-Z]{16}\b|[0-9a-fA-F]{32,}/
/** Each run of token characters once, with the dot after it when a second part and its dot follow. */
const tokenParts = /([A-Za-z0-9_-]+)(\.(?=[A-Za-z0-9_-]{8,}\.))?/g
const webToken = (text: string): boolean =>
  [...text.matchAll(tokenParts)].some(
    ([, part = '', dot]) => dot !== undefined && /eyJ[A-Za-z0-9_-]{8}/.test(part),
  )
const encoded = (text: string): boolean =>
  (text.match(/[A-Za-z0-9+/_]{32,}/g) ?? []).some((r) => /[0-9]/.test(r) && /[A-Za-z]/.test(r))

/** Whether a text holds an address with a scheme, a mail address or a phone number. */
export const holdsAddress = (text: string): boolean => addressLike.test(text)

/** Whether a text holds a key, a token or a long run that reads as one. */
export const holdsSecret = (text: string): boolean =>
  tokenLike.test(text) || webToken(text) || encoded(text)
