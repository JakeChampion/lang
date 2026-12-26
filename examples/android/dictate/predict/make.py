"""Makes the language model of the keyboard from sentences.

    python3 make.py lexicon.bin eng_sentences.tsv.bz2 corpus-webis-tldr-17.zip en_full.txt
    python3 make.py testdata/lexicon.bin testdata/sentences.tsv

It needs numpy. The model has the words, how probable each word is, and how
probable it is after the one word and the two words before it.

The inputs are:

- The English sentences of Tatoeba (tatoeba.org, CC BY 2.0 FR). Each line
  has a number, a language and a sentence, with tabs between them:
  https://downloads.tatoeba.org/exports/per_language/eng/eng_sentences.tsv.bz2
- The posts of Webis-TLDR-17 (Völske and others, CC BY 4.0), text that
  people wrote to each other. The first 700,000,000 bytes are sufficient:
  https://huggingface.co/datasets/webis/tldr-17/resolve/main/data/corpus-webis-tldr-17.zip
- The counts of words in the subtitles of films (FrequencyWords of Hermit
  Dave, CC BY-SA 4.0). They only help to find the words that are words:
  https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/en/en_full.txt

`lexicon.fern` tells the format of the output.
"""

import bz2
import collections
import json
import multiprocessing
import re
import struct
import sys
import zlib

import numpy

WORDS = 60000
# The part of the counts of Tatoeba in the sum of the counts, for one
# word of Tatoeba and one word of the posts.
SHARE = 2.0
DISCOUNT = 0.75
# A pair or a triple stays when the model loses at least this many bits
# without it, in the full text.
PAIR_BITS = 100.0
TRIPLE_BITS = 100.0
POST_BYTES = 700000000
MOST = 131072
WORD = re.compile(r"[A-Za-z]+(?:'[A-Za-z]+)*")
TOKEN = re.compile(r"[A-Za-z]+(?:'[A-Za-z]+)*(?![^\s.,!?;:)\"*'])|[.!?\n]|[^\s,.!?;:()\"*]+")
LINK = re.compile(r"\S*(?:://|www\.|/r/|/u/|@)\S*")
# The keyboard knows these words but does not offer them after a word.
HIDDEN = re.compile(r"^(?:.*(?:fuck|nigg|faggot|cunt|jizz|porn).*|(?:bull|dip|ape|horse|bat|chicken)?shit.*|bitch.*|whore.*|slut.*|dick(?:s|head|heads)?|cocks?|cocksucker.*|puss(?:y|ies)|asshole.*|ass|asses|dumbass.*|jackass.*|badass.*|bastards?|fag|fags|retard.*|rap(?:e|ed|es|ing|ist|ists)|cum|cumming|wank.*|tits|titties|boob.*|penis.*|vagina.*|dildo.*|blowjob.*|handjob.*|masturbat.*|orgasm.*|orgy|orgies|erection.*|incest|paki|spic|kike|chink|tranny|trannies|coon|coons|dyke|dykes|hooker.*|horny|sex|sexy|anal|anus|piss.*|twat.*|bollocks|arse.*|goddamn.*|damn|damned|dammit|motherf.*|killing|suicide|suicidal)$")


def text_of(line):
    return LINK.sub(" # ", line.replace("’", "'").replace("‘", "'"))


def sentences(path):
    opener = bz2.open if path.endswith(".bz2") else open
    out = []
    with opener(path, "rt", encoding="utf-8") as lines:
        for line in lines:
            out.append(line.rstrip("\n").split("\t")[-1] + "\n")
            if len(out) == 200000:
                yield "".join(out)
                out = []
    yield "".join(out)


def posts(path):
    """The posts of the first bytes of the zip file, which has one file."""
    with open(path, "rb") as file:
        head = file.read(30)
        name, extra = struct.unpack("<HH", head[26:30])
        file.read(name + extra)
        inflate = zlib.decompressobj(-15)
        rest = b""
        left = POST_BYTES
        while left > 0 and not inflate.eof:
            block = file.read(1 << 24)
            left -= len(block)
            if not block:
                break
            lines = (rest + inflate.decompress(block)).split(b"\n")
            rest = lines.pop()
            yield "\n".join((json.loads(line).get("body") or "").replace("\n", " ") for line in lines) + "\n"


def tokens(text):
    return TOKEN.findall(text_of(text))


