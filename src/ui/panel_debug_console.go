//go:build !production

package ui

import (
	"fmt"
	"unicode/utf8"

	"gopkg.in/ini.v1"
)

const developmentDefaultIniContent = `
[Suspension]
topLeftX = 0.75 # default: 0.75
topLeftY = 0.09 # default: 0.09
size = 1.0 # size multiplier for entire suspension panel (1.0 = default size)
enabled = true # show/hide suspension panel

[Debug Panel]
topLeftX = 0.30 # default: 0.30
topLeftY = 0.01 # default: 0.01
size = 1.0 # size multiplier for entire debug panel (1.0 = default size)
enabled = false # show/hide debug panel (shows all plugin state variables with sources)

[Debug Console]
topLeftX = 0.02 # default: 0.02
topLeftY = 0.02 # default: 0.02
size = 1.0 # size multiplier for debug console text (1.0 = default size)
enabled = false # show/hide the transparent on-screen log console
`

const (
	debugConsoleMaxVisibleLines = 24
	debugConsoleMaxLineLength   = 96
)

var (
	debugConsoleX    float32 = 0.02
	debugConsoleY    float32 = 0.02
	debugConsoleSize float32 = 1.0
	showDebugConsole         = false
	showSuspension           = true
	showDebugPanel           = false
)

func appendDevelopmentUIElements(elements []UIElement) []UIElement {
	return append(elements,
		UIElement{ID: "suspension", Name: "Suspension", Enabled: &showSuspension},
		UIElement{ID: "debug_panel", Name: "Debug Panel", Enabled: &showDebugPanel},
		UIElement{ID: "debug_console", Name: "Debug Console", Enabled: &showDebugConsole},
	)
}

func drawDevelopmentFeatures() {
	if showSuspension {
		drawSuspensionPanel()
	}
	if showDebugPanel {
		drawDebugPanel()
	}
	if showDebugConsole {
		drawDebugConsole()
	}
}

func getDevelopmentElementBounds(id string) (x0, y0, x1, y1 float32, ok bool) {
	switch id {
	case "suspension":
		if !showSuspension {
			return 0, 0, 0, 0, false
		}
		width := suspensionBaseWidth * suspensionSize
		height := suspensionBaseHeight * suspensionSize
		return suspensionX, suspensionY, suspensionX + width, suspensionY + height, true
	case "debug_panel":
		if !showDebugPanel {
			return 0, 0, 0, 0, false
		}
		textSize := float32(0.014) * debugPanelSize
		rowSpacing := float32(0.016) * debugPanelSize
		sectionSpacing := float32(0.006) * debugPanelSize
		// 8 section headers + 27 value lines + 8 section gaps
		numRows := 35
		width := textWidthMono("EventType:2 [EvInit]  BikeSession:5 [RunInit]___", textSize)
		height := float32(numRows)*rowSpacing + 8*sectionSpacing
		return debugPanelX, debugPanelY, debugPanelX + width, debugPanelY + height, true
	case "debug_console":
		if !showDebugConsole {
			return 0, 0, 0, 0, false
		}
	default:
		return 0, 0, 0, 0, false
	}

	textSize := float32(0.012) * debugConsoleSize
	rowSpacing := float32(0.014) * debugConsoleSize
	lines := getVisibleDebugConsoleLines()
	longestLine := "--- DEBUG CONSOLE ---"
	for _, line := range lines {
		if len(line) > len(longestLine) {
			longestLine = line
		}
	}
	width := textWidthMono(longestLine, textSize)
	height := float32(len(lines)+1) * rowSpacing
	return debugConsoleX, debugConsoleY, debugConsoleX + width, debugConsoleY + height, true
}

func getDevelopmentElementOrigin(id string) (xPosition *float32, yPosition *float32) {
	switch id {
	case "suspension":
		return &suspensionX, &suspensionY
	case "debug_panel":
		return &debugPanelX, &debugPanelY
	case "debug_console":
		return &debugConsoleX, &debugConsoleY
	}
	return nil, nil
}

func ensureDevelopmentIniKeys(cfg *ini.File) bool {
	modified := false
	suspensionSection := cfg.Section("Suspension")
	if !suspensionSection.HasKey("topLeftX") {
		suspensionSection.Key("topLeftX").SetValue("0.75")
		modified = true
	}
	if !suspensionSection.HasKey("topLeftY") {
		suspensionSection.Key("topLeftY").SetValue("0.09")
		modified = true
	}
	if !suspensionSection.HasKey("size") {
		suspensionSection.Key("size").SetValue("1.0")
		modified = true
	}
	if !suspensionSection.HasKey("enabled") {
		suspensionSection.Key("enabled").SetValue("true")
		modified = true
	}

	debugPanelSection := cfg.Section("Debug Panel")
	if !debugPanelSection.HasKey("topLeftX") {
		debugPanelSection.Key("topLeftX").SetValue("0.30")
		modified = true
	}
	if !debugPanelSection.HasKey("topLeftY") {
		debugPanelSection.Key("topLeftY").SetValue("0.01")
		modified = true
	}
	if !debugPanelSection.HasKey("size") {
		debugPanelSection.Key("size").SetValue("1.0")
		modified = true
	}
	if !debugPanelSection.HasKey("enabled") {
		debugPanelSection.Key("enabled").SetValue("false")
		modified = true
	}

	debugConsoleSection := cfg.Section("Debug Console")
	if !debugConsoleSection.HasKey("topLeftX") {
		debugConsoleSection.Key("topLeftX").SetValue("0.02")
		modified = true
	}
	if !debugConsoleSection.HasKey("topLeftY") {
		debugConsoleSection.Key("topLeftY").SetValue("0.02")
		modified = true
	}
	if !debugConsoleSection.HasKey("size") {
		debugConsoleSection.Key("size").SetValue("1.0")
		modified = true
	}
	if !debugConsoleSection.HasKey("enabled") {
		debugConsoleSection.Key("enabled").SetValue("false")
		modified = true
	}
	return modified
}

