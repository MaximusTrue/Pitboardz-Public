//go:build production

package ui

import "gopkg.in/ini.v1"

const developmentDefaultIniContent = ""

func appendDevelopmentUIElements(elements []UIElement) []UIElement {
	return elements
}

func drawDevelopmentFeatures() {}

func getDevelopmentElementBounds(string) (x0, y0, x1, y1 float32, ok bool) {
	return 0, 0, 0, 0, false
}

func getDevelopmentElementOrigin(string) (xPosition *float32, yPosition *float32) {
	return nil, nil
}

func ensureDevelopmentIniKeys(*ini.File) bool {
	return false
}

func loadDevelopmentLayout(*ini.File) {}

func saveDevelopmentLayout(*ini.File) {}
