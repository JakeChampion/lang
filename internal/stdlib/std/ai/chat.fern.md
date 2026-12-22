# Chat prompts

This module makes the prompt text that an instruction model reads for a conversation.

## Model

An instruction model learns from conversations in one fixed form. Each message has a mark that starts it, the name of its role, its text, and a mark that ends it. The prompt ends with the start of a message of the assistant, and the model writes the rest of that message.

A `Template` has the form of one checkpoint. `chatml` is the form with the marks `<|im_start|>` and `<|im_end|>`. `smollm2` is the template of SmolLM2-360M-Instruct, which is `chatml` with the system message of that checkpoint.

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
import "std/i32";
import "std/json";
```

### `messages`

```fern
<<messages>>=
// Who wrote a message.
pub enum Role {
  System,
  User,
  Assistant,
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
```

### `templates`

```fern
<<templates>>=
// The form of the prompt of one checkpoint. `open` starts a message and
// `close` ends it. `system` is the system message for a conversation that
// does not start with one. An empty string gives no such message.
pub struct Template { open: string, close: string, system: string }

// The form with the marks `<|im_start|>` and `<|im_end|>`.
pub function chatml(system: string): Template {
  return Template { open: "<|im_start|>", close: "<|im_end|>", system: system };
}

// The template of SmolLM2-360M-Instruct.
pub function smollm2(): Template {
  return chatml("You are a helpful AI assistant named SmolLM, trained by Hugging Face");
}

// The mark that ends a message. An answer ends at the token of this mark.
pub function (t: Template) end_mark(): string {
  return t.close;
}

function (t: Template) one(role: Role, text: string): string {
  return t.open + role.name() + "\n" + text + t.close + "\n";
}

function starts_with_system(messages: Message[]): boolean {
  match (messages[0].role) {
    System => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

// The prompt of the conversation `messages`. With `start_answer`, the
// prompt ends with the start of a message of the assistant.
pub function (t: Template) prompt(messages: Message[], start_answer: boolean): string {
  let out = "";
  if (messages.len() > 0 && t.system != "" && !starts_with_system(messages)) {
    out = t.one(System, t.system);
  }
  for m in messages {
    out += t.one(m.role, m.text);
  }
  if (start_answer) {
    out += t.open + Assistant.name() + "\n";
  }
  return out;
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
  let Ok(id) = i32.parse_i32(text) else {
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
