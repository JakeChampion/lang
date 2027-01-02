package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// A program reaches the host clock through std/clock. The builtins below it
// are E097 in a program, and the std/clock functions that call them check.
func TestClockBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, wrapper, args string }{
		{"now_ns", "clock.unix_nanos", ""},
		{"now_unix_ms", "clock.unix_millis", ""},
		{"monotonic_ns", "clock.monotonic_nanos", ""},
		{"clock_resolution", "clock.resolution_nanos", ""},
		{"clock_set", "clock.set", "0 as i64, 0 as i64"},
		{"sleep_ms", "clock.sleep_millis", "0 as i64"},
		{"sleep_ns", "clock.sleep_nanos", "0 as i64"},
	} {
		t.Run(tc.builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.builtin+"("+tc.args+"); return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), tc.wrapper+" from \"std/clock\"") {
				t.Fatalf("want E097 naming %s, got %v", tc.wrapper, err)
			}
			prog, _, err := modload.LoadSource("import \"std/clock\";\nfunction main(): i32 { let _ = " + tc.wrapper + "(" + tc.args + "); return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reaches the signal builtins through std/signal.
func TestSignalBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, args, wrapper string }{
		{"signal_catch", "10", "signal.catch(signal.sigusr1())"},
		{"signal_catch_interrupting", "10", "signal.catch_interrupting(signal.sigusr1())"},
		{"signal_default", "10", "signal.default(signal.sigusr1())"},
		{"signal_disposition", "10", "signal.disposition(signal.sigusr1())"},
		{"signal_ignore", "10", "signal.ignore(signal.sigusr1())"},
		{"signal_mask", "0, 0 as i64", "signal.blocked()"},
		{"signal_raise", "10", "signal.raise(signal.sigusr1())"},
		{"signal_send", "1, 0", "signal.probe(signal.OwnGroup)"},
		{"signal_taken", "10", "signal.taken(signal.sigusr1())"},
	} {
		t.Run(tc.builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.builtin+"("+tc.args+"); return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "from \"std/signal\"") {
				t.Fatalf("want E097 naming std/signal, got %v", err)
			}
			prog, _, err := modload.LoadSource("import \"std/signal\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reaches the Unix-domain and VSOCK sockets through std/net.
func TestLocalSocketBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, args, wrapper string }{
		{"unix_listen", "\"/tmp/s\", 4", "net.listen_unix(\"/tmp/s\", 4)"},
		{"unix_connect", "\"/tmp/s\"", "net.connect_unix(\"/tmp/s\")"},
		{"vsock_connect", "2, 1", "net.connect_vsock(2, 1)"},
	} {
		t.Run(tc.builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { return "+tc.builtin+"("+tc.args+").fd; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "from \"std/net\"") {
				t.Fatalf("want E097 naming std/net, got %v", err)
			}
			prog, _, err := modload.LoadSource("import \"std/net\";\nfunction main(): i32 { match (" + tc.wrapper + ") { Ok(s) => { return s.fd; }, Err(e) => { return e.errno(); } } }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reaches these socket builtins through std/net.
func TestSocketBuiltinsAreStdlibOnly(t *testing.T) {
	const params = "s: Socket, own c: Socket, a: net.SocketAddr, b: u8[], f: u8[], n: i32[]"
	raw := strings.Replace(params, "a: net.SocketAddr", "a: u8[]", 1)
	for _, tc := range []struct{ call, wrapper string }{
		{"tcp_listen(0).fd", "net.listen_with(0, net.listen_options())"},
		{"tcp_listen_with(a, 0, 4, false).fd", "net.listen_at(a, net.listen_options())"},
		{"tcp_connect_with(a, 1, false).fd", "net.connect(a)"},
		{"tcp_accept(s).fd", "net.accept(s)"},
		{"tcp_local_port(s)", "net.local_port(s)"},
		{"tcp_recv_into(s, b)", "net.read(s, b)"},
		{"tcp_send_bytes(s, b)", "net.write(s, b)"},
		{"tcp_close(c)", "net.close(c)"},
		{"tcp_accept_with(s, true).fd", "net.accept_with(s, true)"},
		{"tcp_addr_into(s, true, b)", "net.addr_into(s, true, b)"},
		{"tcp_send_buf(s, 0 as usize, 0)", "net.write_builder(s, builder.new(0), 0)"},
		{"tcp_sendfile(s, 0, 1)", "net.send_file(s, 0, 1)"},
		{"tcp_socket_ctl(s, 1, 1)", "net.set_nodelay(s, true)"},
		{"udp_bind(a, 0).fd", "net.udp_socket(a)"},
		{"udp_bind_shared(a, 0).fd", "net.udp_socket_shared(a)"},
		{"udp_bind_with(a, 0, true).fd", "net.udp_socket_with(a, true)"},
		{"udp_connect(s, a, 1)", "net.set_peer(s, a)"},
		{"udp_multicast(s, 1, 0, a)", "net.join_group(s, a.ip, 0)"},
		{"udp_recvfrom(s, b, f)", "net.recv_from(s, b)"},
		{"udp_recvmmsg(s, b, f, n)", "net.inbox(1, 16).receive(s)"},
		{"udp_sendmmsg(s, a, b, n)", "net.send_many(s, f, [b])"},
		{"udp_sendto(s, a, 1, \"x\")", "net.send_to(s, \"x\".bytes(), a)"},
		{"udp_sendto_bytes(s, a, 1, b)", "net.send_to(s, b, a)"},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function f("+raw+"): i32 { return "+tc.call+"; } function main(): i32 { return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/builder\";\nimport \"std/net\";\nfunction f(" + params + "): i32 { let _ = " + tc.wrapper + "; return 0; } function main(): i32 { return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reads and changes its user and groups through std/identity.
func TestIdentityBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{"getuid()", "identity.user()"},
		{"getgid()", "identity.group()"},
		{"geteuid()", "identity.effective_user()"},
		{"getegid()", "identity.effective_group()"},
		{"getgroups()", "identity.groups()"},
		{"setuid(0i64)", "identity.set_user(0i64)"},
		{"setgid(0i64)", "identity.set_group(0i64)"},
		{"setgroups([])", "identity.set_groups([])"},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/identity\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reaches a terminal through std/terminal and std/pty.
func TestTerminalBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, module, wrapper string }{
		{"isatty(1)", "terminal", "terminal.is_terminal(1)"},
		{"window_size(1)", "terminal", "terminal.size(1)"},
		{"set_window_size(1, 24, 80)", "terminal", "terminal.set_size(1, 24, 80)"},
		{"termios_get(0)", "terminal", "terminal.attributes(0)"},
		{"termios_set(0, 0, [])", "terminal", "terminal.set_attributes(0, 0, [])"},
		{"set_extproc(0, true)", "terminal", "terminal.set_external_processing(0, true)"},
		{"pty_open()", "pty", "pty.open()"},
		{"proc_new_session(0)", "pty", "match pty.open() { Ok(p) => pty.new_session(p.slave), Err(e) => Err(e) }"},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/" + tc.module + "\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program gets the addresses of a name through std/dns.
func TestNameLookupIsStdlibOnly(t *testing.T) {
	err := checkSource(t, "function main(): i32 { let b: u8[] = [1u8]; return wasm_name_lookup(b, b); }")
	if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "dns.resolve from \"std/dns\"") {
		t.Fatalf("want E097 naming dns.resolve, got %v", err)
	}
}

// A program asks the host about itself through std/system.
func TestSystemBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{"hostname()", "system.host_name()"},
		{"uname_field(0)", "system.uname(0)"},
		{"cpu_count()", "system.cpus()"},
		{"prctl_query(3)", "system.process_control(3)"},
		{"sysctl([1, 1])", "system.kernel_variable([1, 1])"},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/system\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program reads and changes its working directory through std/workdir.
func TestWorkdirBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{"getcwd()", "workdir.current()"},
		{"chdir(\"/\")", "workdir.change(\"/\")"},
		{"chroot(\"/\")", "workdir.change_root(\"/\")"},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/workdir\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program changes the mode and the owner of a file through std/filemode.
func TestFileModeBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`umask(18)`, `filemode.set_mask(18)`},
		{`chmod("x", 420)`, `filemode.set("x", 420)`},
		{`chmod_at("x", 420, false)`, `filemode.set_at("x", 420, false)`},
		{`chown_at("x", 1, 1, false)`, `filemode.set_owner("x", 1, 1, false)`},
		{`access("x", 4)`, `filemode.check_access("x", 4)`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/filemode\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program uses the extended attributes of a file through std/xattr.
func TestXattrBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`getxattr("x", "user.x")`, `xattr.get("x", "user.x", true)`},
		{`getxattr_bytes("x", "user.x")`, `xattr.get_bytes("x", "user.x", true)`},
		{`lgetxattr("x", "user.x")`, `xattr.get("x", "user.x", false)`},
		{`lgetxattr_bytes("x", "user.x")`, `xattr.get_bytes("x", "user.x", false)`},
		{`setxattr("x", "user.x", "v")`, `xattr.set("x", "user.x", "v", true)`},
		{`setxattr_bytes("x", "user.x", [])`, `xattr.set_bytes("x", "user.x", [], true)`},
		{`lsetxattr("x", "user.x", "v")`, `xattr.set("x", "user.x", "v", false)`},
		{`lsetxattr_bytes("x", "user.x", [])`, `xattr.set_bytes("x", "user.x", [], false)`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/xattr\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program keeps a secret in pages of its own through std/crypto/secret.
func TestSecretPageBuiltinsAreStdlibOnly(t *testing.T) {
	for _, call := range []string{"secret_map(4096i64)", "secret_lock(0i64, 4096i64)", "secret_unmap(0i64, 4096i64)"} {
		err := checkSource(t, "function main(): i32 { unsafe { let _ = "+call+"; } return 0; }")
		if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "secret.new from \"std/crypto/secret\"") {
			t.Errorf("%s: want E097 naming secret.new, got %v", call, err)
		}
	}
}

// A program reads the facts of a file system, and changes its entries, through
// std/filesystem.
func TestFilesystemBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`statfs("/")`, `filesystem.info("/")`},
		{`mounts()`, `filesystem.mounted()`},
		{`sync()`, `filesystem.flush()`},
		{`rename_noreplace("a", "b")`, `filesystem.rename_new("a", "b")`},
		{`rename_exchange("a", "b")`, `filesystem.exchange("a", "b")`},
		{`read_dir("p")`, `filesystem.entries("p")`},
		{`read_dir_bytes("p")`, `filesystem.entries_bytes("p")`},
		{`read_dir_ino("p")`, `filesystem.entries_ino("p")`},
		{`read_dir_ino_bytes("p")`, `filesystem.entries_ino_bytes("p")`},
		{`read_dir_all("p")`, `filesystem.all_entries("p")`},
		{`read_dir_ino_all("p")`, `filesystem.all_entries_ino("p")`},
		{`read_dir_ino_all_bytes("p")`, `filesystem.all_entries_ino_bytes("p")`},
		{`remove_file("p")`, `filesystem.remove("p")`},
		{`remove_dir_all("p")`, `filesystem.remove_tree("p")`},
		{`open_appender("p")`, `filesystem.appender("p")`},
		{`open_exclusive("p")`, `filesystem.new_writer("p")`},
		{`open_reader_with("p", 0)`, `filesystem.reader_with("p", 0)`},
		{`open_writer_with("p", 0)`, `filesystem.writer_with("p", 0)`},
		{`open_reader("p")`, `filesystem.reader("p")`},
		{`open_writer("p")`, `filesystem.writer("p")`},
		{`read_file("p")`, `filesystem.read("p")`},
		{`read_file_bytes("p")`, `filesystem.read_bytes("p")`},
		{`write_file("p", "x")`, `filesystem.write("p", "x")`},
		{`write_file_bytes("p", [1u8])`, `filesystem.write_bytes("p", [1u8])`},
		{`stat("p")`, `filesystem.metadata("p")`},
		{`lstat("p")`, `filesystem.link_metadata("p")`},
		{`rename("p", "q")`, `filesystem.replace("p", "q")`},
		{`temp_dir("p")`, `filesystem.make_temporary_directory("p")`},
		{`create_dir("p", 493)`, `filesystem.make_directory("p", 493)`},
		{`create_dir_all("p")`, `filesystem.make_directories("p")`},
		{`remove_dir("p")`, `filesystem.remove_directory("p")`},
		{`mknod("p", 4516, 0, 0)`, `filesystem.make_node("p", 4516, 0, 0)`},
		{`create_link("a", "b")`, `filesystem.hard_link("a", "b")`},
		{`create_symlink("a", "b")`, `filesystem.symlink("a", "b")`},
		{`read_link("a")`, `filesystem.link_target("a")`},
		{`read_link_bytes("a")`, `filesystem.link_target_bytes("a")`},
		{`clone_file("a", "b")`, `filesystem.clone("a", "b")`},
		{`truncate("p", 0)`, `filesystem.resize("p", 0)`},
		{`write_file_exec("p", "t")`, `filesystem.write_program("p", "t")`},
		{`open_dir("d")`, `filesystem.directory("d")`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/filesystem\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program opens its standard streams through std/io.
func TestStreamBuiltinsAreStdlibOnly(t *testing.T) {
	for _, builtin := range []string{"stdin", "stdout", "stderr"} {
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+builtin+"(); return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/io\";\nfunction main(): i32 { let _ = io." + builtin + "(); return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("io.%s: %v", builtin, err)
			}
		})
	}
}

// A program controls a process through std/process.
func TestProcessControlBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`args()`, `process.arguments()`},
		{`env("N")`, `process.variable("N")`},
		{`process_alive(1)`, `process.pid_of(1)`},
		{`set_process_group(0, 0)`, `process.set_group(None, None)`},
		{`priority()`, `process.niceness()`},
		{`set_priority(5)`, `process.set_niceness(5)`},
		{`rlimit_nofile()`, `process.max_open_files()`},
		{`disable_core_dumps()`, `process.disable_dumps()`},
		{`reader_from_fd(3)`, `process.reader_on(3)`},
		{`set_args(["a"])`, `process.set_arguments(["a"])`},
		{`subprocess("p", [], "")`, `process.run_text`},
		{`environ()`, `process.environment`},
		{`pipe()`, `process.new_pipe()`},
		{`proc_fork()`, `process.fork()`},
		{`proc_exec_as("p", [], [])`, `process.exec_as("p", [], [])`},
		{`proc_waitpid_nohang(1)`, `process.try_wait`},
		{`proc_waitpid_status(1)`, `process.wait_for`},
		{`proc_wait_any()`, `process.wait_any()`},
		{`proc_wait_any_nohang()`, `process.try_wait_any()`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/process\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program sets the times of a file through std/filetime.
func TestFileTimesBuiltinIsStdlibOnly(t *testing.T) {
	err := checkSource(t, `function main(): i32 { let _ = set_file_times("p", 0, 0, 0, 0, 0); return 0; }`)
	if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "filetime.set_with from \"std/filetime\"") {
		t.Fatalf("want E097 naming filetime.set_with, got %v", err)
	}
	prog, _, err := modload.LoadSource(`import "std/filetime"; function main(): i32 { let _ = filetime.set_with("p", 0, 0, 0, 0, filetime.NO_FOLLOW); return 0; }`)
	if err == nil {
		_, err = Check(prog)
	}
	if err != nil {
		t.Fatalf("filetime.set_with: %v", err)
	}
}

// These builtins are E097 on each target, and the std functions check.
func TestConfigKtlsAndMapBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, body, imports, use string }{
		{
			"config_get", `let _ = config_get("K");`,
			`import "std/platform";`, `let _ = platform.host().config("K");`,
		},
		{
			"tcp_ktls", `let _ = tcp_ktls(unsafe { __socket_from_fd(3) }, 1, 0, []);`,
			`import "std/tls/handshake"; import "std/tls/ktls";`,
			`let _ = ktls.install(unsafe { __socket_from_fd(3) }, handshake.KernelKeys { transmit: [], receive: [] });`,
		},
		{
			"map_file_unchecked", `let _ = unsafe { map_file_unchecked("p") };`,
			`import "std/filesystem";`, `let _ = unsafe { filesystem.map_unchecked("p") };`,
		},
	} {
		for _, target := range []string{"", "x86-64-linux", "wasm32-wasi-http"} {
			t.Run(tc.builtin+"/"+target, func(t *testing.T) {
				prog, err := parser.Parse("function main(): i32 { " + tc.body + " return 0; }")
				if err != nil {
					t.Fatal(err)
				}
				_, err = CheckTarget(prog, target)
				if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[tc.builtin]) {
					t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[tc.builtin], err)
				}
			})
		}
		t.Run(tc.builtin+"/std", func(t *testing.T) {
			prog, _, err := modload.LoadSource(tc.imports + " function main(): i32 { " + tc.use + " return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	// A call of map_unchecked needs an unsafe block.
	prog, _, err := modload.LoadSource(`import "std/filesystem"; function main(): i32 { let _ = filesystem.map_unchecked("p"); return 0; }`)
	if err == nil {
		_, err = Check(prog)
	}
	if err == nil || !hasCode(err, "E095") {
		t.Fatalf("want E095 with no unsafe block, got %v", err)
	}
}

// A program waits for a source through std/poll.
func TestPollBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`poll([0], 0)`, `poll.wait([0], 0)`},
		{`wasm_poll([3])`, `poll.wait([3], -1)`},
		{`wasm_block(3)`, `poll.wait([3], -1)`},
		{`timer_fd(5)`, `poll.timer(5)`},
		{`wasm_timer_pollable(5i64)`, `poll.timer(5)`},
		{`tcp_pollable(3)`, `poll.socket(3)`},
		{`wasm_pollable_drop(3)`, `poll.timer(5).close()`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/poll\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program uses an io_uring through the driver of std/async.
func TestRingBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`ring_new(8)`, `d.io_uring()`},
		{`ring_ctl(0i64, 1, 0, 0)`, `d.watch(3, reactor.READ)`},
		{`ring_wait(0i64, [0, 0], 0)`, `d.wait_into([0, 0], None)`},
		{`ring_recv(0i64, 0, [0u8])`, `d.recv_into(s, [0u8])`},
		{`ring_send_zc(0i64, 0, [0u8], 0)`, `d.send_zc(s, [0u8], 0)`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/async\";\nimport \"std/reactor\";\nfunction f(s: Socket): () { let d = async.real_driver_io_uring(); let _ = " + tc.wrapper + "; }\nfunction main(): i32 { return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program keeps a set of descriptors through std/reactor.
func TestReactorBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ call, wrapper string }{
		{`reactor_new()`, `reactor.open()`},
		{`reactor_ctl(3, 1, 4, 1)`, `reactor.open().watch(4, reactor.READ)`},
		{`reactor_wait(3, [0, 0], 0)`, `reactor.open().wait([0, 0], 0)`},
	} {
		builtin, _, _ := strings.Cut(tc.call, "(")
		t.Run(builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let _ = "+tc.call+"; return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), StdlibOnlyBuiltins[builtin]) {
				t.Fatalf("want E097 naming %s, got %v", StdlibOnlyBuiltins[builtin], err)
			}
			prog, _, err := modload.LoadSource("import \"std/reactor\";\nfunction main(): i32 { let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}

// A program makes text and bytes through the Builder of std/builder.
func TestBuilderBuiltinsAreStdlibOnly(t *testing.T) {
	for _, tc := range []struct{ builtin, args, wrapper string }{
		{"buf_new", "8", "builder.new(8)"},
		{"buf_free", "h", "b.clear()"},
		{"buf_push", "h, \"a\"", "b.push(\"a\")"},
		{"buf_push_range", "h, \"abc\", 0, 2", "b.push_range(\"abc\", 0, 2)"},
		{"buf_push_byte", "h, 1", "b.push_byte(1)"},
		{"buf_push_bytes_range", "h, t, 0, 1", "b.push_bytes_range(t, 0, 1)"},
		{"buf_push_decimal", "h, 1 as u64", "b.push_decimal(1)"},
		{"buf_push_u64", "h, 1 as u64", "b.push_u64(1)"},
		{"buf_push_mapped", "h, \"a\", t", "b.push_mapped(\"a\", t)"},
		{"buf_push_bytes_mapped", "h, t, t", "b.push_bytes_mapped(t, t)"},
		{"buf_push_filtered", "h, \"a\", t", "b.push_filtered(\"a\", t)"},
		{"buf_push_bytes_filtered", "h, t, t", "b.push_bytes_filtered(t, t)"},
		{"buf_push_expanded", "h, \"a\", t", "b.push_expanded(\"a\", t)"},
		{"buf_push_bytes_expanded", "h, t, t", "b.push_bytes_expanded(t, t)"},
		{"buf_push_base64", "h, t, 0, 1, t", "b.push_base64(t, 0, 1, t)"},
		{"buf_push_base32", "h, t, 0, 1, t", "b.push_base32(t, 0, 1, t)"},
		{"buf_decode_base32", "h, t, 0, 1, t", "b.decode_base32(t, 0, 1, t)"},
		{"buf_len", "h", "b.len()"},
		{"buf_take", "h", "b.take()"},
		{"buf_take_bytes", "h", "b.take_bytes()"},
		{"buf_clear", "h", "b.clear()"},
	} {
		t.Run(tc.builtin, func(t *testing.T) {
			err := checkSource(t, "function main(): i32 { let h: usize = 0; let t: u8[] = [1]; let _ = "+tc.builtin+"("+tc.args+"); return 0; }")
			if err == nil || !hasCode(err, "E097") || !strings.Contains(err.Error(), "from \"std/builder\"") {
				t.Fatalf("want E097 naming std/builder, got %v", err)
			}
			prog, _, err := modload.LoadSource("import \"std/builder\";\nfunction main(): i32 { let b = builder.new(8); let t: u8[] = [1]; let _ = " + tc.wrapper + "; return 0; }")
			if err == nil {
				_, err = Check(prog)
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.wrapper, err)
			}
		})
	}
}
