// Package main implements a TUI (Terminal User Interface) clock that displays
// the current time in large, colorful digits that dynamically scale to fit
// the terminal size. It supports timezone selection and works in both regular
// terminals and tmux sessions.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// ANSI escape sequences for terminal control
const (
	clearScreen = "\033[H\033[2J" // Clear screen and move cursor to home position
	hideCursor  = "\033[?25l"     // Hide cursor
	showCursor  = "\033[?25h"     // Show cursor
	reset       = "\033[0m"       // Reset all formatting
)

// Scaling and layout constants
const (
	borderWidth       = 2   // Minimum border width in characters
	heightTargetRatio = 0.8 // Target height as ratio of terminal height (80%)
	widthTargetRatio  = 0.9 // Target width as ratio of terminal width (90%)
	defaultWidth      = 80  // Default terminal width if detection fails
	defaultHeight     = 24  // Default terminal height if detection fails
)

// rowColors defines a gradient of cyan/blue colors for each row of the clock display.
// Colors are specified using ANSI 256-color mode (38;5;n format).
var rowColors = []string{
	"\033[38;5;45m",  // Dark cyan
	"\033[38;5;51m",  // Cyan
	"\033[38;5;87m",  // Light cyan
	"\033[38;5;123m", // Bright cyan
	"\033[38;5;159m", // Pale cyan
	"\033[38;5;195m", // Very light cyan
}

// main is the entry point of the application. It parses command-line flags,
// resolves the timezone, and starts the clock display loop.
func main() {
	tz := flag.String("tz", "", "IANA time zone, e.g. Europe/London")
	flag.Parse()

	location, err := resolveLocation(*tz)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tui-clock: %v\n", err)
		os.Exit(1)
	}

	if err := run(location); err != nil {
		fmt.Fprintf(os.Stderr, "tui-clock: %v\n", err)
		os.Exit(1)
	}
}

// run starts the main clock loop. It sets up a ticker to update the display
// every second, handles interrupt signals for graceful shutdown, and manages
// terminal cursor visibility.
func run(location *time.Location) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	// Set up signal handling for graceful shutdown
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	// Hide cursor and ensure it's restored on exit
	fmt.Print(hideCursor)
	defer fmt.Print(showCursor + reset + clearScreen)

	// Initial render
	render(time.Now().In(location))

	// Main loop: update display every second or exit on signal
	for {
		select {
		case <-ticker.C:
			render(time.Now().In(location))
		case <-signals:
			return nil
		}
	}
}

// render displays the current time in the terminal. It handles terminal size
// detection, builds the clock glyphs, scales them appropriately, positions
// them in the center, and applies colors.
func render(now time.Time) {
	// Get terminal dimensions with fallback to defaults
	width, height := terminalSize()
	if width == 0 {
		width = defaultWidth
	}
	if height == 0 {
		height = defaultHeight
	}

	// Build base clock lines from time string (HH:MM format)
	baseLines := buildClockLines(now.Format("15:04"))
	if len(baseLines) == 0 {
		return
	}

	// Calculate base width (longest line)
	baseWidth := maxLineWidth(baseLines)

	// Calculate available space (accounting for borders)
	innerWidth := width - borderWidth
	if innerWidth <= 0 {
		innerWidth = width
	}
	innerHeight := height - borderWidth
	if innerHeight <= 0 {
		innerHeight = height
	}

	// Determine optimal scale and apply it
	scale := determineScale(innerWidth, innerHeight, baseWidth, len(baseLines))
	lines := scaleLines(baseLines, scale)

	// Ensure scaled lines fit within terminal bounds
	maxWidth := maxLineWidth(lines)
	for scale > 1 && (len(lines) > innerHeight || maxWidth > innerWidth) {
		scale--
		lines = scaleLines(baseLines, scale)
		maxWidth = maxLineWidth(lines)
	}

	// Calculate vertical position (centered with constraints)
	startRow := calculateVerticalPosition(height, len(lines))

	// Calculate horizontal position (centered with constraints)
	startCol := calculateHorizontalPosition(width, maxWidth)

	// Build and output the display
	output := buildDisplay(lines, startRow, startCol)
	fmt.Print(output)
}

// calculateVerticalPosition calculates the starting row for vertical centering,
// ensuring the clock stays within terminal bounds with proper borders.
func calculateVerticalPosition(terminalHeight, clockHeight int) int {
	// Start with ideal center position
	startRow := (terminalHeight-clockHeight)/2 + 1

	// Determine minimum row (leave border space)
	minRow := borderWidth
	if terminalHeight <= clockHeight+1 {
		minRow = 1 // No border if terminal is too small
	}

	// Determine maximum row (keep clock within bounds)
	maxRow := terminalHeight - clockHeight
	if maxRow < minRow {
		maxRow = minRow
	}

	// Clamp to valid range
	if startRow < minRow {
		startRow = minRow
	}
	if startRow > maxRow {
		startRow = maxRow
	}

	return startRow
}

