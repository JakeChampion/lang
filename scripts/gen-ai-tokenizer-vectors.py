# Makes tests/stdlib/ai_tokenizer_vectors.fern: a small byte-level BPE
# tokenizer, and the tokens that the reference library gives with it.
#
#   python3 scripts/gen-ai-tokenizer-vectors.py > tests/stdlib/ai_tokenizer_vectors.fern
#   fern -fmt -w tests/stdlib/ai_tokenizer_vectors.fern
#
# With the path of a tokenizer.json file as its argument, it prints one line
# for each test string in place of the Fern file: the text in hexadecimal,
# the tokens, the decoded text and the decoded text with no special tokens.
#
# It was run with tokenizers 0.23.3.
import json
import random
import sys

from tokenizers import Regex, Tokenizer, decoders, models, normalizers, pre_tokenizers, trainers

CORPUS = """The quick brown fox jumps over the lazy dog. The dog does not move, and the fox goes home.
A tokenizer changes text to numbers. The model reads the numbers and gives the next number.
It's the user's question that starts the answer. We've said that they'll read it, and I'm sure she'd agree.
def add(a, b):
    return a + b

for i in range(10):
    print(i, add(i, 1))
In 2024 there were 365 days and 12 months. The price was 19.99, and 100% of the 42 people agreed.
Caf\u00e9 na\u00efve r\u00e9sum\u00e9 \u00fcber stra\u00dfe. \u4f60\u597d\u4e16\u754c. \u043f\u0440\u0438\u0432\u0435\u0442 \u043c\u0438\u0440. \U0001f600 \U0001f44b
the the the and and and of of to to in in is is that that it it was was for for on on are are as as with with
"""

HAND = [
    "", " ", "  ", "   ", "a", " a", "a ", "  a  ", "Hello, world!", "Hello  world", "don't stop", "I'm, you're, we've, he'll, she'd, it's, can't",
    "'s", "'", "''", "'re'", "x'll'd", "DON'T", "123", "a1b22c333", " 42 ", "3.14159", "1,000,000", "\u0661\u0662\u0663 and \u2153 and \u00b2", "tab\there", "line\nbreak", "crlf\r\nline",
    "\n", "\n\n", " \n ", "a \n b", "a\n b", "a \nb", "a  \n\n  b", "trail  ", "trail\n", "\ttab", "nbsp\u00a0here", "nbsp\u00a0\u00a0 x", "em\u2003space", "ideographic\u3000space",
    "caf\u00e9", "cafe\u0301", "na\u00efve r\u00e9sum\u00e9", "\u00fcber stra\u00dfe", "\u4f60\u597d\u4e16\u754c", "\u4f60\u597d, world", "\u65e5\u672c\u8a9e\u306e\u30c6\u30ad\u30b9\u30c8", "\ud55c\uad6d\uc5b4",
    "\u043f\u0440\u0438\u0432\u0435\u0442 \u043c\u0438\u0440", "\u0645\u0631\u062d\u0628\u0627", "\u05e9\u05dc\u05d5\u05dd", "\U0001f600", "hi \U0001f44b\U0001f3fd there", "\U0001f468\u200d\U0001f469\u200d\U0001f467", "a\u200bb", "\ufeffbom",
    "<|im_start|>user\nHello<|im_end|>\n<|im_start|>assistant\n", "<|endoftext|>", "x<|im_end|>y", "<|im_start|><|im_end|>", "<|im_start", "<|im_start |>", "< |im_end|>", "<repo_name>a/b<file_sep>",
    "def f(x):\n    return x + 1\n", "if (a != b) { c = a << 2; }", "https://example.com/a?b=c&d=1", "user@example.com", "C:\\path\\file.txt", "snake_case camelCase PascalCase", "a--b---c", "...", "!!!", " !!! ", "?!",
    "$100 50% #tag @name", "x^2 + y^2 = z^2", "\u00a9 2024 \u2122 \u00ae", "\u201cquoted\u201d \u2018single\u2019 \u2014 dash", "\u00bd \u00bc \u00be", "\x00", "a\x00b", "\x7f", "\x1b[0m",
    "The quick brown fox jumps over the lazy dog.", "THE QUICK BROWN FOX", "tHe QuIcK", "supercalifragilisticexpialidocious", "antidisestablishmentarianism", "aaaaaaaaaaaaaaaaaaaaaaaa", "ababababab", "     x", "x     ",
    "'S", "DON'T 'LL 'Re 'VE", "'\u017f", "\u212a'\u212a", "!a", "!!a", "1a", "a\n\nb", " \n\n", "x  \r\n  y", "12 34", "!!\n\nx", " !\n", "a \n \n b", " \n x", "\n ", "a.\r\nb", "\u00a0a", "\u4e2d1\u6587", " '", "x '",
    "\u0627\u0644\u0639\u0631\u0628\u064a\u0629 123 abc", "\u0e2a\u0e27\u0e31\u0e2a\u0e14\u0e35", "\u0939\u093f\u0928\u094d\u0926\u0940", "\u2167 \u2160\u2161", "1\u00a02", "a\u2028b", "a\u0085b", "e\u0301\u0301", "\u1e9e", "\U0001d54f", "\u00b2\u00b3",
]

