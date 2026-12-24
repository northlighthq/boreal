#!/bin/bash
set -uo pipefail

cd "$(dirname "$0")/.."

go build -o test-server ./ios/TestServer || exit 1
./test-server &
server=$!

xcrun simctl bootstatus "$DEVICE"
xcrun simctl status_bar "$DEVICE" override --time 9:41 --batteryState charged --batteryLevel 100

result=0
for appearance in light dark; do
	xcrun simctl uninstall "$DEVICE" com.windgatesh.windgate
	xcrun simctl keychain "$DEVICE" reset
	xcrun simctl ui "$DEVICE" appearance "$appearance"

	TEST_RUNNER_APPEARANCE=$appearance xcodebuild test-without-building \
		-project ios/Windgate.xcodeproj -scheme Windgate -destination "id=$DEVICE" \
		-derivedDataPath build -parallel-testing-enabled NO \
		-resultBundlePath "$appearance.xcresult" > "test-$appearance.log" 2>&1 || result=1

	xcrun xcresulttool export attachments --path "$appearance.xcresult" --output-path "screenshots/$appearance" > /dev/null
	grep -E 'error:|passed|failed' "test-$appearance.log" | cut -c1-300 | head -30
done

kill $server
exit $result
