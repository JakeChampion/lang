# Chat prompts

This module makes the prompt text that an instruction model reads for a conversation.

## Model

An instruction model learns from conversations in one fixed form. Each message has a mark that starts it, the name of its role, its text, and a mark that ends it. The prompt ends with the start of a message of the assistant, and the model writes the rest of that message.

A `Template` has the form of one checkpoint. `chatml` is the form with the marks `<|im_start|>` and `<|im_end|>`. `smollm2` is the template of SmolLM2-360M-Instruct, which is `chatml` with the system message of that checkpoint. `qwen3` is the template of Qwen3, with or without thoughts before each answer.

A model can call a function of the program. `prompt_with` tells the model which functions it can call. The model then writes a call in its answer, and `calls` reads each call. The program runs the function and adds the result to the conversation as a message of the role `Tool`. Then the model writes its answer from the result.

## Contracts

`prompt` gives the same bytes as the `apply_chat_template` function of the `transformers` library with the template of the checkpoint. A conversation that does not start with a system message gets the system message of the template. An empty conversation gets no system message. The reference refuses an empty conversation.

`prompt` does not change the text of a message. A mark in the text of a message is a mark in the prompt. Remove the marks from text that comes from a source that is not trusted.

`stops` reads the tokens that end an answer from a `generation_config.json` file. The `eos_token_id` field is one number or a list of numbers.

## Executable example

```fern test name=std-ai-chat-example
import "std/ai/chat";

function main(): i32 {
  let talk = [chat.user("Hi")];
  let want = "<|im_start|>system\nYou are a helpful AI assistant named SmolLM, trained by Hugging Face<|im_end|>\n<|im_start|>user\nHi<|im_end|>\n<|im_start|>assistant\n";
  if (chat.smollm2().prompt(talk, true) != want) { return 1; }
  let Ok(ids) = chat.stops("{\"eos_token_id\": 2}") else { return 2; };
  if (ids.len() != 1 || ids[0] != 2) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<messages>>

<<templates>>

<<calls>>

<<stop tokens>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module makes the prompt text that an instruction model reads for a
// conversation.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/json";
import "std/number_parse";
```

### `messages`

```fern
<<messages>>=
// Who wrote a message.
pub enum Role {
  System,
  User,
  Assistant,
  // The result of a function that the model called.
  Tool,
}

// The name of the role in a prompt.
pub function (r: Role) name(): string {
  match (r) {
    System => {
      return "system";
    },
    User => {
      return "user";
    },
    Assistant => {
      return "assistant";
    },
    Tool => {
      return "tool";
    }
  }
}

// One message of a conversation.
pub struct Message { role: Role, text: string }

pub function system(text: string): Message {
  return Message { role: System, text: text };
}

pub function user(text: string): Message {
  return Message { role: User, text: text };
}

pub function assistant(text: string): Message {
  return Message { role: Assistant, text: text };
}

pub function tool(text: string): Message {
  return Message { role: Tool, text: text };
}

// A function that the model can call. `parameters` is a JSON Schema
// object, as JSON text.
pub struct Tool { name: string, description: string, parameters: string }

// The line of the function `f` in a prompt.
function (f: Tool) line(): string {
  return "{\"type\": \"function\", \"function\": {\"name\": \"" + json.escape(f.name) + "\", \"description\": \"" + json.escape(f.description) + "\", \"parameters\": " + f.parameters + "}}";
}
```

### `templates`

