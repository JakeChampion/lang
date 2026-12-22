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
# It was run with transformers 4.46.3 and tokenizers 0.21.4.
import hashlib
import importlib.util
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


def small():
    here = os.path.dirname(os.path.abspath(__file__))
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", os.path.join(here, "gen-ai-tokenizer-vectors.py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.trained()


def main():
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
