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

<<2 pub function info(msg: string): void>>

<<3 pub enum Level>>

<<4 pub function level_name(level: Level): string>>

<<5 pub struct Logger>>

<<6 pub function new(min_level: Level): Logger>>

<<7 function __to_stderr(line: string): void>>

<<8 pub struct LogEntry>>

<<9 pub function (lg: Logger) at(level: Level): LogEntry>>

<<10 function __line(e: LogEntry, msg: string): string>>
```

### `dependencies 1`

```fern
<<dependencies 1>>=
// This module writes log messages.
import "core/cmp";
import "std/i32";
import "std/json";
```

### `2 pub function info(msg: string): void`

```fern
<<2 pub function info(msg: string): void>>=
pub function info(msg: string): void {
  eprint("[INFO] " + msg);
}

pub function warn(msg: string): void {
  eprint("[WARN] " + msg);
}

pub function error(msg: string): void {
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
  json: boolean,
  sink: (string) => void,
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

pub function (lg: Logger) to(sink: (string) => void): Logger {
  return Logger { min_level: lg.min_level, json: lg.json, sink: sink };
}
```

### `7 function __to_stderr(line: string): void`

```fern
<<7 function __to_stderr(line: string): void>>=
function __to_stderr(line: string): void {
  eprint(line);
}
```

### `8 pub struct LogEntry`

```fern
<<8 pub struct LogEntry>>=
pub struct LogEntry {
  min_level: Level,
  is_json: boolean,
  level: Level,
  text: string,
  json: string,
  sink: (string) => void,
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
  let t = e.text + " " + key + "=" + val;
  let j = e.json + ",\"" + json.escape(key) + "\":\"" + json.escape(val) + "\"";
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) int(key: string, val: i32): LogEntry {
  let t = e.text + " " + key + "=" + val.to_string();
  let j = e.json + ",\"" + json.escape(key) + "\":" + val.to_string();
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) bool(key: string, val: boolean): LogEntry {
  let vs = "false";
  if (val) {
    vs = "true";
  }
  let t = e.text + " " + key + "=" + vs;
  let j = e.json + ",\"" + json.escape(key) + "\":" + vs;
  return LogEntry { min_level: e.min_level, is_json: e.is_json, level: e.level, text: t, json: j, sink: e.sink };
}

pub function (e: LogEntry) render(msg: string): string {
  if (e.level < e.min_level) {
    return "";
  }
  return __line(e, msg) + "\n";
}

pub function (e: LogEntry) emit(msg: string): void {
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
  return "[" + level_name(e.level) + "] " + msg + e.text;
}
```
