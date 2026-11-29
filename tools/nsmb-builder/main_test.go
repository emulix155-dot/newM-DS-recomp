package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetROMArgument(t *testing.T) {
	got, err := getROMArgument([]string{`"D:\\Games\\New Super Mario Bros.nds"`})
	if err != nil {
		t.Fatal(err)
	}
	if got != `D:\\Games\\New Super Mario Bros.nds` {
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
		"tools/nsmb-builder",
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findRepositoryRoot(filepath.Join(root, "tools", "nsmb-builder"))
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Fatalf("got %q, want %q", got, root)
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
