package platforms

import (
	"fmt"
	"runtime"
	"sort"
)

type Descriptor struct {
	Name string

	Description string

	Capabilities []string

	HandlerKinds []string

	Bindings []string

	ISA         string
	Environment string

	Entry EntryShape
}

type EntryShape string

const (
	EntryProcess EntryShape = "process"

	EntryExports EntryShape = "exports"

	EntryReset EntryShape = "reset"
)

func (e EntryShape) OrDefault() EntryShape {
	if e == "" {
		return EntryProcess
	}
	return e
}

type capabilityProfile = []string

var capabilityProfiles = map[string]capabilityProfile{
	"hosted-android": {"log", "now", "env", "config", "args", "random", "stdin", "stdout", "fs", "fsmode", "tcp", "proc", "arena", "pollfd", "cabi", "userid", "host", "sysinfo", "cwd", "signal", "rlimit", "sched", "fsinfo", "fsnode", "fsowner", "tty", "fssync", "fsrename", "fsdir", "xattr", "syscall", "rawmem", "subprocess", "unix", "vsock", "reactor", "mmsg", "ktls", "multicast", "atomics"},
	"hosted-linux":   {"log", "now", "env", "config", "args", "random", "stdin", "stdout", "fs", "fsmode", "tcp", "proc", "arena", "pollfd", "cabi", "userid", "host", "sysinfo", "cwd", "signal", "rlimit", "sched", "fsinfo", "fsnode", "fsowner", "tty", "fssync", "fsrename", "fsdir", "xattr", "syscall", "rawmem", "subprocess", "unix", "vsock", "reactor", "uring", "mmsg", "ktls", "multicast", "atomics"},

	"hosted-darwin": {"log", "now", "env", "config", "args", "random", "stdin", "stdout", "fs", "fsmode", "tcp", "proc", "arena", "pollfd", "cabi", "userid", "host", "sysinfo", "cwd", "signal", "rlimit", "sched", "fsinfo", "fsnode", "fsowner", "tty", "fssync", "fsrename", "fsdir", "xattr", "syscall", "rawmem", "subprocess", "unix", "reactor", "sysctl", "multicast", "atomics"},

	"wasi-cli": {"log", "now", "env", "config", "args", "random", "stdin", "stdout", "fs", "tcp", "host", "signal", "reactor", "pollable", "namelookup", "atomics"},

	"wasi-proxy": {"log", "now", "config", "random", "fetch", "pollable", "atomics"},

	"kernel": {"privileged", "arena", "mmio", "atomics"},

	"none": {"mmio", "atomics"},
}

type environment struct {
	profile      string
	handlerKinds []string
	bindings     []string
	entry        EntryShape
}

var environments = map[string]environment{
	"linux":   {profile: "hosted-linux", handlerKinds: []string{"handle", "main"}, entry: EntryProcess},
	"darwin":  {profile: "hosted-darwin", handlerKinds: []string{"handle", "main"}, entry: EntryProcess},
	"android": {profile: "hosted-android", handlerKinds: []string{"handle", "main"}, entry: EntryProcess},
	"wasi":    {profile: "wasi-cli", handlerKinds: []string{"main", "handle"}, entry: EntryProcess},

	"wasi-http": {
		profile:      "wasi-proxy",
		handlerKinds: []string{"handle"},
		entry:        EntryExports,
		bindings:     nil,
	},

	"freestanding": {profile: "none", entry: EntryExports},

	"kernel": {profile: "kernel", entry: EntryReset},
}

var table = map[string]struct {
	isa         string
	environment string
	description string
}{
	"arm64-linux": {
		isa: "arm64", environment: "linux",
		description: "ARM64 Linux ELF (AWS Graviton, Apple Silicon via container; ARMv8.2-A with the crypto extensions).",
	},
	"arm64-darwin": {
		isa: "arm64", environment: "darwin",
		description: "ARM64 macOS Mach-O (native Apple Silicon Macs; no Linux container needed).",
	},
	"arm64-android": {
		isa: "arm64", environment: "android",
		description: "ARM64 Android — Linux ELF as a static position-independent " +
			"executable (ET_DYN, W^X), so it loads at an arbitrary base under " +
			"Android's loader. Same syscalls / AAPCS64 as arm64-linux.",
	},
	"arm64-kernel": {
		isa: "arm64", environment: "kernel",
		description: "ARM64 kernel image — an ELF that the boot loader or the VMM loads at -ram BASE. " +
			"The reset entry sets the stack, clears .bss and calls main. No host and no syscalls.",
	},
	"x86-64-kernel": {
		isa: "x86-64", environment: "kernel",
		description: "x86-64 kernel image — an ELF with a PVH entry that the VMM loads at -ram BASE. " +
			"The entry switches to long mode, sets the stack, clears .bss and calls main. No host and no syscalls.",
	},
	"arm64-freestanding": {
		isa: "arm64", environment: "freestanding",
		description: "ARM64 with no host — no kernel, no syscalls, no process. " +
			"Writes assembly for an embedder to link, entered through the -export functions.",
	},
	"x86-64-linux": {
		isa: "x86-64", environment: "linux",
		description: "x86-64 Linux ELF (native exec on x86_64 hosts, qemu-x86_64 elsewhere).",
	},
	"x86-64-android": {
		isa: "x86-64", environment: "android",
		description: "x86-64 Android (emulators and x86-64 devices) — Linux ELF as a " +
			"static position-independent executable, like arm64-android. Same " +
			"syscalls / System V ABI as x86-64-linux.",
	},
	"x86-64-freestanding": {
		isa: "x86-64", environment: "freestanding",
		description: "x86-64 with no host — no kernel, no syscalls, no process. " +
			"Writes assembly for an embedder to link, entered through the -export functions.",
	},
	"wasm32-wasi": {
		isa: "wasm32", environment: "wasi",
		description: "WebAssembly Component Model — CLI world (wasi:cli/run + wasi:filesystem + wasi:clocks).",
	},
	"wasm32-wasi-http": {
		isa: "wasm32", environment: "wasi-http",
		description: "WebAssembly Component Model — proxy world (wasi:http/incoming-handler).",
	},
}

// Host gives the target of this program, or arm64-linux on a host that is no
// target.
func Host() string {
	isa := map[string]string{"arm64": "arm64", "amd64": "x86-64"}[runtime.GOARCH]
	if name := isa + "-" + runtime.GOOS; isa != "" && ForTarget(name) != nil {
		return name
	}
	return "arm64-linux"
}

func ForTarget(name string) *Descriptor {
	t, ok := table[name]
	if !ok {
		return nil
	}
	env, ok := environments[t.environment]
	if !ok {
		panic("platforms: target " + name + " names unknown environment " + t.environment)
	}
	caps, ok := capabilityProfiles[env.profile]
	if !ok {
		panic("platforms: environment " + t.environment + " names unknown profile " + env.profile)
	}
	return &Descriptor{
		Name:         name,
		Description:  t.description,
		ISA:          t.isa,
		Environment:  t.environment,
		Capabilities: caps,
		HandlerKinds: env.handlerKinds,
		Bindings:     env.bindings,
		Entry:        env.entry,
	}
}

func Targets() []string {
	out := make([]string, 0, len(table))
	for name := range table {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func HasCapability(target, capability string) bool {
	d := ForTarget(target)
	if d == nil {
		return false
	}
	for _, c := range d.Capabilities {
		if c == capability {
			return true
		}
	}
	return false
}

func (d *Descriptor) String() string {
	return fmt.Sprintf("%s: %s", d.Name, d.Description)
}
