package main

import (
	"bufio"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var appVersion = "0.5.0-alpha"

const (
	expectedROMSize  = int64(33_554_432)
	expectedGameCode = "A2DE"
	expectedRevision = byte(0)
	expectedSHA1     = "a22713711b5cd58dfbafc9688dadea66c59888ce"
	expectedSHA256   = "9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354"
	gameLauncherName = "New Super Mario Bros DS Decomp.exe"
)

func main() {
	if len(os.Args) == 1 {
		runGUI()
		return
	}

	verifyOnly := flag.Bool("verify-only", false, "validate a ROM and exit without building")
	noLaunch := flag.Bool("no-launch", false, "build the game but do not start it afterwards")
	outputDir := flag.String("output", "", "game data output directory (default: <repository>/release/game_data)")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "NSMB DS Remastered %s\n\n", appVersion)
		fmt.Fprintln(out, "Unified launcher and builder")
		fmt.Fprintln(out, "\nUsage:")
		fmt.Fprintln(out, "  NSMB-DS-Remastered.exe                         # launch an existing local build")
		fmt.Fprintln(out, "  NSMB-DS-Remastered.exe <clean-USA-A2DE.nds>    # build, then launch")
		fmt.Fprintln(out, "  NSMB-DS-Remastered.exe -verify-only <rom.nds>  # verify a ROM")
		fmt.Fprintln(out, "\nFirst launch: provide your own clean USA A2DE revision 0 ROM. The program builds the local game data, then launches it.")
		fmt.Fprintln(out, "Later launches: run this same EXE without arguments to start the already-built game.")
		fmt.Fprintln(out, "\nOptions:")
		flag.PrintDefaults()
		fmt.Fprintln(out, "\nTip: drag and drop your .nds file onto this executable to build.")
	}
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 && !*verifyOnly {
		if gameExe, gameDir := findInstalledGame(mustExecutablePath()); gameExe != "" {
			fmt.Printf("NSMB DS Remastered %s\nLaunching existing game data...\n", appVersion)
			launchGame(gameExe, gameDir)
			return
		}
	}

	romPath, err := getROMArgument(args)
	if err != nil {
		fail("ROM input: %v", err)
	}
	romPath, err = filepath.Abs(romPath)
	if err != nil {
		fail("invalid ROM path: %v", err)
	}

	fmt.Printf("NSMB DS Remastered %s\n", appVersion)
	fmt.Printf("ROM: %s\n", romPath)
	if err := verifyROM(romPath); err != nil {
		fail("ROM validation failed: %v", err)
	}
	fmt.Println("ROM validation: OK (USA A2DE, revision 0, SHA-1 and SHA-256 match)")
	if *verifyOnly {
		fmt.Println("Verification complete; no files were built.")
		return
	}

	exePath := mustExecutablePath()
	repoRoot, err := findRepositoryRoot(filepath.Dir(exePath))
	if err != nil {
		fail("%v\n\nPlace this executable in the repository's release directory and keep the source checkout beside it.", err)
	}
	script := filepath.Join(repoRoot, "tools", "build_windows.ps1")
	powershell, err := findPowerShell()
	if err != nil {
		fail("%v", err)
	}

	resolvedOutput := *outputDir
	if resolvedOutput == "" {
		resolvedOutput = filepath.Join(repoRoot, "release", "game_data")
	} else if !filepath.IsAbs(resolvedOutput) {
		resolvedOutput = filepath.Join(repoRoot, resolvedOutput)
	}
	if _, err := os.Stat(resolvedOutput); err == nil {
		fail("game data already exists at %s. Run the EXE without arguments to launch it, or remove that folder before rebuilding.", resolvedOutput)
	} else if !errors.Is(err, os.ErrNotExist) {
		fail("cannot inspect output directory %s: %v", resolvedOutput, err)
	}

	cmdArgs := []string{
		"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-RomPath", romPath,
		"-OutputDirectory", resolvedOutput,
		"-NoLaunch",
	}
	fmt.Println("\nStarting the local native build pipeline...")
	fmt.Println("This build requires the repository source, MSYS2 UCRT64, CMake/Ninja, Python 3.11+, and ndspy.")
	cmd := exec.Command(powershell, cmdArgs...)
	cmd.Dir = repoRoot
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fail("could not start the build pipeline: %v", err)
	}

	if *noLaunch {
		fmt.Printf("\nBuild complete. Game data: %s\n", resolvedOutput)
		return
	}
	gameExe, gameDir := findGameInDirectory(resolvedOutput)
	if gameExe == "" {
		fail("build finished but the native game launcher was not found in %s", resolvedOutput)
	}
	fmt.Println("\nBuild complete. Launching the game...")
	launchGame(gameExe, gameDir)
}

