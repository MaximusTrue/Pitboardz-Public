package plugin

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// The bridge is implemented at the SDK CGO boundary. No Go-managed memory is
// retained by native code; Frame and Regions copy before returning.
type OverlayBridge struct {
	Start     func() bool
	Stop      func()
	Frame     func([]byte, int, int)
	Visible   func(bool)
	Regions   func([]OverlayRegion)
	Input     func() []OverlayInput
	Presented func() uint64
}

var NativeOverlay OverlayBridge

type OverlayRegion struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type OverlayInput struct {
	Kind int `json:"kind"`
	X    int `json:"x"`
	Y    int `json:"y"`
}

type overlayCommand struct {
	Type    string          `json:"type"`
	Width   int             `json:"width"`
	Height  int             `json:"height"`
	Visible bool            `json:"visible"`
	Regions []OverlayRegion `json:"regions"`
}

// Read a bounded JSON header, then an exact BGRA payload. Binary pixels never
// pass through a line scanner or JSON/base64; partial pipe reads are supported.
func readOverlayCommand(reader *bufio.Reader, bridge OverlayBridge) (string, error) {
	header, err := reader.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	command := string(header[:len(header)-1])
	if command == "ready" || command == "update" {
		return command, nil
	}
	var message overlayCommand
	if err := json.Unmarshal(header, &message); err != nil {
		return "", err
	}
	switch message.Type {
	case "frame":
		if message.Width < 1 || message.Height < 1 || message.Width > 1024 || message.Height > 1024 {
			return "", fmt.Errorf("invalid overlay frame dimensions")
		}
		pixels := make([]byte, message.Width*message.Height*4)
		if _, err := io.ReadFull(reader, pixels); err != nil {
			return "", err
		}
		if bridge.Frame != nil {
			bridge.Frame(pixels, message.Width, message.Height)
		}
	case "visible":
		if bridge.Visible != nil {
			bridge.Visible(message.Visible)
		}
	case "regions":
		if len(message.Regions) > 16 {
			return "", fmt.Errorf("too many overlay input regions")
		}
		for _, region := range message.Regions {
			if region.X < 0 || region.Y < 0 || region.Width < 0 || region.Height < 0 || region.X+region.Width > 1024 || region.Y+region.Height > 1024 {
				return "", fmt.Errorf("invalid overlay input region")
			}
		}
		if bridge.Regions != nil {
			bridge.Regions(message.Regions)
		}
	default:
		return "", fmt.Errorf("unknown overlay command")
	}
	return message.Type, nil
}
