# Screenshots

This directory contains screenshots for the README.

## How to Add a Screenshot

### Option 1: Manual Screenshot (macOS)

1. Run the clock in your terminal:
   ```bash
   go run .
   ```

2. Take a screenshot:
   - Press `Cmd + Shift + 4` to capture a selection
   - Select the terminal window area
   - The screenshot will be saved to your Desktop

3. Move and rename the screenshot:
   ```bash
   mv ~/Desktop/Screen\ Shot*.png images/screenshot.png
   ```

### Option 2: Using Terminal Capture Tools

You can also use tools like:
- `terminalizer` - Record terminal sessions
- `asciinema` - Record and share terminal sessions
- `ttygif` - Convert terminal recordings to GIF

### Option 3: Quick Script

Run this script to capture a screenshot automatically (macOS):
```bash
# Start clock in background, wait, then capture
go run . &
sleep 2
screencapture -x images/screenshot.png
```

## Image Requirements

- **Format**: PNG (recommended) or JPG
- **Size**: Keep it reasonable (under 1MB for GitHub)
- **Name**: Use `screenshot.png` for the main image

