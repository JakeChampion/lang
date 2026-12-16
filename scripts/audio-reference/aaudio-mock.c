// AAudio.h defines clockid_t and two int64_t output pointers for this API.
#include <assert.h>
#include <stdint.h>
#include <stdlib.h>
#include <time.h>

static int mode;
static int calls;
static int64_t custom_position, custom_time;
static uintptr_t expected_slot;

typedef struct AAudioStream AAudioStream;
typedef int32_t aaudio_result_t;

void mock_timestamp_mode(int value) { mode = value; calls = 0; expected_slot = 0; }
void mock_timestamp_slot(uintptr_t slot) { expected_slot = slot; }
int mock_timestamp_calls(void) { return calls; }
void mock_timestamp_value(int64_t position, int64_t time_ns) {
    mode = 10; calls = 0; custom_position = position; custom_time = time_ns;
}

int64_t AAudioStream_getFramesWritten(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123 && calls == 0);
    calls++;
    return custom_position;
}

int64_t AAudioStream_getFramesRead(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123 && calls == 1);
    calls++;
    return custom_time;
}

int32_t AAudioStream_getXRunCount(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123);
    calls++;
    return mode == 0 ? 0 : mode == 1 ? 17 : -895;
}

aaudio_result_t AAudioStream_getTimestamp(AAudioStream *stream, clockid_t clock,
                                        int64_t *position, int64_t *time_ns) {
    _Static_assert(sizeof(clockid_t) == sizeof(int32_t), "clockid_t ABI");
    assert(stream == (AAudioStream *)123 && clock == CLOCK_MONOTONIC);
    assert(position != NULL && time_ns != NULL && position != time_ns);
    assert(time_ns == position + 1);
    assert(expected_slot == 0 || (uintptr_t)position == expected_slot);
    assert((uintptr_t)position % _Alignof(int64_t) == 0);
    assert(*position == -1 && *time_ns == -1);
    calls++;
    switch (mode) {
    case 0: *position = INT64_C(1099511627776); *time_ns = INT64_C(1125899906842624); return 0;
    case 1: *position = 0; *time_ns = 0; return 0;
    case 2: return -895; // AAUDIO_ERROR_INVALID_STATE, including asynchronous startup.
    case 3: *position = 48000; *time_ns = 1000000000; return -899;
    case 4: *position = -1; *time_ns = 1000000000; return 0;
    case 5: *position = 48000; *time_ns = -1; return 0;
    case 6: *position = 48000; return 0;
    case 7: *time_ns = 1000000000; return 0;
    case 8: *position = INT64_MAX; *time_ns = INT64_MAX; return 0;
    case 9: *position = 48000; *time_ns = 1000000000; return 5;
    case 10: *position = custom_position; *time_ns = custom_time; return 0;
    default: abort();
    }
}

// Every other operation aborts, so the timestamp query must remain read-only.
void AAudio_createStreamBuilder(void) { abort(); }
void AAudioStreamBuilder_setDirection(void) { abort(); }
void AAudioStreamBuilder_setSampleRate(void) { abort(); }
void AAudioStreamBuilder_setChannelCount(void) { abort(); }
void AAudioStreamBuilder_setFormat(void) { abort(); }
void AAudioStreamBuilder_setPerformanceMode(void) { abort(); }
void AAudioStreamBuilder_setUsage(void) { abort(); }
void AAudioStreamBuilder_setContentType(void) { abort(); }
void AAudioStreamBuilder_setInputPreset(void) { abort(); }
void AAudioStreamBuilder_setDataCallback(void) { abort(); }
void AAudioStreamBuilder_openStream(void) { abort(); }
void AAudioStreamBuilder_delete(void) { abort(); }
void AAudioStream_requestStart(void) { abort(); }
void AAudioStream_requestStop(void) { abort(); }
void AAudioStream_close(void) { abort(); }
void AAudioStream_getState(void) { abort(); }
void AAudioStream_read(void) { abort(); }
void AAudioStream_write(void) { abort(); }
void AAudioStream_getSampleRate(void) { abort(); }
void AAudioStream_getBufferCapacityInFrames(void) { abort(); }
void AAudioStream_setBufferSizeInFrames(void) { abort(); }
void AAudioStream_getBufferSizeInFrames(void) { abort(); }

int32_t AAudioStream_getDeviceId(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123 && calls == 0);
    calls++;
    return mode == 0 ? 42 : mode == 1 ? 0 : -1;
}

int32_t AAudioStream_getChannelCount(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123 && calls == 0);
    calls++;
    return mode == 12 ? 0 : 2;
}

int32_t AAudioStream_getFormat(AAudioStream *stream) {
    assert(stream == (AAudioStream *)123 && calls == 1);
    calls++;
    return mode == 13 ? -1 : 2;
}
