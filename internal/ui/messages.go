package ui

import "github.com/sirily11/files-spliter/internal/splitter"

type scanDoneMsg struct {
	plan splitter.Plan
	err  error
}

type progressMsg splitter.Progress

type copyDoneMsg struct{}
