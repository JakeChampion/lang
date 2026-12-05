# Independent WavPack 5.8.1 qualification through its public C API.
# Source: 4827b9889665b937b6ed71b9c6c0123152cd7a02.
from array import array
import ctypes as C
import hashlib

lib = C.CDLL("libwavpack.so.1")
lib.WavpackGetLibraryVersionString.restype = C.c_char_p
if lib.WavpackGetLibraryVersionString() != b"5.8.1":
    raise RuntimeError("WavPack 5.8.1 is required")


class Config(C.Structure):
    _fields_ = (
        [("bitrate", C.c_float), ("shaping_weight", C.c_float)]
        + [
            (n, C.c_int)
            for n in [
                "bits_per_sample",
                "bytes_per_sample",
                "qmode",
                "flags",
                "xmode",
                "num_channels",
                "float_norm_exp",
                "block_samples",
                "worker_threads",
                "sample_rate",
                "channel_mask",
            ]
        ]
        + [
            ("md5_checksum", C.c_ubyte * 16),
            ("md5_read", C.c_ubyte),
            ("num_tag_strings", C.c_int),
            ("tag_strings", C.c_void_p),
        ]
    )


if C.sizeof(Config) != 88:
    raise RuntimeError("unexpected WavPack configuration layout")
CALL = C.CFUNCTYPE(C.c_int, C.c_void_p, C.c_void_p, C.c_int32)
lib.WavpackOpenFileOutput.argtypes = [CALL, C.c_void_p, C.c_void_p]
lib.WavpackOpenFileOutput.restype = C.c_void_p
lib.WavpackSetConfiguration64.argtypes = [
    C.c_void_p,
    C.POINTER(Config),
    C.c_int64,
    C.c_void_p,
]
lib.WavpackPackInit.argtypes = [C.c_void_p]
lib.WavpackPackSamples.argtypes = [C.c_void_p, C.POINTER(C.c_int32), C.c_uint32]
lib.WavpackFlushSamples.argtypes = [C.c_void_p]
lib.WavpackCloseFile.argtypes = [C.c_void_p]
lib.WavpackCloseFile.restype = C.c_void_p
lib.WavpackOpenFileInput.argtypes = [C.c_char_p, C.c_char_p, C.c_int, C.c_int]
lib.WavpackOpenFileInput.restype = C.c_void_p
lib.WavpackUnpackSamples.argtypes = [C.c_void_p, C.POINTER(C.c_int32), C.c_uint32]
lib.WavpackGetNumErrors.argtypes = [C.c_void_p]
for name in [
    "WavpackGetNumChannels",
    "WavpackGetBitsPerSample",
    "WavpackGetSampleRate",
    "WavpackGetMode",
    "WavpackGetFloatNormExp",
    "WavpackGetChannelMask",
]:
    getattr(lib, name).argtypes = [C.c_void_p]
lib.WavpackGetChannelMask.restype = C.c_uint32
lib.WavpackGetErrorMessage.argtypes = [C.c_void_p]
lib.WavpackGetErrorMessage.restype = C.c_char_p
lib.WavpackGetTagItem.argtypes = [C.c_void_p, C.c_char_p, C.c_char_p, C.c_int]
lib.WavpackStoreMD5Sum.argtypes = [C.c_void_p, C.c_void_p]
lib.WavpackGetMD5Sum.argtypes = [C.c_void_p, C.c_void_p]


def source_bytes(samples, width, floating):
    if width == 1 and not floating:
        return bytes((value + 128) & 255 for value in samples)
    mask = (1 << (width * 8)) - 1
    return b"".join((value & mask).to_bytes(width, "little") for value in samples)


def source_md5(samples, width, floating):
    digest = hashlib.md5()
    for start in range(0, len(samples), 4096):
        digest.update(source_bytes(samples[start:start + 4096], width, floating))
    return digest.digest()


