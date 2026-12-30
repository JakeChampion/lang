# Structured log entries

This module writes log messages.

## Model

A logger combines a minimum level, text format, and sink. An entry accumulates typed fields before it renders or emits a message.

## Contracts

A custom sink controls the destination. The render method returns text without an emission. `Level` puts the levels in order, from `Trace` to `Error`.

## Executable example

```fern test name=std-log-example
import "std/log";

function main(): i32 {
  if (log.level_name(log.Warn) != "WARN") { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies 1>>

<<2 pub function info(msg: string): ()>>

<<3 pub enum Level>>

<<4 pub function level_name(level: Level): string>>

<<5 pub struct Logger>>

<<6 pub function new(min_level: Level): Logger>>

<<7 function __to_stderr(line: string): ()>>

<<8 pub struct LogEntry>>

<<9 pub function (lg: Logger) at(level: Level): LogEntry>>

<<10 function __line(e: LogEntry, msg: string): string>>

<<11 function __text_escaped(s: string, quoted: bool): string>>
```

### `dependencies 1`

```fern
<<dependencies 1>>=
// This module writes log messages.
import "core/cmp";
import "std/i32";
import "std/json";
```

### `2 pub function info(msg: string): ()`

```fern
<<2 pub function info(msg: string): ()>>=
pub function info(msg: string): () {
  eprint("[INFO] " + msg);
}

pub function warn(msg: string): () {
  eprint("[WARN] " + msg);
}

pub function error(msg: string): () {
  eprint("[ERROR] " + msg);
}
```

### `3 pub enum Level`

```fern
<<3 pub enum Level>>=
// The levels from the least to the most important.
@derive(cmp.Eq, cmp.Ord)
pub enum Level { Trace, Debug, Info, Warn, Error }
```

### `4 pub function level_name(level: Level): string`

```fern
<<4 pub function level_name(level: Level): string>>=
pub function level_name(level: Level): string {
  return match (level) {
    Trace => "TRACE",
    Debug => "DEBUG",
    Info => "INFO",
    Warn => "WARN",
    Error => "ERROR",
  };
}
```

### `5 pub struct Logger`

```fern
<<5 pub struct Logger>>=
pub struct Logger {
  min_level: Level,
  json: bool,
  sink: (string) => (),
}
```

### `6 pub function new(min_level: Level): Logger`

```fern
<<6 pub function new(min_level: Level): Logger>>=
pub function new(min_level: Level): Logger {
  return Logger { min_level: min_level, json: false, sink: __to_stderr };
}

pub function new_json(min_level: Level): Logger {
  return Logger { min_level: min_level, json: true, sink: __to_stderr };
}

pub function (lg: Logger) to(sink: (string) => ()): Logger {
  return Logger { min_level: lg.min_level, json: lg.json, sink: sink };
}
```

### `7 function __to_stderr(line: string): ()`

```fern
<<7 function __to_stderr(line: string): ()>>=
function __to_stderr(line: string): () {
  eprint(line);
}
```

### `8 pub struct LogEntry`

```fern
<<8 pub struct LogEntry>>=
pub struct LogEntry {
  min_level: Level,
  is_json: bool,
  level: Level,
  text: string,
  json: string,
  sink: (string) => (),
}
```

### `9 pub function (lg: Logger) at(level: Level): LogEntry`

```fern
<<9 pub function (lg: Logger) at(level: Level): LogEntry>>=
pub function (lg: Logger) at(level: Level): LogEntry {
  return LogEntry { min_level: lg.min_level, is_json: lg.json, level: level, text: "", json: "", sink: lg.sink };
}

pub function (lg: Logger) trace_(): LogEntry {
  return lg.at(Trace);
}

pub function (lg: Logger) debug_(): LogEntry {
  return lg.at(Debug);
}

pub function (lg: Logger) info_(): LogEntry {
  return lg.at(Info);
}

pub function (lg: Logger) warn_(): LogEntry {
  return lg.at(Warn);
}

pub function (lg: Logger) error_(): LogEntry {
  return lg.at(Error);
}

pub function (e: LogEntry) str(key: string, val: string): LogEntry {
  let t = e.text + " " + __text_key(key) + "=" + __text_value(val);
  let j = e.json + ",\"" + json.escape(key) + "\":\"" + json.escape(val) + "\"";
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) int(key: string, val: i32): LogEntry {
  let t = e.text + " " + __text_key(key) + "=" + val.to_string();
  let j = e.json + ",\"" + json.escape(key) + "\":" + val.to_string();
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) bool(key: string, val: bool): LogEntry {
  let vs = "false";
  if (val) {
    vs = "true";
  }
  let t = e.text + " " + __text_key(key) + "=" + vs;
  let j = e.json + ",\"" + json.escape(key) + "\":" + vs;
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) render(msg: string): string {
  if (e.level < e.min_level) {
    return "";
  }
  return __line(e, msg) + "\n";
}

pub function (e: LogEntry) emit(msg: string): () {
  if (e.level < e.min_level) {
    return;
  }
  let sink = e.sink;
  sink(__line(e, msg));
}
```

### `10 function __line(e: LogEntry, msg: string): string`

```fern
<<10 function __line(e: LogEntry, msg: string): string>>=
function __line(e: LogEntry, msg: string): string {
  if (e.is_json) {
    return "{\"level\":\"" + level_name(e.level) + "\",\"msg\":\"" + json.escape(msg) + "\"" + e.json + "}";
  }
  return "[" + level_name(e.level) + "] " + __text_escaped(msg, false) + e.text;
}
```

### `11 function __text_escaped(s: string, quoted: bool): string`

A text line holds one entry, so no byte of a message, a key or a value can end the line or start a terminal sequence. A control byte becomes `\n`, `\r`, `\t` or `\xNN`. A quoted value also escapes `"` and `\`.

```fern
<<11 function __text_escaped(s: string, quoted: bool): string>>=
const LOG_HEX: string = "0123456789abcdef";

function __text_special(b: i32, quoted: bool): bool {
  return b < 32 || b == 127 || quoted && (b == 34 || b == 92);
}

function __text_escaped(s: string, quoted: bool): string {
  let n = s.len();
  let i = 0;
  while (i < n && !__text_special(s[i] as i32, quoted)) {
    i += 1;
  }
  if (i == n) {
    return s;
  }
  let out: u8[] = [];
  for at in 0..n {
    let b = s[at] as i32;
    if (!__text_special(b, quoted)) {
      out = out.append(b as u8);
    } else if (b == 10) {
      out = out.append(b'\\').append(b'n');
    } else if (b == 13) {
      out = out.append(b'\\').append(b'r');
    } else if (b == 9) {
      out = out.append(b'\\').append(b't');
    } else if (b == 34 || b == 92) {
      out = out.append(b'\\').append(b as u8);
    } else {
      out = out.append(b'\\').append(b'x').append(LOG_HEX[b >> 4] as u8).append(LOG_HEX[b & 15] as u8);
    }
  }
  return unsafe { string_from_bytes_unchecked(out) };
}

// A value with a space, `=`, `"`, `\` or a control byte is quoted, so that it stays one field.
function __text_value(val: string): string {
  let n = val.len();
  let plain = n > 0;
  let i = 0;
  while (plain && i < n) {
    let b = val[i] as i32;
    plain = b > 32 && b != 127 && b != 34 && b != 92 && b != 61;
    i += 1;
  }
  if (plain) {
    return val;
  }
  return "\"" + __text_escaped(val, true) + "\"";
}

function __text_key(key: string): string {
  return __text_escaped(key, false);
}
```
