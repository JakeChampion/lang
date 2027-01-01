package e2eharness

func ReactorSignalProbe(mode string) string {
	deliver := `import "std/process";
function deliver(): i32 {
    let p = process.run_text("/bin/sh", ["-c", "kill -USR1 $PPID"], "");
    return p.exit_code;
}
`
	if mode == "native" {
		deliver = `import "std/clock";
function deliver(): i32 {
    let Ok(forked) = process.fork() else { return 1; };
    let process.InParent(child) = forked else {
        let _ = process.exec("/bin/sh", ["-c", "kill -USR1 $PPID"]);
        exit(1);
    };
    let Ok(process.Exited(0)) = process.wait_for(child) else { return 2; };
    return 0;
}

function watcher(port: i32): i32 {
    let d: async.RealDriver = async.real_driver();
    if (d.watch_parent().is_err()) { return 1; }
    let got: i32[] = d.wait(2, Some(time.duration_millis(10000)));
    if (got.len() < 2 || got[0] != 0 - 15 || got[1] != 1) { return 2; }
    match (net.connect(net.socket_addr(net.ipv4_loopback(), port))) { Ok(fd) => { net_close(fd); return 0; }, Err(e) => { return 3; } }
    return 3;
}

function parent_exit(drv: async.RealDriver): i32 {
    let ln: Socket = match (net.listen_with(0, net.listen_options())) { Ok(fd) => fd, Err(e) => { return 1; } };
    let port: i32 = net_port(ln);
    let Ok(forked) = process.fork() else { return 2; };
    let process.InParent(child) = forked else {
        if let Ok(process.InChild()) = process.fork() { exit(watcher(port)); }
        clock.sleep_millis(1000 as i64);
        exit(0);
    };
    let Ok(process.Exited(0)) = process.wait_for(child) else { return 2; };
    if (drv.watch(ln.fd, reactor.READ).is_err()) { return 3; }
    let got: i32[] = drv.wait(2, Some(time.duration_millis(15000)));
    if (got.len() < 2 || got[0] != ln.fd) { return 4; }
    match (net.accept(ln)) { Ok(fd) => { net_close(fd); }, Err(e) => { return 5; } }
    drv.unwatch(ln.fd);
    net_close(ln);
    return 0;
}
`
	}
	if mode == "wasm" {
		deliver = ""
	}
	body := `    if (drv.watch_signal(signal.sigusr1()).is_err()) { return fail(2); }
    if (drv.wait(2, Some(time.duration_millis(20))).len() != 0) { return fail(3); }
    if (deliver() != 0) { return fail(4); }
    let got: i32[] = drv.wait(2, Some(time.duration_millis(2000)));
    if (got.len() < 2 || got[0] != -signal.sigusr1().number() || got[1] != 1) { return fail(5); }
    if (drv.wait(2, Some(time.duration_millis(20))).len() != 0) { return fail(6); }
    if (deliver() != 0) { return fail(4); }
    got = drv.wait(2, Some(time.duration_millis(2000)));
    if (got.len() < 2 || got[0] != -signal.sigusr1().number()) { return fail(7); }
    drv.unwatch_signal(signal.sigusr1());
    if (drv.watch_signal(signal.sigusr1()).is_err()) { return fail(9); }
    drv.unwatch_signal(signal.sigusr1());
`
	imports := `import "core/int";
import "std/async";
import "std/errno";
import "std/reactor";
import "std/result";
import "std/signal";
import "std/time";
`
	switch mode {
	case "native":
		body += `    if (parent_exit(drv) != 0) { return fail(12); }
`
		imports += NetImports + `import "std/process";
`
		deliver += NetCalls
	case "interp":
		body += `    if (drv.watch_parent().is_err()) { return fail(12); }
`
	case "wasm":
		body = `    if (refused(drv.watch_signal(signal.sigusr1())) != 58) { return fail(1); }
    if (refused(drv.watch_parent()) != 58) { return fail(12); }
`
	}
	return imports + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}
` + deliver + `

function refused(r: Result[(), IoError]): i32 {
    return match (r) { Ok(_) => 0, Err(e) => errno.of(e) };
}

function main(): i32 {
    let drv: async.RealDriver = async.real_driver();
` + body + `    if (drv.close() != 0) { return fail(11); }
    print("ok");
    return 42;
}
`
}