```fern
<<templates>>=
// The form of the prompt of one checkpoint. `open` starts a message and
// `close` ends it. `system` is the system message for a conversation that
// does not start with one. An empty string gives no such message.
// `answer` is the text that each new answer starts with. With `tools`, the
// template has the form of Qwen for functions and for thoughts.
pub struct Template { open: string, close: string, system: string, answer: string, tools: boolean }

// The form with the marks `<|im_start|>` and `<|im_end|>`.
pub function chatml(system: string): Template {
  return Template { open: "<|im_start|>", close: "<|im_end|>", system: system, answer: "", tools: false };
}

// The template of SmolLM2-360M-Instruct.
pub function smollm2(): Template {
  return chatml("You are a helpful AI assistant named SmolLM, trained by Hugging Face");
}

// The template of Qwen3. With `thinks`, the model writes its thoughts
// between `<think>` and `</think>` before each answer. Without it, each
// answer starts with empty thoughts, and the model writes the answer
// only.
pub function qwen3(thinks: boolean): Template {
  let answer = if (thinks) { "" } else { "<think>\n\n</think>\n\n" };
  return Template { open: "<|im_start|>", close: "<|im_end|>", system: "", answer: answer, tools: true };
}

// The mark that ends a message. An answer ends at the token of this mark.
pub function (t: Template) end_mark(): string {
  return t.close;
}

function (t: Template) one(role: Role, text: string): string {
  return t.open + role.name() + "\n" + text + t.close + "\n";
}

function is_role(messages: Message[], i: i32, want: Role): boolean {
  if (i < 0 || i >= messages.len()) {
    return false;
  }
  return messages[i].role.name() == want.name();
}

function no_lines_before(text: string): string {
  while (text.starts_with("\n")) {
    text = text.drop(1);
  }
  return text;
}

function no_lines_after(text: string): string {
  while (text.ends_with("\n")) {
    text = text.remove_suffix("\n");
  }
  return text;
}

const TOOLS_START: string = "# Tools\n\nYou may call one or more functions to assist with the user query.\n\nYou are provided with function signatures within <tools></tools> XML tags:\n<tools>";

const TOOLS_END: string = "\n</tools>\n\nFor each function call, return a json object with function name and arguments within <tool_call></tool_call> XML tags:\n<tool_call>\n{\"name\": <function-name>, \"arguments\": <args-json-object>}\n</tool_call>";

// The start of the prompt: the system message, with the functions for a
// template that has them.
function (t: Template) head(tools: Tool[], messages: Message[]): string {
  let first = t.system;
  let given = is_role(messages, 0, System);
  if (given) {
    first = messages[0].text;
  }
  if (!t.tools || tools.len() == 0) {
    if (given || messages.len() > 0 && first != "") {
      return t.one(System, first);
    }
    return "";
  }
  let out = t.open + System.name() + "\n";
  if (given || first != "") {
    out += first + "\n\n";
  }
  out += TOOLS_START;
  for f in tools {
    out += "\n" + f.line();
  }
  return out + TOOLS_END + t.close + "\n";
}

// The index of the last question of the user. A message of the user that
// is only the result of a function is not a question.
function last_question(messages: Message[]): i32 {
  let i = messages.len() - 1;
  while (i >= 0) {
    let text = messages[i].text;
    if (is_role(messages, i, User) && !(text.starts_with("<tool_response>") && text.ends_with("</tool_response>"))) {
      return i;
    }
    i -= 1;
  }
  return messages.len() - 1;
}

// The thoughts and the answer of the text of the assistant. Text with no
// end of thoughts is all answer.
function thoughts(text: string): (string, string) {
  let parts = text.split("</think>");
  if (parts.len() < 2) {
    return ("", text);
  }
  let before = no_lines_after(parts[0]).split("<think>");
  return (no_lines_before(before[before.len() - 1]), no_lines_before(parts[parts.len() - 1]));
}

// The message `i` of the assistant for a template with thoughts. The
// thoughts stay only after the last question.
function (t: Template) said(messages: Message[], i: i32, question: i32): string {
  let (thought, text) = thoughts(messages[i].text);
  if (i > question && (i == messages.len() - 1 || thought != "")) {
    text = "<think>\n" + no_lines_after(no_lines_before(thought)) + "\n</think>\n\n" + no_lines_before(text);
  }
  return t.open + Assistant.name() + "\n" + text + t.close + "\n";
}

// The result `i` of a function. Results that follow each other are one
// message of the user.
function (t: Template) result(messages: Message[], i: i32): string {
  let out = "";
  if (!is_role(messages, i - 1, Tool)) {
    out = t.open + User.name();
  }
  out += "\n<tool_response>\n" + messages[i].text + "\n</tool_response>";
  if (!is_role(messages, i + 1, Tool)) {
    out += t.close + "\n";
  }
  return out;
}

// The prompt of the conversation `messages`. With `start_answer`, the
// prompt ends with the start of a message of the assistant.
pub function (t: Template) prompt(messages: Message[], start_answer: boolean): string {
  let none: Tool[] = [];
  return t.prompt_with(none, messages, start_answer);
}

// `prompt` for a model that can call the functions `tools`. A template
// with no form for functions ignores them.
pub function (t: Template) prompt_with(tools: Tool[], messages: Message[], start_answer: boolean): string {
  let out = t.head(tools, messages);
  let question = last_question(messages);
  for i in 0..messages.len() {
    if (i == 0 && is_role(messages, 0, System)) {
      continue;
    }
    if (t.tools && is_role(messages, i, Assistant)) {
      out += t.said(messages, i, question);
    } else if (t.tools && is_role(messages, i, Tool)) {
      out += t.result(messages, i);
    } else {
      out += t.one(messages[i].role, messages[i].text);
    }
  }
  if (start_answer) {
    out += t.open + Assistant.name() + "\n" + t.answer;
  }
  return out;
}
```