// calculateHorizontalPosition calculates the starting column for horizontal
// centering, ensuring the clock stays within terminal bounds with proper borders.
func calculateHorizontalPosition(terminalWidth, clockWidth int) int {
	// Start with ideal center position
	startCol := (terminalWidth-clockWidth)/2 + 1

	// Determine minimum column (leave border space)
	minCol := borderWidth
	if terminalWidth <= clockWidth+1 {
		minCol = 1 // No border if terminal is too small
	}

	// Determine maximum column (keep clock within bounds)
	maxCol := terminalWidth - clockWidth
	if maxCol < minCol {
		maxCol = minCol
	}

	// Clamp to valid range
	if startCol < minCol {
		startCol = minCol
	}
	if startCol > maxCol {
		startCol = maxCol
	}

	return startCol
}

// buildDisplay constructs the ANSI escape sequence string that renders the
// clock at the specified position with colors applied to each row.
func buildDisplay(lines []string, startRow, startCol int) string {
	builder := strings.Builder{}
	builder.WriteString(clearScreen)

	for i, line := range lines {
		row := startRow + i
		col := startCol
		builder.WriteString(moveCursor(row, col))
		color := rowColors[i%len(rowColors)]
		builder.WriteString(color)
		builder.WriteString(line)
		builder.WriteString(reset)
	}

	return builder.String()
}

// resolveLocation resolves the timezone string to a time.Location. If the
// string is empty, it returns the system's local timezone.
func resolveLocation(tz string) (*time.Location, error) {
	if tz == "" {
		return time.Now().Location(), nil
	}

	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q", tz)
	}
	return loc, nil
}

// winsize represents the terminal window size structure used by the TIOCGWINSZ
// ioctl call on Unix-like systems.
type winsize struct {
	row    uint16 // Number of rows (height)
	col    uint16 // Number of columns (width)
	xpixel uint16 // Width in pixels (unused)
	ypixel uint16 // Height in pixels (unused)
}

func terminalSize() (int, int) {
	// Method 1: If in tmux, query tmux directly for accurate pane size
	// This is the most reliable method for tmux as ioctl might return the server's size
	if os.Getenv("TMUX") != "" {
		if width, height := queryTmuxSize(); width > 0 && height > 0 {
			return width, height
		}
	}

	// Method 2: Try ioctl (works for regular terminals and most cases)
	ws := &winsize{}
	retCode, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(syscall.Stdout), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(ws)))
	if errno == 0 && retCode == 0 && ws.col > 0 && ws.row > 0 {
		return int(ws.col), int(ws.row)
	}

	// Final fallback: return defaults (will be handled by render function)
	return 0, 0
}

// queryTmuxSize queries tmux for the current pane size using the tmux
// display-message command. This is more accurate than ioctl when running
// inside tmux, as ioctl may return the tmux server's terminal size rather
// than the current pane size.
func queryTmuxSize() (int, int) {
	cmd := exec.Command("tmux", "display-message", "-p", "#{pane_width}x#{pane_height}")
	output, err := cmd.Output()
	if err != nil {
		return 0, 0
	}

	// Parse output format: "widthxheight"
	parts := strings.Split(strings.TrimSpace(string(output)), "x")
	if len(parts) != 2 {
		return 0, 0
	}

	width, err1 := strconv.Atoi(parts[0])
	height, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || width <= 0 || height <= 0 {
		return 0, 0
	}

	return width, height
}