# More strings for the CLIP form, which changes the text to small letters.
FOLDED = [
    "A photo of a CAT", "\u03a3\u03bf\u03c6\u03cc\u03c2 \u03a3\u039f\u03a6\u039f\u03a3", "\u0130stanbul I\u0307", "\u01c5 \u01c4", "\u1e9e \u00df", "a\u2003\t\n b", "<|startoftext|>a photo<|endoftext|>", "<|STARTOFTEXT|> A", "<|ENDOFTEXT|> A", "a<|StartOfText|>b",
    "'S 'T it'S IT'S", "''s", "!'s", "year2024", "'tis", "\u0916\u0941\u0936 1\u0967", "\u212b \u2126", "\ufb01 \u0345", "\u10a0 \u13a0 \uab70", "\U00010400 \U0001e900",
]

PARTS = ["the", "The", " ", "  ", "\n", "\t", "a", "I", "'s", "'ll", "n't", "1", "23", "456", ".", ",", "!", "?", "-", "_", "(", ")", "\u00e9", "\u00df", "\u4e2d", "\u6587", "\U0001f600", "\u00a0", "word", "Token", "izer", "ing", "ed",
         "<|im_start|>", "<|im_end|>", "<|endoftext|>", "<", "|", ">", "im", "\u0301", "x", "Z", "0", "\u0663", "\r\n", "http", "://", "/", "="]


SPLIT = "(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\\r\\n\\p{L}\\p{N}]?\\p{L}+|\\p{N}| ?[^\\s\\p{L}\\p{N}]+[\\r\\n]*|\\s*[\\r\\n]+|\\s+(?!\\S)|\\s+"


# The pattern of CLIP.
WORDS = r"<\|startoftext\|>|<\|endoftext\|>|'s|'t|'re|'ve|'m|'ll|'d|[\p{L}]+|[\p{N}]|[^\s\p{L}\p{N}]+"


def strings(first=(), count=240, seed=7):
    out = list(first) + HAND
    rnd = random.Random(seed)
    while len(out) < count:
        out.append("".join(rnd.choice(PARTS) for _ in range(rnd.randint(1, 14))))
    return out


def rows(t, first=()):
    for s in strings(first):
        ids = t.encode(s, add_special_tokens=False).ids
        yield s, ids, t.decode(ids, skip_special_tokens=False), t.decode(ids, skip_special_tokens=True)


def fern(text):
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def trained():
    t = Tokenizer(models.BPE())
    t.pre_tokenizer = pre_tokenizers.Sequence([pre_tokenizers.Digits(individual_digits=True), pre_tokenizers.ByteLevel(add_prefix_space=False, use_regex=True)])
    t.decoder = decoders.ByteLevel()
    special = ["<|endoftext|>", "<|im_start|>", "<|im_end|>"]
    trainer = trainers.BpeTrainer(vocab_size=520, special_tokens=special, initial_alphabet=pre_tokenizers.ByteLevel.alphabet(), show_progress=False)
    t.train_from_iterator(CORPUS.split("\n"), trainer)
    return t