### `calls`

```fern
<<calls>>=
// One call of a function in an answer. `arguments` is a JSON object, as
// JSON text.
pub struct Call { name: string, arguments: string }

// The argument `name` of the call, when it is a string.
pub function (c: Call) text(name: string): Option[string] {
  let Ok(json.JObject(o)) = json.parse(c.arguments) else {
    return None;
  };
  let Some(json.JString(found)) = o.get(name) else {
    return None;
  };
  return Some(found);
}

function call_of(text: string): Option[Call] {
  let Ok(json.JObject(o)) = json.parse(text.trim()) else {
    return None;
  };
  let Some(json.JString(name)) = o.get("name") else {
    return None;
  };
  match (o.get("arguments")) {
    Some(json.JObject(arguments)) => {
      return Some(Call { name: name, arguments: json.encode(json.JObject(arguments)) });
    },
    _ => {
      return None;
    }
  }
}

// The calls of functions in the answer `text`. A call with no end mark
// goes to the end of the text. A call that is not a JSON object with a
// name and with arguments is not in the result.
pub function calls(text: string): Call[] {
  let out: Call[] = [];
  let parts = text.split("<tool_call>");
  for i in 1..parts.len() {
    if let Some(c) = call_of(parts[i].split("</tool_call>")[0]) {
      out = out.append(c);
    }
  }
  return out;
}

// The thoughts of the answer `text`, and the text after them. An answer
// that the model has not completed can have thoughts with no end.
function thought_and_rest(text: string): (string, string) {
  if (text.contains("</think>")) {
    return thoughts(text);
  }
  let parts = text.split("<think>");
  if (parts.len() < 2) {
    return ("", text);
  }
  return (no_lines_before(parts[parts.len() - 1]), "");
}

// The thoughts of the answer `text`.
pub function thought(text: string): string {
  let (found, _) = thought_and_rest(text);
  return found.trim().to_owned();
}

// The answer `text` with no calls of functions and no thoughts.
pub function spoken(text: string): string {
  let (_, rest) = thought_and_rest(text);
  let parts = rest.split("<tool_call>");
  let out = parts[0];
  for i in 1..parts.len() {
    let after = parts[i].split("</tool_call>");
    if (after.len() > 1) {
      out += after[after.len() - 1];
    }
  }
  return out.trim().to_owned();
}
```

### `stop tokens`

```fern
<<stop tokens>>=
pub enum Error {
  // The file is not a JSON object.
  NotJson,
  // The file does not have the field of the string, or the field has a
  // wrong value.
  BadField(string),
}

pub function (e: Error) message(): string {
  match (e) {
    NotJson => {
      return "chat: the file is not a JSON object";
    },
    BadField(name) => {
      return "chat: the file has no correct " + name;
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
}

impl error.Error for Error {}

impl cmp.Display for Error {}

function token(v: json.JsonValue): Result[i32, Error] {
  let json.JNumber(text) = v else {
    return Err(BadField("eos_token_id"));
  };
  let Ok(id) = text.parse[i32]() else {
    return Err(BadField("eos_token_id"));
  };
  if (id < 0) {
    return Err(BadField("eos_token_id"));
  }
  return Ok(id);
}

// The tokens that end an answer, from the `generation_config.json` file
// `text`.
pub function stops(text: string): Result[i32[], Error] {
  let Ok(json.JObject(o)) = json.parse(text) else {
    return Err(NotJson);
  };
  let Some(v) = o.get("eos_token_id") else {
    return Err(BadField("eos_token_id"));
  };
  let out: i32[] = [];
  match (v) {
    json.JArray(items) => {
      for item in items {
        out = out.append(token(item)?);
      }
    },
    _ => {
      out = out.append(token(v)?);
    }
  }
  if (out.len() == 0) {
    return Err(BadField("eos_token_id"));
  }
  return Ok(out);
}
```
