package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/MaximusTrue/PitBoardz"
)

var (
	logFile  *os.File
	logMutex sync.Mutex
)

func writeLog(format string, args ...any) {
	message := fmt.Sprintf(format, args...)

	logMutex.Lock()
	defer logMutex.Unlock()

	if logFile == nil {
		return
	}

	_, _ = fmt.Fprintln(logFile, message)
	captureDebugConsoleMessage(message)
}

func initializeLogging(savePath string) error {
	if savePath != "" {
		_ = os.MkdirAll(savePath, 0o755)
	}
	logPath := filepath.Join(savePath, "PitBoardz.log")
	if file, err := os.Create(logPath); err == nil {
		logMutex.Lock()
		logFile = file
		clearDebugConsoleMessages()
		logMutex.Unlock()
		writeLog("Startup: version=%s savePath=%s", pitboardz.Version, savePath)
		return nil
	} else {
		return err
	}
}

func cleanupResources() {
	writeLog("Shutdown")
	logMutex.Lock()
	defer logMutex.Unlock()

	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}
