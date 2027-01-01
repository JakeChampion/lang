package e2eharness

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// StdinSocket names descriptor 0 as a Socket, for a probe of a call that fails on it.
const StdinSocket = `function stdin_socket(): Socket {
    unsafe { return __socket_from_fd(0); }
}
`

// WasiSocketCloseProbe makes a socket with expr and closes it.
func WasiSocketCloseProbe(expr string) string {
	return StdinSocket + NetImports + NetCalls + "function main(): i32 { let h: Socket = " + expr + "; if (h.fd < 0) { return h.fd; } return net_close(h); }"
}

// WasiSocketStorageProbe runs expr 32 times. Each round must leave the heap at
// the same size and make allocations allocations, or, when that is zero, as
// many as the first round.
func WasiSocketStorageProbe(expr string, closeSocket bool, allocations int) string {
	made := "if (i == 0) { first = made; }\n        if (made != first) { return -1001; }"
	if allocations > 0 {
		made = fmt.Sprintf("if (made != %d as i64) { return -1001; }", allocations)
	}
	hold := "let h: i32 = " + expr + ";\n        result = h;"
	if closeSocket {
		hold = "let h: Socket = " + expr + ";\n        result = h.fd;\n        if (h.fd >= 0) { result = net_close(h); }"
	}
	return StdinSocket + NetImports + NetCalls + `function main(): i32 {
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let i: i32 = 0;
    let stable: i64 = 0;
    let first: i64 = 0;
    let result: i32 = 0;
    while (i < 32) {
        let allocations: i64 = __heap_alloc_count();
        ` + hold + `
        let used: i64 = __heap_bump_bytes();
        if (i == 0) { stable = used; }
        if (used != stable) { return -1000; }
        let made: i64 = __heap_alloc_count() - allocations;
        ` + made + `
        i = i + 1;
    }
    return result;
}`
}

// UDPSendOnce follows UdpRawSend or UdpStdSend.
const UDPSendOnce = `function send_once(addr: u8[], port: i32, data: string): i32 {
    let s: Socket = udp_any();
    if (s.fd < 0) { return s.fd; }
    let n: i32 = udp_text(s, addr, port, data);
    net_close(s);
    return n;
}
`

func WasiUDPStorageProbe(calls, addr, data string) string {
	return calls + UDPSendOnce + fmt.Sprintf(`function main(): i32 {
    let addr: u8[] = %s;
    let data: string = %q;
    let i: i32 = 0;
    let stable: i64 = 0;
    let result: i32 = 0;
    while (i < 32) {
        result = send_once(addr, 1, data);
        if (result >= 0) {
            if (result != data.len()) { return -1002; }
            result = 1;
        }
        let used: i64 = __heap_bump_bytes();
        if (i == 0) { stable = used; }
        if (used != stable) { return -1000; }
        if (data != %q) { return -1003; }
        i = i + 1;
    }
    return result;
}`, addr, data, data)
}

func WasiStreamSendStorageProbe(data string) string {
	return BytesOf + StdinSocket + fmt.Sprintf(NetImports+NetCalls+`function main(): i32 {
    let data: u8[] = bytes_of(%q);
    let i: i32 = 0;
    let stable: i64 = 0;
    let result: i32 = 0;
    while (i < 32) {
        result = net_write(stdin_socket(), data);
        if (result >= 0 && result < data.len()) { result = -1; }
        if (result >= 0) { result = 1; }
        let used: i64 = __heap_bump_bytes();
        if (i == 0) { stable = used; }
        if (used != stable) { return -1000; }
        i = i + 1;
    }
    return result;
}`, data)
}

func WasiStreamRecvStorageProbe(max int) string {
	return StdinSocket + fmt.Sprintf(NetImports+NetCalls+`function read(buf: u8[]): i32 {
    let n: i32 = net_read(stdin_socket(), buf);
    let i: i32 = 0;
    while (i < n) {
        if (buf[i] != 120u8) { return -1002; }
        i = i + 1;
    }
    return n;
}
function main(): i32 {
    let buf: u8[] = __alloc_u8(%d);
    let i: i32 = 0;
    let stable: i64 = 0;
    let result: i32 = 0;
    while (i < 32) {
        result = read(buf);
        let used: i64 = __heap_bump_bytes();
        if (i == 0) { stable = used; }
        if (used != stable) { return -1000; }
        i = i + 1;
    }
    return result;
}`, max)
}

