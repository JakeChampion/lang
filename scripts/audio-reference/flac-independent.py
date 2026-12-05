"""Decode native FLAC with libFLAC and verify its PCM MD5."""
import ctypes
import ctypes.util
from pathlib import Path


def verify_pcm(path, channels, bits, rate, expected):
    # libFLAC skips MD5 verification when STREAMINFO carries the all-zero sentinel.
    with Path(path).open('rb') as stream:
        header = stream.read(42)
    if (len(header) != 42 or header[:4] != b'fLaC' or header[4] & 0x7f != 0
            or int.from_bytes(header[5:8], 'big') != 34):
        raise ValueError(f'{path}: expected native FLAC STREAMINFO')
    if not any(header[26:42]):
        raise ValueError(f'{path}: missing STREAMINFO PCM MD5')
    library = ctypes.CDLL(ctypes.util.find_library('FLAC'))
    pointer = ctypes.c_void_p
    i32 = ctypes.c_int32
    library.FLAC__stream_decoder_new.restype = pointer
    library.FLAC__stream_decoder_set_md5_checking.argtypes = [pointer, ctypes.c_int]
    library.FLAC__stream_decoder_set_md5_checking.restype = ctypes.c_int
    library.FLAC__stream_decoder_init_file.argtypes = [pointer, ctypes.c_char_p, pointer, pointer, pointer, pointer]
    library.FLAC__stream_decoder_init_file.restype = ctypes.c_int
    library.FLAC__stream_decoder_process_until_end_of_stream.argtypes = [pointer]
    library.FLAC__stream_decoder_process_until_end_of_stream.restype = ctypes.c_int
    library.FLAC__stream_decoder_finish.argtypes = [pointer]
    library.FLAC__stream_decoder_finish.restype = ctypes.c_int
    library.FLAC__stream_decoder_delete.argtypes = [pointer]
    for field in ['channels', 'bits_per_sample', 'sample_rate']:
        function = getattr(library, 'FLAC__stream_decoder_get_' + field)
        function.argtypes = [pointer]
        function.restype = ctypes.c_uint
    errors = []
    position = 0

    @ctypes.CFUNCTYPE(ctypes.c_int, pointer, pointer, ctypes.POINTER(ctypes.POINTER(i32)), pointer)
    def write(decoder, frame, buffers, client):
        nonlocal position
        # FLAC__Frame starts with FLAC__FrameHeader.blocksize, an unsigned int.
        count = ctypes.cast(frame, ctypes.POINTER(ctypes.c_uint))[0]
        if not 1 <= count <= 65535 or library.FLAC__stream_decoder_get_channels(decoder) != channels:
            errors.append('unexpected decoded frame geometry')
            return 1
        if count * channels > len(expected) - position:
            errors.append("decoded more PCM than expected")
            return 1
        for at in range(count):
            for channel in range(channels):
                if buffers[channel][at] != expected[position]:
                    errors.append(f"PCM differs at interleaved sample {position}")
                    return 1
                position += 1
        return 0

    @ctypes.CFUNCTYPE(None, pointer, ctypes.c_int, pointer)
    def error(decoder, code, client):
        errors.append(code)

    decoder = library.FLAC__stream_decoder_new()
    if not decoder:
        raise MemoryError('libFLAC could not allocate a decoder')
    try:
        if not library.FLAC__stream_decoder_set_md5_checking(decoder, 1):
            raise ValueError('libFLAC could not enable PCM MD5 verification')
        status = library.FLAC__stream_decoder_init_file(decoder, str(Path(path)).encode(),
                                                        ctypes.cast(write, pointer), None,
                                                        ctypes.cast(error, pointer), None)
        if status != 0:
            raise ValueError(f'libFLAC could not open {path}: status {status}')
        if not library.FLAC__stream_decoder_process_until_end_of_stream(decoder) or errors:
            raise ValueError(f'libFLAC failed to decode {path}: {errors}')
        if position != len(expected):
            raise ValueError(f"{path}: decoded {position} PCM samples, expected {len(expected)}")
        actual = (library.FLAC__stream_decoder_get_channels(decoder),
                  library.FLAC__stream_decoder_get_bits_per_sample(decoder),
                  library.FLAC__stream_decoder_get_sample_rate(decoder))
        if actual != (channels, bits, rate):
            raise ValueError(f'unexpected FLAC channels, bits or rate: {actual}')
        if not library.FLAC__stream_decoder_finish(decoder):
            raise ValueError('libFLAC rejected the PCM MD5')
    finally:
        library.FLAC__stream_decoder_delete(decoder)
    version = ctypes.c_char_p.in_dll(library, 'FLAC__VERSION_STRING').value.decode()
    return version
