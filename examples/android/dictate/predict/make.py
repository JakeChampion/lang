"""Makes the lexicon of the keyboard from sentences.

    python3 make.py eng_sentences.tsv.bz2 lexicon.txt
    python3 make.py testdata/sentences.tsv testdata/lexicon.txt 2

The third argument is the least count of a word or a pair, 5 without it.

The input is the English sentences of Tatoeba (tatoeba.org, CC BY 2.0 FR):
https://downloads.tatoeba.org/exports/per_language/eng/eng_sentences.tsv.bz2
Each line has a number, a language and a sentence, with tabs between them.

The output has one line for each word and one line for each first word of
a pair, in the order of the bytes of the small letters of the word:

    w <tab> word <tab> count
    p <tab> first word in small letters <tab> next words, most frequent first

The first word "^" is the start of a sentence.
"""

import bz2
import collections
import re
import sys

WORDS = 20000
LEAST = 5
NEXT = 5
# The sentences of Tatoeba use these two names much more than other text.
NAMES = {"tom", "mary"}
TOKEN = re.compile(r"[A-Za-z]+(?:'[A-Za-z]+)*|[.!?]")


def main(source, target):
    forms = collections.defaultdict(collections.Counter)
    counts = collections.Counter()
    pairs = collections.defaultdict(collections.Counter)
    opener = bz2.open if source.endswith(".bz2") else open
    with opener(source, "rt", encoding="utf-8") as lines:
        for line in lines:
            before = "^"
            for token in TOKEN.findall(line.rstrip("\n").split("\t")[-1]):
                if token in ".!?":
                    before = "^"
                    continue
                key = token.lower()
                counts[key] += 1
                # The first word of a sentence does not tell its own case.
                if before != "^":
                    forms[key][token] += 1
                pairs[before][key] += 1
                before = key
    kept = sorted(counts, key=lambda key: (-counts[key], key))[:WORDS]
    kept = {key for key in kept if counts[key] >= LEAST}
    with open(target, "w", encoding="ascii", newline="\n") as out:
        for key in sorted(kept, key=lambda key: key.encode()):
            seen = forms[key]
            # A word keeps its capital when most sentences write it so.
            form = max(seen, key=lambda form: (seen[form], form)) if seen else key
            out.write("w\t%s\t%d\n" % (form, counts[key]))
        for before in sorted(pairs, key=lambda key: key.encode()):
            if before != "^" and before not in kept:
                continue
            ranked = sorted(pairs[before].items(), key=lambda item: (-item[1], item[0]))
            words = [key for key, count in ranked if key in kept and key not in NAMES and count >= LEAST][:NEXT]
            if words:
                out.write("p\t%s\t%s\n" % (before, " ".join(words)))


if __name__ == "__main__":
    if len(sys.argv) > 3:
        LEAST = int(sys.argv[3])
    main(sys.argv[1], sys.argv[2])
