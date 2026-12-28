#ifndef ICHOR_RT_H
#define ICHOR_RT_H

#include <stdint.h>
#include <stddef.h>
#include <stdbool.h>

#ifdef __cplusplus
extern "C" {
#endif

// ---------------------------------------------------------------------------
// Core Owned Zero-GC Value Types
// ---------------------------------------------------------------------------

typedef struct {
    const char *ptr;
    int64_t len;
} IchorStr;

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} IchorVec;

typedef struct {
    uint8_t *data;
    int64_t len;
    int64_t cap;
} IchorBytes;

typedef struct {
    uint8_t *buf;
    int64_t pos;
    int64_t cap;
    void *prev_chunk;
} IchorArena;

typedef struct {
    uint8_t *ctrl;
    int64_t *keys;
    int64_t *vals;
    int64_t cap;
    int64_t len;
    uint64_t seed;
} IchorMap;

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} IchorHeap;

// ---------------------------------------------------------------------------
// Traps, Assertions & IO
// ---------------------------------------------------------------------------
void ichor_bounds_trap(int64_t idx, int64_t len);
void ichor_div0_trap(void);
void ichor_assert(int64_t cond);
void ichor_println_i64(int64_t v);
void ichor_println_f64(double v);
void ichor_println_bool(int64_t v);
void ichor_println_str(const char *s, int64_t len);
void ichor_print_str(const char *s, int64_t len);
void ichor_print_i64(int64_t v);

// ---------------------------------------------------------------------------
// Vec[i64] (Stack-Unboxable 24B Header + Unchecked Octagon-Proved Fast Path)
// ---------------------------------------------------------------------------
IchorVec *ichor_vec_new(int64_t cap);
void ichor_vec_grow(IchorVec *v);
void ichor_vec_push(IchorVec *v, int64_t val);
int64_t ichor_vec_pop(IchorVec *v);
int64_t ichor_vec_len(IchorVec *v);
int64_t ichor_vec_get_checked(IchorVec *v, int64_t idx);
void ichor_vec_set_checked(IchorVec *v, int64_t idx, int64_t val);
void ichor_vec_clear(IchorVec *v);
void ichor_vec_free(IchorVec *v);

static inline void ichor_vec_push_fast(IchorVec *v, int64_t val) {
    if (__builtin_expect(v->len == v->cap, 0)) {
        ichor_vec_grow(v);
    }
    v->data[v->len++] = val;
}
static inline int64_t ichor_vec_get_unchecked(IchorVec *v, int64_t idx) {
    return v->data[idx];
}
static inline void ichor_vec_set_unchecked(IchorVec *v, int64_t idx, int64_t val) {
    v->data[idx] = val;
}

// ---------------------------------------------------------------------------
// Scoped O(1) Bump Arena
// ---------------------------------------------------------------------------
IchorArena *ichor_arena_new(int64_t initial_bytes);
void *ichor_arena_alloc(IchorArena *a, int64_t bytes);
void ichor_arena_reset(IchorArena *a);
void ichor_arena_free(IchorArena *a);

// ---------------------------------------------------------------------------
// Keyed SwissTable HashMap (HashDoS-safe + Lemire fastrange sizing)
// ---------------------------------------------------------------------------
IchorMap *ichor_map_new(int64_t cap);
void ichor_map_insert(IchorMap *m, int64_t key, int64_t val);
int64_t ichor_map_get_or(IchorMap *m, int64_t key, int64_t def);
int64_t ichor_map_contains(IchorMap *m, int64_t key);
int64_t ichor_map_remove(IchorMap *m, int64_t key);
int64_t ichor_map_len(IchorMap *m);
void ichor_map_free(IchorMap *m);

// ---------------------------------------------------------------------------
// 4-ary Cache-Friendly BinaryHeap
// ---------------------------------------------------------------------------
IchorHeap *ichor_heap_new(int64_t cap);
void ichor_heap_push(IchorHeap *h, int64_t val);
int64_t ichor_heap_pop(IchorHeap *h);
int64_t ichor_heap_len(IchorHeap *h);
void ichor_heap_free(IchorHeap *h);

// ---------------------------------------------------------------------------
// High-Performance Systems Kernels (Radix Sort, Hardware CRC32C, SHA-256, Base64)
// ---------------------------------------------------------------------------
void ichor_sort_asc(IchorVec *v);
void ichor_sort_desc(IchorVec *v);
int64_t ichor_sort_is_sorted(IchorVec *v);

uint32_t ichor_crc32c(const uint8_t *data, int64_t len);
uint64_t ichor_wyhash_u64(uint64_t x);
void ichor_sha256(const uint8_t *data, int64_t len, uint8_t out32[32]);
int64_t ichor_base64_encode(const uint8_t *src, int64_t len, char *dst);
int64_t ichor_base64_decode(const char *src, int64_t len, uint8_t *dst);

// ---------------------------------------------------------------------------
// Time & Deterministic PRNG
// ---------------------------------------------------------------------------
int64_t ichor_time_now_ns(void);
uint64_t ichor_splitmix64(uint64_t x);

#ifdef __cplusplus
}
#endif

#endif // ICHOR_RT_H
