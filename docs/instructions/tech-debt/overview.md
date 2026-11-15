<!-- paqad:tech-debt:start -->
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0T](TD-01M7HQ1A2B3C4D5E6F7G8H9J0T.md) (debt, low): The connectors page still lists live HTTP calls and per-person sign-in as not in this change
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0S](TD-01M7HQ1A2B3C4D5E6F7G8H9J0S.md) (gap, low): A Postgres write statement with no parameters goes over the simple protocol
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0R](TD-01M7HQ1A2B3C4D5E6F7G8H9J0R.md) (gap, low): IMAP search values and credentials outside ASCII are refused
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q](TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q.md) (follow-up, medium): XOAUTH2 sign-in for the email connector
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0P](TD-01M7HQ1A2B3C4D5E6F7G8H9J0P.md) (gap, low): A GitHub OAuth app without expiring tokens lapses the sign-in after 8 hours
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0N](TD-01M7HQ1A2B3C4D5E6F7G8H9J0N.md) (gap, low): create-event retries a 429 with its event id although writes are not retried
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0M](TD-01M7HQ1A2B3C4D5E6F7G8H9J0M.md) (debt, low): A leftover examples/tmp-calendar directory sits in the working tree
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0K](TD-01M7HQ1A2B3C4D5E6F7G8H9J0K.md) (gap, low): Gmail push and Calendar watch triggers are not shipped
- [TD-01M7HC2N4Q6S8V0X2Z4B6D8F0H](TD-01M7HC2N4Q6S8V0X2Z4B6D8F0H.md) (gap, medium): A HubSpot delivery of several events starts one run that follows the first event
- [TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W](TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W.md) (gap, low): A live connector call is reported as a guard log record, not a run event
- [TD-01M7GQ4JRX3D9F6H0K2M5P8S1V](TD-01M7GQ4JRX3D9F6H0K2M5P8S1V.md) (gap, low): The build's MCP pin call does not cross the fence
- [TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA](TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA.md) (follow-up, medium): The live vendor smoke tests have not been run against the vendors
- [TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE](TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE.md) (gap, low): Header, cookie and multipart parameters and server variables are not called live
- [TD-01M7GD696R09DGAPC0SNTG4BJ6](TD-01M7GD696R09DGAPC0SNTG4BJ6.md) (follow-up, medium): Mistral prices and the tracing page's image versions need a check against the live pages
- [TD-01M7GD68NZ2XMBVBS8RKWR1M9X](TD-01M7GD68NZ2XMBVBS8RKWR1M9X.md) (gap, low): Search does not mark older runs as still being filled
- [TD-01M7GD6859F4TSKQ6BDZC1DS5D](TD-01M7GD6859F4TSKQ6BDZC1DS5D.md) (debt, low): Postgres version 6 indexes are built inside the migration transaction
- [TD-01M7GD67MK8SVYX01D2759ZDYK](TD-01M7GD67MK8SVYX01D2759ZDYK.md) (gap, medium): Run search has no browser walk proving two clicks
- [TD-01M7GD673Q51P82AQXH5Y5XE03](TD-01M7GD673Q51P82AQXH5Y5XE03.md) (gap, low): The error-code picker shows no catalog description
- [TD-01M7FHR8K8ECBZFC7QJSDTN2BS](TD-01M7FHR8K8ECBZFC7QJSDTN2BS.md) (debt, low): RL-fc32 lets a reasoned conditional skip through only when held in a named const
- [TD-01M7DZP3HRADJM4SF7K0J8E3SW](TD-01M7DZP3HRADJM4SF7K0J8E3SW.md) (gap, low): Doctor shows no sign-in rows while a live guard runs
- [TD-01M7DT9GQFVQ4HXAY0FJPSEJ68](TD-01M7DT9GQFVQ4HXAY0FJPSEJ68.md) (gap, low): On fakes a per-person fake answers without the guard checking the sign-in
- [TD-01M7DC6332NKM0S6QJFQXXSA6E](TD-01M7DC6332NKM0S6QJFQXXSA6E.md) (debt, low): Vendor failed-block reason is uncapped and loses its untrusted mark after an unknown attempt
- [TD-01M7D7BWP5ZCZXH629P6Q9HYMK](TD-01M7D7BWP5ZCZXH629P6Q9HYMK.md) (gap, low): The fence lets NAT64, 6to4, IPv4-compatible and other special-use ranges through
- [TD-01M7CQJ8CR8939DEP31FWJZZN4](TD-01M7CQJ8CR8939DEP31FWJZZN4.md) (gap, low): baori.config.ts env reads made through an imported helper are not named by the build
- [TD-01M7CQJ7W62WSZNTAZP6HXZ1CK](TD-01M7CQJ7W62WSZNTAZP6HXZ1CK.md) (bug, medium): A pending repeat claim left by a crashed start blocks its key with 409 for the whole 72h window
- [TD-01M7CQJ7BMHN65QHJB8S5KNPH8](TD-01M7CQJ7BMHN65QHJB8S5KNPH8.md) (bug, medium): Starting a second guard on one spend file settles the other guard's live reservations, so calls count twice
- [TD-01M7ASCP1PVF9A6MBQ06X9100P](TD-01M7ASCP1PVF9A6MBQ06X9100P.md) (follow-up, medium): The run 2 live checks AC-16 to AC-18 have not been run
- [TD-01M7ASCNHKESVPMANSG3K6HJWX](TD-01M7ASCNHKESVPMANSG3K6HJWX.md) (bug, low): A Drive file whose download answers application/json is refused
- [TD-01M7ASCN1F8NNZBBJSJXGPG9BM](TD-01M7ASCN1F8NNZBBJSJXGPG9BM.md) (follow-up, low): SharePoint folder items are counted as not read on fakes only, not confirmed live
- [TD-01M7ASCM0G8X5QEZ36QZH3K6X2](TD-01M7ASCM0G8X5QEZ36QZH3K6X2.md) (follow-up, medium): Notion reads only a page's first hundred blocks, with no child blocks
- [TD-01M7AQ8TP1SJ5C8BKCFR88X0NY](TD-01M7AQ8TP1SJ5C8BKCFR88X0NY.md) (gap, medium): knowledge:sync plans no re-read when a set's embedding model changes
- [TD-01M7AJ47DABEASZHW6GK1HCNFP](TD-01M7AJ47DABEASZHW6GK1HCNFP.md) (gap, low): A set pinned to an embedding model builds when no driver declares meaning
- [TD-01M79Y6NJSQ8DF9DYAG9QNYEFW](TD-01M79Y6NJSQ8DF9DYAG9QNYEFW.md) (gap, low): Doctor on a Postgres store migrates its schema when it reads the version
- [TD-01M79Y6NJRDMKEDGJGMCTGR7JR](TD-01M79Y6NJRDMKEDGJGMCTGR7JR.md) (risk, low): A Postgres server that asks for a clear-text password gets one, inside TLS only by default
- [TD-01M79Y6NJQ6W819X0VXB99MPER](TD-01M79Y6NJQ6W819X0VXB99MPER.md) (gap, low): Finished runs are kept with no time limit
- [TD-01M79Y6NJPY72SC1T21GGKSCCB](TD-01M79Y6NJPY72SC1T21GGKSCCB.md) (gap, low): No copy of an embedded store into Postgres
- [TD-01M79Y6NJNBF22KC2AZSNR3VX2](TD-01M79Y6NJNBF22KC2AZSNR3VX2.md) (gap, medium): Runs found running at start are shown interrupted and not resumed
- [TD-01M79Y6NJM2VK2MH6A8MRVK5Q3](TD-01M79Y6NJM2VK2MH6A8MRVK5Q3.md) (gap, low): Schedule times missed while the guard was stopped are not reported
- [TD-01M79Y6NJK5M523DE6V056XK9V](TD-01M79Y6NJK5M523DE6V056XK9V.md) (gap, medium): Runs carry no tenant
- [TD-01M79Y6NJJK6F41PANM8KEMRV4](TD-01M79Y6NJJK6F41PANM8KEMRV4.md) (gap, low): Keys and approver links stay their own files instead of moving into the store
- [TD-01M78JRK7D7DTW6N4B8BVQ41AN](TD-01M78JRK7D7DTW6N4B8BVQ41AN.md) (follow-up, low): Knowledge guard check 15 with model shaping on waits for run 2
- [TD-01M77V2H8TZ3VKBKMQQ11T1DQ6](TD-01M77V2H8TZ3VKBKMQQ11T1DQ6.md) (gap, low): RL-fed6 script exempts all of contract validate.ts; newAjv could feed runtime data unseen
- [TD-01M77TS1T0DBYY7BHRZEXFDQ0K](TD-01M77TS1T0DBYY7BHRZEXFDQ0K.md) (follow-up, low): Three Playwright rule scripts held for their own change
- [TD-01M77TS1A72KHP6NPM2FX9KXPA](TD-01M77TS1A72KHP6NPM2FX9KXPA.md) (follow-up, medium): RL-d85d held: axe cannot judge contrast in the diagram SVG
- [TD-01M77BT3GQEHGDQKMHFVDBCZNC](TD-01M77BT3GQEHGDQKMHFVDBCZNC.md) (follow-up, medium): High-risk approvals need identity re-confirmation after sign-in
- [TD-01M77BT3214FWK9ABX7A34PQBY](TD-01M77BT3214FWK9ABX7A34PQBY.md) (follow-up, medium): The Teams approval channel driver on the same seam
- [TD-01M75WAAN0CK93VPY07MDTYH2X](TD-01M75WAAN0CK93VPY07MDTYH2X.md) (follow-up, medium): Connector event triggers
- [TD-01M75WA9GXY3DEDHNY4TN1RQQT](TD-01M75WA9GXY3DEDHNY4TN1RQQT.md) (gap, medium): One signing secret per connection, no rotation overlap
- [TD-01M75WA7RBS44WP8S8SNSXDWXY](TD-01M75WA7RBS44WP8S8SNSXDWXY.md) (follow-up, medium): Returning a run's output on the way in
- [TD-01M75N55C4ZXMNY80EYXS3C2S3](TD-01M75N55C4ZXMNY80EYXS3C2S3.md) (gap, low): MCP servers over stdio are not supported
- [TD-01M72PCS3N0KN4EEN80WCRY85J](TD-01M72PCS3N0KN4EEN80WCRY85J.md) (bug, low): Not-JSON 200 answers release their reservation instead of settling at most cost
- [TD-01M70H56BQ0Y937888N77NGT7G](TD-01M70H56BQ0Y937888N77NGT7G.md) (follow-up, low): The refund manifest's PAYMENTS_KEY secret names a host no connection lists
- [TD-01M70H55N7S53CZ5KQ5CHD0QBT](TD-01M70H55N7S53CZ5KQ5CHD0QBT.md) (follow-up, low): baori dev does not refuse to start in live mode on a grey granted connection
- [TD-01M70H548W7G7P6ARKD2EFTNX0](TD-01M70H548W7G7P6ARKD2EFTNX0.md) (follow-up, low): The living view draws no connection dots
- [TD-01M70H53JG3PHFSRKF1N0XNM0T](TD-01M70H53JG3PHFSRKF1N0XNM0T.md) (follow-up, low): Usage families that name a connection: storage, memory, knowledge, cache
- [TD-01M6X5XEZYAD08VERY0FTEV4XQ](TD-01M6X5XEZYAD08VERY0FTEV4XQ.md) (follow-up, low): The journey drawing's start says A ticket arrives for every agent
- [TD-01M6TWBSY4YGEJG4XGJFJ6G73G](TD-01M6TWBSY4YGEJG4XGJFJ6G73G.md) (follow-up, low): Schedule catch-up for times missed while the guard was down
- [TD-01M6TWBQJR2E8PGXCV2PM511YJ](TD-01M6TWBQJR2E8PGXCV2PM511YJ.md) (follow-up, low): Chat and intent routing as a way in
- [TD-01M6TWBPZVVWACE7A3FR5DWQ1W](TD-01M6TWBPZVVWACE7A3FR5DWQ1W.md) (follow-up, medium): The user and client (OAuth) auth kinds
- [TD-01M6T8ZZZAHQWCBKE4RA3MHC8K](TD-01M6T8ZZZAHQWCBKE4RA3MHC8K.md) (debt, low): Two root AC-3 golden tests skip since a later commit changed the contract examples
- [TD-01M6T7668HF86BTY26DY0DJCHT](TD-01M6T7668HF86BTY26DY0DJCHT.md) (debt, low): With the panel closed a long flow is a thin band with text near 8px at 1920
- [TD-01M6SJG2BWZ9C6Q4KECZD6VHH1](TD-01M6SJG2BWZ9C6Q4KECZD6VHH1.md) (gap, low): Runs are lost when baori dev itself restarts
- [TD-01M6SJG1S7ZTBW9CM0SR2TAK2P](TD-01M6SJG1S7ZTBW9CM0SR2TAK2P.md) (follow-up, low): The living view has no live production mode
- [TD-01M6SJG16E0Z2QWGPH4KZ53EZG](TD-01M6SJG16E0Z2QWGPH4KZ53EZG.md) (follow-up, low): There is no marketplace export
- [TD-01M6SJG0M16421SR1RQQ0S54RE](TD-01M6SJG0M16421SR1RQQ0S54RE.md) (follow-up, low): There is no agent card export
- [TD-01M6SJG01S34A65MMJ06SDG12B](TD-01M6SJG01S34A65MMJ06SDG12B.md) (gap, low): baori dev does not watch source files
- [TD-01M6PX4RPSVKEXH76XHM8PSRSS](TD-01M6PX4RPSVKEXH76XHM8PSRSS.md) (bug, low): CLI tests may leak baori-* temporary folders in TMPDIR
- [TD-01M6PX4R54R260BG8MQ1N4SFVZ](TD-01M6PX4R54R260BG8MQ1N4SFVZ.md) (gap, low): The compiler gives no warning for a parallel approval beside an unbound write
- [TD-01M6PV79ENG93J52MKK1DERKV2](TD-01M6PV79ENG93J52MKK1DERKV2.md) (gap, low): baori dev outlives a parent that dies without a signal reaching it
- [TD-01M6PS24814ETGHPAQYT41T2W4](TD-01M6PS24814ETGHPAQYT41T2W4.md) (follow-up, low): baori build has no driver discovery, readsPartial or output-growth note
- [TD-01M6PF7TXA70K3MSDMH9YJNR6V](TD-01M6PF7TXA70K3MSDMH9YJNR6V.md) (gap, low): checkEvent lets root keys named after Object.prototype members through the closed events schema
- [TD-01M6P9JTH1PJMK2AH1DFVQAV56](TD-01M6P9JTH1PJMK2AH1DFVQAV56.md) (debt, low): custom.value takes any field on ten event names the guard writes with fixed keys, and by passes on every CUSTOM event
- [TD-01M6P9JT3SZVSCS6E8EPN00PDK](TD-01M6P9JT3SZVSCS6E8EPN00PDK.md) (gap, medium): A sealed tool can still signal the front and any process of the same user
- [TD-01M6NTKT6T0PN4SD5H3MPKFKV9](TD-01M6NTKT6T0PN4SD5H3MPKFKV9.md) (debt, low): The refund example stream differs from the real stream by named tolerances
- [TD-01M6N4BJ77C6ZY3KD0Q6M6FMTA](TD-01M6N4BJ77C6ZY3KD0Q6M6FMTA.md) (debt, low): The text read of a tool file keeps known limits
- [TD-01M6KW9ZJ7KRAGY1AZ2Z82D54J](TD-01M6KW9ZJ7KRAGY1AZ2Z82D54J.md) (gap, low): A bare truthy read says is set where a set value can still fail the condition
- [TD-01M6KW9Z2B22AKVPWW6HA7WVM0](TD-01M6KW9Z2B22AKVPWW6HA7WVM0.md) (gap, low): A closing clause on one group entry reads as covering the whole group
- [TD-01M6KW9YJMKWRH6SFMF68WM8P0](TD-01M6KW9YJMKWRH6SFMF68WM8P0.md) (gap, medium): A gate's hand-over is stated in its title and tells no team
- [TD-01M6KN4BFY62F0CSWARWZ9W6QZ](TD-01M6KN4BFY62F0CSWARWZ9W6QZ.md) (debt, low): Old AC-n test titles can match a new spec's criteria by substring
- [TD-01M6KN4B5K3H3MMH6VR4D61WZ5](TD-01M6KN4B5K3H3MMH6VR4D61WZ5.md) (gap, low): Refund streams take inputs and reads from the stub, not the plan
- [TD-01M6KN4AVTG8Q8BGKGW8X9CY57](TD-01M6KN4AVTG8Q8BGKGW8X9CY57.md) (follow-up, low): The demo's reconcile finds nothing when given a real operation id
- [TD-01M6KMP9J577WF5G86STX2MX7X](TD-01M6KMP9J577WF5G86STX2MX7X.md) (gap, low): Two contract features have no api.md, so the docs gate fails when they are next edited
- [TD-01M6KEWC2X8RF0X919RQGAJMGJ](TD-01M6KEWC2X8RF0X919RQGAJMGJ.md) (gap, low): No test fails if runParallel stops taking its frame from parallelFrame
- [TD-01M6KDMVXWBQ2S76T6GC3DQ64Z](TD-01M6KDMVXWBQ2S76T6GC3DQ64Z.md) (gap, low): The guard module has no error catalog, so its refusals are not listed as RL-3335 asks
- [TD-01M6KBVMZ282BR942DHTD9TP2N](TD-01M6KBVMZ282BR942DHTD9TP2N.md) (bug, low): The freeze's spec review calls every FR, NFR and AC id in a pipeline spec a dangling reference
- [TD-01M6KB1MSGTS7DVEAAER7Y65K4](TD-01M6KB1MSGTS7DVEAAER7Y65K4.md) (gap, low): The schema copy test runs only under npm run test:go
- [TD-01M6K2XP4C2NET715GG4NH6SB1](TD-01M6K2XP4C2NET715GG4NH6SB1.md) (gap, low): Waiting, stopped and the never-ran sentence survive mutation, and a compiled resume test claims more than it proves
- [TD-01M6K2XNGDT3QK8ZRFDADP1Q40](TD-01M6K2XNGDT3QK8ZRFDADP1Q40.md) (gap, low): A failure in a parallel sibling asks or skips an approval by timing alone
- [TD-01M6K2XMXWZJ2YPDH81QKDYEEE](TD-01M6K2XMXWZJ2YPDH81QKDYEEE.md) (debt, low): The compiled plans in engine testdata have no source in the repo, so nothing regenerates or checks them
- [TD-01M6K0YJH715EHA4X6720CHXWB](TD-01M6K0YJH715EHA4X6720CHXWB.md) (gap, low): Two failed-step behaviours survive mutation of the code that states them
- [TD-01M6JZ2QWXSY9VHVR9J8H7ANW6](TD-01M6JZ2QWXSY9VHVR9J8H7ANW6.md) (bug, low): The evaluator cannot read a linked framework's own dependencies
- [TD-01M6JZ2QB9FY2CXM6MZQ61PDRY](TD-01M6JZ2QB9FY2CXM6MZQ61PDRY.md) (gap, low): A bound write mapping a step after its approval compiles and can never be sent
- [TD-01M6JZ2P6EXWJ067QH666Z08QX](TD-01M6JZ2P6EXWJ067QH666Z08QX.md) (debt, low): A 4xx with no JSON error reads as a stated failure and opens a write's fallback
- [TD-01M6JWRKZFPZAXMAK5Q4X956NJ](TD-01M6JWRKZFPZAXMAK5Q4X956NJ.md) (debt, low): A retry refused after its record reports attempt 2 with one send
- [TD-01M6JWRKEXWN3THVQX5T0CE469](TD-01M6JWRKEXWN3THVQX5T0CE469.md) (debt, low): A duplicate cost key merges into the run total
- [TD-01M6JTNWJN0YW9KKVY25X2ZBYG](TD-01M6JTNWJN0YW9KKVY25X2ZBYG.md) (gap, low): A step that fails with otherwise alert or handover informs no one
- [TD-01M6JTMCF1NMSGND9R1ZMW4C1S](TD-01M6JTMCF1NMSGND9R1ZMW4C1S.md) (gap, low): A read tool's approval in the manifest compiles and is ignored
- [TD-01M6JTMBX5EZTDGRNBJP7EDD6X](TD-01M6JTMBX5EZTDGRNBJP7EDD6X.md) (gap, low): Nothing pins a gate's RUN_ERROR when the worker is unreachable
- [TD-01M6JTMA9W7RY5VZZ3E96KCTEW](TD-01M6JTMA9W7RY5VZZ3E96KCTEW.md) (gap, low): An approval's shown values are not checked against shows or the proposed write
- [TD-01M6JTM9S0JD7R9VZD4S50Y8GB](TD-01M6JTM9S0JD7R9VZD4S50Y8GB.md) (follow-up, low): A compiled gate or approval never retries its condition
- [TD-01M6JSZB33GJTMNZXPFJC969A3](TD-01M6JSZB33GJTMNZXPFJC969A3.md) (gap, low): The compiler lets through a fallback naming an approval, and a write naming an approval an earlier write took
- [TD-01M6JRYRFMDWE5VN697PN44EF3](TD-01M6JRYRFMDWE5VN697PN44EF3.md) (bug, low): An empty answer from /execute counts as a successful write
- [TD-01M6JRYQEAH4A3RCK3G3GXXKZA](TD-01M6JRYQEAH4A3RCK3G3GXXKZA.md) (bug, low): A refusal in a parallel is lost when a sibling failed first
- [TD-01M6JPV9JHCQZ40SC84QNEJSSY](TD-01M6JPV9JHCQZ40SC84QNEJSSY.md) (follow-up, low): Approval events do not carry the revision, so a stream client must read it with GET
- [TD-01M6JPV93J5MC05EAAKVW1H7AW](TD-01M6JPV93J5MC05EAAKVW1H7AW.md) (debt, low): Numbers held as text compare through float64, so a raise below its precision passes
- [TD-01M6JPV8MHSZDXJV3ZPR21VZM3](TD-01M6JPV8MHSZDXJV3ZPR21VZM3.md) (gap, low): A canChange text value with digits that is not a plain decimal cannot be changed
- [TD-01M6JMVCJNTQHQ0CX8VCKHEV1T](TD-01M6JMVCJNTQHQ0CX8VCKHEV1T.md) (bug, low): A later approval's lowering is refused against an earlier binding
- [TD-01M6HPC966Q15FREJTJAR7MFRH](TD-01M6HPC966Q15FREJTJAR7MFRH.md) (follow-up, low): Unique refusal says already done for a write that failed
- [TD-01M6HPC8NNCVAFSVRF8NWQ3WPQ](TD-01M6HPC8NNCVAFSVRF8NWQ3WPQ.md) (gap, low): The secret test cannot fail while the guard reads no secret
- [TD-01M6HPC7MPSDYMKKRAXAC8NJTJ](TD-01M6HPC7MPSDYMKKRAXAC8NJTJ.md) (gap, low): events.json does not declare by on write.reconciled or unverified names
- [TD-01M6HPC74EAFP5MTPM8XJMKA34](TD-01M6HPC74EAFP5MTPM8XJMKA34.md) (bug, low): Approvals of ended runs stay answerable; events after RUN_FINISHED keep the stream open
- [TD-01M6HPC6M2YEGW0RZM54FD4EV3](TD-01M6HPC6M2YEGW0RZM54FD4EV3.md) (bug, medium): POST /api/events blocks behind any run being driven
<!-- paqad:tech-debt:end -->

