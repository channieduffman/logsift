package model

import (
	"encoding/json"
	"time"
)

// SessionSummary is the per-session rollup shown by `sessions list` / `sessions show`.
// Pointer fields (and the absence of omitempty) make the JSON formatter emit `null`
// for missing values, matching the original C# System.Text.Json output.
type SessionSummary struct {
	SessionId             string     `json:"sessionId"`
	GitBranch             *string    `json:"gitBranch"`
	FirstPrompt           *string    `json:"firstPrompt"`
	Created               *time.Time `json:"created"`
	Modified              *time.Time `json:"modified"`
	UserMessageCount      int        `json:"userMessageCount"`
	AssistantMessageCount int        `json:"assistantMessageCount"`
	ToolUseCount          int        `json:"toolUseCount"`
	FileSizeBytes         int64      `json:"fileSizeBytes"`
	ProjectPath           string     `json:"projectPath"`
}

// SessionMessage is a single rendered message (user or assistant).
type SessionMessage struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	Timestamp *time.Time `json:"timestamp"`
	Model     *string    `json:"model"`
	ToolUses  []ToolUse  `json:"toolUses"`
}

// ToolUse names a tool invoked by the assistant.
type ToolUse struct {
	Name  string  `json:"name"`
	Input *string `json:"input"`
}

// SearchResult groups the matching messages from a single session, emitted by
// `sessions search`.
type SearchResult struct {
	SessionId string           `json:"sessionId"`
	GitBranch *string          `json:"gitBranch"`
	Created   *time.Time       `json:"created"`
	Matches   []SessionMessage `json:"matches"`
}

// ToolStat is one tool's aggregate use count, emitted by `sessions tools`.
type ToolStat struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// JsonlEntry is one raw line of a Claude Code conversation log.
type JsonlEntry struct {
	Type        *string       `json:"type"`
	Role        *string       `json:"role"`
	ParentUuid  *string       `json:"parentUuid"`
	IsSidechain *bool         `json:"isSidechain"`
	Uuid        *string       `json:"uuid"`
	SessionId   *string       `json:"sessionId"`
	GitBranch   *string       `json:"gitBranch"`
	Timestamp   *string       `json:"timestamp"`
	Cwd         *string       `json:"cwd"`
	Message     *JsonlMessage `json:"message"`
}

// JsonlMessage holds the nested message payload. Content is polymorphic
// (string | []ContentBlock), so parsing is deferred via json.RawMessage —
// see Gotcha 1 in SPEC.md.
type JsonlMessage struct {
	Role    *string         `json:"role"`
	Content json.RawMessage `json:"content"`
	Model   *string         `json:"model"`
}

// ContentBlock is a single element of an array-form content payload. It stays
// flat: Content carries the nested (string | []ContentBlock) of a tool_result
// block, parsed recursively by parser.extractText (SPEC Gap 1).
type ContentBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text,omitempty"`
	Name    *string         `json:"name,omitempty"`
	Content json.RawMessage `json:"content,omitempty"`
}
