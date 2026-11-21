// Package launchgate holds the framework's launch-gate proof (Egret progress, the launch gate): a repeated entry call
// starts no second run against the released runtime image. The proof runs under the dockerproofs build tag only:
//
//	docker build -f docker/runtime/Dockerfile -t baori-runtime .
//	cd runtime && go test -tags dockerproofs -run TestLaunchGate ./internal/launchgate/
//
// BAORI_TEST_RUNTIME_IMAGE names another image; with no Docker or no image the proof fails, never skips.
package launchgate
