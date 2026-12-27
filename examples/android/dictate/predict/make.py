"""Makes the language model of the keyboard from sentences.

    python3 make.py lexicon.bin eng_sentences.tsv.bz2 corpus-webis-tldr-17.zip en_full.txt
    python3 make.py lexicon-de.bin --language de deu_sentences.tsv.bz2 de_full.txt
    python3 make.py testdata/lexicon.bin testdata/sentences.tsv
    python3 make.py testdata/lexicon-de.bin --language de testdata/sentences-de.tsv

It needs numpy. The model has the words, how probable each word is, and how
probable it is after the one word and the two words before it.

The inputs are:

- The sentences of Tatoeba (tatoeba.org, CC BY 2.0 FR) in the language. Each
  line has a number, a language and a sentence, with tabs between them:
  https://downloads.tatoeba.org/exports/per_language/eng/eng_sentences.tsv.bz2
  https://downloads.tatoeba.org/exports/per_language/deu/deu_sentences.tsv.bz2
- The posts of Webis-TLDR-17 (Völske and others, CC BY 4.0), text that
  people wrote to each other, for English only. The first 700,000,000 bytes
  are sufficient:
  https://huggingface.co/datasets/webis/tldr-17/resolve/main/data/corpus-webis-tldr-17.zip
- The counts of words in the subtitles of films (FrequencyWords of Hermit
  Dave, CC BY-SA 4.0). For English they only help to find the words that are
  words. For a language with no posts they also tell how probable a word is:
  https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/en/en_full.txt
  https://raw.githubusercontent.com/hermitdave/FrequencyWords/master/content/2018/de/de_full.txt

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
# The same for a language with the sentences of Tatoeba only.
ALONE_BITS = 20.0
POST_BYTES = 700000000
MOST = 131072
LINK = re.compile(r"\S*(?:://|www\.|/r/|/u/|@)\S*")
# The letters of the words of each language.
LETTERS = {"en": "A-Za-z", "de": "A-Za-zÄÖÜäöüß"}
# The keyboard knows these words but does not offer them after a word.
HIDDEN = {
    "en": r"^(?:.*(?:fuck|nigg|faggot|cunt|jizz|porn).*|(?:bull|dip|ape|horse|bat|chicken)?shit.*|bitch.*|whore.*|slut.*|dick(?:s|head|heads)?|cocks?|cocksucker.*|puss(?:y|ies)|asshole.*|ass|asses|dumbass.*|jackass.*|badass.*|bastards?|fag|fags|retard.*|rap(?:e|ed|es|ing|ist|ists)|cum|cumming|wank.*|tits|titties|boob.*|penis.*|vagina.*|dildo.*|blowjob.*|handjob.*|masturbat.*|orgasm.*|orgy|orgies|erection.*|incest|paki|spic|kike|chink|tranny|trannies|coon|coons|dyke|dykes|hooker.*|horny|sex|sexy|anal|anus|piss.*|twat.*|bollocks|arse.*|goddamn.*|damn|damned|dammit|motherf.*|killing|suicide|suicidal)$",
    "de": r"^(?:.*(?:fick|fotze|nigger|neger|porno|hure|arschl|wichs|schlampe|schwuchtel|kanake|muschi|vergewalt|scheiß|scheiss|nutte|selbstmord).*|arsch|ärsche|schwanz|schwänze|titten|möse|penis|vagina|sex|sexy|geil|geile|geiler|geilen|bastarde?|spast|spasti|pisse|pissen|kacke|verdammt|verdammte[nrsm]?|miststück|zigeuner)$",
}
# A word gets a capital in the list when this part of its uses has one. In
# German a word such as "essen" is a verb and a noun.
CAPITAL = {"en": 0.0, "de": 0.9}
# The words of one letter.
ONE = {"en": ("a", "i"), "de": ()}
LANGUAGE = sys.argv[sys.argv.index("--language") + 1] if "--language" in sys.argv else "en"
WORD = re.compile(rf"[{LETTERS[LANGUAGE]}]+(?:'[{LETTERS[LANGUAGE]}]+)*")
TOKEN = re.compile(WORD.pattern + r"(?![^\s.,!?;:)\"*'])|[.!?\n]|[^\s,.!?;:()\"*]+")
OFFENSIVE = re.compile(HIDDEN[LANGUAGE])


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


def film_counts(films):
    out = {}
    with open(films, encoding="utf-8") as lines:
        for line in lines:
            parts = line.split()
            if len(parts) == 2 and parts[1].isdigit():
                out[parts[0]] = int(parts[1])
    return out


def words_of(sources, film):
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
    if not film:
        kept = {w for w, n in counts[0].items() if n >= 2}
    elif len(sources) == 1:
        book, talk = counts[0], film
        kept = {w for w, n in book.items() if (len(w) > 1 or w in ONE[LANGUAGE]) and (n >= 5 or film.get(w, 0) >= 20)}
    else:
        book, talk = counts
        kept = set()
        for w in set(book) | set(talk):
            if len(w) == 1 and w not in ONE[LANGUAGE]:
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
        every = collections.Counter()
        for word, n in form.items():
            every[word.lower()] += n
        for word, n in form.items():
            key = word.lower()
            if word != key and n < CAPITAL[LANGUAGE] * every[key]:
                continue
            if key in kept and (n, word) > best.get(key, (2 if len(sources) > 1 else 0, "")):
                best[key] = (n, word)
        shown.update({key: word for key, (n, word) in best.items()})
    # A name that Tatoeba uses much more than other people do tells nothing.
    rare = set()
    if film:
        scale = sum(book.values()) / sum(talk.values())
        rare = {w for w in kept if book[w] >= 200 and book[w] > 12 * scale * (talk.get(w, 0) + 1)}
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
    if len(paths) > 2:
        sources.append((1.0, lambda: posts(paths[1])))
    film = film_counts(paths[-1]) if len(paths) > 1 else {}
    words, shown, rare = words_of(sources, film)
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
    alone = bool(film) and len(sources) == 1
    if alone:
        # The films and the sentences tell the same amount about a word. A
        # name of the sentences counts as often as in the films.
        heard = numpy.array([film.get(w, 0) for w in words], dtype=numpy.float64)
        heard *= ones.sum() / heard.sum()
        part = numpy.where(names[:n], heard / numpy.maximum(ones, 1.0), 1.0)
        ones = ones * part + heard
        pair_n = pair_n * part[pairs % MOST]
        triple_n = triple_n * part[triples % MOST]
    hidden = numpy.array([bool(OFFENSIVE.match(w)) for w in words])
    good = ~hidden[pairs % MOST]
    pairs, pair_n = pairs[good], pair_n[good]
    good = ~hidden[triples % MOST] & (triple_n > 1.5 if film else triple_n > 0)
    triples, triple_n = triples[good], triple_n[good]
    ones[hidden] = 0
    p1 = (ones + 0.5) / (ones.sum() + 0.5 * n)
    small = not film
    pair_bits, triple_bits = (0.0, 0.0) if small else (ALONE_BITS, ALONE_BITS) if alone else (PAIR_BITS, TRIPLE_BITS)
    pairs, p2, firsts, weight2 = level(pairs, pair_n, p1[pairs % MOST], pair_bits)
    # The probability of the last word of each triple after one word.
    under = triples % (MOST * MOST)
    at, found = looked_up(firsts, under // MOST)
    lower = numpy.where(found, weight2[at], 1.0) * p1[under % MOST]
    at, found = looked_up(pairs, under)
    lower = numpy.where(found, p2[at], lower)
    triples, p3, befores, weight3 = level(triples, triple_n, lower, triple_bits)
    _, pair_at, _ = spans(pairs)
    _, triple_at, _ = spans(triples)
    text = "".join(shown.get(w, w) + "\n" for w in words).encode("utf-8")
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
    values = sys.argv[1:]
    if "--language" in values:
        at = values.index("--language")
        del values[at : at + 2]
    main(*values)
