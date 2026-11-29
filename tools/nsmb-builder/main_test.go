package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGetROMArgument(t *testing.T) {
	got, err := getROMArgument([]string{`"D:\Games\New Super Mario Bros.nds"`})
	if err != nil {
		t.Fatal(err)
	}
	if got != `D:\Games\New Super Mario Bros.nds` {
		t.Fatalf("unexpected path: %q", got)
	}
	if _, err := getROMArgument([]string{"a.nds", "b.nds"}); err == nil {
		t.Fatal("expected multiple-argument error")
	}
}

func TestFindRepositoryRoot(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"CMakeLists.txt",
		"tools/build_windows.ps1",
		"ndsrecomp/runner/CMakeLists.txt",
		"release/NSMB-DS-Remastered.exe",
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findRepositoryRoot(filepath.Join(root, "release"))
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Fatalf("got %q, want %q", got, root)
	}
}

func TestFindGameInDirectory(t *testing.T) {
	dir := t.TempDir()
	if got, _ := findGameInDirectory(dir); got != "" {
		t.Fatalf("unexpected game executable: %s", got)
	}
	want := filepath.Join(dir, gameLauncherName)
	if err := os.WriteFile(want, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	got, gotDir := findGameInDirectory(dir)
	if got != want || gotDir != dir {
		t.Fatalf("got (%q, %q), want (%q, %q)", got, gotDir, want, dir)
	}
}

func TestFindInstalledGame(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "release", "NSMB-DS-Remastered.exe")
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	gameDir := filepath.Join(root, "release", "game_data")
	if err := os.MkdirAll(gameDir, 0755); err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(gameDir, gameLauncherName)
	if err := os.WriteFile(game, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	got, gotDir := findInstalledGame(exe)
	if got != game || gotDir != gameDir {
		t.Fatalf("got (%q, %q), want (%q, %q)", got, gotDir, game, gameDir)
	}
}

func TestVerifyROMRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "short file", data: make([]byte, 512)},
		{name: "wrong size", data: make([]byte, 1024)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "candidate.nds")
			if err := os.WriteFile(path, tc.data, 0644); err != nil {
				t.Fatal(err)
			}
			if err := verifyROM(path); err == nil {
				t.Fatal("expected ROM validation error")
			}
		})
	}
}

func writeSourceFixture(t *testing.T, root string) {
	t.Helper()
	for _, rel := range []string{
		"CMakeLists.txt",
		"tools/build_windows.ps1",
		"ndsrecomp/runner/CMakeLists.txt",
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindSourceAndSupportLocalCheckout(t *testing.T) {
	root := t.TempDir()
	release := filepath.Join(root, "release")
	if err := os.MkdirAll(release, 0755); err != nil {
		t.Fatal(err)
	}
	writeSourceFixture(t, root)

	gotRoot, gotSupport, err := findSourceAndSupport(release)
	if err != nil {
		t.Fatal(err)
	}
	if gotRoot != root {
		t.Fatalf("root = %q, want %q", gotRoot, root)
	}
	if gotSupport != "" {
		t.Fatalf("support = %q, want empty for a plain source checkout", gotSupport)
	}
}

func TestFindSourceAndSupportBundledLayout(t *testing.T) {
	release := t.TempDir()
	support := filepath.Join(release, "Support")
	source := filepath.Join(support, "source")
	writeSourceFixture(t, source)

	gotRoot, gotSupport, err := findSourceAndSupport(release)
	if err != nil {
		t.Fatal(err)
	}
	if gotRoot != source {
		t.Fatalf("root = %q, want %q", gotRoot, source)
	}
	if gotSupport != support {
		t.Fatalf("support = %q, want %q", gotSupport, support)
	}
}

func TestBuilderEnvironmentActivatesBundledTools(t *testing.T) {
	support := filepath.Join(t.TempDir(), "Support")
	env := builderEnvironment([]string{"PATH=C:\\Windows\\System32", "TEMP=C:\\Temp"}, support)
	values := map[string]string{}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			values[strings.ToUpper(key)] = value
		}
	}
	if values["MSYS2_ROOT"] != filepath.Join(support, "msys64") {
		t.Fatalf("unexpected MSYS2_ROOT: %q", values["MSYS2_ROOT"])
	}
	if values["PYTHONHOME"] != filepath.Join(support, "python") {
		t.Fatalf("unexpected PYTHONHOME: %q", values["PYTHONHOME"])
	}
	if values["NSMB_PYTHON"] != filepath.Join(support, "python", "python.exe") {
		t.Fatalf("unexpected NSMB_PYTHON: %q", values["NSMB_PYTHON"])
	}
	for _, required := range []string{
		filepath.Join(support, "python"),
		filepath.Join(support, "msys64", "ucrt64", "bin"),
		filepath.Join(support, "msys64", "usr", "bin"),
		"C:\\Windows\\System32",
	} {
		if !strings.Contains(values["PATH"], required) {
			t.Fatalf("PATH %q does not contain %q", values["PATH"], required)
		}
	}
	if len(env) != 5 {
		t.Fatalf("environment should replace PATH and add three bundled tool variables, got %d entries: %#v", len(env), env)
	}
}

