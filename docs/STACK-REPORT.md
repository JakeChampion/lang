# The stack report

Status: [reference] shipped.

`fern -stack-report FILE.fern` prints the largest stack that a program can
use. It runs nothing. Use it for a kernel, for an interrupt handler, and for
each program whose stack has no guard page (`docs/security/STACK-GUARD.md`).

```
$ fern -target arm64-kernel -ram 0x40200000,126M -stack-report kernel.fern
_start: 48 bytes
        16  main
        32  poll
interrupt handler __fern_vector_irq: 608 bytes
       576  __fern_vector_irq
        32  on_irq
```

The report has a part for each root. The first line of a part has the name of
the root and its bytes. The next lines have the deepest path of calls. Each
line has the bytes that a function puts on the stack before the next call.

## The check

`-stack-limit SIZE` makes the report a check. The exit code is 1 in these
conditions:

- A root needs more than SIZE bytes. A handler runs on the stack of the code
  that it interrupts, so the check adds the bytes of all handlers to each
  other root.
- The program has a recursion with no bound.
- The program calls a function that is not in the program, such as a
  function of a C library.

`-stack-bounds FILE` gives the bounds of the recursions. Each line
starts with the largest number of calls that run at the same time. The names
of all the functions of one recursion follow. A `#` starts a comment. Write the reason for the
bound there.

```
40 parse_item parse_list  # the parser refuses a list below level 20
```

If a new function joins the recursion, the line does not have its name, and
the check fails. A line can have the name of a function that is not in the
recursion.

## The rules

`compiler/stackuse.fern` reads the assembly that the compiler emits. Thus the
report has the code after all optimisations. It has the routines of the
runtime too.

### Roots

The roots are the start of the program, each exported function, and each
`@interrupt` handler. A routine whose address the runtime gives to the system
is a root too. An x86-64 handler has 64 bytes more, for the registers and the
error code that the CPU puts on the stack.

### Calls through a pointer

A call through a pointer can reach each function whose address the program
takes. A call through a `dyn` tests the type and calls the method directly.
Such a call reaches only the methods of the types that become that `dyn`.

### Recursions

The functions of a recursion are the functions that call each other. With a
bound of N calls, the report counts the largest frame of the recursion N - 1
times. It then adds the deepest path out of the recursion. A call that takes
no stack is a loop and needs no bound.

The helpers that release a value of a recursive type count their depth, and
they put the deeper values on a list. The report uses that depth as the
bound.

An `@interrupt` handler must not reach a recursion. The checker reports E103,
so a handler always has a bound.

### Errors

A loop that takes stack at each turn stops the report with an error. An
instruction that the report does not know does the same. The report never leaves out bytes
without a message.

The report does not have the stack of the system, such as the frame that
Linux makes for a signal. The wasm targets have no stack in memory for the
report to read, and the compiler refuses them.