func getROMArgument(args []string) (string, error) {
	if len(args) > 1 {
		return "", fmt.Errorf("expected one ROM path, received %d arguments", len(args))
	}
	if len(args) == 1 {
		return strings.Trim(args[0], "\"'"), nil
	}
	fmt.Print("Path to your clean New Super Mario Bros. DS USA ROM (.nds): ")
	value, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("no ROM path supplied: %w", err)
	}
	value = strings.Trim(strings.TrimSpace(value), "\"'")
	if value == "" {
		return "", errors.New("empty ROM path")
	}
	return value, nil
}

func verifyROM(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("cannot access ROM: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("ROM path is not a regular file")
	}
	if info.Size() != expectedROMSize {
		return fmt.Errorf("expected %d bytes, got %d", expectedROMSize, info.Size())
	}
	if !strings.EqualFold(filepath.Ext(path), ".nds") {
		return errors.New("input file must use the .nds extension")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	header := make([]byte, 0x200)
	if _, err := io.ReadFull(file, header); err != nil {
		return fmt.Errorf("cannot read Nintendo DS header: %w", err)
	}
	if string(header[0x0c:0x10]) != expectedGameCode {
		return fmt.Errorf("game code is %q, expected %s", string(header[0x0c:0x10]), expectedGameCode)
	}
	if header[0x1e] != expectedRevision {
		return fmt.Errorf("ROM revision is %d, expected revision 0", header[0x1e])
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sha1Hash := sha1.New()
	sha256Hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(sha1Hash, sha256Hash), file); err != nil {
		return fmt.Errorf("cannot hash ROM: %w", err)
	}
	gotSHA1 := fmt.Sprintf("%x", sha1Hash.Sum(nil))
	gotSHA256 := fmt.Sprintf("%x", sha256Hash.Sum(nil))
	if gotSHA1 != expectedSHA1 {
		return fmt.Errorf("SHA-1 mismatch: %s", gotSHA1)
	}
	if gotSHA256 != expectedSHA256 {
		return fmt.Errorf("SHA-256 mismatch: %s", gotSHA256)
	}
	return nil
}

func findRepositoryRoot(start string) (string, error) {
	current, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for depth := 0; depth < 10; depth++ {
		if fileExists(filepath.Join(current, "CMakeLists.txt")) &&
			fileExists(filepath.Join(current, "tools", "build_windows.ps1")) &&
			fileExists(filepath.Join(current, "ndsrecomp", "runner", "CMakeLists.txt")) {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return "", errors.New("source tree not found (expected CMakeLists.txt, tools/build_windows.ps1, and ndsrecomp/runner/CMakeLists.txt in a parent directory)")
}

// findSourceAndSupport resolves either a normal source checkout or the
// relocatable Support/source layout shipped in the Windows release package.
func findSourceAndSupport(executableDir string) (string, string, error) {
	// Prefer the shipped support tree: the executable may live below an
	// unrelated parent folder that also happens to contain a CMakeLists.txt.
	support := filepath.Join(executableDir, "Support")
	root, bundledErr := findRepositoryRoot(filepath.Join(support, "source"))
	if bundledErr == nil {
		return root, support, nil
	}
	root, err := findRepositoryRoot(executableDir)
	if err == nil {
		return root, "", nil
	}
	return "", "", fmt.Errorf("source checkout not found; expected Support\\source or a complete checkout beside the executable (%v)", err)
}

// validateBundledSupport ensures the portable compiler and Python runtime are
// present before the GUI enables the Build button.
func validateBundledSupport(supportDir string) error {
	required := []string{
		filepath.Join(supportDir, "source", "CMakeLists.txt"),
		filepath.Join(supportDir, "source", "tools", "build_windows.ps1"),
		filepath.Join(supportDir, "msys64", "ucrt64", "bin", "g++.exe"),
		filepath.Join(supportDir, "msys64", "ucrt64", "bin", "cmake.exe"),
		filepath.Join(supportDir, "msys64", "ucrt64", "bin", "ninja.exe"),
		filepath.Join(supportDir, "msys64", "ucrt64", "bin", "SDL3.dll"),
		filepath.Join(supportDir, "python", "python.exe"),
	}
	for _, path := range required {
		if !fileExists(path) {
			return fmt.Errorf("required bundled build file is missing: %s", path)
		}
	}
	return nil
}

// builderEnvironment activates toolchain and Python copies bundled under Support.
// Existing user PATH entries remain available as fallbacks.
func builderEnvironment(base []string, supportDir string) []string {
	if supportDir == "" {
		return base
	}
	msysRoot := filepath.Join(supportDir, "msys64")
	pythonRoot := filepath.Join(supportDir, "python")
	ucrtBin := filepath.Join(msysRoot, "ucrt64", "bin")
	msysBin := filepath.Join(msysRoot, "usr", "bin")
	oldPath := ""
	for _, entry := range base {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, "PATH") {
			oldPath = value
			break
		}
	}
	path := strings.Join([]string{pythonRoot, ucrtBin, msysBin, oldPath}, string(os.PathListSeparator))
	base = setEnvironmentValue(base, "MSYS2_ROOT", msysRoot)
	base = setEnvironmentValue(base, "PYTHONHOME", pythonRoot)
	base = setEnvironmentValue(base, "NSMB_PYTHON", filepath.Join(pythonRoot, "python.exe"))
	base = setEnvironmentValue(base, "PATH", path)
	return base
}

func setEnvironmentValue(env []string, key, value string) []string {
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		name, _, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, key) {
			continue
		}
		result = append(result, entry)
	}
	return append(result, key+"="+value)
}

