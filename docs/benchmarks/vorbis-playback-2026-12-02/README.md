# Indexed Vorbis playback on x86-64 Linux

Seven fresh processes per implementation decoded each of the 36 pinned file
and seek fixtures on an Intel Xeon Platinum 8573C running Linux 6.18.57.
The reference used Debian libvorbisfile and libvorbis 1.3.7-3 and libogg
1.3.5-3+b2. The collector alternated the Fern and reference process order.
Each inner interval covers opening the file, indexing or positioning,
decoding through EOF, computing the PCM checksum and closing the file.
Host load and filesystem cache state were uncontrolled.

The mixed-rate chained file contained 0.266470 seconds of audio. Its median
playback time was 8.33 ms in Fern and 1.58 ms in the reference. Each link
contributes its frame count divided by its own sample rate. Across seven
trials the two decoders processed 31.2 and 168.8 audio seconds per wall
second respectively. The p50 and p95 use nearest rank over whole-file times.

The raw record contains all 504 trial observations, input and executable
hashes, and the per-file PCM comparisons. [Compressed JSON](x86-64-linux.json.gz)

Build the reference driver against libvorbisfile 1.3.7, then run the collector
with the native self-host compiler.

```sh
cc -O2 scripts/audio-reference/vorbis-file.c -lvorbisfile -o /tmp/vorbis-reference
scripts/bench-vorbis-file --compiler bin/fern-selfhost --reference /tmp/vorbis-reference --trials 7
```
