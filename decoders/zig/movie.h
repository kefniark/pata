#ifndef PATM_H
#define PATM_H
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
/* Read 16 bytes, then fetch the complete index (including that header).
   patm_size validates the index and returns the expected total file length.
   Both functions return 0 on error. */
size_t patm_index_size(const uint8_t *p, size_t len);
uint64_t patm_size(const uint8_t *p, size_t len);
/* Pass the unchanged validated index to these calls. Positions count stereo
   sample pairs. End positions saturate at duration or frame count. */
bool patm_has_audio(const uint8_t *p);
uint64_t patm_sample(const uint8_t *p, uint32_t frame);
uint32_t patm_frame(const uint8_t *p, uint64_t sample);
/* Supply the indexed Paku packet for group i and distinct PCM storage.
   Capacity and result count interleaved int16 values. Zero on failure.
   Decode ahead of the mixer callback. */
size_t patm_audio(const uint8_t *p, uint32_t i, const uint8_t *data,
                  size_t len, int16_t *dst, size_t capacity);
#ifdef __cplusplus
}
#endif
#endif
