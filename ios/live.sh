#!/bin/bash
set -uo pipefail

cd "$(dirname "$0")/.."

minutes=${LIVE_MINUTES:-15}

go build -o test-server ./ios/TestServer || exit 1
./test-server &
server=$!

xcrun simctl bootstatus "$DEVICE"
xcrun simctl install "$DEVICE" build/Build/Products/Debug-iphonesimulator/Windgate.app || exit 1
open -a Simulator
xcrun simctl launch "$DEVICE" com.windgatesh.windgate || exit 1

echo "The iPhone is ready. Connect with VNC now: it stays open for $minutes minutes."
echo "Test server: address 127.0.0.1, port 2222, username demo, password demo"
sleep $((minutes * 60))
kill $server