// buildClockLines constructs the ASCII art representation of the time string
// by concatenating glyphs for each character. Each glyph is a multi-line
// string, and they are combined horizontally with spacing.
func buildClockLines(timeStr string) []string {
	glyphHeight := len(glyphs['0'])
	lines := make([]string, glyphHeight)

	// Build each line by concatenating glyph rows
	for _, ch := range timeStr {
		glyph, ok := glyphs[ch]
		if !ok {
			continue // Skip unknown characters
		}
		for i := 0; i < glyphHeight; i++ {
			lines[i] += glyph[i] + "  " // Two spaces between glyphs
		}
	}

	// Trim trailing spaces from each line
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

// scaleLines scales the clock display by duplicating each line and each
// character horizontally. This creates a larger, blockier appearance.
// Scale of 1 returns the original lines unchanged.
func scaleLines(lines []string, scale int) []string {
	if scale <= 1 {
		return lines
	}

	scaled := make([]string, 0, len(lines)*scale)
	for _, line := range lines {
		scaledLine := scaleLine(line, scale)
		// Duplicate each line vertically to scale height
		for i := 0; i < scale; i++ {
			scaled = append(scaled, scaledLine)
		}
	}
	return scaled
}

// scaleLine scales a single line horizontally by duplicating each character.
// This creates a blockier, larger appearance for the glyphs.
func scaleLine(line string, scale int) string {
	if scale <= 1 {
		return line
	}

	var b strings.Builder
	for _, r := range line {
		// Duplicate each character horizontally to scale width
		for i := 0; i < scale; i++ {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// maxLineWidth returns the width of the longest line in the given slice.
func maxLineWidth(lines []string) int {
	max := 0
	for _, line := range lines {
		if len(line) > max {
			max = len(line)
		}
	}
	return max
}

// determineScale calculates the optimal scaling factor to make the clock
// fill approximately 80% of the terminal height and 90% of the width while
// ensuring it never exceeds the available space. The algorithm:
//  1. Calculates maximum scale that fits in both dimensions
//  2. Calculates ideal scale based on target ratios
//  3. Returns the best scale that fits within constraints
func determineScale(width, height, baseWidth, baseHeight int) int {
	if baseWidth == 0 || baseHeight == 0 {
		return 1
	}

	// Calculate maximum scale that fits in width
	maxScaleWidth := width / baseWidth
	if maxScaleWidth < 1 {
		maxScaleWidth = 1
	}

	// Calculate maximum scale that fits in height
	maxScaleHeight := height / baseHeight
	if maxScaleHeight < 1 {
		maxScaleHeight = 1
	}

	// Start with the smaller of the two maximums (constraining dimension)
	scale := maxScaleWidth
	if maxScaleHeight < maxScaleWidth {
		scale = maxScaleHeight
	}

	// Calculate target dimensions based on desired fill ratios
	targetHeight := int(math.Ceil(float64(height) * heightTargetRatio))
	targetWidth := int(math.Floor(float64(width) * widthTargetRatio))

	// Calculate ideal scale based on height target
	idealScaleHeight := int(math.Ceil(float64(targetHeight) / float64(baseHeight)))
	if idealScaleHeight < 1 {
		idealScaleHeight = 1
	}

	// Calculate ideal scale based on width target
	idealScaleWidth := int(math.Floor(float64(targetWidth) / float64(baseWidth)))
	if idealScaleWidth < 1 {
		idealScaleWidth = 1
	}

	// Use the smaller of the two ideal scales (to fit both dimensions)
	idealScale := idealScaleHeight
	if idealScaleWidth < idealScaleHeight {
		idealScale = idealScaleWidth
	}

	// Don't exceed the maximum scale that fits
	if idealScale > scale {
		scale = idealScale
	}

	// Ensure scale is at least 1
	if scale < 1 {
		scale = 1
	}

	return scale
}

// moveCursor returns an ANSI escape sequence to move the cursor to the
// specified row and column (1-indexed).
func moveCursor(row, col int) string {
	return fmt.Sprintf("\033[%d;%dH", row, col)
}

// glyphs contains ASCII art representations of digits 0-9 and the colon
// separator. Each glyph is a slice of strings, where each string represents
// one row of the glyph. All glyphs must have the same height.
var glyphs = map[rune][]string{
	'0': {
		"  ######  ",
		" ##    ## ",
		" ##    ## ",
		" ##    ## ",
		" ##    ## ",
		" ##    ## ",
		"  ######  ",
	},
	'1': {
		"    ##    ",
		"  ####    ",
		"    ##    ",
		"    ##    ",
		"    ##    ",
		"    ##    ",
		"  ######  ",
	},
	'2': {
		"  ######  ",
		" ##    ## ",
		"       ## ",
		"   #####  ",
		"  ##      ",
		" ##       ",
		" ######## ",
	},
	'3': {
		"  ######  ",
		" ##    ## ",
		"       ## ",
		"   #####  ",
		"       ## ",
		" ##    ## ",
		"  ######  ",
	},
	'4': {
		" ##   ##  ",
		" ##   ##  ",
		" ##   ##  ",
		" ######## ",
		"      ##  ",
		"      ##  ",
		"      ##  ",
	},
	'5': {
		" ######## ",
		" ##       ",
		" ##       ",
		" #######  ",
		"       ## ",
		" ##    ## ",
		"  ######  ",
	},
	'6': {
		"  ######  ",
		" ##    ## ",
		" ##       ",
		" #######  ",
		" ##    ## ",
		" ##    ## ",
		"  ######  ",
	},
	'7': {
		" ######## ",
		"       ## ",
		"      ##  ",
		"     ##   ",
		"    ##    ",
		"   ##     ",
		"   ##     ",
	},
	'8': {
		"  ######  ",
		" ##    ## ",
		" ##    ## ",
		"  ######  ",
		" ##    ## ",
		" ##    ## ",
		"  ######  ",
	},
	'9': {
		"  ######  ",
		" ##    ## ",
		" ##    ## ",
		"  ####### ",
		"       ## ",
		" ##    ## ",
		"  ######  ",
	},
	':': {
		"          ",
		"    ##    ",
		"    ##    ",
		"          ",
		"    ##    ",
		"    ##    ",
		"          ",
	},
}
