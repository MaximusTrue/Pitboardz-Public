// Creates the compressed overlay payload embedded by the Go installer.
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	source := flag.String("source", "apps/pitboardz-overlay/out/Pitboardz-win32-x64", "packaged Windows overlay directory")
	output := flag.String("output", "cmd/pitboardz-installer/payload/overlay.zip", "installer payload archive")
	flag.Parse()
	if err := archiveOverlay(*source, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func archiveOverlay(source, output string) error {
	for _, required := range []string{"Pitboardz.exe", "resources/app.asar"} {
		info, err := os.Stat(filepath.Join(source, filepath.FromSlash(required)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing packaged overlay file %s", required)
		}
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(output), "overlay-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	archive := zip.NewWriter(temporary)
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported overlay file %s", path)
		}
		name, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(name)
		header.Method = zip.Deflate
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(writer, file)
		return err
	})
	archiveErr := archive.Close()
	closeErr := temporary.Close()
	if err != nil {
		return err
	}
	if archiveErr != nil {
		return archiveErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temporary.Name(), output)
}
