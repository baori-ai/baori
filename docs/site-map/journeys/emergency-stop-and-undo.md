# Journey: a person stops every agent on AWS at once, and undoes it

Actor: an operator signed in to the runtime console, or a person or Egret with a key the location gate takes.

| Step | Where                   | What happens                                                                                                                                                    | Guarded by                                                                                            |
| ---- | ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| 1    | the console or the gate | the person presses Emergency stop and confirms, or the gate takes a signed `emergency_stop.raise`                                                               | `packages/view/test/page-controls-aws-stop.test.ts`, `runtime/internal/egret/location/caller_test.go` |
| 2    | the guard               | the flag is written first: every new run is refused at once, running work stops at its next checkpoint, and parked runs and tickets are held                    | `runtime/internal/drivers/aws/driver/stop_test.go`                                                    |
| 3    | the function            | the capacity is lowered to 10 copies plus 8 for each run still running, and to 10 when none runs; that keeps the console, its sign-in and the undo within reach | `runtime/internal/drivers/aws/driver/stop_test.go`                                                    |
| 4    | the console             | the Controls page says how the flag and the capacity stand, closes the run stream and reads only the controls                                                   | `packages/view/test/page-controls-aws-stop.test.ts`                                                   |
| 5    | the console or the gate | the operator, or a person's key at the gate, releases the stop: the earlier cap comes back first, and the flag is cleared after it                              | `runtime/internal/drivers/aws/driver/stop_test.go`                                                    |
| 6    | the console             | held runs stay held until a person releases or cancels each of them                                                                                             | `packages/view/test/controls-console.test.ts`                                                         |

## Refusals

| When                                                                  | What the person reads                                                             | Guarded by                                                 |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| the flag could not be written                                         | the capacity is cut and the answer says it is not a stop: press again             | `runtime/internal/drivers/aws/driver/stop_test.go`         |
| the capacity could not be lowered                                     | the stop holds by its flag, and the page says the capacity was not lowered        | `packages/view/test/page-controls-aws-stop.test.ts`        |
| the earlier cap could not be put back                                 | the stop stays in force, and the page says so                                     | `packages/view/test/page-controls-aws-stop.test.ts`        |
| Egret's key asks to release a stop                                    | refused: Egret can stop and never restart                                         | `runtime/internal/egret/location/caller_test.go`           |
| a release signed before the stop in force began                       | refused as `gate-request-old`: the stop stays, and the person signs again         | `runtime/internal/controls/command/event_test.go`          |
| a new run, a run a schedule starts or an event stream during the stop | refused from the flag at once, so a flood of calls does not lock the operator out | `runtime/internal/drivers/aws/lambdart/stop_doors_test.go` |

Not proved: that AWS accepts the cap on a small account, and a console held at 10 copies under real load. How it works is on [the AWS page](../../drivers/aws.md#emergency-stop).
