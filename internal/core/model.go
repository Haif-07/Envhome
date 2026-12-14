package core

import (
	"strings"
	"time"
)

type Tool struct {
	ID, Name, Version, Path, RealPath, Source, Note string
	Active                                          bool
}

type Startup struct {
	ID, Name, Label, Kind, Path, Executable, Domain, Status, Note string
	PID                                                           int
	Enabled, EnabledKnown, Editable, RunAtLoad, KeepAlive         bool
}

type Variable struct {
	ID, Name, Value, Source, Scope string
	Managed                        bool
	Literal                        bool
}

// ConfiguredVariables combines file settings and saved overrides. Expressions
// remain source text; the list does not describe a running terminal's values.
func ConfiguredVariables(variables []Variable) []Variable {
	saved := map[string]bool{}
	for _, v := range variables {
		if v.Managed {
			saved[v.Name] = true
		}
	}
	var out []Variable
	for _, v := range variables {
		if strings.HasPrefix(v.ID, "process:") || (!v.Managed && saved[v.Name]) {
			continue
		}
		out = append(out, v)
	}
	return out
}

type PathEntry struct {
	Index                    int
	Path                     string
	Exists, Duplicate, Empty bool
}

type Source struct {
	Path        string
	Exists      bool
	Assignments int
}

type Issue struct{ Title, Detail, Page string }

type Snapshot struct {
	Tools         []Tool
	Startups      []Startup
	Variables     []Variable
	Paths         []PathEntry
	Sources       []Source
	Issues        []Issue
	Updated       time.Time
	Shadows       []ShadowCommand
	TerminalRead  bool
	TerminalError string
	TerminalEnv   []string
}

type ManagedConfig struct {
	Variables map[string]string `json:"variables"`
	Paths     []string          `json:"paths"`
}

type FileChange struct {
	Path    string `json:"path"`
	Before  []byte `json:"before"`
	After   []byte `json:"after"`
	Existed bool   `json:"existed"`
	Mode    uint32 `json:"mode"`
	Delete  bool   `json:"delete,omitempty"`
}

type Change struct {
	ID, Title, Status, Error string
	Created                  time.Time
	Files                    []FileChange
	Startup                  *Startup `json:"startup,omitempty"`
}