func TestValidateBundledSupport(t *testing.T) {
	support := filepath.Join(t.TempDir(), "Support")
	required := []string{
		"source/CMakeLists.txt",
		"source/tools/build_windows.ps1",
		"msys64/ucrt64/bin/g++.exe",
		"msys64/ucrt64/bin/cmake.exe",
		"msys64/ucrt64/bin/ninja.exe",
		"msys64/ucrt64/bin/SDL3.dll",
		"python/python.exe",
	}
	for _, rel := range required {
		path := filepath.Join(support, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateBundledSupport(support); err != nil {
		t.Fatalf("valid support package rejected: %v", err)
	}
	if err := os.Remove(filepath.Join(support, "msys64", "ucrt64", "bin", "SDL3.dll")); err != nil {
		t.Fatal(err)
	}
	if err := validateBundledSupport(support); err == nil {
		t.Fatal("incomplete support package was accepted")
	}
}

func TestParseBuildLogLine(t *testing.T) {
	t.Run("progress marker", func(t *testing.T) {
		event, ok := parseBuildLogLine("@@NSMB_PROGRESS|35|Extract ROM and generate static C banks")
		if !ok {
			t.Fatal("expected progress marker to parse")
		}
		if event.kind != "progress" || event.progress != 35 || event.text != "Extract ROM and generate static C banks" {
			t.Fatalf("unexpected event: %#v", event)
		}
	})
	t.Run("ordinary output", func(t *testing.T) {
		event, ok := parseBuildLogLine("[20:14:03] [cmake.exe] --build generator")
		if !ok || event.kind != "log" || event.text != "[20:14:03] [cmake.exe] --build generator" {
			t.Fatalf("unexpected ordinary log event: %#v, ok=%v", event, ok)
		}
	})
	t.Run("invalid progress is ignored", func(t *testing.T) {
		for _, line := range []string{
			"@@NSMB_PROGRESS|oops|bad",
			"@@NSMB_PROGRESS|101|too high",
			"@@NSMB_PROGRESS|-1|negative",
			"@@NSMB_PROGRESS|12",
		} {
			if _, ok := parseBuildLogLine(line); ok {
				t.Fatalf("invalid progress marker accepted: %q", line)
			}
		}
	})
}

func TestTailBuildLogStreamsProgressAndOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build.log")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	state := &uiState{events: make(chan uiEvent, 8)}
	stop := make(chan struct{})
	finished := make(chan struct{})
	go tailBuildLog(state, path, stop, finished)

	content := "@@NSMB_PROGRESS|35|Generate static C banks\\r\\n[20:15:00] [ninja] [1/15] Preparing ARM9\\r\\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	var gotProgress, gotOutput bool
	deadline := time.After(3 * time.Second)
	for !gotProgress || !gotOutput {
		select {
		case event := <-state.events:
			switch event.kind {
			case "progress":
				gotProgress = event.progress == 35 && event.text == "Generate static C banks"
			case "log":
				gotOutput = strings.Contains(event.text, "[1/15] Preparing ARM9")
			}
		case <-deadline:
			close(stop)
			<-finished
			t.Fatalf("timed out waiting for log events (progress=%v, output=%v)", gotProgress, gotOutput)
		}
	}
	close(stop)
	<-finished
}
