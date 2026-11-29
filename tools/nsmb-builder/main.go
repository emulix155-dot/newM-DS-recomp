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

const (
	appVersion       = "0.2.0-alpha"
	expectedROMSize  = int64(33_554_432)
	expectedGameCode = "A2DE"
	expectedRevision = byte(0)
	expectedSHA1     = "a22713711b5cd58dfbafc9688dadea66c59888ce"
	expectedSHA256   = "9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354"
)

func main() {
	verifyOnly := flag.Bool("verify-only", false, "validate the ROM and exit without building")
	noLaunch := flag.Bool("no-launch", false, "build the game but do not start the launcher afterwards")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "NSMB DS Remastered Builder %s\n\n", appVersion)
		fmt.Fprintln(flag.CommandLine.Output(), "Usage:")
		fmt.Fprintln(flag.CommandLine.Output(), "  NSMB-DS-Remastered-Builder.exe <clean-USA-A2DE.nds>")
		fmt.Fprintln(flag.CommandLine.Output(), "  NSMB-DS-Remastered-Builder.exe -verify-only <clean-USA-A2DE.nds>")
		fmt.Fprintln(flag.CommandLine.Output(), "\nThe builder verifies your local ROM, generates the NSMB static code banks, builds the native Windows runner and launcher, and stages a local game folder. It does not upload or distribute the ROM.")
		fmt.Fprintln(flag.CommandLine.Output(), "\nOptions:")
		flag.PrintDefaults()
		fmt.Fprintln(flag.CommandLine.Output(), "\nTip: drag and drop your .nds file onto this executable.")
	}
	flag.Parse()

	romPath, err := getROMArgument(flag.Args())
	if err != nil {
		fail("ROM input: %v", err)
	}
	romPath, err = filepath.Abs(romPath)
	if err != nil {
		fail("invalid ROM path: %v", err)
	}

	fmt.Printf("NSMB DS Remastered Builder %s\n", appVersion)
	fmt.Printf("ROM: %s\n", romPath)
	if err := verifyROM(romPath); err != nil {
		fail("ROM validation failed: %v", err)
	}
	fmt.Println("ROM validation: OK (USA A2DE, revision 0, SHA-1 and SHA-256 match)")
	if *verifyOnly {
		fmt.Println("Verification complete; no files were built.")
		return
	}

	repoRoot, err := findRepositoryRoot(filepath.Dir(mustExecutablePath()))
	if err != nil {
		fail("%v", err)
	}
	script := filepath.Join(repoRoot, "tools", "build_windows.ps1")
	powershell, err := findPowerShell()
	if err != nil {
		fail("%v", err)
	}

	args := []string{
		"-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-RomPath", romPath,
	}
	if *noLaunch {
		args = append(args, "-NoLaunch")
	}

	fmt.Println("\nStarting the native build pipeline...")
	cmd := exec.Command(powershell, args...)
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
	return strings.Trim(strings.TrimSpace(value), "\"'"), nil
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
	for depth := 0; depth < 8; depth++ {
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
	return "", errors.New("source tree not found. Place this executable in the root of the full emulix155-dot/newM-DS-recomp checkout; the CMake, ndsrecomp, and tools directories must be beside it")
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
	fmt.Fprintf(os.Stderr, "\nBUILD ERROR: "+format+"\n", args...)
	os.Exit(1)
}
