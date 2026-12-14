// Package systemprobe is a native module: its interfaces are implemented in
// Swift, Kotlin, Rust or Zig, in the directory of the language (see AGENTS.md).
package systemprobe

import "context"

type InterfaceCounters struct {
	Name           string
	Received, Sent uint64
}

type NetworkAddress struct {
	Interface, Address string
}

type Snapshot struct {
	CPUUser, CPUSystem, CPUIdle, CPUNice uint64
	CPUAvailable                         bool
	MemoryTotal, MemoryUsed              uint64
	MemoryAvailable                      bool
	DiskTotal, DiskFree                  uint64
	DiskAvailable                        bool
	Interfaces                           []InterfaceCounters
	NetworkAvailable                     bool
	Addresses                            []NetworkAddress
	DNSServers                           []string
	UptimeSeconds                        float64
	BatteryPresent                       bool
	BatteryPercent                       float64
	BatteryCharging                      bool
	ThermalState                         string
	Warnings                             []string
}

// Telemetry reads macOS counters. It never starts processes or prompts for access.
//
//mygo:native
type Telemetry interface {
	Read(ctx context.Context, metrics []string) (Snapshot, error)
}

// ProcessCounters are cumulative OS resource counters, never derived by
// assigning a share of battery power to a process.
type ProcessCounters struct {
	PID                                int
	Start                              uint64
	ID, Name, Path                     string
	CPUTime, EnergyNJ, Memory, Wakeups uint64
	EnergyAvailable                    bool
}

type EnergySnapshot struct {
	Processes                     []ProcessCounters
	PowerWatts                    float64
	PowerAvailable, ExternalPower bool
	PowerSource                   string
	Readable, Unreadable          int
	Warnings                      []string
}

//mygo:native
type EnergyTelemetry interface {
	Read(ctx context.Context) (EnergySnapshot, error)
}

type ProcessSnapshot struct {
	Processes  []ProcessCounters
	Unreadable int
}

// ProcessTelemetry reads process counters without battery or energy sampling.
//
//mygo:native
type ProcessTelemetry interface {
	Read(ctx context.Context) (ProcessSnapshot, error)
}

// Secrets restores saved connection credentials from the system Keychain.
// Save and Delete are explicit user actions; macOS controls legacy access checks.
//
//mygo:native
type Secrets interface {
	Load(ctx context.Context, service, account string) (string, error)
	Save(ctx context.Context, service, account, value string) error
	Delete(ctx context.Context, service, account string) error
}

type LaunchFile struct {
	Path, Label, Executable, AppName      string
	Disabled, Valid, RunAtLoad, KeepAlive bool
}

//mygo:native
type StartupFiles interface {
	Read(ctx context.Context, directories []string) ([]LaunchFile, error)
}

type LoginApp struct {
	Name, Path string
}

// LoginApps reads the current user's Open at Login list without prompting.
//
//mygo:native
type LoginApps interface {
	Read(ctx context.Context) ([]LoginApp, error)
}

// ApplicationIcons reads a local application's icon as a small PNG.
//
//mygo:native
type ApplicationIcons interface {
	Read(ctx context.Context, path, name string) ([]byte, error)
}
