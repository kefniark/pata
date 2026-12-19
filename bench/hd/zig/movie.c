/* Exercise both native libraries using the generated 95-frame fixture. */
#include "movie.h"
#include "pata.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>

static uint32_t word(const uint8_t *p) {
    return p[0] | p[1] << 8 | p[2] << 16 | (uint32_t)p[3] << 24;
}

int main(void) {
    FILE *f = fopen("cue.pata", "rb");
    uint8_t table[80];
    assert(f && fread(table, 1, sizeof table, f) == sizeof table);
    assert(!patm_index_size(table, 15) && patm_index_size(table, 16) == 80);
    assert(!patm_size(table, 79));
    table[16]++;
    assert(!patm_size(table, 80));
    table[16]--;
    assert(patm_size(table, 80) > 80 && patm_has_audio(table));
    uint8_t silent[80];
    FILE *s = fopen("silent.pata", "rb");
    assert(s && fread(silent, 1, sizeof silent, s) == sizeof silent);
    assert(patm_size(silent, 80) > 80 && !patm_has_audio(silent));
    silent[40] = 1;
    assert(!patm_size(silent, 80));
    fclose(s);
    assert(patm_sample(table, 95) == 152152);
    for (unsigned i = 1; i <= 95; ++i) {
        uint64_t s = patm_sample(table, i);
        assert(patm_frame(table, s) == i && patm_frame(table, s-1) == i-1);
    }
    pata_decoder *d = malloc(pata_context_size());
    for (unsigned i = 0; i < 4; ++i) {
        const uint8_t *entry = table + 16*(1+i);
        size_t a = word(entry+8), v = word(entry+12);
        size_t n = 2*(patm_sample(table, 30*i+30)-patm_sample(table, 30*i));
        uint8_t *data = malloc(a+v);
        int16_t *pcm = malloc(2*n);
        assert(data && pcm && fread(data, 1, a+v, f) == a+v);
        assert(!patm_audio(table, i, data, a, pcm, n-1));
        assert(patm_audio(table, i, data, a, pcm, n) == n);
        assert(fwrite(pcm, 2, n, stdout) == n);
        size_t size = pata_pixels(data+a, v);
        uint8_t *pixels = malloc(size);
        assert(d && size && pixels && pata_open(d, data+a, v, pixels, size));
        for (unsigned j = 0; j < data[a+7]; ++j) {
            unsigned frame = i*30+j;
            assert(pata_next(d));
            assert((pata_plane(d, 0)[0] > 128) ==
                (frame == 10 || frame == 29 || frame == 30 || frame == 61 || frame == 90));
        }
        free(pixels);
        free(data);
        free(pcm);
    }
    assert((uint64_t)ftell(f) == patm_size(table, 80) && fgetc(f) == EOF);
    fclose(f);
    free(d);
}