func CheckWasiSocketReclaim(t *testing.T, modulePath, operation string) {
	t.Helper()
	emptySend, chunkedSend := operation == "send-empty", operation == "send-chunked"
	if emptySend || chunkedSend {
		operation = "send"
	}
	closing := strings.HasSuffix(operation, "-close")
	operation = strings.TrimSuffix(operation, "-close")
	for _, tool := range []string{"wasm-tools", "wasmtime"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not on PATH")
		}
	}
	out, err := exec.Command("wasm-tools", "print", modulePath).CombinedOutput()
	if err != nil {
		t.Fatalf("print core module: %v\n%s", err, out)
	}
	wat := string(out)
	export := regexp.MustCompile(`\(export "main" \(func ([^\s)]+)\)\)`).FindStringSubmatch(wat)
	if len(export) != 2 {
		export = regexp.MustCompile(`\(func (\$main)\s`).FindStringSubmatch(wat)
	}
	if len(export) != 2 {
		t.Fatal("core module has no main export")
	}
	allocator := ""
	if strings.HasPrefix(operation, "recv") {
		alloc := regexp.MustCompile(`\(export "cabi_realloc" \(func ([^\s)]+)\)\)`).FindStringSubmatch(wat)
		if len(alloc) != 2 {
			t.Fatal("receive module has no canonical allocator")
		}
		allocator = "(func $fh_alloc (param $n i32) (result i32) (call " + alloc[1] + " (i32.const 0) (i32.const 0) (i32.const 1) (local.get $n)))"
	}
	// tcp_listen_with sets the backlog between the bind and the listen.
	if operation == "listen" && strings.Contains(wat, ".set-listen-backlog-size") {
		operation = "listen-with"
	}
	imports := regexp.MustCompile(`\(import "([^"]+)" "([^"]+)" \(func ((?:\$[^\s()]+\s+)?\(;[0-9]+;\)) \(type ([0-9]+)\)(?:\s+\((?:param|result)[^()]*\))*\)\)`)
	seen := 0
	wat = imports.ReplaceAllStringFunc(wat, func(decl string) string {
		m := imports.FindStringSubmatch(decl)
		seen++
		body := socketHostBody(operation, m[1], m[2])
		return "(func " + m[3] + " (type " + m[4] + ") " + body + ")"
	})
	if seen == 0 || strings.Contains(wat, "(import ") {
		t.Fatal("unhandled core import syntax")
	}
	steps := map[string]int{"listen": 5, "listen-with": 6, "connect": 3, "accept": 1, "port": 1, "udp": 6, "send": 2, "recv": 3, "recv-zero": 1}[operation]
	if steps == 0 {
		t.Fatal("unknown socket operation")
	}
	socket, streams := 1, 0
	successFailure := "(i32.le_s (local.get $result) (i32.const 0))"
	if operation == "connect" || operation == "accept" {
		streams = 1
	}
	if operation == "udp" {
		socket = 0
		successFailure = "(i32.ne (local.get $result) (i32.const 1))"
	}
	if operation == "port" {
		socket = 0
		successFailure = "(i32.ne (local.get $result) (select (i32.const 0) (i32.const 65535) (i32.eqz (global.get $fh_handle))))"
	}
	if closing {
		socket, streams = 0, 0
		successFailure = "(i32.ne (local.get $result) (i32.const 0))"
	}
	errorResult := "(i32.const -29)"
	if strings.HasPrefix(operation, "recv") {
		socket, streams = 0, 0
		errorResult = "(select (i32.const -6) (select (i32.const 0) (i32.const -29) (i32.eq (local.get $step) (i32.const 2))) (i32.eq (local.get $step) (i32.const 1)))"
		successFailure = "(i32.ne (local.get $result) (i32.const 3))"
		if operation != "recv" {
			steps = 0
			successFailure = "(i32.ne (local.get $result) (i32.const 0))"
		}
	}
	if operation == "send" {
		socket, streams = 0, 0
		successFailure = "(i32.ne (local.get $result) (i32.const 1))"
		errorResult = "(select (i32.const -64) (select (i32.const -29) (i32.const -1) (i32.eq (local.get $step) (i32.const 2))) (i32.eq (local.get $step) (i32.const 1)))"
		if emptySend {
			steps = 0
		}
		if chunkedSend {
			steps = 4
		}
	}
	borrowedListener := ""
	if operation == "accept" || operation == "port" {
		borrowedListener = "(i32.store (i32.const 0) (i32.const 42))"
	}
	if strings.HasPrefix(operation, "recv") {
		borrowedListener = "(i32.store offset=12 (i32.const 0) (i32.const 1)) (i32.store offset=16 (i32.const 0) (i32.const 1))"
	}
	census := ""
	if strings.Contains(wat, "(global $__fern_lc_alloc_count ") {
		census = `(if (i64.ne (global.get $__fern_lc_alloc_count) (global.get $__fern_lc_free_count)) (then (return (i32.const 8))))
    (if (i64.ne (global.get $__fern_lc_alloc_bytes) (global.get $__fern_lc_free_bytes)) (then (return (i32.const 9))))`
	}
	probe := allocator + fmt.Sprintf(`
  (global $fh_fail (mut i32) (i32.const 0))
  (global $fh_handle (mut i32) (i32.const 0))
  (global $fh_socket (mut i32) (i32.const 0))
  (global $fh_in (mut i32) (i32.const 0))
  (global $fh_out (mut i32) (i32.const 0))
  (global $fh_poll (mut i32) (i32.const 0))
  (global $fh_error (mut i32) (i32.const 0))
  (global $fh_writes (mut i32) (i32.const 0))
  (func (export "fault_probe") (param $step i32) (param $handle i32) (result i32)
    (local $result i32)
    (global.set $fh_fail (local.get $step))
    (global.set $fh_handle (local.get $handle))
    %s
    (local.set $result (call %s))
    (if (local.get $step) (then
      (if (i32.ne (local.get $result) %s) (then (return (i32.const 1)))))
    (else
      (if %s (then (return (i32.const 2))))))
    (if (i32.ne (global.get $fh_socket) (select (i32.const 0) (i32.const %d) (local.get $step))) (then (return (i32.const 3))))
    (if (i32.ne (global.get $fh_in) (select (i32.const 0) (i32.const %d) (local.get $step))) (then (return (i32.const 4))))
    (if (i32.ne (global.get $fh_out) (select (i32.const 0) (i32.const %d) (local.get $step))) (then (return (i32.const 5))))
    (if (global.get $fh_poll) (then (return (i32.const 6))))
    (if (global.get $fh_error) (then (return (i32.const 7))))
    %s
    (i32.const 0))
`, borrowedListener, export[1], errorResult, successFailure, socket, streams, streams, census)
	end := strings.LastIndex(wat, ")")
	path := filepath.Join(t.TempDir(), "socket-faults.wat")
	if err := os.WriteFile(path, []byte(wat[:end]+probe+")"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, handle := range []int{0, 7} {
		for step := 0; step <= steps; step++ {
			t.Run(fmt.Sprintf("handle%d/step%d", handle, step), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "wasmtime", "run", "--invoke", "fault_probe", path, strconv.Itoa(step), strconv.Itoa(handle))
				got, err := cmd.Output()
				if err != nil {
					if ee, ok := err.(*exec.ExitError); ok {
						t.Fatalf("fault probe: %v\n%s", err, ee.Stderr)
					}
					t.Fatal(err)
				}
				if strings.TrimSpace(string(got)) != "0" {
					t.Errorf("fault probe returned %q (1=result, 2=success, 3=socket, 4=input, 5=output, 6=pollable, 7=error resource, 8=allocation balance, 9=byte balance)", got)
				}
			})
		}
	}
}

