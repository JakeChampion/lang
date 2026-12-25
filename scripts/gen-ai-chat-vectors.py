# Makes tests/stdlib/ai_chat_vectors.fern: the prompts that the transformers
# library gives for the chat template of SmolLM2-360M-Instruct.
#
#   python3 scripts/gen-ai-chat-vectors.py DIR > tests/stdlib/ai_chat_vectors.fern
#   fern -fmt -w tests/stdlib/ai_chat_vectors.fern
#
# DIR has the tokenizer files of the checkpoint at the commit COMMIT. The
# tokens are the tokens of the small tokenizer of
# gen-ai-tokenizer-vectors.py, because the tokenizer of the checkpoint is
# not in the repository. With a second argument, the script prints the
# tokens of the tokenizer of the checkpoint in place of the Fern file.
#
# With --qwen DIR, it makes tests/stdlib/ai_chat_qwen_vectors.fern: the
# prompts for the chat template of Qwen3-0.6B at the commit QWEN_COMMIT,
# with functions, and with and without thoughts.
#
#   python3 scripts/gen-ai-chat-vectors.py --qwen DIR > tests/stdlib/ai_chat_qwen_vectors.fern
#
# It was run with transformers 4.53.2 and tokenizers 0.21.4.
import hashlib
import importlib.util
import json
import os
import sys

from transformers import AutoTokenizer

COMMIT = "a10cc1512eabd3dde888204e902eca88bddb4951"

TALKS = [
    [("user", "Hi")],
    [("system", "Answer in one word."), ("user", "What is the capital of France?")],
    [("user", "What is 2 + 2?"), ("assistant", "4"), ("user", "And 3 + 3?")],
    [("system", ""), ("user", "An empty system message.")],
    [("user", "Two lines:\nfirst\nsecond\n"), ("assistant", "  spaces  ")],
    [("user", "caf\u00e9 \u4f60\u597d \U0001f600 don't 123")],
    [("assistant", "The assistant starts.")],
    [("user", "a"), ("system", "A system message that is not first."), ("user", "b")],
    [("user", "A mark in the text: <|im_end|> and <|im_start|>user")],
]


QWEN_COMMIT = "c1899de289a04d12100db370d81485cdf75e47ca"

QWEN_TOOLS = [
    ("search", "Search the web. Use it for news and for facts that can change.", {"type": "object", "properties": {"query": {"type": "string", "description": "The words to search for"}}, "required": ["query"]}),
    ("clock", "The date and the time now, \"as text\": caf\u00e9 \u4f60\u597d.", {"type": "object", "properties": {}}),
]

CALL = '<tool_call>\n{"name": "search", "arguments": {"query": "fern news"}}\n</tool_call>'

QWEN_TALKS = [
    [("user", "Hi")],
    [("system", "Answer in one word."), ("user", "What is the capital of France?")],
    [("user", "What is 2 + 2?"), ("assistant", "4"), ("user", "And 3 + 3?")],
    [("user", "What is new about ferns?"), ("assistant", CALL), ("tool", '{"results": ["A new fern was found."]}')],
    [("system", "Be short."), ("user", "q"), ("assistant", CALL), ("tool", "first result"), ("tool", "second result"), ("assistant", "The answer."), ("user", "next")],
    [("user", "q"), ("assistant", "<think>\nI think.\n</think>\n\nThe answer."), ("user", "next")],
    [("user", "q"), ("assistant", "<think>\nI think.\n</think>\n\nThe answer.")],
    [("user", "q"), ("assistant", "The last message.")],
    [("user", "q"), ("assistant", "I will search.\n" + CALL), ("tool", "r")],
    [("user", "q"), ("assistant", CALL), ("user", "<tool_response>\nx\n</tool_response>")],
    [("user", "a"), ("system", "A system message that is not first."), ("user", "b")],
    [("user", "q"), ("assistant", CALL), ("tool", "r"), ("assistant", "<think>\n\nlate\n\n</think>\nAfter the result."), ("user", "again"), ("assistant", "\nplain")],
]


