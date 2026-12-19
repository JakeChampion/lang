package e2ecompiler

import (
	"testing"
)

const forinBinderDecl = `@noinline function rt(s: string): string { return s; }
function mkstr(a: string): string { return rt(a) + "-long-enough-to-heap-allocate"; }
function churn(i: i32): i32 { let a: string[] = [mkstr("c"), mkstr("d")]; return a[0].len() + a[1].len(); }
function keepstr(x: string): i32 { return x.len(); }
@noinline function stash(x: string): string { return x; }
`

const forinBinderChurnMain = `
function main(): i32 {
    let acc: i32 = 0; let i: i32 = 0; let bad: i32 = 0;
    while (i < 200) { let r: i32 = round(i); if (r < 0) { bad = bad + 1; } acc = acc + r; i = i + 1; }
    if (bad > 0) { return 100; }
    if (__rc_underflow_count() != 0) { return 99; }
    return acc % 83;
}`

func forinBinderCases() []arrenumShareCase {
	plain := "\nfunction main(): i32 { let acc: i32 = 0; let i: i32 = 0; " +
		"while (i < 100) { acc = acc + round(i); i = i + 1; } " +
		"if (__rc_underflow_count() != 0) { return 99; } return acc % 83; }\n"
	return []arrenumShareCase{
		{
			name: "forin_len_read",
			src: `@noinline function rt(s: string): string { return s; }
function mkstr(a: string): string { return rt(a) + "!"; }
function round(i: i32): i32 {
    let names: string[] = [mkstr("a"), mkstr("b")];
    let t: i32 = 0;
    for s in names { t = (t + s.len()) % 101; }
    return t;
}` + plain,
			want: 68,
		},
		{
			name: "indexed_read_unchanged",
			src: `@noinline function rt(s: string): string { return s; }
function mkstr(a: string): string { return rt(a) + "!"; }
function round(i: i32): i32 {
    let names: string[] = [mkstr("a"), mkstr("b")];
    let t: i32 = 0;
    let j: i32 = 0;
    while (j < names.len()) { t = (t + names[j].len()) % 101; j = j + 1; }
    return t;
}` + plain,
			want: 68,
		},
		{
			name: "binder_scalar_call_arg",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let names: string[] = [mkstr("a"), mkstr("b")];
    let t: i32 = 0;
    for s in names { t = t + keepstr(s); }
    let junk: i32 = churn(i);
    if (t < 20) { return 0 - 1; }
    return (t + junk) % 101;
}` + forinBinderChurnMain,
			want: 65,
		},
		{
			name: "refused_binder_escapes_local",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let want: i32 = mkstr("a").len();
    let names: string[] = [mkstr("a"), mkstr("b")];
    let keep: string = "";
    for s in names { keep = s; }
    let junk: i32 = churn(i);
    if (keep.len() != want) { return 0 - 1; }
    return (keep.len() + junk) % 101;
}` + forinBinderChurnMain,
			want: 72,
		},
		{
			name: "refused_binder_bound_local",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let want: i32 = mkstr("a").len();
    let names: string[] = [mkstr("a"), mkstr("b")];
    let last: string = "";
    for s in names { let t2: string = s; last = t2; }
    let junk: i32 = churn(i);
    if (last.len() != want) { return 0 - 1; }
    return (last.len() + junk) % 101;
}` + forinBinderChurnMain,
			want: 72,
		},
		{
			name: "refused_binder_into_container",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let want: i32 = mkstr("a").len();
    let names: string[] = [mkstr("a"), mkstr("b")];
    let out: string[] = [];
    for s in names { out = out.append(s); }
    let junk: i32 = churn(i);
    if (out[0].len() != want) { return 0 - 1; }
    return (out.len() + junk) % 101;
}` + forinBinderChurnMain,
			want: 33,
		},
		{
			name: "refused_binder_returned",
			src: forinBinderDecl + `function grab(i: i32): string {
    let names: string[] = [mkstr("a"), mkstr("b")];
    for s in names { return s; }
    return mkstr("z");
}
function round(i: i32): i32 {
    let want: i32 = mkstr("a").len();
    let g: string = grab(i);
    let junk: i32 = churn(i);
    if (g.len() != want) { return 0 - 1; }
    return (g.len() + junk) % 101;
}` + forinBinderChurnMain,
			want: 72,
		},
		{
			name: "refused_call_launders_binder",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let want: i32 = mkstr("a").len();
    let names: string[] = [mkstr("a"), mkstr("b")];
    let kept: string = "";
    for s in names { kept = stash(s); }
    let junk: i32 = churn(i);
    if (kept.len() != want) { return 0 - 1; }
    return (kept.len() + junk) % 101;
}` + forinBinderChurnMain,
			want: 72,
		},
		{
			name: "binder_shadows_array",
			src: forinBinderDecl + `function round(i: i32): i32 {
    let names: string[] = [mkstr("a"), mkstr("b")];
    let t: i32 = 0;
    for names in names { t = (t + names.len()) % 101; }
    let junk: i32 = churn(i);
    return (t + junk) % 101;
}` + forinBinderChurnMain,
			want: 65,
		},
	}
}

func TestSelfHostForInStrArrBinderX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")

	for _, tc := range forinBinderCases() {
		t.Run(tc.name, func(t *testing.T) {
			asm := hevCompile(t, runner, driverBin, tc.src, []string{"FERN_LEAKCHECK=1"})
			progBin := buildBin(t, gcc, dir, "forinbinder_"+tc.name, asm)
			stderr, exit := hevRun(t, runner, progBin)
			if exit != tc.want {
				t.Fatalf("%s exited %d, want %d (99 = rc underflow; 100 = a value read back "+
					"wrong, i.e. an over-release; 139 = it read freed memory)", tc.name, exit, tc.want)
			}
			summary := leakSummaryLine(stderr)
			if summary == "" {
				t.Fatalf("%s: no leakcheck summary", tc.name)
			}
			var allocs, frees, live int64
			if _, err := fmtSscan(summary, &allocs, &frees, &live); err != nil {
				t.Fatalf("%s: parse %q: %v", tc.name, summary, err)
			}
			if allocs == 0 {
				t.Fatalf("%s allocated nothing — the probe is not exercising the path", tc.name)
			}
			if live != 0 || allocs != frees {
				t.Errorf("%s: %s — must balance at live_bytes 0", tc.name, summary)
			}
		})
	}
}