func socketHostBody(operation, moduleName, name string) string {
	if strings.HasPrefix(moduleName, "wasi:sockets/instance-network@") {
		return "(i32.const 0)"
	}
	if moduleName == "wasi_snapshot_preview1" && name == "fd_write" {
		return "(i32.const 0)"
	}
	if strings.Contains(name, "[resource-drop]") {
		kind := ""
		switch {
		case strings.HasSuffix(name, "]error"):
			kind = "error"
		case strings.HasSuffix(name, "tcp-socket"), strings.HasSuffix(name, "udp-socket"):
			kind = "socket"
		case strings.HasSuffix(name, "input-stream"), strings.HasSuffix(name, "incoming-datagram-stream"):
			kind = "in"
		case strings.HasSuffix(name, "output-stream"), strings.HasSuffix(name, "outgoing-datagram-stream"):
			kind = "out"
		case strings.HasSuffix(name, "pollable"):
			kind = "poll"
		}
		if kind == "" {
			return "unreachable"
		}
		body := fmt.Sprintf("(if (i32.or (i32.ne (local.get 0) (global.get $fh_handle)) (i32.eqz (global.get $fh_%s))) (then unreachable)) (global.set $fh_%s (i32.const 0))", kind, kind)
		if kind == "socket" {
			body += " (if (i32.or (global.get $fh_in) (i32.or (global.get $fh_out) (global.get $fh_poll))) (then unreachable))"
		}
		return body
	}
	if strings.HasSuffix(name, ".subscribe") {
		return "(global.set $fh_poll (i32.const 1)) (global.get $fh_handle)"
	}
	if strings.HasSuffix(name, "pollable.block") {
		return "(if (i32.eqz (global.get $fh_poll)) (then unreachable))"
	}
	if strings.HasSuffix(name, "input-stream.read") {
		if operation != "recv" {
			return "unreachable"
		}
		return `(local $p i32)
    (if (i64.ne (local.get 1) (i64.const 3)) (then unreachable))
    (i32.store8 (local.get 2) (i32.ge_u (global.get $fh_fail) (i32.const 2)))
    (if (i32.ge_u (global.get $fh_fail) (i32.const 2)) (then
      (i32.store8 offset=4 (local.get 2) (i32.eq (global.get $fh_fail) (i32.const 2)))
      (if (i32.eq (global.get $fh_fail) (i32.const 3)) (then
        (global.set $fh_error (i32.const 1))
        (i32.store offset=8 (local.get 2) (global.get $fh_handle)))))
    (else
      (if (i32.eqz (global.get $fh_fail)) (then
        (local.set $p (call $fh_alloc (i32.const 3)))
        (i32.store8 (local.get $p) (i32.const 120))
        (i32.store8 offset=1 (local.get $p) (i32.const 120))
        (i32.store8 offset=2 (local.get $p) (i32.const 120))))
      (i32.store offset=4 (local.get 2) (local.get $p))
      (i32.store offset=8 (local.get 2) (select (i32.const 0) (i32.const 3) (global.get $fh_fail)))))`
	}
	if strings.HasSuffix(name, "output-stream.blocking-write-and-flush") {
		return `(local $i i32) (local $fail i32)
    (global.set $fh_writes (i32.add (global.get $fh_writes) (i32.const 1)))
    (local.set $fail (i32.and (i32.ne (global.get $fh_fail) (i32.const 0))
      (i32.or (i32.le_u (global.get $fh_fail) (i32.const 2)) (i32.eqz (i32.rem_u (global.get $fh_writes) (i32.const 2))))))
    (if (i32.gt_u (local.get 2) (i32.const 4096)) (then unreachable))
    (block $done (loop $bytes
      (br_if $done (i32.ge_u (local.get $i) (local.get 2)))
      (if (i32.ne (i32.load8_u (i32.add (local.get 1) (local.get $i))) (i32.const 120)) (then unreachable))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $bytes)))
    (i32.store8 (local.get 3) (local.get $fail))
    (if (local.get $fail) (then
      (i32.store8 offset=4 (local.get 3) (i32.and (global.get $fh_fail) (i32.const 1)))
      (if (i32.eqz (i32.and (global.get $fh_fail) (i32.const 1))) (then
        (global.set $fh_error (i32.const 1))
        (i32.store offset=8 (local.get 3) (global.get $fh_handle))))))`
	}
	phase, ret, own := 0, 1, ""
	errAt := 4
	switch {
	case strings.HasPrefix(name, "create-"):
		phase, own = 1, "(global.set $fh_socket (i32.const 1))"
	case strings.HasSuffix(name, ".start-bind"), strings.HasSuffix(name, ".start-connect"):
		phase, ret, errAt = 2, 14, 1
	case strings.HasSuffix(name, ".finish-bind"):
		phase, errAt = 3, 1
	case strings.HasSuffix(name, ".finish-connect"):
		phase, own = 3, "streams"
	case strings.HasSuffix(name, ".accept"):
		phase, own = 1, "accepted"
	case strings.HasSuffix(name, ".local-address"), strings.HasSuffix(name, ".remote-address"):
		phase = 1
	case strings.HasSuffix(name, ".start-listen"):
		phase, errAt = 4, 1
	case strings.HasSuffix(name, ".set-listen-backlog-size"):
		phase, ret, errAt = 4, 2, 1
	case strings.HasSuffix(name, ".finish-listen"):
		phase, errAt = 5, 1
	case strings.HasSuffix(name, ".stream"):
		phase, ret, own = 4, 14, "streams"
	case strings.HasSuffix(name, ".check-send"):
		phase, errAt = 5, 8
	case strings.HasSuffix(name, ".send"):
		phase, ret, errAt = 6, 3, 8
	}
	if operation == "listen-with" && (strings.HasSuffix(name, ".start-listen") || strings.HasSuffix(name, ".finish-listen")) {
		phase++
	}
	if phase == 0 {
		return "unreachable"
	}
	if own == "streams" {
		own = "(global.set $fh_in (i32.const 1)) (global.set $fh_out (i32.const 1))"
	}
	if own == "accepted" {
		own = "(global.set $fh_socket (i32.const 1)) (global.set $fh_in (i32.const 1)) (global.set $fh_out (i32.const 1))"
	}
	payload := fmt.Sprintf("(i32.store offset=4 (local.get %d) (global.get $fh_handle)) (i32.store offset=8 (local.get %d) (global.get $fh_handle))", ret, ret)
	if operation == "port" {
		payload = "(if (i32.ne (local.get 0) (i32.const 42)) (then unreachable)) " +
			"(i32.store offset=4 (local.get 1) (i32.ne (global.get $fh_handle) (i32.const 0))) " +
			"(i32.store16 offset=8 (local.get 1) (select (i32.const 0) (i32.const 65535) (i32.eqz (global.get $fh_handle))))"
	}
	if operation == "accept" {
		payload += fmt.Sprintf(" (i32.store offset=12 (local.get %d) (global.get $fh_handle))", ret)
	}
	if operation == "udp" && phase >= 5 {
		payload = fmt.Sprintf("(i64.store offset=8 (local.get %d) (i64.const 1))", ret)
	}
	return fmt.Sprintf("(if (i32.eq (global.get $fh_fail) (i32.const %d)) (then (i32.store (local.get %d) (i32.const 1)) (i32.store8 offset=%d (local.get %d) (i32.const 0))) (else (i32.store (local.get %d) (i32.const 0)) %s %s))", phase, ret, errAt, ret, ret, payload, own)
}

const BytesOf = `function bytes_of(s: string): u8[] {
    let out: u8[] = __alloc_u8(s.len());
    let i: i32 = 0;
    while (i < s.len()) {
        out = out.with(i, s[i]);
        i = i + 1;
    }
    return out;
}
`
