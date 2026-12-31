#!/bin/bash
set -euo pipefail

device=$1
results="$RUNNER_TEMP/rotation"
mkdir -p "$results"
for attempt in 1 2; do
  log="$results/attempt-$attempt.log"
  if xcodebuild test-without-building -xctestrun build/Build/Products/*.xctestrun \
    -destination "id=$device" -resultBundlePath "$results/attempt-$attempt.xcresult" \
    -only-testing:TeaNodeTurn/TurnSideways CODE_SIGNING_ALLOWED=NO 2>&1 | tee "$log"; then
    exit 0
  fi

  # Retry only an explicit failure to start, never an assertion or an unknown exit.
  if [ "$attempt" = 2 ] || grep -Eq 'Test [Cc]ase .*TurnSideways.*started|Requesting landscapeLeft|XCTAssert|[Cc]rashed' "$log" ||
    ! grep -Eiq 'failed to (launch|start).*runner|runner.*failed to (launch|start)|runner never (launched|started|began executing tests)|timed out waiting for .*runner to (launch|start)' "$log"; then
    exit 1
  fi
  echo "The rotation test runner did not start. Starting it once more."
done
