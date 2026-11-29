//go:build production

package main

func captureDebugConsoleMessage(string) {}

func clearDebugConsoleMessages() {}

func getDebugConsoleMessages(int) []string {
	return nil
}
