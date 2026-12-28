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
    const char **data;
    int64_t len;
    int64_t cap;
} IchorStrVec;

typedef struct {
    char *data;
    int64_t len;
    int64_t cap;
} IchorSB;

typedef struct {
    uint8_t *buf;
    int64_t pos;
    int64_t cap;
    void *prev_chunk;
} IchorArena;

typedef struct {
    int64_t k;
    int64_t v;
} IchorMapEntry;

typedef struct {
    uint8_t *ctrl;
    IchorMapEntry *entries;
    int64_t cap;
    int64_t len;
    int64_t growth_left;
    uint64_t seed;
} IchorMap;

typedef struct {
    uint8_t *ctrl;
    const char **keys;
    int64_t *vals;
    int64_t cap;
    int64_t len;
    int64_t growth_left;
} IchorStrMap;

typedef struct {
    int64_t *data;
    int64_t len;
    int64_t cap;
} IchorHeap;

typedef struct {
    uint64_t *tape;
    int64_t tape_len;
    int64_t root_len;
    int64_t valid;
} IchorJsonDoc;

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
void ichor_println_cstr(const char *s);
void ichor_eprintln_cstr(const char *s);
void ichor_print_str(const char *s, int64_t len);
void ichor_print_cstr(const char *s);
void ichor_print_i64(int64_t v);

// ---------------------------------------------------------------------------
// Vec[i64] (Stack-Unboxable 24B Header + Unchecked Octagon-Proved Fast Path)
// ---------------------------------------------------------------------------
void ichor_vec_init(IchorVec *v, int64_t cap);
void ichor_vec_destroy(IchorVec *v);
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
// Bytes (Zero-Page Friendly Compact Buffer)
// ---------------------------------------------------------------------------
IchorBytes *ichor_bytes_new(int64_t cap);
IchorBytes *ichor_bytes_zeroed(int64_t n);
void ichor_bytes_push(IchorBytes *b, int64_t val);
int64_t ichor_bytes_len(IchorBytes *b);
int64_t ichor_bytes_get(IchorBytes *b, int64_t idx);
void ichor_bytes_set(IchorBytes *b, int64_t idx, int64_t val);
void ichor_bytes_free(IchorBytes *b);

// ---------------------------------------------------------------------------
// StrVec, StrMap, StringBuilder & Strings (Self-Hosting Compiler Core!)
// ---------------------------------------------------------------------------
IchorStrVec *ichor_strvec_new(int64_t cap);
void ichor_strvec_push(IchorStrVec *v, const char *s);
const char *ichor_strvec_pop(IchorStrVec *v);
const char *ichor_strvec_get(IchorStrVec *v, int64_t idx);
void ichor_strvec_set(IchorStrVec *v, int64_t idx, const char *s);
int64_t ichor_strvec_len(IchorStrVec *v);
void ichor_strvec_clear(IchorStrVec *v);
void ichor_strvec_free(IchorStrVec *v);

IchorStrMap *ichor_strmap_new(int64_t cap);
void ichor_strmap_insert(IchorStrMap *m, const char *key, int64_t val);
int64_t ichor_strmap_get_or(IchorStrMap *m, const char *key, int64_t def);
int64_t ichor_strmap_contains(IchorStrMap *m, const char *key);
void ichor_strmap_clear(IchorStrMap *m);
void ichor_strmap_free(IchorStrMap *m);

IchorSB *ichor_sb_new(int64_t cap);
void ichor_sb_push_str(IchorSB *sb, const char *s);
void ichor_sb_push_slice(IchorSB *sb, const char *s, int64_t start, int64_t end);
void ichor_sb_push_byte(IchorSB *sb, int64_t ch);
void ichor_sb_push_i64(IchorSB *sb, int64_t v);
int64_t ichor_sb_len(IchorSB *sb);
const char *ichor_sb_finish(IchorSB *sb);
void ichor_sb_clear(IchorSB *sb);
void ichor_sb_free(IchorSB *sb);