# A tokenizer of the form of CLIP.
def clip_form():
    t = Tokenizer(models.BPE(end_of_word_suffix="</w>", unk_token="<|endoftext|>"))
    t.normalizer = normalizers.Sequence([normalizers.NFC(), normalizers.Replace(Regex(r"\s+"), " "), normalizers.Lowercase()])
    t.pre_tokenizer = pre_tokenizers.Sequence([pre_tokenizers.Split(Regex(WORDS), "removed", invert=True), pre_tokenizers.ByteLevel(add_prefix_space=False)])
    alphabet = sorted(pre_tokenizers.ByteLevel.alphabet())
    trainer = trainers.BpeTrainer(vocab_size=620, special_tokens=alphabet + [c + "</w>" for c in alphabet], end_of_word_suffix="</w>", show_progress=False)
    t.train_from_iterator(CORPUS.split("\n"), trainer)
    # The trainer takes the alphabet as added tokens, so the file gets its
    # added tokens after the training.
    whole = json.loads(t.to_str())
    size = len(whole["model"]["vocab"])
    marks = [("<|startoftext|>", True), ("<|endoftext|>", False)]
    for i, (text, _) in enumerate(marks):
        whole["model"]["vocab"][text] = size + i
    whole["added_tokens"] = [dict(id=size + i, special=True, content=text, single_word=False, lstrip=False, rstrip=False, normalized=late) for i, (text, late) in enumerate(marks)]
    whole["post_processor"] = dict(type="RobertaProcessing", sep=["<|endoftext|>", size + 1], cls=["<|startoftext|>", size], trim_offsets=False, add_prefix_space=False)
    whole["decoder"] = dict(type="ByteLevel", add_prefix_space=True, trim_offsets=True)
    return Tokenizer.from_str(json.dumps(whole))


def cases(name, note, t, first=()):
    print(f"// {note}\npub function {name}(): Case[] {{\n  [")
    for s, ids, whole, plain in rows(t, first):
        print(f'    Case {{ text: "{s.encode().hex()}", ids: [{", ".join(map(str, ids))}], whole: "{whole.encode().hex()}", plain: "{plain.encode().hex()}" }},')
    print("  ]\n}\n")


def main():
    if len(sys.argv) > 1:
        for s, ids, whole, plain in rows(Tokenizer.from_file(sys.argv[1]), FOLDED):
            print(s.encode().hex() + "\t" + " ".join(map(str, ids)) + "\t" + whole.encode().hex() + "\t" + plain.encode().hex())
        return
    t = trained()
    whole = json.loads(t.to_str())
    print("// A small byte-level BPE tokenizer, and the tokens that the reference\n// library gives with it. scripts/gen-ai-tokenizer-vectors.py makes this\n// file. Do not edit it.\n")
    print("// One test string. `text`, `whole` and `plain` are UTF-8 in hexadecimal:\n// the string, its decoded tokens, and its decoded tokens with no special\n// tokens.\npub struct Case { text: string, ids: i32[], whole: string, plain: string }\n")
    print("// The `model` part of the tokenizer file.\npub function model(): string {\n  " + fern(json.dumps(whole["model"], ensure_ascii=True, separators=(",", ":"))) + "\n}\n")
    print("// The `added_tokens` part of the tokenizer file.\npub function added(): string {\n  " + fern(json.dumps(whole["added_tokens"], ensure_ascii=True, separators=(",", ":"))) + "\n}\n")
    cases("digits", "The tokens with the pre-tokenizer of SmolLM2: each digit apart, then byte level.", t)
    t.pre_tokenizer = pre_tokenizers.ByteLevel(add_prefix_space=False, use_regex=True)
    cases("bytes", "The tokens with the byte-level pre-tokenizer only, as GPT-2 has it.", t)
    t.normalizer = normalizers.NFC()
    cases("composed", "The tokens with the NFC normalizer and the byte-level pre-tokenizer.", t)
    t.pre_tokenizer = pre_tokenizers.Sequence([pre_tokenizers.Split(Regex(SPLIT), "isolated"), pre_tokenizers.ByteLevel(add_prefix_space=False, use_regex=False)])
    cases("pattern", "The tokens with the pre-tokenizer of Qwen: the NFC normalizer, a Split with a pattern, then byte level.", t)
    t = clip_form()
    print("// A whole tokenizer file with the form of CLIP.\npub function clip_file(): string {\n  " + fern(json.dumps(json.loads(t.to_str()), ensure_ascii=True, separators=(",", ":"))) + "\n}\n")
    cases("clip_words", "The tokens with the tokenizer of `clip_file`.", t, FOLDED)


if __name__ == "__main__":
    main()
