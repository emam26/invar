# Inventory webhook trial

Use a fresh working directory for each tool. The assigned test port is local to the trial. The checker starts and stops the synthetic app on that port. Work only with that instance and the provided synthetic payloads.

## Setup

Run `python <pilot.py> start setup <port>` before reading tool references, designing the suite or making any test files. It writes the three initial JSON fixtures. A test case must begin with `POST /testing/reset` (HTTP 204), send every delivery to `POST /inventory/webhook` (HTTP 200, JSON), and finish by reading `GET /testing/state` (HTTP 200, JSON). Apply both checks to that state. `inventory.on_hand` must be 12 and `inventory.safety_stock` must be 9.

Write a suite for the original event order (`receive_12`, `safety_4`, `safety_9`), its full reversal, and each case with one adjacent duplicate of one event. Arrange the cases sequentially. The corrected server must pass all cases. Two other servers each contain one intentional defect. The reversal exposes the stale policy bug and the repeated receipt exposes the duplicate effect. Other cases must pass. The suite should point out the affected field and actual and expected values in each failing case.

Run `python <pilot.py> check setup -- <suite command and arguments>` to validate your implementation. The checker launches all three app variants, independently verifies the HTTP sequences and resulting states, and records elapsed wall time through the first accepted check. For Go tests, use `-count=1` to avoid cached results. With Hurl, use `--jobs 1` if running several test files in one call.

## Extend

As soon as setup passes, run `python <pilot.py> start extend <port>`. The command reveals a fourth fixture and the updated oracle. Update your existing suite, then run the same suite through `check extend`. You may change the command to include new test files. Keep the setup artifacts needed to inspect the change when practical, outside the active test suite or in a separate snapshot.

## Replay

As soon as the extended suite passes validation, run `python <pilot.py> start replay <port>`. Find the reversal failure in `.pilot/extend-stale.txt` using the workflow the tool supplies. Prepare the narrowest native replay command. Run `python <pilot.py> check replay -- <replay command and arguments>`. The checker accepts only the exact four-event reversal against the corrected and stale apps. It expects the corrected app to pass and the stale app to identify the same field.

Use the installed tools and their normal documentation. The trial includes reading and writing after the initial timer and time spent fixing attempts, compiling tests and running verification. Each phase is recorded separately. Document any pauses, tool errors or help you receive. Keep the workspace and `.pilot` logs for audit. During the trial, avoid other participants' work and prior implementations of these scenarios.
