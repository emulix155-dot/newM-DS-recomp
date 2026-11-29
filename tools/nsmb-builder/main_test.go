package main

import (
	"os"
	"path/filepath"
	"testing"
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
