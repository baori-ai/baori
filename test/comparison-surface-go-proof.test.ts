// @obligation AC-50
// @obligation AC-51
// @obligation AC-52
// @obligation AC-53
// @obligation AC-54
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const pkg = (dir: string, name: string): string => `internal/egret/${dir}/${name}`

void test(
  'AC-50: a production link compares production now with the release before',
  goProof(pkg('compare', 'TestAC50AProductionLinkComparesProductionNowWithTheReleaseBefore')),
)

void test(
  'AC-50: an agent only in one release is added or removed whole and no line of code is shown',
  goProof(
    pkg('compare', 'TestAC50AnAgentOnlyInOneReleaseIsAddedOrRemovedWholeAndNoLineOfCodeIsShown'),
  ),
)

void test(
  'AC-50: differences are exact and each row says its change in words',
  goProof(pkg('compare', 'TestAC50DifferencesAreExactAndEachRowSaysItsChangeInWords')),
)

void test(
  'AC-50: money and switch values read as people read them',
  goProof(pkg('compare', 'TestAC50MoneyAndSwitchValuesReadAsPeopleReadThem')),
)

void test(
  'AC-50: production with nothing live and two same environments end on their sentences',
  goProof(
    pkg('compare', 'TestAC50ProductionWithNothingLiveAndTwoSameEnvironmentsEndOnTheirSentences'),
  ),
)

void test(
  'AC-50: the comparison reads the releases the road kept and skips one that no longer matches its digest',
  goProof(
    pkg(
      'compare',
      'TestAC50TheComparisonReadsTheReleasesTheRoadKeptAndSkipsOneThatNoLongerMatchesItsDigest',
    ),
  ),
)

void test(
  'AC-51: a compare link serves the production column and logs the view',
  goProof(pkg('compare', 'TestAC51ACompareLinkServesTheProductionColumnAndLogsTheView')),
)

void test(
  'AC-51: only a compare link opens the comparison',
  goProof(pkg('compare', 'TestAC51OnlyACompareLinkOpensTheComparison')),
)

void test(
  'AC-51: the comparison page is framed by egret alone',
  goProof(pkg('compare', 'TestAC51TheComparisonPageIsFramedByEgretAlone')),
)

void test(
  'AC-51: a link opens only the page of its own purpose',
  goProof(pkg('viewlink', 'TestAC51ALinkOpensOnlyThePageOfItsOwnPurpose')),
)

void test(
  'AC-52: the samples are drawn as plain text inside the page',
  goProof(pkg('pages', 'TestAC52TheSamplesAreDrawnAsPlainTextInsideThePage')),
)

void test(
  'AC-52: a long sample is cut and a file outside the bound is not read',
  goProof(pkg('samples', 'TestAC52ALongSampleIsCutAndAFileOutsideTheBoundIsNotRead')),
)

void test(
  'AC-52: a samples link serves the shadow samples newest first and logs the view',
  goProof(pkg('samples', 'TestAC52ASamplesLinkServesTheShadowSamplesNewestFirstAndLogsTheView')),
)

void test(
  'AC-52: a used or expired link ends on the names pages closing sentence',
  goProof(pkg('samples', 'TestAC52AUsedOrExpiredLinkEndsOnTheNamesPagesClosingSentence')),
)

void test(
  'AC-52: with no shadow report the page says no sample runs are ready yet',
  goProof(pkg('samples', 'TestAC52WithNoShadowReportThePageSaysNoSampleRunsAreReadyYet')),
)

void test(
  'AC-53: the comparison page reuses the shell and adds no confirm button',
  goProof(pkg('compare', 'TestAC53TheComparisonPageReusesTheShellAndAddsNoConfirmButton')),
)

void test(
  'AC-53: egret is told shown and nothing of the answer',
  goProof(pkg('pages', 'TestAC53EgretIsToldShownAndNothingOfTheAnswer')),
)

void test(
  'AC-53: the compare script adds no confirm button and writes every answer as text',
  goProof(pkg('pages', 'TestAC53TheCompareScriptAddsNoConfirmButtonAndWritesEveryAnswerAsText')),
)

void test(
  'AC-53: the changes purpose stays refused on the samples route',
  goProof(pkg('samples', 'TestAC53TheChangesPurposeStaysRefusedOnTheSamplesRoute')),
)

void test(
  'AC-53: the samples page reuses the shell and adds no confirm button',
  goProof(pkg('samples', 'TestAC53TheSamplesPageReusesTheShellAndAddsNoConfirmButton')),
)

void test(
  'AC-53: the purpose handler is the names page handler with another answer',
  goProof(pkg('viewlink', 'TestAC53ThePurposeHandlerIsTheNamesPageHandlerWithAnotherAnswer')),
)

void test(
  'AC-54: a row shows its label then its exact name and flags a waiting setting',
  goProof(pkg('compare', 'TestAC54ARowShowsItsLabelThenItsExactNameAndFlagsAWaitingSetting')),
)

void test(
  'AC-54: every setting of the table has a plain label and an unknown one shows its exact name',
  goProof(
    pkg('compare', 'TestAC54EverySettingOfTheTableHasAPlainLabelAndAnUnknownOneShowsItsExactName'),
  ),
)

void test(
  'AC-54: the fixed sentences are the ones the ruling names',
  goProof(pkg('compare', 'TestAC54TheFixedSentencesAreTheOnesTheRulingNames')),
)

void test(
  'AC-54: a row shows its plain label first and its exact name below',
  goProof(pkg('pages', 'TestAC54ARowShowsItsPlainLabelFirstAndItsExactNameBelow')),
)

void test(
  'AC-54: every empty state is one fixed sentence',
  goProof(pkg('pages', 'TestAC54EveryEmptyStateIsOneFixedSentence')),
)

void test(
  'AC-54: the change is said in words and a waiting setting carries its sentence',
  goProof(pkg('pages', 'TestAC54TheChangeIsSaidInWordsAndAWaitingSettingCarriesItsSentence')),
)

void test(
  'AC-54: the compare script is a static file with its hash in the page header and the tag',
  goProof(pkg('pages', 'TestAC54TheCompareScriptIsAStaticFileWithItsHashInThePageHeaderAndTheTag')),
)

void test(
  'AC-54: the comparison is a real table with its column headers',
  goProof(pkg('pages', 'TestAC54TheComparisonIsARealTableWithItsColumnHeaders')),
)

void test(
  'AC-54: the stylesheet stacks the table at narrow width and never tells a change by colour alone',
  goProof(
    pkg(
      'pages',
      'TestAC54TheStylesheetStacksTheTableAtNarrowWidthAndNeverTellsAChangeByColourAlone',
    ),
  ),
)

void test(
  'AC-54: the comparison and samples sentences add to the view sentences',
  goProof(pkg('viewlink', 'TestAC54TheComparisonAndSamplesSentencesAddToTheViewSentences')),
)
