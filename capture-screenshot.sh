#!/bin/bash
# Quick script to capture a screenshot of the clock

echo "Starting clock in 3 seconds..."
echo "Make sure your terminal window is visible and ready!"
sleep 3

# Start the clock in the background
go run . &
CLOCK_PID=$!

# Wait a moment for it to render
sleep 2

# Capture screenshot (macOS)
if [[ "$OSTYPE" == "darwin"* ]]; then
    echo "Capturing screenshot..."
    screencapture -x images/screenshot.png
    echo "Screenshot saved to images/screenshot.png"
elif [[ "$OSTYPE" == "linux-gnu"* ]]; then
    echo "On Linux, use a tool like gnome-screenshot or import (ImageMagick)"
    echo "Example: gnome-screenshot -a -f images/screenshot.png"
fi

# Kill the clock process
kill $CLOCK_PID 2>/dev/null
wait $CLOCK_PID 2>/dev/null

echo "Done!"