## Counts

Re-triaged from the TD files by hardening sweep 2 on 14 November 2026: 112 open, 83 closed. Closed entries leave the list above.

| Severity | Open |
| --- | --- |
| high | 0 |
| medium | 22 |
| low | 90 |

## Re-rated as features

These stay open as follow-up (feature): each is a feature still to build, not hardening debt, and keeps its severity.

- [TD-01M7ASCN1F8NNZBBJSJXGPG9BM](TD-01M7ASCN1F8NNZBBJSJXGPG9BM.md) follow-up (feature), low: SharePoint folder items are counted as not read on fakes only, not confirmed live
- [TD-01M7ASCM0G8X5QEZ36QZH3K6X2](TD-01M7ASCM0G8X5QEZ36QZH3K6X2.md) follow-up (feature), medium: Notion reads only a page's first hundred blocks, with no child blocks
- [TD-01M77BT3GQEHGDQKMHFVDBCZNC](TD-01M77BT3GQEHGDQKMHFVDBCZNC.md) follow-up (feature), medium: High-risk approvals need identity re-confirmation after sign-in
- [TD-01M77BT3214FWK9ABX7A34PQBY](TD-01M77BT3214FWK9ABX7A34PQBY.md) follow-up (feature), medium: The Teams approval channel driver on the same seam
- [TD-01M75WAAN0CK93VPY07MDTYH2X](TD-01M75WAAN0CK93VPY07MDTYH2X.md) follow-up (feature), medium: Connector event triggers
- [TD-01M75WA7RBS44WP8S8SNSXDWXY](TD-01M75WA7RBS44WP8S8SNSXDWXY.md) follow-up (feature), medium: Returning a run's output on the way in
- [TD-01M6TWBPZVVWACE7A3FR5DWQ1W](TD-01M6TWBPZVVWACE7A3FR5DWQ1W.md) follow-up (feature), medium: The user and client (OAuth) auth kinds
