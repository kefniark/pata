#ifndef PATA_H
#define PATA_H
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct pata_decoder pata_decoder;
/* Read at least 16 header bytes. Returns total compressed bytes including
   the header, or zero for a short/invalid header. Validate application limits. */
size_t pata_group_size(const uint8_t *data, size_t length);
/* Allocate a context with malloc or equivalent (alignment >= 8).
   Keep the context at a fixed address from open through the last frame.
   Input must be one complete group and remain immutable. Pixel storage
   and context must be disjoint from each other and the input. */
size_t pata_context_size(void);
size_t pata_pixels(const uint8_t *data, size_t length);
size_t pata_open(pata_decoder *d, const uint8_t *data, size_t length,
                 uint8_t *pixels, size_t capacity); /* 1..4 bands, 0 on failure */
/* Call once per display frame, count = data[7]. Stop on any failure. */
bool pata_next(pata_decoder *d);
/* Read-only, valid after a successful frame until the next decode.
   Y, U, V, A use indices 0..3. Alpha is NULL for opaque frames. */
const uint8_t *pata_plane(const pata_decoder *d, size_t index);
/* Parallel alternative to pata_next. When pending, run each band exactly
   once and wait for all tasks. Call join even if nothing was pending.
   2 repeats this process, 1 delivers a picture, 0 means invalid input. */
bool pata_pending(const pata_decoder *d);
bool pata_band(pata_decoder *d, size_t lane);
uint32_t pata_join(pata_decoder *d);
#ifdef __cplusplus
}
#endif
#endif
