# Shared cleanup tails

Status: [record] a design that the first measurement stopped. The code is not different.

## The result

The first step of this design was a count of the gain, and the count is small.
An estimate on the assembly of the program below joins each group of exits that end in the same instructions.
It saves 19,914 of 529,440 instructions: 3.8%.
In `x509.parse` it saves 1%.

The release code is not at the ends of the functions.
It is on paths in the middle of a function, and each path jumps to a different place after its releases.
Such paths have no common tail to share.

The size comes from the form of one release, not from the count of copies.
Each release is about 12 instructions in line: a test of the pointer, two tests of the count, and a decrement or a call.
A smaller form of one release is a different change, and it changes the count of instructions that run, which the perf baselines pin.

The work stopped here. The design below stays as the record.

## The problem

A function that returns early releases each value that it owns at that point.
The compiler emits that release code again at each exit.
A function with many exits and many owned values gets a copy of almost the same code at each exit.

The measurements are from a program of 10 lines that imports `std/fetch`, compiled for `x86-64-linux` on 2026-11-30.

| Measure | Value |
| --- | ---: |
| Instructions in the assembly | 577,012 |
| Calls | 22,233 |
| Calls that release a value (`__fern_box_dec`, `__fern_str_free`, `__sem_release_*`, `__sem_drop_*`) | 12,747 |
| Share of the calls that release a value | 57% |

`x509.parse` is the largest function.
It has 33,414 instructions.
1,309 of its 1,986 calls are `__fern_box_dec`, and 281 are `__fern_str_free`.
The function uses `?` on each field of a certificate, and each `?` is an exit that releases the fields before it.

The limits of the inliner are not the cause.
`seminline.fern` already limits a caller to 1,500 instructions, or 6,000 when a splice saves a box.

## The cost

- Size of the binary. The three largest functions are 14% of the assembly of that program.
- Compile time. The backend allocates registers and emits code for each copy.
- Instruction cache at run time. The copies are cold code between hot code.

## The design

Two exits that release the same values in the same order can share one block.
Exit A owns `a`, `b` and `c`. Exit B owns `a` and `b`.
With a fixed order of release, the code for exit A is `release c` and then the code for exit B.
So each exit jumps into one chain of releases, at the point for the values that it owns.
Rust calls this form a drop ladder.

1. **A fixed order.** Each exit releases its values in the reverse order of their definitions. Two exits then agree on the order of the values that the two own.
2. **One chain for each function.** The pass builds the chain from the exits. An exit whose values are a prefix of the values of a longer exit jumps into the chain of that exit.
3. **The result.** Each exit puts its result in one value, and the end of the chain returns that value. The value is a block parameter of the chain, so that no exit needs a copy of the return.
4. **A fallback.** An exit whose values are not a prefix of another exit keeps its own code. The pass makes the code smaller, and it does not have to share each exit.

## Where the pass goes

The pass needs the release operations, so it runs after the physical lowering of the reference counts (`ssarc.fern`).
It must run before register allocation, so that the backend does the work one time for each shared block.
The IR is the same for each target, so each backend gets the change.

## What can go wrong

- **The certifier.** `rccertify.fern` proves that each path releases what it owns. A shared block has more than one predecessor. The certifier must accept the join, or the pass must run after the certifier. This is the first question to answer.
- **The order of release.** A program can observe the order through `Drop`. The order in each exit today is the order that the lowering chose. A fixed order must be the same order, or the change is a change to the language.
- **Reuse.** Perceus reuse takes the memory of a value that an exit releases (`docs/SELFHOST-PERCEUS-REUSE.md`). A release that moves to a shared block must not hide a reuse.
- **The baselines.** The `.text` rows of `.github/perf-baseline.txt` and the emitted-size rows go down. The `.ir` rows can go up by one jump for each exit.
- **Debug lines.** A shared block has one source line. A backtrace through a release then names the line of one exit.

## How to measure it

- The count of instructions and of release calls for the `std/fetch` program, before and after.
- `scripts/perf-bench` for the `.text`, `.ir` and `.dr` rows.
- The instruction count of one compile with `callgrind`, as `docs/COMPILER-PERFORMANCE.md` describes.

## The steps

1. Count how many exits of the compiler and of the standard library have values that are a prefix of another exit. That number is the largest possible gain. If it is small, stop.
2. Answer the certifier question on one function by hand.
3. Write the pass behind a debug switch, with a differential test: each program does the same with the pass and without it.
4. Turn the pass on, and pin the baselines in that pull request.
