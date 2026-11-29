package main

import (
	"strconv"
	"strings"
)

type buildLogEvent struct {
	kind     string
	text     string
	progress int
}

func parseBuildLogLine(line string) (buildLogEvent, bool) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\\r"))
	if line == "" {
		return buildLogEvent{}, false
	}
	if strings.HasPrefix(line, "@@NSMB_PROGRESS|") {
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			return buildLogEvent{}, false
		}
		percent, err := strconv.Atoi(parts[1])
		if err != nil || percent < 0 || percent > 100 {
			return buildLogEvent{}, false
		}
		return buildLogEvent{kind: "progress", text: parts[2], progress: percent}, true
	}
	return buildLogEvent{kind: "log", text: line}, true
}
