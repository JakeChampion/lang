"""Makes the lexicon of the keyboard from sentences.

    python3 make.py eng_sentences.tsv.bz2 lexicon.txt
    python3 make.py testdata/sentences.tsv testdata/lexicon.txt 2
    python3 make.py eng_sentences.tsv.bz2 lexicon.txt 5 en_full.txt

The third argument is the least count of a word or a pair, 5 without it.

The fourth argument is a file of counts from the subtitles of films, one
word and its count on each line (FrequencyWords of Hermit Dave, from
OpenSubtitles, CC BY-SA 4.0):
https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/en/en_full.txt
The sentences of Tatoeba use some words much more than a person who types
does, and some words much less. With the file, the count of a word is the
geometric mean of its count in the sentences and its count in the
subtitles, on the scale of the sentences. The sentences still give the
words, their capitals and the pairs. A lexicon made with the file has the
licence CC BY-SA 4.0.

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
import math
import re
import sys

WORDS = 40000
LEAST = 5
NEXT = 5
# The sentences of Tatoeba use these two names much more than other text.
NAMES = {"tom", "mary"}
TOKEN = re.compile(r"[A-Za-z]+(?:'[A-Za-z]+)*|[.!?]")


def blended(counts, path):
    """The counts of the sentences, each one with the count of `path`."""
    other = {}
    with open(path, encoding="utf-8") as lines:
        for line in lines:
            parts = line.split()
            if len(parts) == 2 and parts[0] in counts and parts[1].isdigit():
                other[parts[0]] = int(parts[1])
    if not other:
        return counts
    scale = sum(counts[key] for key in other) / sum(other.values())
    out = collections.Counter()
    for key, count in counts.items():
        out[key] = max(1, round(math.sqrt(count * (other.get(key, 0) * scale + 1))))
    return out


def main(source, target, others=""):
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
    shown = blended(counts, others) if others else counts
    with open(target, "w", encoding="ascii", newline="\n") as out:
        for key in sorted(kept, key=lambda key: key.encode()):
            seen = forms[key]
            # A word keeps its capital when most sentences write it so.
            form = max(seen, key=lambda form: (seen[form], form)) if seen else key
            out.write("w\t%s\t%d\n" % (form, shown[key]))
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
    main(sys.argv[1], sys.argv[2], sys.argv[4] if len(sys.argv) > 4 else "")
