package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MaximusTrue/PitBoardz"
	"github.com/MaximusTrue/PitBoardz/internal/updateflow"
)

//go:embed payload
var payload embed.FS

var payloadFiles = []struct {
	name     string
	gameRoot bool
}{
	{"pitboardz.dlo", false},
	{"pitboardz_data/pointer.tga", false},
	{"pitboardz_data/pointer_shadow.tga", false},
	{"pitboardz_data/FontFix_CqMono.fnt", false},
	{"soft_oal.dll", true},
	{"OpenAL-Soft-COPYING.txt", true},
}

func main() {
	if err := run(); err != nil {
		exitf("%v", err)
	}
}

func run() (resultErr error) {
	dirFlag := flag.String("dir", "", "MX Bikes install folder or plugins folder")
	dryRun := flag.Bool("dry-run", false, "print the target and files without writing them")
	waitPID := flag.Int("wait-pid", 0, "wait for this game process to exit before installing")
	relaunch := flag.Bool("relaunch", false, "launch MX Bikes through Steam after a successful install")
	statusPath := flag.String("status-file", "", "private update progress file supplied by the plugin")
	overlayPID := flag.Int("overlay-pid", 0, "old overlay process to wait for before relaunch")
	flag.Parse()
	report := func(phase, message string) error {
		fmt.Println(message)
		if *statusPath == "" || *dryRun {
			return nil
		}
		return updateflow.Write(*statusPath, updateflow.Status{Phase: phase, Message: message, InstallerPID: os.Getpid()})
	}
	defer func() {
		if resultErr != nil {
			report("error", resultErr.Error())
		}
	}()
	installDir, err := resolveInstallDir(*dirFlag)
	if err != nil {
		return err
	}
	fmt.Printf("PitBoardz %s\nTarget plugin folder: %s\n", pitboardz.Version, installDir)
	if *dryRun {
		for _, file := range payloadFiles {
			destination := installDir
			if file.gameRoot {
				destination = filepath.Dir(installDir)
			}
			fmt.Printf("would write %s\n", filepath.Join(destination, filepath.FromSlash(file.name)))
		}
		fmt.Printf("would extract bundled Windows overlay into %s and select it in current.json\n", filepath.Join(installDir, "pitboardz_data", "overlay", "release-<unique>"))
		return nil
	}
	if err := os.MkdirAll(installDir, 0755); err != nil {
		return err
	}
	releaseLock, err := acquireInstallLock(installDir)
	if err != nil {
		return err
	}
	defer releaseLock()
	if *overlayPID == 0 {
		running, err := processesUnder(filepath.Join(installDir, "pitboardz_data", "overlay"))
		if err != nil {
			return err
		}
		if running {
			return fmt.Errorf("close the PitBoardz overlay before running the installer manually")
		}
	}
	// Capture the original process handles before staging, not just their PIDs.
	waitOverlay, closeOverlayHandle, err := captureProcessWait(*overlayPID)
	if err != nil {
		return err
	}
	defer closeOverlayHandle()
	waitGame, closeGameHandle, err := captureProcessWait(*waitPID)
	if err != nil {
		return err
	}
	defer closeGameHandle()
	if err := report("preparing", "Preparing the new plugin and overlay"); err != nil {
		return err
	}
	transaction, err := prepareInstall(installDir)
	if err != nil {
		return err
	}
	defer transaction.close()
	if *waitPID > 0 {
		if err := report("waiting", "Closing MX Bikes to install the update"); err != nil {
			return err
		}
		if err := waitGame(60 * time.Second); err != nil {
			return fmt.Errorf("MX Bikes did not close: %w", err)
		}
	}
	if err := ensureGameStopped(filepath.Dir(installDir)); err != nil {
		return err
	}
	if err := report("installing", "Installing the new plugin and overlay"); err != nil {
		return err
	}
	if err := transaction.commit(); err != nil {
		return err
	}
	if *relaunch {
		if err := report("restarting", "Update installed. Restarting MX Bikes"); err != nil {
			return err
		}
		if err := waitOverlay(30 * time.Second); err != nil {
			return fmt.Errorf("update installed, but the old overlay did not exit: %w", err)
		}
		cleanupOverlayReleases(installDir, transaction.overlayDirectory)
		if err := launchMXBikes(); err != nil {
			return fmt.Errorf("update installed, but could not relaunch MX Bikes: %w", err)
		}
	} else {
		cleanupOverlayReleases(installDir, transaction.overlayDirectory)
	}
	return report("complete", "Installation complete")
}

