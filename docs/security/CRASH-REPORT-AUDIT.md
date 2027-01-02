# Abort, signal and crash report audit

Status: [reference] audit record for [SEC-021](https://github.com/JakeChampion/lang/issues/13523).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).

The record reads the native failure paths as they stand: the aborts the runtime raises, the fault handler, and the backtrace walk.
It names what each path does, what it must not do, the tests that pin each rule, and the gaps.
It changes one thing, which the last section records.

## The report path

Every fatal condition ends in `__fern_report` (`emit_report` in `compiler/asm_ir.fern`, the same name on arm64).
The caller hands it the exit status, the cause line, and its length.
It writes the cause line to descriptor 2 with one `write` system call.
With the backtrace on, it continues into `__fern_bt_exit`, which writes `backtrace:` and one line per frame and exits.

A line has the address and the name of the function that holds it.
The helper `__fern_frame_name` reads the name from a table in the read-only data, which the program cannot change.

With the backtrace off (`-backtrace=false` or `FERN_BACKTRACE=0`), it exits at once.

Every step is a register move, a stack buffer of 192 bytes, a read of the table, or a system call.
No step allocates, takes a lock, or calls back into the program.

The cause lines live in `compiler/aborts.fern`: array index, string index, slice range, stack overflow, stack mapping, stack guard, allocation size, out of memory, and map failure.
The bounds and allocation aborts exit with status 134.
`docs/security/BOUNDS-AUDIT.md` pins the abort of every checked path on x86-64, arm64, and Wasm.

## The fault handler

Startup maps a 64 KiB alternate signal stack and installs `__fern_segv` for `SIGSEGV`, `SIGILL` and `SIGBUS` with `SA_ONSTACK`, `SA_SIGINFO`, and `SA_RESTORER`.
A refused install of any of the three stops startup with `fern: could not install the fault handler`.
Darwin installs it for `SIGSEGV` and `SIGBUS` alone, because a wild read raises `SIGBUS` there.

The handler reads the fault address from the signal information.
A fault inside the 1 MiB guard of the runtime's own stack is a stack overflow.
The runtime always has a stack of its own when the handler runs, because startup stops the program when that mapping fails ([STACK-GUARD.md](STACK-GUARD.md)).

The handler then builds a frame record on the alternate stack from the context's frame pointer and return address.
It enters the report path with `fern: stack overflow` and status 134.

Any other fault resets the disposition to the default and returns.
The instruction faults again, and the kernel ends the process with a bare `SIGSEGV`.
`TestSelfHostStackOverflow` pins all three outcomes on both targets: the overflow report, a million-deep control, and a bare fault from a wild read.

The handler blocks all the signals it handles while it runs, and it does not set `SA_NODEFER` or `SA_RESETHAND`.
A second fault inside the handler is then blocked, so the kernel ends the process with the default action of that signal.
There is no recursion and no second report.
A fault on the alternate stack itself has the same outcome.

On Linux the handler sends a `SIGILL` or a `SIGBUS` to its own path.
When the kernel raised the signal, the handler builds a frame record from the context, as the overflow path does.
It enters the report path with `fern: illegal instruction` or `fern: bus error`, and the backtrace follows.
A negative status marks the report, so after the walk the report resets the three signals to the default action and returns from the handler.

The faulting instruction runs again, and the process ends by the same signal.
So a parent, a debugger, or a fault test sees the signal it expects. A BTI or a PAC fault is such a signal.

A signal that another process sent (`si_code` at or below zero) writes no cause line, because no instruction faulted.
That path exits with 128 plus the signal number, as a shell reports a death by that signal.
The handler does not send the signal again with `kill`.
That call can signal other processes, and every program's seccomp allowlist then holds it.

## The backtrace walk

`__fern_bt_exit` walks the frame-pointer chain from the current frame.
On x86-64 `__fern_unwind_step` takes each step from the unwind table of the image, and uses the chain for code with no entry there.
A step from the table obeys the same limits. The next frame must be above the frame before it, 8-byte aligned, and not above the top.
The table is read-only data, and the helper reads the stack only between the current frame and the top.

The startup code keeps the first stack pointer of the process in the word above the top.
The helper finds the program headers from it, through the auxiliary vector.

It stops after 64 frames.
It also stops at a frame pointer below the stack pointer, or not 8-byte aligned, and at a return address below 64 KiB.
It stops at a frame pointer at or above the application stack's top.
It stops at a frame pointer that is not above the frame before it. So a record whose saved frame pointer is itself, or points back down the stack, prints once.

The top is the stack pointer after the startup switch, stored in `__fern_stack_top`.
A shared object runs on its caller's stack. Each export wrapper stores its own frame address there on entry, so the walk ends at the wrapper.

The first frame of a walk is the reporter's own record and is not checked against the top.
The overflow handler builds that record on the alternate signal stack, which the kernel can map above the application stack.
It leaves the faulting stack pointer in `__fern_bt_floor`, and the walk takes that as the lower bound of the frames after the first.
Under `-harden` on arm64 the walk strips the pointer authentication code from each return address before it prints it.

## What the tests pin

| Rule | Test |
|---|---|
| Every abort cause line and exit status on x86-64 and arm64 | `TestSelfHostAbortReportsX86_64`, `TestSelfHostAbortReportsArm64` |
| The frames of an abort name the caller chain | `TestSelfHostAbortBacktraceX86_64`, `TestSelfHostAbortBacktraceArm64`, `TestSelfHostAbortHelperFrameAgrees` |
| The name of each frame agrees with the symbol table, and the switches that drop the names keep the report | `TestSelfHostAbortBacktraceX86_64`, `TestSelfHostAbortBacktraceArm64`, `TestSelfHostBacktraceNames` |
| A frameless function is in the report, and so are its callers | `TestSelfHostAbortBareFrameX86_64` |
| A function that makes its frame on one path only is in the report | `TestSelfHostBacktraceSplitFrameX86_64` |
| The walk off leaves the cause line alone | `TestSelfHostAbortBacktraceOffX86_64`, `TestSelfHostAbortBacktraceOffArm64` |
| Stack overflow, a deep control, and an unrelated fault | `TestSelfHostStackOverflow` |
| A stack mapping or a guard the kernel refuses stops startup before `main` | `TestSelfHostStackMapDenial`, `TestSelfHostStackGuardDenial` (`docs/security/STACK-GUARD.md`) |
| A frame pointer above the stack top ends the walk, and the report keeps its cause line and status 134 | `TestSelfHostAbortBacktraceCorruptFrame`, on x86-64 and arm64 under QEMU |
| A frame record that names itself as the frame before it prints once | `TestSelfHostAbortBacktraceCorruptFrame`, the `loop-frame` case, on x86-64 and arm64 under QEMU |
| An abort in a shared object prints the Fern frames and stops at the export wrapper | `TestSharedLibX86AbortBacktrace`, `TestArm64SharedLibAbortBacktrace` |
| An overflow report walks past the handler's record into the application stack | `TestSelfHostStackOverflow` requires two frames or more |
| The sanitizer's use-after-free report carries a backtrace | `TestSelfHostSanitizeReportCarriesBacktrace` |
| A `SIGILL` writes its cause and a backtrace and ends by `SIGILL` on both targets, a `SIGBUS` does the same on x86-64, and a sent `SIGBUS` exits 135 with no report | `TestSelfHostFatalSignalReport` |
| A `SIGILL` inside the `SIGSEGV` handler, or a `SIGSEGV` inside the `SIGILL` handler, ends the process by the second signal with no report | `TestSelfHostFatalSignalReport`, on x86-64 and arm64 under QEMU |

## Gaps

| Gap | Consequence |
|---|---|
| A corrupt frame pointer inside the stack range | The walk prints whatever the frame holds and stops at the first failed check: a frame pointer that does not climb, an unaligned one, or a return address below 64 KiB. A chain of words that climbs through the stack prints up to 64 lines. It cannot fault, because every address it reads is inside the mapped stack |
| A frame the backend turned into a tail jump, or an x86-64 function that needs no frame pointer | The walk cannot see it; `docs/security/ABI-AUDIT.md` records both rules |
| A real `SIGBUS` on arm64 | QEMU user mode does not enforce alignment, so the arm64 test covers the sent signal alone |
| A report from a thread | The runtime has one context, so no second thread exists to report |

## Changes in this record

The walk had no upper bound.
A frame pointer above the stack, which a corrupted frame or a foreign caller can leave, made the walk read unmapped memory.
On the overflow path that fault reached the handler with `SIGSEGV` blocked.
On the abort path it re-raised as a bare `SIGSEGV`.
In both cases the report lost its status.

The startup switch now stores the stack top, and the walk stops there.
The corrupt-frame test shows the old outcome against the previous compiler and the report against this one.
Against the previous compiler, the patched build on each target ended by signal with no exit status, and both controls passed.
With this change, both patched builds exit 134 with the cause line and `backtrace:`.
The walk prints at most the one frame below the corrupt pointer.

The walk had no upper bound in a shared object, and the overflow handler dropped the bound for its report.
A corrupt frame pointer above the stack then faulted inside the walk.
Each export wrapper now records its frame as the stack top on entry.
The handler keeps the top and leaves the faulting stack pointer as the floor of the frames after its record.
The walk checks the top on every frame after the first, so a report ends at the wrapper or at the stack top.

The handler blocked only the signal that it handled.
A `SIGILL` inside the `SIGSEGV` handler then entered the handler again.
That second entry wrote an illegal instruction report for a fault in the runtime.
The handler now blocks `SIGSEGV`, `SIGILL` and `SIGBUS` on Linux, and `SIGSEGV` and `SIGBUS` on Darwin.
The nested fault tests show the second report against the previous compiler and a bare death by signal against this one.

## Commands

```
go test ./internal/testing/e2ecompiler -run 'TestSelfHostAbortBacktraceCorruptFrame$|TestSelfHostAbort|TestSelfHostStackOverflow$'
```

Host: Linux 6.18.44-fc-v165, Intel(R) Xeon(R) Processor @ 2.80GHz, Go go1.27.3, QEMU 8.2.2, wasmtime 46.0.1.
