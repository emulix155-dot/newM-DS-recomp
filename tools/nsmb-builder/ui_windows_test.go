//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