def word_counts(text):
    """How often each word is there, and its forms not at a start."""
    counts = collections.Counter()
    forms = collections.Counter()
    start = True
    for token in tokens(text):
        if token in ".!?\n":
            start = True
            continue
        if WORD.fullmatch(token):
            counts[token.lower()] += 1
            if not start:
                forms[token] += 1
        start = False
    return counts, forms


IDS = {}


def pair_counts(text):
    """The counts of the words, the pairs and the triples of `text`."""
    start = len(IDS)
    other = start + 1
    ids = numpy.array([start] + [start if t in ".!?\n" else IDS.get(t.lower(), other) for t in tokens(text)], dtype=numpy.int64)
    one = numpy.bincount(ids, minlength=other + 1)[:start]
    a, b, c = ids[:-2], ids[1:-1], ids[2:]
    good = (ids[:-1] != other) & (ids[1:] < start)
    two = numpy.unique(ids[:-1][good] * MOST + ids[1:][good], return_counts=True)
    good = (a != other) & (b < start) & (c < start)
    three = numpy.unique((a[good] * MOST + b[good]) * MOST + c[good], return_counts=True)
    return one, two, three


def merged(parts):
    keys = numpy.concatenate([part[0] for part in parts])
    counts = numpy.concatenate([part[1] for part in parts]).astype(numpy.float64)
    order = numpy.argsort(keys, kind="stable")
    keys, counts = keys[order], counts[order]
    first = numpy.flatnonzero(numpy.r_[True, keys[1:] != keys[:-1]])
    return keys[first], numpy.add.reduceat(counts, first)


def words_of(sources, films):
    """The words of the model, each with the form that text shows."""
    counts, forms = [], []
    for _, blocks in sources:
        count, form = collections.Counter(), collections.Counter()
        with multiprocessing.Pool() as pool:
            for c, f in pool.imap_unordered(word_counts, blocks()):
                count.update(c)
                form.update(f)
        counts.append(count)
        forms.append(form)
    if len(sources) == 1:
        kept = {w for w, n in counts[0].items() if n >= 2}
    else:
        book, talk = counts
        film = {}
        with open(films, encoding="utf-8") as lines:
            for line in lines:
                parts = line.split()
                if len(parts) == 2 and parts[1].isdigit():
                    film[parts[0]] = int(parts[1])
        kept = set()
        for w in set(book) | set(talk):
            if len(w) == 1 and w not in ("a", "i"):
                continue
            if book[w] >= 5 or book[w] >= 2 and talk[w] >= 25 or len(w) > 2 and talk[w] >= 50 and ("'" in w or film.get(w, 0) >= 1000):
                kept.add(w)
        # A word that is only a word without its apostrophe, such as "dont".
        for w in [w for w in kept if "'" in w]:
            bare = w.replace("'", "")
            if bare in kept and book[w] > 300 * book[bare]:
                kept.discard(bare)
    total = sum(counts, collections.Counter())
    kept = set(sorted(kept, key=lambda w: (-total[w], w))[:WORDS])
    shown = {}
    # The sentences of Tatoeba write a word with more care.
    for form in reversed(forms):
        best = {}
        for word, n in form.items():
            key = word.lower()
            if key in kept and (n, word) > best.get(key, (2 if len(sources) > 1 else 0, "")):
                best[key] = (n, word)
        shown.update({key: word for key, (n, word) in best.items()})
    # A name that Tatoeba uses much more than other people do tells nothing.
    rare = set()
    if len(sources) > 1:
        scale = sum(book.values()) / sum(talk.values())
        rare = {w for w in kept if book[w] >= 200 and book[w] > 12 * scale * (talk[w] + 1)}
    return sorted(kept, key=lambda w: w.encode()), shown, rare


def spans(keys):
    """The start of each run of equal context, and the context."""
    contexts = keys // MOST
    first = numpy.flatnonzero(numpy.r_[True, contexts[1:] != contexts[:-1]])
    return contexts[first], first, numpy.diff(numpy.r_[first, len(keys)])


