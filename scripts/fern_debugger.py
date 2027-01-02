"""Shows the values of a Fern program in gdb and in lldb as Fern text.

Build the program with `fern -g`. Then load this file:

  gdb -x scripts/fern_debugger.py PROGRAM
  lldb -o "command script import scripts/fern_debugger.py" PROGRAM

`print x` in gdb and `frame variable x` in lldb then show an array as
`[1, 2]`, a string with its text, an option as `Some(1)` or `None`, a map as
`{"a": 1}`, a set as `{1, 2}`, and a struct with its fields.
"""

MAX_ITEMS = 200
MAX_DEPTH = 8

try:
    import gdb
except ImportError:
    gdb = None
try:
    import lldb
except ImportError:
    lldb = None


DEBUGGER_ERRORS = (gdb.error, gdb.MemoryError) if gdb else ()


class Unreadable(Exception):
    """A value that the program does not hold now."""


# Each of the two classes below gives the same view of a value:
#   type_name()          the name of its type, without a pointer
#   is_pointer()         whether it is a pointer
#   is_struct()          whether it has fields or variants
#   target()             the value that it points to
#   names()              the names of its fields
#   field(name)          one field
#   address()            its address, or None for a value in a register
#   scalar()             its text when it is a number, a bool or a variant name
#   integer()            its number
#   view(address, type)  a value of the named type at an address
#   memory(address, n)   n bytes


class GdbValue:
    def __init__(self, value):
        self.value = value
        self.type = value.type.strip_typedefs()

    def type_name(self):
        kind = self.type.target() if self.is_pointer() else self.type
        return kind.name or ""

    def is_pointer(self):
        return self.type.code == gdb.TYPE_CODE_PTR

    def is_struct(self):
        return self.type.code == gdb.TYPE_CODE_STRUCT

    def target(self):
        return GdbValue(self.value.dereference())

    def names(self):
        if self.type.code != gdb.TYPE_CODE_STRUCT:
            return []
        return [f.name for f in self.type.fields()]

    def field(self, name):
        return GdbValue(self.value[name])

    def address(self):
        if self.is_pointer():
            if self.value.is_optimized_out:
                raise Unreadable()
            return int(self.value)
        return None if self.value.address is None else int(self.value.address)

    def scalar(self):
        if self.value.is_optimized_out:
            raise Unreadable()
        code = self.type.code
        if code == gdb.TYPE_CODE_ENUM:
            return str(self.value)
        if code == gdb.TYPE_CODE_BOOL:
            return "true" if int(self.value) else "false"
        if code == gdb.TYPE_CODE_FLT:
            return repr(float(self.value))
        return number(self.type.name, int(self.value))

    def integer(self):
        return int(self.value)

    def size(self):
        return self.type.sizeof

    def view(self, address, name):
        for prefix in ("struct ", "enum ", ""):
            try:
                found = gdb.lookup_type(prefix + name)
            except gdb.error:
                continue
            return GdbValue(gdb.Value(address).cast(found.pointer()).dereference())
        return None

    def element(self, address):
        """The value at `address` with the type of the elements of this array."""
        kind = self.type.target()
        return GdbValue(gdb.Value(address).cast(kind.pointer()).dereference())

    def memory(self, address, size):
        return bytes(gdb.selected_inferior().read_memory(address, size))


class LldbValue:
    def __init__(self, value):
        self.value = value
        self.type = value.GetType().GetCanonicalType()

    def checked(self, value):
        if not value.IsValid() or value.GetError().Fail():
            raise Unreadable()
        return LldbValue(value)

    def type_name(self):
        kind = self.type.GetPointeeType() if self.is_pointer() else self.type
        name = kind.GetName() or ""
        return name.split(" ", 1)[1] if name.startswith(("struct ", "enum ")) else name

    def is_pointer(self):
        return self.type.IsPointerType()

    def is_struct(self):
        return self.type.GetTypeClass() == lldb.eTypeClassStruct

    def target(self):
        return self.checked(self.value.Dereference())

    def names(self):
        return [self.type.GetFieldAtIndex(i).GetName() for i in range(self.type.GetNumberOfFields())]

    def field(self, name):
        for i in range(self.type.GetNumberOfFields()):
            if self.type.GetFieldAtIndex(i).GetName() == name:
                return self.checked(self.value.GetChildAtIndex(i))
        raise Unreadable()

    def address(self):
        if self.is_pointer():
            return self.integer()
        at = self.value.GetLoadAddress()
        return None if at == lldb.LLDB_INVALID_ADDRESS else at

    def scalar(self):
        text = self.value.GetValue()
        if text is None or self.value.GetError().Fail():
            raise Unreadable()
        kind = self.type.GetBasicType()
        if self.type.GetTypeClass() == lldb.eTypeClassEnumeration or kind == lldb.eBasicTypeBool:
            return text
        if self.type.GetTypeFlags() & lldb.eTypeIsFloat:
            error = lldb.SBError()
            data = self.value.GetData()
            read = data.GetFloat if self.size() == 4 else data.GetDouble
            return repr(read(error, 0))
        return number(self.type.GetName(), self.integer())

    def integer(self):
        error = lldb.SBError()
        if self.is_pointer() or not self.type.GetTypeFlags() & lldb.eTypeIsSigned:
            out = self.value.GetValueAsUnsigned(error, 0)
        else:
            out = self.value.GetValueAsSigned(error, 0)
        if error.Fail():
            raise Unreadable()
        return out

    def size(self):
        return self.type.GetByteSize()

    def view(self, address, name):
        found = self.value.GetTarget().FindFirstType(name)
        if not found.IsValid():
            return None
        return self.at(address, found)

    def at(self, address, kind):
        place = lldb.SBAddress(address, self.value.GetTarget())
        return self.checked(self.value.GetTarget().CreateValueFromAddress("value", place, kind))

    def element(self, address):
        return self.at(address, self.type.GetArrayElementType())

    def memory(self, address, size):
        error = lldb.SBError()
        data = self.value.GetProcess().ReadMemory(address, size, error)
        if error.Fail():
            raise Unreadable()
        return data


