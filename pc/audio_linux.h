// The Micbogle microphone, made with PulseAudio (or PipeWire speaking its
// language). Sound played into a hidden output comes out of the microphone.
#include <stddef.h>
#include <stdint.h>

// Creates the microphone. Returns 0 on success.
int mic_create(void);
// Whether the sound server is still there, and the microphone with it.
int mic_alive(void);
void mic_remove(void);

typedef struct pa_simple mic_stream;
mic_stream *mic_open(int rate, int chunk_samples);
// Blocks until there is room. Returns 0 on success.
int mic_write(mic_stream *s, const int16_t *samples, size_t count);
void mic_close(mic_stream *s);
