# AWS drivers

The AWS clients under `runtime/` (the EventBridge wakes driver and the RDS Data API store) share one endpoint seam, `runtime/internal/drivers/aws`, which reads `baori.drivers.aws.endpoint` from `BAORI_DRIVERS_AWS_ENDPOINT`. The setting is empty in production, where it resolves to the real regional AWS host, and set to an emulator only in the gated layer-2 tests. There are no emulator-only code paths.

<!-- trigger: runtime/** -->

- Non-test runtime Go under `runtime/` MUST NOT contain an emulator-only host or port string: no `:4566` gateway, `floci`, `local-data-api` or `localstack`. <!-- @rule RL-a3f1 -->