def number(kind, value):
    if kind in ("char", "char32_t"):
        return quoted(chr(value), "'") if 0 <= value < 0x110000 else str(value)
    return str(value)


def quoted(text, mark):
    out = [mark]
    for c in text:
        if c in (mark, "\\"):
            out.append("\\" + c)
        elif c == "\n":
            out.append("\\n")
        elif c == "\t":
            out.append("\\t")
        elif c == "\r":
            out.append("\\r")
        elif ord(c) < 32:
            out.append("\\x%02x" % ord(c))
        else:
            out.append(c)
    return "".join(out) + mark


def text_of(value):
    """The text of the value in the form that a program writes it."""
    return show(value, 0)


def show(value, depth):
    try:
        return described(value, depth)
    except Unreadable:
        return "<not available>"
    except DEBUGGER_ERRORS as error:
        return "<%s>" % error


def described(value, depth):
    if depth > MAX_DEPTH:
        return "..."
    name = value.type_name()
    if value.is_pointer():
        address = value.address()
        if address == 0:
            return "null"
        whole = value.target()
        if whole.size() == 0:
            return "<%s at 0x%x>" % (name, address)
        return described(whole, depth)
    names = value.names()
    if names == ["some", "value"]:
        return "Some(%s)" % show(value.field("value"), depth + 1) if value.field("some").integer() else "None"
    if names == ["value"] and name.startswith("Option["):
        # An option of a box is the box, or null.
        full = value.field("value")
        return "Some(%s)" % show(full, depth + 1) if full.address() else "None"
    if not value.is_struct():
        return value.scalar()
    tags = variants(value, name)
    if tags is not None:
        return tags(depth)
    if declared_name(name) in ("string", "str") and names == ["data", "length"]:
        return shown_string(value)
    if names == ["length", "elements"]:
        return listed(array_items(value), depth, "[", "]")
    if names == ["table"]:
        return entries(map_entries(value), depth)
    base = declared_name(name).split(".")[-1]
    if base == "OrdMap" and names == ["root"]:
        return entries(ordered_entries(value.field("root").target()), depth)
    if base in ("PSet", "OrdSet") and names == ["root"]:
        root = value.field("root")
        pairs = trie_entries(root.target()) if base == "PSet" else ordered_entries(root.target().field("root").target())
        return listed((key for key, _ in pairs), depth, "{", "}")
    return structure(name, names, value, depth)


def shown_string(value):
    size = value.field("length").integer()
    data = value.memory(value.field("data").integer(), min(size, MAX_ITEMS)) if size > 0 else b""
    return quoted(data.decode("utf-8", "replace"), '"') + ("..." if size > MAX_ITEMS else "")


def declared_name(name):
    """The name in the source of a type: "std__T__i32" is "std.T"."""
    # A later layout of the type has `$` and a number.
    parts = name.split("[")[0].split("$")[0].split("__")
    for i, part in enumerate(parts):
        if part[:1].isupper():
            return ".".join(parts[: i + 1])
    return name.split("$")[0]


def structure(name, names, value, depth):
    if names and names[0] == "_0":
        return "(%s)" % ", ".join(show(value.field(n), depth + 1) for n in names)
    fields = ", ".join("%s: %s" % (n, show(value.field(n), depth + 1)) for n in names)
    return ("%s { %s }" % (declared_name(name), fields)).lstrip() if fields else declared_name(name)


