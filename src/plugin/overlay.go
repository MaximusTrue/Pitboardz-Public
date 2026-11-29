package plugin

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/MaximusTrue/PitBoardz/internal/updateflow"
)

type overlaySession struct {
	mutex      sync.Mutex
	context    context.Context
	cancel     context.CancelFunc
	listener   net.Listener
	connection net.Conn
	process    *os.Process
	pluginDir  string
	statusPath string
	version    string
}

// Coordinates are physical screen pixels; Electron converts them to display DIPs.
type overlayGameWindow struct {
	X          int32 `json:"x"`
	Y          int32 `json:"y"`
	Width      int32 `json:"width"`
	Height     int32 `json:"height"`
	Foreground bool  `json:"foreground"`
}

// BikeInfo is a plugin-owned copy of the current bike's SDK metadata.
type BikeInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	NumberOfGears int    `json:"numberOfGears"`
	MaxRPM        int    `json:"maxRPM"`
}

// SetBikeInfo publishes an immutable snapshot for the overlay goroutine.
func (state *State) SetBikeInfo(info BikeInfo) {
	state.overlayBike.Store(&info)
}

// StartOverlay is called only by the SDK Startup callback. It never waits for Electron.
func (state *State) StartOverlay(pluginDir, version string) {
	if runtime.GOOS != "windows" || pluginDir == "" {
		return
	}
	state.overlayMutex.Lock()
	defer state.overlayMutex.Unlock()
	if state.overlay != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	session := &overlaySession{context: ctx, cancel: cancel, pluginDir: pluginDir, version: version}
	sessionDir, err := os.MkdirTemp("", "pitboardz-session-")
	if err != nil {
		cancel()
		state.log("Overlay: create session: %v", err)
		return
	}
	session.statusPath = filepath.Join(sessionDir, "status.json")
	if err := updateflow.Write(session.statusPath, updateflow.Status{Phase: "idle", Message: "Connected to MX Bikes"}); err != nil {
		cancel()
		os.RemoveAll(sessionDir)
		state.log("Overlay: create status: %v", err)
		return
	}
	state.overlay = session
	go func() {
		if err := session.run(state); err != nil {
			state.log("Overlay: %v", err)
		}
	}()
}

func (state *State) StopOverlay() {
	state.overlayMutex.Lock()
	session := state.overlay
	state.overlay = nil
	state.overlayMutex.Unlock()
	if session == nil {
		return
	}
	session.cancel()
	session.mutex.Lock()
	defer session.mutex.Unlock()
	if session.connection != nil {
		session.connection.Close()
	}
	if session.listener != nil {
		session.listener.Close()
	}
}

func (session *overlaySession) run(state *State) error {
	manifestBytes, err := os.ReadFile(filepath.Join(session.pluginDir, "pitboardz_data", "overlay", "current.json"))
	if err != nil {
		return fmt.Errorf("read installed overlay: %w", err)
	}
	var manifest struct {
		Directory string `json:"directory"`
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return err
	}
	if !strings.HasPrefix(manifest.Directory, "release-") || strings.ContainsAny(manifest.Directory, `/\:`) {
		return fmt.Errorf("invalid overlay directory")
	}
	executable := filepath.Join(session.pluginDir, "pitboardz_data", "overlay", manifest.Directory, "Pitboardz.exe")
	nativeRendering := NativeOverlay.Start != nil && NativeOverlay.Start()
	if nativeRendering {
		defer NativeOverlay.Stop()
	}
	state.log("Overlay: in-game OpenGL compositor enabled=%t", nativeRendering)
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(randomBytes)
	pipeName := `\\.\pipe\pitboardz-` + token[:24]
	listener, err := listenOverlayPipe(pipeName)
	if err != nil {
		return err
	}
	defer listener.Close()
	session.mutex.Lock()
	if session.context.Err() != nil {
		session.mutex.Unlock()
		return nil
	}
	session.listener = listener
	command := exec.Command(executable, "--plugin-pipe="+pipeName, "--plugin-token="+token)
	command.Dir = filepath.Dir(executable)
	if err := command.Start(); err != nil {
		session.mutex.Unlock()
		return fmt.Errorf("launch: %w", err)
	}
	session.process = command.Process
	state.log("Overlay: launched %s (PID %d)", executable, command.Process.Pid)
	session.mutex.Unlock()
	go func() {
		if err := command.Wait(); err != nil {
			state.log("Overlay: process exited: %v", err)
		}
		listener.Close()
		session.mutex.Lock()
		session.process = nil
		session.mutex.Unlock()
	}()
	// A failed launch/handshake must not leave a listener behind forever.
	timeout := time.AfterFunc(30*time.Second, func() { listener.Close() })
	connection, err := listener.Accept()
	timeout.Stop()
	if err != nil {
		return err
	}
	defer connection.Close()
	session.mutex.Lock()
	if session.context.Err() != nil {
		session.mutex.Unlock()
		return nil
	}
	session.connection = connection
	session.mutex.Unlock()
	connection.SetReadDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReaderSize(connection, 65536)
	authentication, err := reader.ReadSlice('\n')
	if err != nil || string(authentication) != token+"\n" {
		return fmt.Errorf("overlay authentication failed")
	}
	connection.SetReadDeadline(time.Time{})
	encoder := json.NewEncoder(connection)
	if err := encoder.Encode(map[string]any{"type": "hello", "version": session.version, "statusPath": session.statusPath, "gamePID": os.Getpid(), "nativeRendering": nativeRendering}); err != nil {
		return err
	}
	state.log("Overlay: authenticated connection")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			command, err := readOverlayCommand(reader, NativeOverlay)
			if err != nil {
				return
			}
			if command == "ready" {
				state.log("Overlay: window ready")
			}
			if command == "update" {
				state.StartUpdate()
			}
		}
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer func() { connection.Close(); <-done }()
	defer ticker.Stop()
	inputTicker := time.NewTicker(16 * time.Millisecond)
	defer inputTicker.Stop()
	loggedPresentation := false
	for {
		connection.SetWriteDeadline(time.Now().Add(2 * time.Second))
		release := state.updateRelease.Load()
		latestVersion := ""
		if release != nil {
			latestVersion = release.Version
		}
		if err := encoder.Encode(map[string]any{"type": "state", "latestVersion": latestVersion, "updating": state.UpdateInProgress(), "gameWindow": currentOverlayGameWindow()}); err != nil {
			return err
		}
	waitForState:
		for {
			select {
			case <-session.context.Done():
				return nil
			case <-done:
				return nil
			case <-ticker.C:
				break waitForState
			case <-inputTicker.C:
				if nativeRendering {
					if !loggedPresentation && NativeOverlay.Presented() > 0 {
						state.log("Overlay: Electron frame composited into MX Bikes OpenGL back buffer")
						loggedPresentation = true
					}
					if events := NativeOverlay.Input(); len(events) > 0 {
						connection.SetWriteDeadline(time.Now().Add(2 * time.Second))
						if err := encoder.Encode(map[string]any{"type": "input", "events": events}); err != nil {
							return err
						}
					}
				}
			}
		}
	}
}

func (state *State) installerOptions() UpdateOptions {
	state.overlayMutex.Lock()
	defer state.overlayMutex.Unlock()
	if state.overlay == nil {
		return UpdateOptions{}
	}
	session := state.overlay
	session.mutex.Lock()
	defer session.mutex.Unlock()
	options := UpdateOptions{PluginDir: session.pluginDir, StatusPath: session.statusPath, Context: session.context}
	if session.process != nil {
		options.OverlayPID = session.process.Pid
	}
	return options
}
