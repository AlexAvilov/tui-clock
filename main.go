package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	clearScreen = "\033[H\033[2J"
	hideCursor  = "\033[?25l"
	showCursor  = "\033[?25h"
	reset       = "\033[0m"
)

var rowColors = []string{
	"\033[38;5;45m",
	"\033[38;5;51m",
	"\033[38;5;87m",
	"\033[38;5;123m",
	"\033[38;5;159m",
	"\033[38;5;195m",
}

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

func run(location *time.Location) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)

	fmt.Print(hideCursor)
	defer fmt.Print(showCursor + reset + clearScreen)

	render(time.Now().In(location))

	for {
		select {
		case <-ticker.C:
			render(time.Now().In(location))
		case <-signals:
			return nil
		}
	}
}

func render(now time.Time) {
	width, height := terminalSize()
	if width == 0 {
		width = 80
	}
	if height == 0 {
		height = 24
	}

	baseLines := buildClockLines(now.Format("15:04"))
	if len(baseLines) == 0 {
		return
	}
	baseWidth := 0
	for _, line := range baseLines {
		if len(line) > baseWidth {
			baseWidth = len(line)
		}
	}

	innerWidth := width - 2
	if innerWidth <= 0 {
		innerWidth = width
	}
	innerHeight := height - 2
	if innerHeight <= 0 {
		innerHeight = height
	}

	scale := determineScale(innerWidth, innerHeight, baseWidth, len(baseLines))
	lines := scaleLines(baseLines, scale)

	maxWidth := maxLineWidth(lines)
	for scale > 1 && (len(lines) > innerHeight || maxWidth > innerWidth) {
		scale--
		lines = scaleLines(baseLines, scale)
		maxWidth = maxLineWidth(lines)
	}

	startRow := (height-len(lines))/2 + 1
	minRow := 2
	if height <= len(lines)+1 {
		minRow = 1
	}
	maxRow := height - len(lines)
	if maxRow < minRow {
		maxRow = minRow
	}
	if startRow < minRow {
		startRow = minRow
	}
	if startRow > maxRow {
		startRow = maxRow
	}

	startCol := (width-maxWidth)/2 + 1
	minCol := 2
	if width <= maxWidth+1 {
		minCol = 1
	}
	maxCol := width - maxWidth
	if maxCol < minCol {
		maxCol = minCol
	}
	if startCol < minCol {
		startCol = minCol
	}
	if startCol > maxCol {
		startCol = maxCol
	}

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

	fmt.Print(builder.String())
}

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

type winsize struct {
	row    uint16
	col    uint16
	xpixel uint16
	ypixel uint16
}

func terminalSize() (int, int) {
	ws := &winsize{}
	retCode, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(syscall.Stdout), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(ws)))
	if errno != 0 || retCode != 0 {
		return 0, 0
	}
	return int(ws.col), int(ws.row)
}

func buildClockLines(timeStr string) []string {
	glyphHeight := len(glyphs['0'])
	lines := make([]string, glyphHeight)
	for _, ch := range timeStr {
		glyph, ok := glyphs[ch]
		if !ok {
			continue
		}
		for i := 0; i < glyphHeight; i++ {
			lines[i] += glyph[i] + "  "
		}
	}

	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return lines
}

func scaleLines(lines []string, scale int) []string {
	if scale <= 1 {
		return lines
	}

	scaled := make([]string, 0, len(lines)*scale)
	for _, line := range lines {
		scaledLine := scaleLine(line, scale)
		for i := 0; i < scale; i++ {
			scaled = append(scaled, scaledLine)
		}
	}
	return scaled
}

func scaleLine(line string, scale int) string {
	if scale <= 1 {
		return line
	}

	var b strings.Builder
	for _, r := range line {
		for i := 0; i < scale; i++ {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func maxLineWidth(lines []string) int {
	max := 0
	for _, line := range lines {
		if len(line) > max {
			max = len(line)
		}
	}
	return max
}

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

	// Start with the smaller of the two maximums
	scale := maxScaleWidth
	if maxScaleHeight < maxScaleWidth {
		scale = maxScaleHeight
	}

	// Calculate target dimensions (80% of height, 90% of width)
	targetHeight := int(math.Ceil(float64(height) * 0.8))
	targetWidth := int(math.Floor(float64(width) * 0.9))

	// Calculate ideal scale based on height
	idealScaleHeight := int(math.Ceil(float64(targetHeight) / float64(baseHeight)))
	if idealScaleHeight < 1 {
		idealScaleHeight = 1
	}

	// Calculate ideal scale based on width
	idealScaleWidth := int(math.Floor(float64(targetWidth) / float64(baseWidth)))
	if idealScaleWidth < 1 {
		idealScaleWidth = 1
	}

	// Use the smaller of the two ideal scales, but don't exceed maximums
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

func moveCursor(row, col int) string {
	return fmt.Sprintf("\033[%d;%dH", row, col)
}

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