func loadDevelopmentLayout(cfg *ini.File) {
	suspensionX = float32(cfg.Section("Suspension").Key("topLeftX").MustFloat64(float64(suspensionX)))
	suspensionY = float32(cfg.Section("Suspension").Key("topLeftY").MustFloat64(float64(suspensionY)))
	suspensionSize = float32(cfg.Section("Suspension").Key("size").MustFloat64(1.0))
	suspensionTextSize = suspensionBaseTextSize * suspensionSize
	suspensionRowSpacing = suspensionBaseRowSpacing * suspensionSize
	showSuspension = cfg.Section("Suspension").Key("enabled").MustBool(true)

	debugPanelX = float32(cfg.Section("Debug Panel").Key("topLeftX").MustFloat64(float64(debugPanelX)))
	debugPanelY = float32(cfg.Section("Debug Panel").Key("topLeftY").MustFloat64(float64(debugPanelY)))
	debugPanelSize = float32(cfg.Section("Debug Panel").Key("size").MustFloat64(1.0))
	showDebugPanel = cfg.Section("Debug Panel").Key("enabled").MustBool(false)

	debugConsoleX = float32(cfg.Section("Debug Console").Key("topLeftX").MustFloat64(float64(debugConsoleX)))
	debugConsoleY = float32(cfg.Section("Debug Console").Key("topLeftY").MustFloat64(float64(debugConsoleY)))
	debugConsoleSize = float32(cfg.Section("Debug Console").Key("size").MustFloat64(1.0))
	showDebugConsole = cfg.Section("Debug Console").Key("enabled").MustBool(false)
}

func saveDevelopmentLayout(cfg *ini.File) {
	cfg.Section("Suspension").Key("topLeftX").SetValue(fmt.Sprintf("%.3f", suspensionX))
	cfg.Section("Suspension").Key("topLeftY").SetValue(fmt.Sprintf("%.3f", suspensionY))
	cfg.Section("Suspension").Key("size").SetValue(fmt.Sprintf("%.2f", suspensionSize))
	cfg.Section("Suspension").Key("enabled").SetValue(fmt.Sprintf("%t", showSuspension))

	cfg.Section("Debug Panel").Key("topLeftX").SetValue(fmt.Sprintf("%.3f", debugPanelX))
	cfg.Section("Debug Panel").Key("topLeftY").SetValue(fmt.Sprintf("%.3f", debugPanelY))
	cfg.Section("Debug Panel").Key("size").SetValue(fmt.Sprintf("%.2f", debugPanelSize))
	cfg.Section("Debug Panel").Key("enabled").SetValue(fmt.Sprintf("%t", showDebugPanel))

	cfg.Section("Debug Console").Key("topLeftX").SetValue(fmt.Sprintf("%.3f", debugConsoleX))
	cfg.Section("Debug Console").Key("topLeftY").SetValue(fmt.Sprintf("%.3f", debugConsoleY))
	cfg.Section("Debug Console").Key("size").SetValue(fmt.Sprintf("%.2f", debugConsoleSize))
	cfg.Section("Debug Console").Key("enabled").SetValue(fmt.Sprintf("%t", showDebugConsole))
}

func wrapDebugConsoleMessage(message string) []string {
	if message == "" {
		return []string{""}
	}

	lines := make([]string, 0, (len(message)/debugConsoleMaxLineLength)+1)
	for len(message) > debugConsoleMaxLineLength {
		splitIndex := debugConsoleMaxLineLength
		for splitIndex > 0 && !utf8.RuneStart(message[splitIndex]) {
			splitIndex--
		}
		lines = append(lines, message[:splitIndex])
		message = message[splitIndex:]
	}
	return append(lines, message)
}

func getVisibleDebugConsoleLines() []string {
	messages := getDebugConsoleMessages(debugConsoleMaxVisibleLines)
	lines := make([]string, 0, len(messages))
	for _, message := range messages {
		lines = append(lines, wrapDebugConsoleMessage(message)...)
	}
	if len(lines) > debugConsoleMaxVisibleLines {
		lines = lines[len(lines)-debugConsoleMaxVisibleLines:]
	}
	return lines
}

func drawDebugConsole() {
	textSize := float32(0.012) * debugConsoleSize
	rowSpacing := float32(0.014) * debugConsoleSize
	textColor := color(255, 255, 255, 255)
	lines := getVisibleDebugConsoleLines()

	addText("--- DEBUG CONSOLE ---", debugConsoleX, debugConsoleY, textSize, 0, textColor)
	for lineIndex, line := range lines {
		lineY := debugConsoleY + float32(lineIndex+1)*rowSpacing
		addText(line, debugConsoleX, lineY, textSize, 0, textColor)
	}
}
