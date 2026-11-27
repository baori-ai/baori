<!-- paqad:tech-debt:start -->
- [TD-01M8EWAKRBRGFFRCBWZR8W972A](TD-01M8EWAKRBRGFFRCBWZR8W972A.md) (gap, medium): Held test-environment messages are not reached by the subject erase
- [TD-01M8E6ZMG7K7PPE0Q7CZH41XE7](TD-01M8E6ZMG7K7PPE0Q7CZH41XE7.md) (gap, low): release --ci desired state is still signed with the stored test key
- [TD-01M8E6ZKHVZSEEBC01SJBBFHWB](TD-01M8E6ZKHVZSEEBC01SJBBFHWB.md) (gap, medium): baori deploy --target aws installs no connector, so first policy enrolment cannot complete on AWS
- [TD-01M8E6ZJKRWTQ2Y87CQ2532GWB](TD-01M8E6ZJKRWTQ2Y87CQ2532GWB.md) (gap, medium): Runtime pin and Baori release key ship as empty placeholders; test-only pin overrides read in production
- [TD-01M8CXNAPWCD855WQ4AC9QJ3N4](TD-01M8CXNAPWCD855WQ4AC9QJ3N4.md) (debt, low): Tests leave tmp-egret-* folders under packages/baori/test/__fixtures__, which feed false duplication rows
- [TD-01M8AY7HKYVJ9XT5BY6H8D8V1V](TD-01M8AY7HKYVJ9XT5BY6H8D8V1V.md) (gap, medium): Host reachability through the build network gateway depends on the Docker engine version
- [TD-01M8AY7C2R7GTEVHG28AHR5HP6](TD-01M8AY7C2R7GTEVHG28AHR5HP6.md) (gap, medium): Builder egress CONNECT tunnel to the registry is opaque (publish or CDN-fronted exfiltration stays possible)
- [TD-01M89TWNDP95679PAZXB2CVTXB](TD-01M89TWNDP95679PAZXB2CVTXB.md) (gap, medium): Desired state trust policy envelope is carried but never verified or digest-checked by the runtime
- [TD-01M89KN1B5E2PFQKC2114GM69W](TD-01M89KN1B5E2PFQKC2114GM69W.md) (bug, low): A deployed guard tells public visitors to run npm run build
- [TD-01M89KN0WFZ4SHPYFSXXE0K889](TD-01M89KN0WFZ4SHPYFSXXE0K889.md) (bug, medium): The Data API store fails a statement on one transport error and hides its cause
- [TD-01M89KN0D8HCX792GX3HDX5YEK](TD-01M89KN0D8HCX792GX3HDX5YEK.md) (gap, low): The sandbox sweep skips the tables the front desk suite makes for itself
- [TD-01M89KMZY6HVWTKS0RRNAEDSKZ](TD-01M89KMZY6HVWTKS0RRNAEDSKZ.md) (gap, medium): The sandbox harness policy lacks the DynamoDB item rights the front desk suite needs
- [TD-01M88GCXZ9Q57DQG6J1SAF66VR](TD-01M88GCXZ9Q57DQG6J1SAF66VR.md) (gap, high): Scheduler wakes on Lambda always fail: the image's guard runs on --store memory, which guard wake refuses
- [TD-01M875G0NJ4FDS2CZB4QDSV2WV](TD-01M875G0NJ4FDS2CZB4QDSV2WV.md) (debt, medium): Scoped policy lets its holder mint an admin baori- role (no permissions boundary on CreateRole/PutRolePolicy)
- [TD-01M87575NDM1X6HTZKMG1Z54BZ](TD-01M87575NDM1X6HTZKMG1Z54BZ.md) (follow-up, medium): Run the sandbox tooling once against real AWS (AC-24): setup, tests, sweep, teardown
- [TD-01M86KPMBNW6K0SY0ANKCMPVJ5](TD-01M86KPMBNW6K0SY0ANKCMPVJ5.md) (gap, low): The base image must be in the customer's own account; sharing one from a Baori account is not supported
- [TD-01M851NF4HMEQX1NSNB1GGY9JN](TD-01M851NF4HMEQX1NSNB1GGY9JN.md) (gap, low): The AWS driver signs global hosts for us-east-1 only, so aws-cn and aws-us-gov are not supported
- [TD-01M80CEYERA7100SZK1R6HK5B4](TD-01M80CEYERA7100SZK1R6HK5B4.md) (debt, low): Home updates on S3 and Drive are checked by the guard, not by If-Match
- [TD-01M80CEXNXVWV4EV8KP4B9Z06P](TD-01M80CEXNXVWV4EV8KP4B9Z06P.md) (gap, low): O3: DynamoDB expiry lag not yet measured on real AWS
- [TD-01M80CEWXFV5D3FV9RJSGKD7N2](TD-01M80CEWXFV5D3FV9RJSGKD7N2.md) (follow-up, low): Cache usage family has no config file and no consumer
- [TD-01M7XZVPB5YB8G9CWRTAEXJV66](TD-01M7XZVPB5YB8G9CWRTAEXJV66.md) (debt, low): Pre-push hook clone test fails inside a git worktree (core.hooksPath is absolute)
- [TD-01M7SXQT2PFBD1QXCE230HNHQR](TD-01M7SXQT2PFBD1QXCE230HNHQR.md) (debt, medium): Acceptance 4 at 10,000 items misses NFR-4: each item's worker call carries the whole context
- [TD-01M7SPTS2H19VBTB82ZB636FMC](TD-01M7SPTS2H19VBTB82ZB636FMC.md) (gap, low): Erasure does not yet reach ticket checks and short answers on the front desk
- [TD-01M7SPH5Z51RBBJM3D516VZR2N](TD-01M7SPH5Z51RBBJM3D516VZR2N.md) (gap, low): SharePoint has no source search yet: its search sits in an OData path
- [TD-01M7RTMKES728NFX6W0BXQD37J](TD-01M7RTMKES728NFX6W0BXQD37J.md) (gap, medium): Only top-level steps split for time; groups must split before the Lambda driver relies on rule 3
- [TD-01M7RS62V0HXST65C8S28V0B4V](TD-01M7RS62V0HXST65C8S28V0B4V.md) (gap, medium): Subject show and erase miss records digested under the previous memory key after a rotation and restart
- [TD-01M7RJKX75YT0FHAH0CJG0KV90](TD-01M7RJKX75YT0FHAH0CJG0KV90.md) (debt, medium): Parallel branches run in one process until the Lambda driver splits them into their own invocations
- [TD-01M7RFM0T6WGD74KVFCPTW6GGD](TD-01M7RFM0T6WGD74KVFCPTW6GGD.md) (bug, medium): The rules-map test and the rule scripts can time out under full-suite load
- [TD-01M7R7Z19K49V4G6119VCF4BRY](TD-01M7R7Z19K49V4G6119VCF4BRY.md) (gap, medium): B7: a signed-in Console session can never hold operator rights for the controls
- [TD-01M7QSW29NJ441938S781CWMV4](TD-01M7QSW29NJ441938S781CWMV4.md) (debt, low): Ticket sweep re-scans every waiting run without a deadline after any busy run
- [TD-01M7QEH1BG6AWG8PDCENTHSM49](TD-01M7QEH1BG6AWG8PDCENTHSM49.md) (gap, low): Run and sync leases use each guard's own clock, so cross-host clock skew over the lease term breaks exclusivity
- [TD-01M7PQ5XQHW23FQ0NC1N639RA7](TD-01M7PQ5XQHW23FQ0NC1N639RA7.md) (bug, low): A settle in the month after its reservation leaves the spend file's reservation open
- [TD-01M7NE8HSNAWHS1EDTA4XB2PG7](TD-01M7NE8HSNAWHS1EDTA4XB2PG7.md) (follow-up, low): Register webhooks through the vendor APIs the one-registration recipe does not fit
- [TD-01M7NE1A7PSNM8FAFVSKRX0P5G](TD-01M7NE1A7PSNM8FAFVSKRX0P5G.md) (follow-up, medium): Callbacks that deliver a run's output to an address the caller names
- [TD-01M7N8XZJH220EAZKD7GYQBFWD](TD-01M7N8XZJH220EAZKD7GYQBFWD.md) (follow-up, low): Opaque access tokens checked by introspection
- [TD-01M7N8XZ0W7D28TME38578T4NC](TD-01M7N8XZ0W7D28TME38578T4NC.md) (follow-up, low): Dynamic client registration for MCP clients
- [TD-01M7N8XYF584XAMGHE1VCB792F](TD-01M7N8XYF584XAMGHE1VCB792F.md) (follow-up, low): An authorization server in the guard
- [TD-01M7N8XXXC5G9ZF67DY79VWQGW](TD-01M7N8XXXC5G9ZF67DY79VWQGW.md) (follow-up, low): SAML sign-in for the console and the user kind
- [TD-01M7M5YJGC5KAMP4FJ44KYC6QB](TD-01M7M5YJGC5KAMP4FJ44KYC6QB.md) (follow-up, low): No real published outside package is listed yet; the publishing rail is proven only on a fixture
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0T](TD-01M7HQ1A2B3C4D5E6F7G8H9J0T.md) (debt, low): The connectors page still lists live HTTP calls and per-person sign-in as not in this change
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0S](TD-01M7HQ1A2B3C4D5E6F7G8H9J0S.md) (gap, low): A Postgres write statement with no parameters goes over the simple protocol
- [TD-01M7GD6859F4TSKQ6BDZC1DS5D](TD-01M7GD6859F4TSKQ6BDZC1DS5D.md) (debt, low): Postgres version 6 indexes are built inside the migration transaction
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0R](TD-01M7HQ1A2B3C4D5E6F7G8H9J0R.md) (gap, low): IMAP search values and credentials outside ASCII are refused
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0P](TD-01M7HQ1A2B3C4D5E6F7G8H9J0P.md) (gap, low): A GitHub OAuth app without expiring tokens lapses the sign-in after 8 hours
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0N](TD-01M7HQ1A2B3C4D5E6F7G8H9J0N.md) (gap, low): create-event retries a 429 with its event id although writes are not retried
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0M](TD-01M7HQ1A2B3C4D5E6F7G8H9J0M.md) (debt, low): A leftover examples/tmp-calendar directory sits in the working tree
- [TD-01M7HQ1A2B3C4D5E6F7G8H9J0K](TD-01M7HQ1A2B3C4D5E6F7G8H9J0K.md) (gap, low): Gmail push and Calendar watch triggers are not shipped
- [TD-01M7FHR8K8ECBZFC7QJSDTN2BS](TD-01M7FHR8K8ECBZFC7QJSDTN2BS.md) (debt, low): RL-fc32 lets a reasoned conditional skip through only when held in a named const
- [TD-01M7DZP3HRADJM4SF7K0J8E3SW](TD-01M7DZP3HRADJM4SF7K0J8E3SW.md) (gap, low): Doctor shows no sign-in rows while a live guard runs
- [TD-01M7DT9GQFVQ4HXAY0FJPSEJ68](TD-01M7DT9GQFVQ4HXAY0FJPSEJ68.md) (gap, low): On fakes a per-person fake answers without the guard checking the sign-in
- [TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W](TD-01M7GQ4K8Y1C4E7G9J2M5Q8T0W.md) (gap, low): A live connector call is reported as a guard log record, not a run event
- [TD-01M7GQ4JRX3D9F6H0K2M5P8S1V](TD-01M7GQ4JRX3D9F6H0K2M5P8S1V.md) (gap, low): The build's MCP pin call does not cross the fence
- [TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA](TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA.md) (follow-up, medium): The live vendor smoke tests have not been run against the vendors
- [TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE](TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE.md) (gap, low): Header, cookie and multipart parameters and server variables are not called live
- [TD-01M7DC6332NKM0S6QJFQXXSA6E](TD-01M7DC6332NKM0S6QJFQXXSA6E.md) (debt, low): Vendor failed-block reason is uncapped and loses its untrusted mark after an unknown attempt
- [TD-01M7D7BWP5ZCZXH629P6Q9HYMK](TD-01M7D7BWP5ZCZXH629P6Q9HYMK.md) (gap, low): The fence lets NAT64, 6to4, IPv4-compatible and other special-use ranges through
- [TD-01M7CQJ8CR8939DEP31FWJZZN4](TD-01M7CQJ8CR8939DEP31FWJZZN4.md) (gap, low): baori.config.ts env reads made through an imported helper are not named by the build
- [TD-01M7ASCP1PVF9A6MBQ06X9100P](TD-01M7ASCP1PVF9A6MBQ06X9100P.md) (follow-up, medium): The run 2 live checks AC-16 to AC-18 have not been run
- [TD-01M7ASCNHKESVPMANSG3K6HJWX](TD-01M7ASCNHKESVPMANSG3K6HJWX.md) (bug, low): A Drive file whose download answers application/json is refused
- [TD-01M7ASCN1F8NNZBBJSJXGPG9BM](TD-01M7ASCN1F8NNZBBJSJXGPG9BM.md) (follow-up, low): SharePoint folder items are counted as not read on fakes only, not confirmed live
- [TD-01M7AJ47DABEASZHW6GK1HCNFP](TD-01M7AJ47DABEASZHW6GK1HCNFP.md) (gap, low): A set pinned to an embedding model builds when no driver declares meaning
- [TD-01M79Y6NJSQ8DF9DYAG9QNYEFW](TD-01M79Y6NJSQ8DF9DYAG9QNYEFW.md) (gap, low): Doctor on a Postgres store migrates its schema when it reads the version
- [TD-01M79Y6NJRDMKEDGJGMCTGR7JR](TD-01M79Y6NJRDMKEDGJGMCTGR7JR.md) (gap, low): A Postgres server that asks for a clear-text password gets one, inside TLS only by default
- [TD-01M79Y6NJQ6W819X0VXB99MPER](TD-01M79Y6NJQ6W819X0VXB99MPER.md) (gap, low): Finished runs are kept with no time limit
- [TD-01M79Y6NJPY72SC1T21GGKSCCB](TD-01M79Y6NJPY72SC1T21GGKSCCB.md) (gap, low): No copy of an embedded store into Postgres
- [TD-01M79Y6NJM2VK2MH6A8MRVK5Q3](TD-01M79Y6NJM2VK2MH6A8MRVK5Q3.md) (gap, low): Schedule times missed while the guard was stopped are not reported
- [TD-01M79Y6NJK5M523DE6V056XK9V](TD-01M79Y6NJK5M523DE6V056XK9V.md) (gap, medium): Runs carry no tenant
- [TD-01M79Y6NJJK6F41PANM8KEMRV4](TD-01M79Y6NJJK6F41PANM8KEMRV4.md) (gap, low): Keys and approver links stay their own files instead of moving into the store
- [TD-01M78JRK7D7DTW6N4B8BVQ41AN](TD-01M78JRK7D7DTW6N4B8BVQ41AN.md) (follow-up, low): Knowledge guard check 15 with model shaping on waits for run 2
- [TD-01M77V2H8TZ3VKBKMQQ11T1DQ6](TD-01M77V2H8TZ3VKBKMQQ11T1DQ6.md) (gap, low): RL-fed6 script exempts all of contract validate.ts; newAjv could feed runtime data unseen
- [TD-01M77TS1A72KHP6NPM2FX9KXPA](TD-01M77TS1A72KHP6NPM2FX9KXPA.md) (follow-up, medium): RL-d85d held: axe cannot judge contrast in the diagram SVG
- [TD-01M75N55C4ZXMNY80EYXS3C2S3](TD-01M75N55C4ZXMNY80EYXS3C2S3.md) (gap, low): MCP servers over stdio are not supported
- [TD-01M72PCS3N0KN4EEN80WCRY85J](TD-01M72PCS3N0KN4EEN80WCRY85J.md) (bug, low): Not-JSON 200 answers release their reservation instead of settling at most cost
- [TD-01M70H56BQ0Y937888N77NGT7G](TD-01M70H56BQ0Y937888N77NGT7G.md) (follow-up, low): The refund manifest's PAYMENTS_KEY secret names a host no connection lists
- [TD-01M70H55N7S53CZ5KQ5CHD0QBT](TD-01M70H55N7S53CZ5KQ5CHD0QBT.md) (follow-up, low): baori dev does not refuse to start in live mode on a grey granted connection
- [TD-01M70H548W7G7P6ARKD2EFTNX0](TD-01M70H548W7G7P6ARKD2EFTNX0.md) (follow-up, low): The living view draws no connection dots
- [TD-01M6X5XEZYAD08VERY0FTEV4XQ](TD-01M6X5XEZYAD08VERY0FTEV4XQ.md) (follow-up, low): The journey drawing's start says A ticket arrives for every agent
- [TD-01M6TWBSY4YGEJG4XGJFJ6G73G](TD-01M6TWBSY4YGEJG4XGJFJ6G73G.md) (follow-up, low): Schedule catch-up for times missed while the guard was down
- [TD-01M6TWBQJR2E8PGXCV2PM511YJ](TD-01M6TWBQJR2E8PGXCV2PM511YJ.md) (follow-up, low): Chat and intent routing as a way in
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
<!-- paqad:tech-debt:end -->

## Counts

Re-triaged from the TD files by hardening sweep 2 on 14 November 2026: 130 open, 127 closed. Closed entries leave the list above.

| Severity | Open |
| -------- | ---- |
| high     | 1    |
| medium   | 22   |
| low      | 107  |

## Re-rated as features

These stay open as follow-up (feature): each is a feature still to build, not hardening debt, and keeps its severity.

- [TD-01M7ASCN1F8NNZBBJSJXGPG9BM](TD-01M7ASCN1F8NNZBBJSJXGPG9BM.md) follow-up (feature), low: SharePoint folder items are counted as not read on fakes only, not confirmed live
