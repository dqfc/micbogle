#include "audio_linux.h"

#include <pulse/pulseaudio.h>
#include <pulse/simple.h>
#include <string.h>

#define SINK "micbogle_internal"

static pa_threaded_mainloop *loop;
static pa_context *context;
static uint32_t sink_module = PA_INVALID_INDEX;
static uint32_t source_module = PA_INVALID_INDEX;

static void wake(pa_context *c, void *unused) { pa_threaded_mainloop_signal(loop, 0); }

static void on_loaded(pa_context *c, uint32_t index, void *result) {
    *(uint32_t *)result = index;
    pa_threaded_mainloop_signal(loop, 0);
}

static void on_done(pa_context *c, int success, void *unused) {
    pa_threaded_mainloop_signal(loop, 0);
}

// Removes what a crashed Micbogle left behind.
static void on_module(pa_context *c, const pa_module_info *m, int eol, void *unused) {
    if (eol) {
        pa_threaded_mainloop_signal(loop, 0);
    } else if (m->argument && strstr(m->argument, SINK)) {
        pa_operation *o = pa_context_unload_module(c, m->index, NULL, NULL);
        if (o) pa_operation_unref(o);
    }
}

// Call with the loop locked.
static void finish(pa_operation *o) {
    if (!o) return;
    while (pa_operation_get_state(o) == PA_OPERATION_RUNNING &&
           PA_CONTEXT_IS_GOOD(pa_context_get_state(context)))
        pa_threaded_mainloop_wait(loop);
    pa_operation_unref(o);
}

static uint32_t load(const char *module, const char *arguments) {
    uint32_t index = PA_INVALID_INDEX;
    finish(pa_context_load_module(context, module, arguments, on_loaded, &index));
    return index;
}

int mic_create(void) {
    loop = pa_threaded_mainloop_new();
    if (!loop) return -1;
    context = pa_context_new(pa_threaded_mainloop_get_api(loop), "Micbogle");
    pa_context_set_state_callback(context, wake, NULL);
    if (pa_context_connect(context, NULL, PA_CONTEXT_NOFLAGS, NULL) < 0 ||
        pa_threaded_mainloop_start(loop) < 0) {
        mic_remove();
        return -1;
    }

    pa_threaded_mainloop_lock(loop);
    pa_context_state_t state;
    while ((state = pa_context_get_state(context)) != PA_CONTEXT_READY && PA_CONTEXT_IS_GOOD(state))
        pa_threaded_mainloop_wait(loop);
    if (state == PA_CONTEXT_READY) {
        finish(pa_context_get_module_info_list(context, on_module, NULL));
        // Volume controls such as KDE's leave out "virtual" devices. That should
        // be the internal output, not the microphone, which is the default.
        sink_module = load("module-null-sink",
            "sink_name=" SINK " rate=48000 channels=1 channel_map=mono "
            "sink_properties=\"device.description=Micbogle-internal node.virtual=true\"");
        if (sink_module != PA_INVALID_INDEX)
            source_module = load("module-remap-source",
                "master=" SINK ".monitor source_name=micbogle "
                "source_properties=\"device.description=Micbogle node.virtual=false\"");
    }
    int ok = source_module != PA_INVALID_INDEX;
    pa_threaded_mainloop_unlock(loop);
    if (!ok) mic_remove();
    return ok ? 0 : -1;
}

int mic_alive(void) {
    if (!loop) return 0;
    pa_threaded_mainloop_lock(loop);
    int alive = pa_context_get_state(context) == PA_CONTEXT_READY;
    pa_threaded_mainloop_unlock(loop);
    return alive;
}

void mic_remove(void) {
    if (!loop) return;
    pa_threaded_mainloop_lock(loop);
    if (pa_context_get_state(context) == PA_CONTEXT_READY) {
        if (source_module != PA_INVALID_INDEX)
            finish(pa_context_unload_module(context, source_module, on_done, NULL));
        if (sink_module != PA_INVALID_INDEX)
            finish(pa_context_unload_module(context, sink_module, on_done, NULL));
    }
    source_module = sink_module = PA_INVALID_INDEX;
    pa_context_set_state_callback(context, NULL, NULL);
    pa_context_disconnect(context);
    pa_context_unref(context);
    pa_threaded_mainloop_unlock(loop);
    pa_threaded_mainloop_stop(loop);
    pa_threaded_mainloop_free(loop);
    context = NULL;
    loop = NULL;
}

mic_stream *mic_open(int rate, int chunk_samples) {
    pa_sample_spec format = {.format = PA_SAMPLE_S16LE, .rate = rate, .channels = 1};
    uint32_t chunk = chunk_samples * sizeof(int16_t);
    pa_buffer_attr buffer = {
        .maxlength = (uint32_t)-1, .tlength = chunk * 10, .prebuf = chunk * 5,
        .minreq = chunk, .fragsize = (uint32_t)-1,
    };
    return pa_simple_new(NULL, "Micbogle", PA_STREAM_PLAYBACK, SINK, "Phone",
                         &format, NULL, &buffer, NULL);
}

int mic_write(mic_stream *s, const int16_t *samples, size_t count) {
    return pa_simple_write(s, samples, count * sizeof *samples, NULL);
}

void mic_close(mic_stream *s) { pa_simple_free(s); }
