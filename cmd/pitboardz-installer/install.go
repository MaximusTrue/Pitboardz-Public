package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MaximusTrue/PitBoardz"
	"github.com/MaximusTrue/PitBoardz/internal/updateflow"
)

type installedFile struct {
	destination string
	staged      string
	backup      string
	existed     bool
	applied     bool
}

type installTransaction struct {
	stage            string
	overlayDirectory string
	files            []installedFile
	committed        bool
	preserveRecovery bool
}

func prepareInstall(installDir string) (_ *installTransaction, resultErr error) {
	stage, err := os.MkdirTemp(installDir, ".pitboardz-install-")
	if err != nil {
		return nil, err
	}
	transaction := &installTransaction{stage: stage}
	defer func() {
		if resultErr != nil {
			transaction.close()
		}
	}()
	overlayRoot := filepath.Join(installDir, "pitboardz_data", "overlay")
	if err := os.MkdirAll(overlayRoot, 0755); err != nil {
		return nil, err
	}
	transaction.overlayDirectory, err = os.MkdirTemp(overlayRoot, "release-")
	if err != nil {
		return nil, err
	}
	archiveFile, err := payload.Open("payload/overlay.zip")
	if err != nil {
		return nil, fmt.Errorf("missing bundled overlay: %w", err)
	}
	defer archiveFile.Close()
	info, err := archiveFile.Stat()
	if err != nil {
		return nil, err
	}
	reader, ok := archiveFile.(io.ReaderAt)
	if !ok {
		return nil, fmt.Errorf("overlay archive is not seekable")
	}
	archive, err := zip.NewReader(reader, info.Size())
	if err != nil {
		return nil, err
	}
	if err := extractOverlay(archive, transaction.overlayDirectory); err != nil {
		return nil, err
	}
	for _, required := range []string{"Pitboardz.exe", "resources/app.asar"} {
		info, err := os.Stat(filepath.Join(transaction.overlayDirectory, filepath.FromSlash(required)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("overlay package is missing %s", required)
		}
	}
	for fileIndex, file := range payloadFiles {
		destination := installDir
		if file.gameRoot {
			destination = filepath.Dir(installDir)
		}
		data, err := fs.ReadFile(payload, "payload/"+file.name)
		if err != nil {
			return nil, err
		}
		staged := filepath.Join(stage, fmt.Sprintf("file-%d", fileIndex))
		if err := os.WriteFile(staged, data, 0644); err != nil {
			return nil, err
		}
		transaction.files = append(transaction.files, installedFile{destination: filepath.Join(destination, filepath.FromSlash(file.name)), staged: staged})
	}
	manifest, err := json.Marshal(map[string]string{"directory": filepath.Base(transaction.overlayDirectory), "version": pitboardz.Version})
	if err != nil {
		return nil, err
	}
	manifestStage := filepath.Join(stage, "current.json")
	if err := os.WriteFile(manifestStage, manifest, 0644); err != nil {
		return nil, err
	}
	// The selection changes last, after every plugin file is installed.
	transaction.files = append(transaction.files, installedFile{destination: filepath.Join(overlayRoot, "current.json"), staged: manifestStage})
	return transaction, nil
}

func extractOverlay(archive *zip.Reader, destination string) error {
	for _, entry := range archive.File {
		name := entry.Name
		if strings.ContainsAny(name, `\:`) || !fs.ValidPath(strings.TrimSuffix(name, "/")) || entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe overlay archive entry %q", name)
		}
		target := filepath.Join(destination, filepath.FromSlash(name))
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unsupported overlay archive entry %q", name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := extractFile(entry, target); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(entry *zip.File, target string) error {
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, source)
	closeErr := output.Close()
	return errors.Join(copyErr, closeErr)
}

func (transaction *installTransaction) commit() (resultErr error) {
	defer func() {
		if resultErr != nil {
			if rollbackErr := transaction.rollback(); rollbackErr != nil {
				transaction.preserveRecovery = true
				resultErr = errors.Join(resultErr, fmt.Errorf("restore failed; recovery files remain at %s: %w", transaction.stage, rollbackErr))
			}
		}
	}()
	for fileIndex := range transaction.files {
		file := &transaction.files[fileIndex]
		if err := os.MkdirAll(filepath.Dir(file.destination), 0755); err != nil {
			return err
		}
		data, err := os.ReadFile(file.destination)
		if err == nil {
			file.backup = filepath.Join(transaction.stage, fmt.Sprintf("backup-%d", fileIndex))
			if err := os.WriteFile(file.backup, data, 0644); err != nil {
				return err
			}
			file.existed = true
		} else if !os.IsNotExist(err) {
			return err
		}
		data, err = os.ReadFile(file.staged)
		if err != nil {
			return err
		}
		if err := updateflow.WriteFile(file.destination, data); err != nil {
			return fmt.Errorf("replace %s: %w", file.destination, err)
		}
		file.applied = true
	}
	transaction.committed = true
	return nil
}

func (transaction *installTransaction) rollback() error {
	var failures []error
	for fileIndex := len(transaction.files) - 1; fileIndex >= 0; fileIndex-- {
		file := transaction.files[fileIndex]
		if !file.applied {
			continue
		}
		if !file.existed {
			if err := os.Remove(file.destination); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		data, err := os.ReadFile(file.backup)
		if err == nil {
			err = updateflow.WriteFile(file.destination, data)
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (transaction *installTransaction) close() {
	if transaction.preserveRecovery {
		return
	}
	os.RemoveAll(transaction.stage)
	if !transaction.committed {
		os.RemoveAll(transaction.overlayDirectory)
	}
}

func cleanupOverlayReleases(installDir, currentDirectory string) {
	root := filepath.Join(installDir, "pitboardz_data", "overlay")
	// Never remove resources from an overlay that is still showing progress.
	if running, err := processesUnder(root); err != nil || running {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "release-") && entry.Name() != filepath.Base(currentDirectory) {
			os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}
