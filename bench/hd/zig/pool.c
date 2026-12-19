// Benchmark host only. Use the game's existing pool in an engine.
#define _POSIX_C_SOURCE 200809L
#include "pata.h"
#include <pthread.h>
#include <stdlib.h>

static pthread_barrier_t start, done;
static pthread_t threads[4];
static size_t ids[4], workers, bands;
static bool valid[4];
static pata_decoder *current;

static void run(size_t id) {
    valid[id] = true;
    for (size_t i = id; i < bands; i += workers) {
        if (!pata_band(current, i)) {
            valid[id] = false;
            break;
        }
    }
}

static void *worker(void *arg) {
    size_t id = *(size_t *)arg;
    for (;;) {
        pthread_barrier_wait(&start);
        if (!current) return NULL;
        run(id);
        pthread_barrier_wait(&done);
    }
}

void pool_init(size_t n) {
    workers = n;
    if (n < 2 || n > 4 || pthread_barrier_init(&start, NULL, n) ||
        pthread_barrier_init(&done, NULL, n)) abort();
    for (size_t i = 1; i < n; i++) {
        ids[i] = i;
        if (pthread_create(&threads[i], NULL, worker, &ids[i])) abort();
    }
}

bool pool_next(pata_decoder *d, size_t count) {
    current = d;
    bands = count;
    for (;;) {
        if (pata_pending(d)) {
            pthread_barrier_wait(&start);
            run(0);
            pthread_barrier_wait(&done);
            for (size_t i = 0; i < workers; i++) if (!valid[i]) return false;
        }
        uint32_t result = pata_join(d);
        if (result != 2) return result == 1;
    }
}

void pool_close(void) {
    current = NULL;
    pthread_barrier_wait(&start);
    for (size_t i = 1; i < workers; i++) pthread_join(threads[i], NULL);
    pthread_barrier_destroy(&start);
    pthread_barrier_destroy(&done);
}