func resolveInstallDir(dirFlag string) (string, error) {
	if strings.TrimSpace(dirFlag) != "" {
		return normalizeInstallDir(dirFlag)
	}

	dirs := findMXBikesPluginDirs()
	switch len(dirs) {
	case 0:
		return "", fmt.Errorf("could not auto-detect MX Bikes. Run again with -dir pointing to the MX Bikes folder or plugins folder")
	case 1:
		return dirs[0], nil
	default:
		return "", fmt.Errorf("found multiple MX Bikes plugin folders. Run again with -dir and one of these paths:\n%s", strings.Join(dirs, "\n"))
	}
}

func normalizeInstallDir(path string) (string, error) {
	clean, err := filepath.Abs(filepath.Clean(os.ExpandEnv(path)))
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Base(clean), "plugins") {
		if !dirExists(clean) && !dirExists(filepath.Dir(clean)) {
			return "", fmt.Errorf("plugins folder parent does not exist: %s", filepath.Dir(clean))
		}
		return clean, nil
	}
	if !dirExists(clean) {
		return "", fmt.Errorf("MX Bikes folder does not exist: %s", clean)
	}
	return filepath.Join(clean, "plugins"), nil
}

func findMXBikesPluginDirs() []string {
	var dirs []string
	seen := map[string]bool{}

	for _, libraryDir := range findSteamLibraryDirs() {
		gameDir := filepath.Join(libraryDir, "steamapps", "common", "MX Bikes")
		if !dirExists(gameDir) {
			continue
		}
		pluginDir := filepath.Join(gameDir, "plugins")
		key := strings.ToLower(filepath.Clean(pluginDir))
		if seen[key] {
			continue
		}
		seen[key] = true
		dirs = append(dirs, pluginDir)
	}

	return dirs
}

func findSteamLibraryDirs() []string {
	seen := map[string]bool{}
	var dirs []string

	add := func(path string) {
		path = filepath.Clean(os.ExpandEnv(strings.TrimSpace(path)))
		if path == "." || path == "" {
			return
		}
		key := strings.ToLower(path)
		if seen[key] || !dirExists(filepath.Join(path, "steamapps")) {
			return
		}
		seen[key] = true
		dirs = append(dirs, path)
	}

	for _, root := range candidateSteamRoots() {
		if !dirExists(filepath.Join(root, "steamapps")) {
			continue
		}
		add(root)
		for _, path := range readSteamLibraryFolders(filepath.Join(root, "steamapps", "libraryfolders.vdf")) {
			add(path)
		}
	}

	return dirs
}

func candidateSteamRoots() []string {
	systemDrive := os.Getenv("SystemDrive")
	if systemDrive == "" {
		systemDrive = `C:`
	}

	return uniqueStrings([]string{
		os.Getenv("STEAM_PATH"),
		os.Getenv("STEAMDIR"),
		readRegistryValue(`HKCU\Software\Valve\Steam`, "SteamPath"),
		readRegistryValue(`HKLM\SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"),
		readRegistryValue(`HKLM\SOFTWARE\Valve\Steam`, "InstallPath"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam"),
		filepath.Join(os.Getenv("ProgramFiles"), "Steam"),
		filepath.Join(systemDrive+`\`, "Program Files (x86)", "Steam"),
		filepath.Join(systemDrive+`\`, "Program Files", "Steam"),
	})
}

func readSteamLibraryFolders(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseSteamLibraryFolders(string(data))
}

func readRegistryValue(key, value string) string {
	output, err := exec.Command("reg", "query", key, "/v", value).Output()
	if err != nil {
		return ""
	}

	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.EqualFold(fields[0], value) {
			continue
		}
		return strings.Join(fields[2:], " ")
	}
	return ""
}

func parseSteamLibraryFolders(data string) []string {
	var paths []string
	for _, match := range vdfPairRE.FindAllStringSubmatch(data, -1) {
		key := match[1]
		value := unescapeVDFString(match[2])
		if key == "path" || numericRE.MatchString(key) {
			paths = append(paths, value)
		}
	}
	return uniqueStrings(paths)
}

func exitf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	var unique []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, value)
	}
	return unique
}

func unescapeVDFString(value string) string {
	value = strings.ReplaceAll(value, `\\`, `\`)
	value = strings.ReplaceAll(value, `\"`, `"`)
	return value
}

var (
	vdfPairRE = regexp.MustCompile(`"([^"]+)"\s+"([^"]+)"`)
	numericRE = regexp.MustCompile(`^\d+$`)
)