int64_t ichor_str_len(const char *s);
int64_t ichor_str_eq(const char *a, const char *b);
int64_t ichor_str_byte_at(const char *s, int64_t idx);
const char *ichor_str_slice(const char *s, int64_t start, int64_t end);
const char *ichor_str_concat(const char *a, const char *b);
int64_t ichor_str_contains(const char *hay, const char *needle);
int64_t ichor_str_starts_with(const char *s, const char *pref);
int64_t ichor_str_ends_with(const char *s, const char *suf);
int64_t ichor_str_find(const char *hay, const char *needle);
const char *ichor_str_from_i64(int64_t v);
int64_t ichor_str_parse_i64(const char *s);

// ---------------------------------------------------------------------------
// Scoped O(1) Bump Arena
// ---------------------------------------------------------------------------
IchorArena *ichor_arena_new(int64_t initial_bytes);
void *ichor_arena_alloc(IchorArena *a, int64_t bytes);
void ichor_arena_reset(IchorArena *a);
void ichor_arena_free(IchorArena *a);

// ---------------------------------------------------------------------------
// 16-Way NEON/SSE2 SwissTable HashMap (AoS Single Cache-Line + Fastrange!)
// ---------------------------------------------------------------------------
IchorMap *ichor_map_new(int64_t cap);
void ichor_map_insert(IchorMap *m, int64_t key, int64_t val);
int64_t ichor_map_get_or(IchorMap *m, int64_t key, int64_t def);
int64_t ichor_map_contains(IchorMap *m, int64_t key);
int64_t ichor_map_remove(IchorMap *m, int64_t key);
int64_t ichor_map_len(IchorMap *m);
void ichor_map_free(IchorMap *m);

// ---------------------------------------------------------------------------
// 4-ary Bottom-Up Floyd BinaryHeap
// ---------------------------------------------------------------------------
IchorHeap *ichor_heap_new(int64_t cap);
void ichor_heap_push(IchorHeap *h, int64_t val);
int64_t ichor_heap_pop(IchorHeap *h);
int64_t ichor_heap_len(IchorHeap *h);
void ichor_heap_free(IchorHeap *h);

// ---------------------------------------------------------------------------
// Hardware-Accelerated Systems Kernels
// ---------------------------------------------------------------------------
void ichor_sort_asc(IchorVec *v);
void ichor_sort_desc(IchorVec *v);
int64_t ichor_sort_is_sorted(IchorVec *v);

uint32_t ichor_crc32c(const uint8_t *data, int64_t len);
int64_t ichor_crc32c_bytes(IchorBytes *b);
uint64_t ichor_wyhash_u64(uint64_t x);

void ichor_sha256(const uint8_t *data, int64_t len, uint8_t out32[32]);
const char *ichor_sha256_bytes(IchorBytes *b);
const char *ichor_sha256_str(const char *s);

int64_t ichor_base64_encode(const uint8_t *src, int64_t len, char *dst);
int64_t ichor_base64_decode(const char *src, int64_t len, uint8_t *dst);
const char *ichor_base64_encode_bytes(IchorBytes *b);
IchorBytes *ichor_base64_decode_to_bytes(const char *s);

IchorJsonDoc *ichor_json_parse(const char *s);
int64_t ichor_json_is_valid(IchorJsonDoc *d);
int64_t ichor_json_len(IchorJsonDoc *d);
void ichor_json_free(IchorJsonDoc *d);

// ---------------------------------------------------------------------------
// POSIX FS, OS Process & CLI Runtime (for 100% Self-Hosted Compiler!)
// ---------------------------------------------------------------------------
void ichor_rt_init_args(int argc, char **argv);
int64_t ichor_sys_argc(void);
const char *ichor_sys_arg(int64_t idx);
int64_t ichor_sys_exec(const char *cmd);
void ichor_sys_exit(int64_t code);
const char *ichor_fs_read_text(const char *path);
int64_t ichor_fs_write_text(const char *path, const char *content);
int64_t ichor_fs_write_bytes(const char *path, IchorBytes *b);
int64_t ichor_fs_exists(const char *path);

// ---------------------------------------------------------------------------
// Time & PRNG
// ---------------------------------------------------------------------------
int64_t ichor_time_now_ns(void);
uint64_t ichor_splitmix64(uint64_t x);

#ifdef __cplusplus
}
#endif

#endif // ICHOR_RT_H
