# Runs a program one instruction at a time in gdb. At each instruction the frames
# that gdb finds must have the return addresses of the calls that are open.
import os

import gdb

CALLS = ("call", "callq", "bl", "blr")
RETURNS = ("ret", "retq")
LIMIT = int(os.environ["FERN_WALK_STEPS"])


def frames(limit):
    """The return address of each frame. An inlined call has no frame of its own."""
    found = []
    frame = gdb.newest_frame()
    try:
        while frame is not None and len(found) < limit:
            caller = frame.older()
            if caller is not None and frame.type() != gdb.INLINE_FRAME:
                found.append(caller.pc())
            frame = caller
    except gdb.error as error:
        found.append(str(error))
    return found


def text(addresses):
    return [hex(a) if isinstance(a, int) else a for a in addresses[:6]]


for command in ("pagination off", "confirm off", "width 0", "backtrace past-main on"):
    gdb.execute("set " + command)
gdb.execute("starti", to_string=True)
arch = gdb.selected_frame().architecture()
calls = []
steps = 0
wrong = {}
functions = set()
while steps < LIMIT:
    frame = gdb.newest_frame()
    pc = frame.pc()
    instruction = arch.disassemble(pc)[0]
    functions.add(frame.name())
    got = frames(len(calls) + 1)
    if got != calls[::-1]:
        wrong.setdefault(pc, (frame.name(), instruction["asm"], text(got), text(calls[::-1])))
    operation = instruction["asm"].split()[0]
    try:
        gdb.execute("stepi", to_string=True)
    except gdb.error:
        break
    if not gdb.selected_inferior().threads():
        break
    steps += 1
    if operation in CALLS:
        calls.append(pc + instruction["length"])
    elif operation in RETURNS and calls:
        calls.pop()
print("walked %d steps through %d functions" % (steps, len(functions)))
for pc, (name, asm, got, want) in sorted(wrong.items()):
    print("wrong at %#x in %s: %s: frames %s, want %s" % (pc, name, asm, got, want))