def level(keys, counts, lower, bits):
    """The entries that stay of the pairs or the triples `keys`: their
    probabilities, and for each context the weight of `lower`."""
    contexts, first, sizes = spans(keys)
    total = numpy.add.reduceat(counts, first)
    weight = numpy.minimum(1.0, (DISCOUNT * sizes + 1) / (total + 1))
    each = numpy.repeat(numpy.arange(len(contexts)), sizes)
    p = numpy.maximum(0.0, counts - DISCOUNT) / (total[each] + 1) + weight[each] * lower
    stays = counts * numpy.log2(p / (weight[each] * lower)) >= bits
    keys, p, lower, each = keys[stays], p[stays], lower[stays], each[stays]
    used = numpy.unique(each)
    # The words that do not stay share the rest of the probability.
    left = 1.0 - numpy.bincount(each, p, len(contexts))
    under = 1.0 - numpy.bincount(each, lower, len(contexts))
    weight = numpy.clip(left / numpy.maximum(under, 1e-9), 1e-6, 1.0)
    return keys, p, contexts[used], weight[used]


def looked_up(keys, wanted):
    at = numpy.minimum(numpy.searchsorted(keys, wanted), len(keys) - 1)
    return at, keys[at] == wanted


def steps(p):
    """A probability as the number of eighths of a bit, 0 to 255."""
    return numpy.clip(numpy.rint(-8 * numpy.log2(p)), 0, 255).astype(numpy.uint8).tobytes()


def main(target, *paths):
    sources = [(SHARE, lambda: sentences(paths[0]))]
    if len(paths) > 1:
        sources.append((1.0, lambda: posts(paths[1])))
    words, shown, rare = words_of(sources, paths[2] if len(paths) > 2 else "")
    n = len(words)
    IDS.update({w: k for k, w in enumerate(words)})
    ones, twos, threes = numpy.zeros(n), [], []
    names = numpy.array([w in rare for w in words] + [False, False])
    for share, blocks in sources:
        with multiprocessing.Pool() as pool:
            parts = pool.map(pair_counts, blocks(), chunksize=1)
        one = sum(part[0] for part in parts) * share
        two = merged([part[1] for part in parts])
        three = merged([part[2] for part in parts])
        if share != 1.0 and len(sources) > 1:
            one[names[:n]] = 0
            two = two[0][~names[two[0] % MOST]], two[1][~names[two[0] % MOST]]
            three = three[0][~names[three[0] % MOST]], three[1][~names[three[0] % MOST]]
        ones += one
        twos.append((two[0], two[1] * share))
        threes.append((three[0], three[1] * share))
    pairs, pair_n = merged(twos)
    triples, triple_n = merged(threes)
    hidden = numpy.array([bool(HIDDEN.match(w)) for w in words])
    good = ~hidden[pairs % MOST]
    pairs, pair_n = pairs[good], pair_n[good]
    good = ~hidden[triples % MOST] & (triple_n > 1.5 if len(sources) > 1 else triple_n > 0)
    triples, triple_n = triples[good], triple_n[good]
    ones[hidden] = 0
    p1 = (ones + 0.5) / (ones.sum() + 0.5 * n)
    small = len(sources) == 1
    pairs, p2, firsts, weight2 = level(pairs, pair_n, p1[pairs % MOST], 0.0 if small else PAIR_BITS)
    # The probability of the last word of each triple after one word.
    under = triples % (MOST * MOST)
    at, found = looked_up(firsts, under // MOST)
    lower = numpy.where(found, weight2[at], 1.0) * p1[under % MOST]
    at, found = looked_up(pairs, under)
    lower = numpy.where(found, p2[at], lower)
    triples, p3, befores, weight3 = level(triples, triple_n, lower, 0.0 if small else TRIPLE_BITS)
    _, pair_at, _ = spans(pairs)
    _, triple_at, _ = spans(triples)
    text = "".join(shown.get(w, w) + "\n" for w in words).encode("ascii")
    two = (firsts // 1).astype("<u4")
    three = ((befores // MOST) << 16 | befores % MOST).astype("<u4")
    with open(target, "wb") as out:
        out.write(b"FERNLEX2")
        out.write(struct.pack("<6I", len(text), n, len(two), len(pairs), len(three), len(triples)))
        # The numbers of 4 bytes come first, and then those of 2 and of 1.
        for part in (two, numpy.r_[pair_at, len(pairs)].astype("<u4"), three, numpy.r_[triple_at, len(triples)].astype("<u4")):
            out.write(part.tobytes())
        out.write((pairs % MOST).astype("<u2").tobytes())
        out.write((triples % MOST).astype("<u2").tobytes())
        for part in (p1, weight2, p2, weight3, p3):
            out.write(steps(part))
        out.write(text)
    print(n, "words,", len(pairs), "pairs,", len(triples), "triples; not from Tatoeba:", " ".join(sorted(rare)))


if __name__ == "__main__":
    main(*sys.argv[1:])
