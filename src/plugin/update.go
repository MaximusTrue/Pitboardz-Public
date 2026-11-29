package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MaximusTrue/PitBoardz/internal/updateflow"
)

const updateStateFileName = "pitboardz_update.json"
const githubReleasesURL = "https://api.github.com/repos/MaximusTrue/Pitboardz-Public/releases?per_page=10"
const installerAssetName = "pitboardz.exe"

type UpdateState struct {
	CurrentVersion string `json:"currentVersion"`
}

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// UpdateRelease identifies the installer for a newer published version.
type UpdateRelease struct {
	Version      string
	InstallerURL string
}

func WriteUpdateState(savePath, version string, logger Logger) {
	if savePath == "" {
		return
	}

	state := UpdateState{
		CurrentVersion: version,
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		logger("initUpdateState: Failed to encode update state: %v", err)
		return
	}
	data = append(data, '\n')

	updateStatePath := filepath.Join(savePath, updateStateFileName)
	if err := os.WriteFile(updateStatePath, data, 0644); err != nil {
		logger("initUpdateState: Failed to write update state: %v", err)
		return
	}

	logger("initUpdateState: Wrote update state to %s", updateStatePath)
}

func LogLatestVersionComparison(version string, logger Logger) *UpdateRelease {
	client := &http.Client{Timeout: 5 * time.Second}
	request, err := http.NewRequest(http.MethodGet, githubReleasesURL, nil)
	if err != nil {
		logger("Version check: failed to create GitHub request: %v", err)
		return nil
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "PitBoardz/"+version)
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	response, err := client.Do(request)
	if err != nil {
		logger("Version check: failed to fetch GitHub releases: %v", err)
		return nil
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		logger("Version check: GitHub returned %s", response.Status)
		return nil
	}

	var releases []githubRelease
	if err := json.NewDecoder(response.Body).Decode(&releases); err != nil {
		logger("Version check: failed to decode GitHub releases: %v", err)
		return nil
	}

	for _, release := range releases {
		if release.Draft {
			continue
		}

		installedVersion := normalizeVersion(version)
		latestVersion := normalizeVersion(release.TagName)
		versionsMatch := installedVersion == latestVersion
		logger(
			"Version check: Installed version: %s | Latest version: %s | Versions match: %t | Latest is prerelease: %t",
			version,
			latestVersion,
			versionsMatch,
			release.Prerelease,
		)
		if versionsMatch {
			return nil
		}

		for _, asset := range release.Assets {
			if strings.EqualFold(asset.Name, installerAssetName) && asset.BrowserDownloadURL != "" {
				return &UpdateRelease{
					Version:      latestVersion,
					InstallerURL: asset.BrowserDownloadURL,
				}
			}
		}
		logger("Version check: %s does not include %s", release.TagName, installerAssetName)
		return nil
	}

	logger("Version check: no published GitHub releases found")
	return nil
}

type UpdateOptions struct {
	PluginDir  string
	StatusPath string
	OverlayPID int
	Context    context.Context
}