def encode(
    samples, channels, bits, rate, flags=0, block=128, floating=False, md5=False
):
    chunks = []

    @CALL
    def output(_, p, n):
        chunks.append(C.string_at(p, n))
        return 1

    config = Config()
    config.bits_per_sample = bits
    config.bytes_per_sample = (bits + 7) // 8
    config.num_channels = channels
    config.sample_rate = rate
    config.flags = flags | (0x80 if floating else 0)
    config.float_norm_exp = 127 if floating else 0
    config.block_samples = block
    config.channel_mask = {
        1: 4,
        2: 3,
        3: 7,
        4: 0x33,
        5: 0x37,
        6: 0x3F,
        7: 0x70F,
        8: 0x63F,
    }.get(channels, 0)
    if md5:
        config.flags |= 0x8000000
    if channels <= 0 or len(samples) % channels:
        raise ValueError("expected complete WavPack input frames")
    frames = len(samples) // channels
    ctx = lib.WavpackOpenFileOutput(output, None, None)
    if not ctx:
        raise RuntimeError("could not open WavPack encoder")
    try:
        if not lib.WavpackSetConfiguration64(ctx, C.byref(config), frames, None):
            raise ValueError(lib.WavpackGetErrorMessage(ctx))
        if not lib.WavpackPackInit(ctx):
            raise ValueError(lib.WavpackGetErrorMessage(ctx))
        batch = min(frames, 4096)
        data = (C.c_int32 * (batch * channels))()
        source = None
        if isinstance(samples, array) and samples.typecode == "i" and samples.itemsize == 4:
            source = memoryview(samples)
            target = memoryview(data).cast("B").cast("i")
        for frame in range(0, frames, 4096):
            count = min(batch, frames - frame)
            start = frame * channels
            size = count * channels
            if source is None:
                data[:size] = samples[start:start + size]
            else:
                target[:size] = source[start:start + size]
            if not lib.WavpackPackSamples(ctx, data, count):
                raise ValueError(lib.WavpackGetErrorMessage(ctx))
        if not lib.WavpackFlushSamples(ctx):
            raise ValueError(lib.WavpackGetErrorMessage(ctx))
        if md5:
            digest = C.create_string_buffer(source_md5(samples, config.bytes_per_sample, floating))
            if not lib.WavpackStoreMD5Sum(ctx, digest) or not lib.WavpackFlushSamples(ctx):
                raise ValueError(lib.WavpackGetErrorMessage(ctx))
    finally:
        lib.WavpackCloseFile(ctx)
    return b"".join(chunks)


def verify(path, samples, channels):
    if channels <= 0 or len(samples) % channels:
        raise ValueError("expected complete WavPack reference frames")
    error = C.create_string_buffer(100)
    ctx = lib.WavpackOpenFileInput(str(path).encode(), error, 2, 0)
    if not ctx:
        raise ValueError(error.value)
    try:
        if lib.WavpackGetNumChannels(ctx) != channels:
            raise ValueError("unexpected WavPack channel count")
        frames = len(samples) // channels
        batch = min(frames, 4096)
        out = (C.c_int32 * (batch * channels))()
        decoded = memoryview(out).cast("B").cast("i")
        expected = memoryview(samples) if isinstance(samples, array) and samples.typecode == "i" else None
        for frame in range(0, frames, 4096):
            count = min(batch, frames - frame)
            start = frame * channels
            size = count * channels
            if lib.WavpackUnpackSamples(ctx, out, count) != count:
                raise ValueError("decoded WavPack PCM differs from the reference")
            if expected is not None:
                matches = decoded[:size] == expected[start:start + size]
            else:
                matches = out[:size] == list(samples[start:start + size])
            if not matches:
                raise ValueError("decoded WavPack PCM differs from the reference")
        extra = (C.c_int32 * channels)()
        if lib.WavpackUnpackSamples(ctx, extra, 1) or lib.WavpackGetNumErrors(ctx):
            raise ValueError("unexpected trailing WavPack samples or decode error")
        info = {
            key: getattr(lib, "WavpackGet" + name)(ctx)
            for key, name in [
                ("channels", "NumChannels"),
                ("depth", "BitsPerSample"),
                ("rate", "SampleRate"),
                ("mode", "Mode"),
                ("norm_exp", "FloatNormExp"),
                ("channel_mask", "ChannelMask"),
            ]
        }
        title = C.create_string_buffer(100)
        lib.WavpackGetTagItem(ctx, b"Title", title, 100)
        info["title"] = title.value.decode()
        digest = C.create_string_buffer(16)
        info["md5"] = None
        if lib.WavpackGetMD5Sum(ctx, digest):
            if digest.raw != source_md5(samples, (info["depth"] + 7) // 8, bool(info["mode"] & 8)):
                raise ValueError("decoded WavPack PCM MD5 differs from the reference")
            info["md5"] = digest.raw.hex()
        return info
    finally:
        lib.WavpackCloseFile(ctx)
