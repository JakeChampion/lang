package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfHostAmbientEffectDifferentialX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("ambient differential runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	nativeBin := buildFernCLIBin(t)
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const tail = `
    return http.ok("");
}
function main(): i32 { return 0; }
`
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "direct",
			src: `import "std/http";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    eprint("hit");` + tail,
			want: []string{"3:1 handle eprint log"},
		},
		{
			name: "through a helper",
			src: `import "std/http";
import "std/platform";
function helper(): () { eprint("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    helper();` + tail,
			want: []string{"4:1 handle eprint log"},
		},
		{
			name: "one per capability, in vocabulary order",
			src: `import "std/clock";
import "std/http";
import "std/platform";
import "std/process";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let a: i64 = clock.unix_millis();
    match (process.variable("HOME")) { Some(v) => { }, None => { } }` + tail,
			want: []string{"5:1 handle env env", "5:1 handle now_unix_ms now"},
		},
		{
			name: "the bag by type, in any position",
			src: `import "std/http";
import "std/platform";
import "std/rand";
function route(bag: platform.Platform, req: HttpRequest): HttpResponse {
    let c: i32 = rand.next_i32();` + tail,
			want: []string{"4:1 route random_i32 random"},
		},
		{
			name: "through the bag",
			src: `import "std/http";
import "std/platform";
function helper(plat: platform.Platform): () { plat.log("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    helper(plat);
    let a: i64 = plat.now().sec;` + tail,
			want: nil,
		},
		{
			name: "a fan-out that waits on its scheduler",
			src: `import "std/http";
import "std/platform";
import "std/fetch";
import "std/async";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let calls: async.Future[Result[HttpResponse, fetch.FetchError]][] = [
        async.spawn(() => plat.http(fetch.get("https://example.com/"))),
        async.spawn(() => plat.http(fetch.get("https://example.org/"))),
    ];
    let all: Option[Result[HttpResponse, fetch.FetchError][]] = async.wait(async.gather(calls));` + tail,
			want: nil,
		},
		{
			name: "a method reached by a method call",
			src: `import "std/http";
import "std/platform";
struct Sock { fd: i32 }
function (s: Sock) close(): i32 { eprint("closing"); return s.fd; }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let s: Sock = Sock { fd: 3 };
    let n: i32 = s.close();` + tail,
			want: []string{"5:1 handle eprint log"},
		},
		{
			name: "an array method named like a method on another type",
			src: `import "std/http";
import "std/platform";
import "std/array";
struct Sock { fd: i32 }
function (s: Sock) join(sep: string): i32 { eprint("joining"); return s.fd; }
function names(): string[] { return ["a", "b"]; }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let text: string = names().join(",");
    let parts: string[] = ["c"];
    let more: string = parts.join(";");` + tail,
			want: nil,
		},
		{
			name: "a local named like a method",
			src: `import "std/http";
import "std/platform";
struct Sock { fd: i32 }
function (s: Sock) close(): i32 { eprint("closing"); return s.fd; }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let close: i32 = 3;
    let n: i32 = close + 1;` + tail,
			want: nil,
		},
		{
			name: "a local named like a function",
			src: `import "std/http";
import "std/platform";
function noisy(): i32 { eprint("hit"); return 1; }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let noisy: i32 = 2;
    let n: i32 = noisy + 1;` + tail,
			want: nil,
		},
		{
			name: "a std local named like an entry function",
			src: `import "std/http";
import "std/platform";
function mid(): () { eprint("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let h: HttpResponse = http.ok("");
    h.headers.set("X-Mode", "Plain");` + tail + `function run(): () { mid(); }
`,
			want: nil,
		},
		{
			name: "a nested function named like a function",
			src: `import "std/http";
import "std/platform";
function noisy(): () { eprint("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    function noisy(): () {}
    noisy();` + tail,
			want: nil,
		},
		{
			name: "a nested function's own effects",
			src: `import "std/http";
import "std/platform";
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    function helper(): () { eprint("hit"); }
    helper();` + tail,
			want: []string{"3:1 handle eprint log"},
		},
		{
			name: "a free function spelled like a bag method",
			src: `import "std/http";
import "std/platform";
function log(msg: string): () { eprint(msg); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    plat.log("hit");` + tail,
			want: nil,
		},
		{
			name: "a method spelled like a bag method on another type",
			src: `import "std/http";
import "std/platform";
struct Sink { n: i32 }
function (s: Sink) log(msg: string): () { eprint(msg); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    plat.log("hit");` + tail,
			want: nil,
		},
		{
			name: "a method reached on a typed receiver",
			src: `import "std/http";
import "std/platform";
struct Sink { n: i32 }
function (s: Sink) log(msg: string): () { eprint(msg); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let s: Sink = Sink { n: 1 };
    s.log("hit");` + tail,
			want: []string{"5:1 handle eprint log"},
		},
		{
			name: "an array receiver method reached on a typed receiver",
			src: `import "std/http";
import "std/platform";
function (arr: i32[]) noisy(): () { eprint("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    let xs: i32[] = [1];
    xs.noisy();` + tail,
			want: []string{"4:1 handle eprint log"},
		},
		{
			name: "a same-named method on another type is not the platform's",
			src: `import "std/http";
import "std/platform";
struct Logger { n: i32 }
function (l: Logger) log(m: string): () { eprint(m); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    plat.log("hit");` + tail,
			want: nil,
		},
		{
			name: "a method reached on a typed receiver two calls from the handler",
			src: `import "std/http";
import "std/platform";
struct Sink { n: i32 }
function (s: Sink) log(msg: string): () { eprint(msg); }
function inner(): () { let s: Sink = Sink { n: 1 }; s.log("hit"); }
function outer(): () { inner(); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    outer();` + tail,
			want: []string{"7:1 handle eprint log"},
		},
		{
			name: "a same-named method on another type two calls from the handler",
			src: `import "std/http";
import "std/platform";
struct Quiet { n: i32 }
struct Loud { n: i32 }
function (q: Quiet) say(m: string): () {}
function (l: Loud) say(m: string): () { eprint(m); }
function inner(): () { let q: Quiet = Quiet { n: 1 }; q.say("hit"); }
function outer(): () { inner(); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    outer();` + tail,
			want: nil,
		},
		{
			name: "two handlers that share a helper with a typed receiver",
			src: `import "std/http";
import "std/platform";
struct Quiet { n: i32 }
struct Loud { n: i32 }
function (q: Quiet) say(m: string): () {}
function (l: Loud) say(m: string): () { eprint(m); }
function shared(): () { let q: Quiet = Quiet { n: 1 }; q.say("hit"); }
function first(req: HttpRequest, plat: platform.Platform): HttpResponse {
    shared();
    return http.ok("");
}
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    shared();` + tail,
			want: nil,
		},
		{
			name: "a function without a bag",
			src: `function helper(): i32 { eprint("hit"); return 0; }
function main(): i32 { return helper(); }
`,
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			nativeOut, nativeErr := exec.Command(nativeBin, "-check", src).CombinedOutput()
			shOut, shErr := exec.Command(driverBin, "-check", src, stdlib).CombinedOutput()
			want := strings.Join(tc.want, "; ")
			if got := strings.Join(e080Sites(string(nativeOut)), "; "); got != want {
				t.Errorf("native E080 = [%s], want [%s]\n%s", got, want, nativeOut)
			}
			if got := strings.Join(e080Sites(string(shOut)), "; "); got != want {
				t.Errorf("self-host E080 = [%s], want [%s]\n%s", got, want, shOut)
			}
			if (nativeErr == nil) != (shErr == nil) {
				t.Errorf("verdicts differ: native err=%v, self-host err=%v\nnative:\n%s\nself-host:\n%s", nativeErr, shErr, nativeOut, shOut)
			}
			if tc.want == nil && (nativeErr != nil || shErr != nil) {
				t.Errorf("a clean program was refused:\nnative:\n%s\nself-host:\n%s", nativeOut, shOut)
			}
		})
	}
}

func e080Sites(out string) []string {
	var sites []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "error[E080]") {
			continue
		}
		pos := "<no position>"
		if i := strings.Index(line, ": error[E080]"); i >= 0 {
			head := line[:i]
			parts := strings.Split(head, ":")
			if len(parts) >= 2 {
				pos = parts[len(parts)-2] + ":" + parts[len(parts)-1]
			}
		}
		handler := between(line, "handler `", "`")
		builtin := between(line, "reaches `", "`")
		capability := between(line, "` (`", "`)")
		sites = append(sites, pos+" "+handler+" "+builtin+" "+capability)
	}
	return sites
}

func between(s, open, close string) string {
	i := strings.Index(s, open)
	if i < 0 {
		return ""
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		return ""
	}
	return rest[:j]
}
