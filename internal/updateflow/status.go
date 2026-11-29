// Package updateflow shares the installer handoff between the plugin and overlay.
package updateflow

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Status struct {
	Phase        string `json:"phase"`
	Message      string `json:"message"`
	Bytes        int64  `json:"bytes,omitempty"`
	Total        int64  `json:"total,omitempty"`
	InstallerPID int    `json:"installerPID,omitempty"`
}

// Write replaces a whole snapshot so readers never see partially written JSON.
func Write(path string, status Status) error {
	data, err := json.Marshal(status)
	if err != nil {
		return err
	}
	return WriteFile(path, data)
}

func WriteFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".pitboardz-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return replaceFile(file.Name(), path)
}

func Read(path string) (Status, error) {
	var status Status
	data, err := os.ReadFile(path)
	if err != nil {
		return status, err
	}
	err = json.Unmarshal(data, &status)
	return status, err
}