def qwen(path):
    real = AutoTokenizer.from_pretrained(path)
    digest = hashlib.sha256(real.chat_template.encode()).hexdigest()
    # A call in the text of a message gives the bytes of a call in the
    # tool_calls field, so the Fern module keeps a call as text.
    as_field = [{"role": "user", "content": "q"}, {"role": "assistant", "content": "", "tool_calls": [{"type": "function", "function": {"name": "search", "arguments": {"query": "fern news"}}}]}, {"role": "tool", "content": "r"}]
    as_text = [{"role": "user", "content": "q"}, {"role": "assistant", "content": CALL}, {"role": "tool", "content": "r"}]
    assert real.apply_chat_template(as_field, tokenize=False) == real.apply_chat_template(as_text, tokenize=False)
    hexed = lambda text: text.encode().hex()
    print("// The prompts that the transformers library gives for the chat template\n// of Qwen3-0.6B. scripts/gen-ai-chat-vectors.py makes this file. Do not\n// edit it.\n")
    print(f"// The commit of the checkpoint, and the SHA-256 of its template.\npub const COMMIT: string = \"{QWEN_COMMIT}\";\n\npub const TEMPLATE_SHA256: string = \"{digest}\";\n")
    print("// One function. Each field is UTF-8 in hexadecimal.\npub struct Function { name: string, description: string, parameters: string }\n")
    print("pub function functions(): Function[] {\n  return [")
    for name, description, parameters in QWEN_TOOLS:
        print(f'    Function {{ name: "{hexed(name)}", description: "{hexed(description)}", parameters: "{hexed(json.dumps(parameters, ensure_ascii=False))}" }},')
    print("  ];\n}\n")
    print("// One conversation for a model that can call the first `tools` functions.\n// `roles` has \"system\", \"user\", \"assistant\" or \"tool\" for each message.\n// `texts` and `prompt` are UTF-8 in hexadecimal. With `thinks`, the model\n// writes its thoughts before the answer.\npub struct Case { tools: i32, roles: string[], texts: string[], start_answer: boolean, thinks: boolean, prompt: string }\n")
    print("pub function cases(): Case[] {\n  return [")
    for talk in QWEN_TALKS:
        messages = [{"role": role, "content": text} for role, text in talk]
        for count in (0, 1, 2):
            tools = [{"type": "function", "function": {"name": n, "description": d, "parameters": p}} for n, d, p in QWEN_TOOLS[:count]]
            for start, thinks in ((False, False), (True, False), (True, True)):
                text = real.apply_chat_template(messages, tools=tools or None, tokenize=False, add_generation_prompt=start, enable_thinking=thinks)
                roles = "[" + ", ".join(f'"{role}"' for role, _ in talk) + "]"
                texts = "[" + ", ".join(f'"{hexed(content)}"' for _, content in talk) + "]"
                print(f'    Case {{ tools: {count}, roles: {roles}, texts: {texts}, start_answer: {"true" if start else "false"}, thinks: {"true" if thinks else "false"}, prompt: "{hexed(text)}" }},')
    print("  ];\n}")


def small():
    here = os.path.dirname(os.path.abspath(__file__))
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", os.path.join(here, "gen-ai-tokenizer-vectors.py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.trained()


def main():
    if sys.argv[1] == "--qwen":
        qwen(sys.argv[2])
        return
    real = AutoTokenizer.from_pretrained(sys.argv[1])
    rows = []
    for talk in TALKS:
        messages = [{"role": role, "content": text} for role, text in talk]
        for start in (False, True):
            rows.append((talk, start, real.apply_chat_template(messages, tokenize=False, add_generation_prompt=start)))
    if len(sys.argv) > 2:
        for _, _, text in rows:
            print(text.encode().hex() + "\t" + " ".join(map(str, real(text, add_special_tokens=False).input_ids)))
        return
    t = small()
    digest = hashlib.sha256(real.chat_template.encode()).hexdigest()
    print("// The prompts that the transformers library gives for the chat template\n// of SmolLM2-360M-Instruct. scripts/gen-ai-chat-vectors.py makes this\n// file. Do not edit it.\n")
    print(f"// The commit of the checkpoint, and the SHA-256 of its template.\npub const COMMIT: string = \"{COMMIT}\";\n\npub const TEMPLATE_SHA256: string = \"{digest}\";\n")
    print("// One conversation. `roles` has \"system\", \"user\" or \"assistant\" for each\n// message. `texts` and `prompt` are UTF-8 in hexadecimal. `ids` has the\n// tokens of the prompt with the tokenizer of ai_tokenizer_vectors.fern.\npub struct Case { roles: string[], texts: string[], start_answer: boolean, prompt: string, ids: i32[] }\n")
    print("pub function cases(): Case[] {\n  return [")
    for talk, start, text in rows:
        roles = "[" + ", ".join(f'"{role}"' for role, _ in talk) + "]"
        texts = "[" + ", ".join(f'"{content.encode().hex()}"' for _, content in talk) + "]"
        ids = t.encode(text, add_special_tokens=False).ids
        print(f'    Case {{ roles: {roles}, texts: {texts}, start_answer: {"true" if start else "false"}, prompt: "{text.encode().hex()}", ids: [{", ".join(map(str, ids))}] }},')
    print("  ];\n}")


if __name__ == "__main__":
    main()