// DownloadAndLaunchUpdate returns only when the installer has staged the release
// and is ready for MX Bikes to exit. Both update buttons use this same handoff.
func DownloadAndLaunchUpdate(installerURL string, options UpdateOptions) (resultErr error) {
	if err := validateInstallerURL(installerURL); err != nil {
		return err
	}
	if options.Context == nil {
		options.Context = context.Background()
	}
	if options.StatusPath == "" {
		directory, err := os.MkdirTemp("", "pitboardz-session-")
		if err != nil {
			return err
		}
		options.StatusPath = filepath.Join(directory, "status.json")
	}
	defer func() {
		if resultErr != nil {
			updateflow.Write(options.StatusPath, updateflow.Status{Phase: "error", Message: resultErr.Error()})
		}
	}()
	report := func(status updateflow.Status) error { return updateflow.Write(options.StatusPath, status) }
	if err := report(updateflow.Status{Phase: "downloading", Message: "Downloading update"}); err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 30 * time.Minute,
		CheckRedirect: func(request *http.Request, previous []*http.Request) error {
			if len(previous) >= 10 {
				return fmt.Errorf("too many update redirects")
			}
			if !isTrustedDownloadHost(request.URL) {
				return fmt.Errorf("untrusted update redirect host %q", request.URL.Hostname())
			}
			return nil
		},
	}
	request, err := http.NewRequestWithContext(options.Context, http.MethodGet, installerURL, nil)
	if err != nil {
		return fmt.Errorf("create installer request: %w", err)
	}
	request.Header.Set("Accept", "application/octet-stream")
	request.Header.Set("User-Agent", "PitBoardz-Updater")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("download installer: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download installer: GitHub returned %s", response.Status)
	}
	installerFile, err := os.CreateTemp("", "pitboardz-update-*.exe")
	if err != nil {
		return fmt.Errorf("create temporary installer: %w", err)
	}
	installerPath := installerFile.Name()
	handedOff := false
	defer func() {
		installerFile.Close()
		if !handedOff {
			os.Remove(installerPath)
		}
	}()
	progress := &downloadProgress{statusPath: options.StatusPath, total: response.ContentLength}
	if _, err := io.Copy(installerFile, io.TeeReader(response.Body, progress)); err != nil {
		return fmt.Errorf("save installer: %w", err)
	}
	if err := installerFile.Close(); err != nil {
		return fmt.Errorf("close installer: %w", err)
	}
	if err := report(updateflow.Status{Phase: "launching", Message: "Preparing installation"}); err != nil {
		return err
	}
	arguments := []string{"-wait-pid", strconv.Itoa(os.Getpid()), "-relaunch", "-status-file", options.StatusPath}
	if options.PluginDir != "" {
		arguments = append(arguments, "-dir", options.PluginDir)
	}
	if options.OverlayPID > 0 {
		arguments = append(arguments, "-overlay-pid", strconv.Itoa(options.OverlayPID))
	}
	command := exec.Command(installerPath, arguments...)
	if err := command.Start(); err != nil {
		return fmt.Errorf("launch installer: %w", err)
	}
	finished := make(chan error, 1)
	go func() { finished <- command.Wait() }()
	deadline := time.NewTimer(3 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-options.Context.Done():
			command.Process.Kill()
			return options.Context.Err()
		case <-deadline.C:
			command.Process.Kill()
			return fmt.Errorf("installer did not become ready; MX Bikes has been left running")
		case err := <-finished:
			status, _ := updateflow.Read(options.StatusPath)
			return fmt.Errorf("installer stopped before installation: %s (%v)", status.Message, err)
		case <-ticker.C:
			status, err := updateflow.Read(options.StatusPath)
			if err != nil {
				continue
			}
			if status.InstallerPID != command.Process.Pid {
				continue
			}
			if status.Phase == "error" {
				return fmt.Errorf("installer: %s", status.Message)
			}
			if status.Phase == "waiting" {
				handedOff = true
				return nil
			}
		}
	}
}

type downloadProgress struct {
	statusPath string
	total      int64
	written    int64
	lastReport time.Time
}

func (progress *downloadProgress) Write(data []byte) (int, error) {
	progress.written += int64(len(data))
	if time.Since(progress.lastReport) >= 250*time.Millisecond {
		progress.lastReport = time.Now()
		// Progress is advisory; losing a UI refresh must not corrupt a download.
		updateflow.Write(progress.statusPath, updateflow.Status{Phase: "downloading", Message: "Downloading update", Bytes: progress.written, Total: progress.total})
	}
	return len(data), nil
}

func validateInstallerURL(installerURL string) error {
	parsedURL, err := url.Parse(installerURL)
	if err != nil {
		return fmt.Errorf("parse installer URL: %w", err)
	}
	if parsedURL.Scheme != "https" || !isTrustedDownloadHost(parsedURL) {
		return fmt.Errorf("untrusted installer URL %q", installerURL)
	}
	if !strings.EqualFold(filepath.Base(parsedURL.Path), installerAssetName) {
		return fmt.Errorf("unexpected installer asset %q", filepath.Base(parsedURL.Path))
	}
	return nil
}

func isTrustedDownloadHost(downloadURL *url.URL) bool {
	hostname := strings.ToLower(downloadURL.Hostname())
	return downloadURL.Scheme == "https" &&
		(hostname == "github.com" || strings.HasSuffix(hostname, ".githubusercontent.com"))
}

func normalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	version = strings.TrimPrefix(version, "v")
	version = strings.TrimPrefix(version, "V")
	return version
}
