package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A dyn value is the address of a box. A handle is a number, so its widening
// to a dyn value makes a box for it.
const dynHandleSrc = `import "std/i32";
import "std/io";
` + e2eharness.NetImports + e2eharness.NetCalls + `
trait Numbered { function (self: Self) number(): i32; }
struct Fixed { v: i32 }

impl Numbered for Reader { function (self: Self) number(): i32 { return self.fd + 10; } }
impl Numbered for Writer { function (self: Self) number(): i32 { return self.fd + 20; } }
impl Numbered for Socket { function (self: Self) number(): i32 { return if (self.fd >= 0) { 400 } else { 0 }; } }
impl Numbered for Fixed { function (self: Self) number(): i32 { return self.v; } }

function number_of(d: dyn Numbered): i32 { return d.number(); }

function main(): i32 {
  let s: Socket = net_listen_any(0);
  let total: i32 = number_of(io.stdin()) + number_of(io.stdout()) + number_of(s) + number_of(Fixed { v: 1000 });
  let held: dyn Numbered[] = [io.stdin(), Fixed { v: 2000 }, io.stdout()];
  for d in held {
    total += d.number();
  }
  let back: i32 = match (held[2] as? Writer) { Some(w) => w.fd, None => 50000 };
  let other: i32 = match (held[0] as? Writer) { Some(w) => 60000, None => 10000 };
  net_close(s);
  print((total + back + other).to_string());
  return 0;
}
`

func TestSelfHostDynHandle(t *testing.T) {
	runSocketProgram(t, dynHandleSrc, "13463\n")
}

const dynNarrowIntSrc = `import "std/i32";

trait Numbered { function (self: Self) number(): i32; }
impl Numbered for u16 { function (self: Self) number(): i32 { return self as i32 + 1; } }
impl Numbered for i16 { function (self: Self) number(): i32 { return self as i32 + 2; } }

function number_of(d: dyn Numbered): i32 { return d.number(); }

function main(): i32 {
  let low: i16 = -300;
  print((number_of(65000u16) + number_of(low)).to_string());
  return 0;
}
`

func TestSelfHostDynNarrowInteger(t *testing.T) {
	runSocketProgram(t, dynNarrowIntSrc, "64703\n")
}
