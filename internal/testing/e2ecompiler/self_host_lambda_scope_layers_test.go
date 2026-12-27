package e2ecompiler

import "testing"

// A lambda reads the names of each scope around it: a parameter of the lambda
// around it, a local of the function, and a name that hides a module.
func TestSelfHostLambdaReadsEachScopeAroundIt(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `import "std/base64";

function apply(f: (i32) => i32, v: i32): i32 {
  return f(v);
}

function wide(f: (i64) => i64): i64 {
  return f(1);
}

function main(): i32 {
  let n: i32 = 2;
  let outer = (f: (i32) => i32, base64: i32[]): i32 => {
    let twice = (x: i32): i32 => f(f(x));
    return apply((x: i32): i32 => twice(x) + base64.len() + n, 1);
  };
  let got = outer((x: i32): i32 => x * 3, [7, 8]);
  let big = wide((n: i64): i64 => {
    let inner = (k: i64): i64 => k + n + 5000000000;
    return inner(1);
  });
  if (big != 5000000002) {
    return 1;
  }
  return got - 13;
}
`)
}