def variants(value, name):
    """A function that shows the variant of a value of an enum with fields."""
    if declared_name(name).endswith("PMap"):
        return lambda depth: entries(trie_entries(value), depth)
    found = variant_of(value, name)
    if found is None:
        return None
    variant, fields = found
    names = fields.names()
    return lambda depth: variant + ((" " if names[:1] != ["_0"] else "") + structure("", names, fields, depth) if names else "")


def variant_of(value, name):
    """The name of the variant of a boxed enum, and its fields."""
    # An option and a result have the tag in the value. Each other enum has it
    # before the value.
    start = 0 if name.startswith(("Option[", "Result[")) else -4
    at = value.address()
    tag = value.view(at + start, name + ".Tag") if at is not None else None
    if tag is None:
        return None
    variant = tag.scalar().split("::")[-1]
    return declared_name(variant).split(".")[-1], value.view(at, name + "." + variant)


def array_items(value):
    size = value.field("length").integer()
    first = value.field("elements")
    at = value.address() + 8
    step = first.element(at).size()
    words = flat_words(value, first, step)
    for i in range(size // words):
        yield first.element(at + i * step)


def flat_words(value, elements, step):
    """The number that the length has for each element of the array."""
    kind = elements.element(value.address() + 8)
    return len(kind.names()) if kind.names() and not kind.is_pointer() else 1


def map_entries(value):
    table = value.field("table")
    at = table.address()
    head = table.target()
    size = head.field("length").integer()
    first = at + 32 + 4 * head.field("capacity").integer()
    for i in range(size):
        entry = value.view(first + 16 * i, value.type_name() + ".Entry")
        if entry is None:
            return
        yield entry.field("key"), entry.field("value")


def ordered_entries(node):
    """The entries of a node of std/ordmap."""
    variant, fields = variant_of(node, node.type_name())
    if variant == "Leaf":
        yield from zip(array_items(fields.field("_2").target()), array_items(fields.field("_3").target()))
        return
    for child in array_items(fields.field("_3").target()):
        yield from ordered_entries(child.target())


def trie_entries(node):
    """The entries of a node of std/pmap."""
    variant, fields = variant_of(node, node.type_name())
    if variant == "Leaf":
        yield fields.field("_1"), fields.field("_2")
    elif variant != "Empty":
        for child in array_items(fields.field(fields.names()[-1]).target()):
            yield from trie_entries(child.target())


def limited(items):
    for i, item in enumerate(items):
        if i == MAX_ITEMS:
            yield None
            return
        yield item


def listed(items, depth, left, right):
    return left + ", ".join("..." if item is None else show(item, depth + 1) for item in limited(items)) + right


def entries(pairs, depth):
    shown = ("..." if p is None else "%s: %s" % (show(p[0], depth + 1), show(p[1], depth + 1)) for p in limited(pairs))
    return "{" + ", ".join(shown) + "}"


def fern_file(name):
    return name is not None and name.endswith((".fern", ".fern.md"))


class Printer:
    def __init__(self, value):
        self.value = value

    def to_string(self):
        return text_of(GdbValue(self.value))


def gdb_in_fern():
    """Whether the first frame that has source is in Fern source."""
    frame = gdb.selected_frame()
    while frame is not None:
        table = frame.find_sal().symtab
        if table is not None:
            return fern_file(table.filename)
        frame = frame.older()
    return False


def gdb_printer(value):
    kind = value.type.strip_typedefs()
    if kind.code == gdb.TYPE_CODE_PTR:
        kind = kind.target().strip_typedefs()
    if kind.code != gdb.TYPE_CODE_STRUCT and kind.name not in ("char", "u8"):
        return None
    try:
        return Printer(value) if gdb_in_fern() else None
    except gdb.error:
        return None


def lldb_summary(value, _):
    frame = value.GetFrame()
    if frame.IsValid() and not fern_file(frame.GetCompileUnit().GetFileSpec().GetFilename()):
        return None
    shown = LldbValue(value.GetNonSyntheticValue())
    if shown.is_struct() or shown.is_pointer() or shown.type.GetName() in ("unsigned char", "char32_t"):
        return text_of(shown)
    return ""


def __lldb_init_module(debugger, _):
    # A struct or a pointer to one has no summary of its own. The names of the
    # number types are those of C in lldb.
    debugger.HandleCommand('type summary add -w fern -x "^(unsigned char|char32_t)$" -x "^[A-Z(].*$" -x "^(string|str) ?\\*?$" -x "^.*\\](\\$[0-9]+)? ?\\*?$" -x "^[a-z0-9_]+__[A-Z].*$" -F %s.lldb_summary' % __name__)
    debugger.HandleCommand("type category enable fern")


if gdb is not None and hasattr(gdb, "pretty_printers"):
    gdb.pretty_printers.append(gdb_printer)
