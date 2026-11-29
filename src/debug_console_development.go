//go:build !production

package main

const maxDebugConsoleMessages = 200

var debugConsoleMessages []string

func captureDebugConsoleMessage(message string) {
	debugConsoleMessages = append(debugConsoleMessages, message)
	if len(debugConsoleMessages) > maxDebugConsoleMessages {
		copy(debugConsoleMessages, debugConsoleMessages[len(debugConsoleMessages)-maxDebugConsoleMessages:])
		debugConsoleMessages = debugConsoleMessages[:maxDebugConsoleMessages]
	}
}

func clearDebugConsoleMessages() {
	debugConsoleMessages = nil
}

func getDebugConsoleMessages(maxMessages int) []string {
	logMutex.Lock()
	defer logMutex.Unlock()

	startIndex := 0
	if len(debugConsoleMessages) > maxMessages {
		startIndex = len(debugConsoleMessages) - maxMessages
	}
	messages := make([]string, len(debugConsoleMessages)-startIndex)
	copy(messages, debugConsoleMessages[startIndex:])
	return messages
}
