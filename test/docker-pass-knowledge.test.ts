import { goProofs } from './go-proofs/runner.js'

// Docker pass fix of the knowledge folder source (P2-03): a file that is not UTF-8 text is skipped.

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-1701
  'AC-1701: a knowledge file that is not UTF-8 text is listed under NotRead': [
    'internal/knowledge/TestAC1701AFolderFileThatIsNotUTF8IsListedAsNotRead',
  ],
  // @obligation AC-1702
  'AC-1702: a knowledge file that is not UTF-8 text makes no document': [
    'internal/knowledge/TestAC1702AFolderFileThatIsNotUTF8MakesNoDocument',
  ],
})