func findInstalledGame(exePath string) (string, string) {
	exeDir := filepath.Dir(exePath)
	candidates := []string{
		filepath.Join(exeDir, "game_data"),
		filepath.Join(exeDir, "release", "game_data"),
		filepath.Join(filepath.Dir(exeDir), "release", "game_data"),
	}
	for _, dir := range candidates {
		if gameExe, gameDir := findGameInDirectory(dir); gameExe != "" {
			return gameExe, gameDir
		}
	}
	return "", ""
}

func findGameInDirectory(dir string) (string, string) {
	if dir == "" {
		return "", ""
	}
	path := filepath.Join(dir, gameLauncherName)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path, dir
	}
	return "", ""
}

func launchGame(path, workingDirectory string) {
	cmd := exec.Command(path)
	cmd.Dir = workingDirectory
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fail("could not launch native game: %v", err)
	}
}

func findPowerShell() (string, error) {
	for _, name := range []string{"pwsh.exe", "powershell.exe", "pwsh", "powershell"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("PowerShell was not found on PATH")
}

func mustExecutablePath() string {
	path, err := os.Executable()
	if err != nil {
		fail("cannot resolve executable path: %v", err)
	}
	return path
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "\nNSMB DS REMASTERED ERROR: "+format+"\n", args...)
	os.Exit(1)
}
