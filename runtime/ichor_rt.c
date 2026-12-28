#define _POSIX_C_SOURCE 200809L
#include "ichor_rt.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <sys/stat.h>

#if defined(__aarch64__)
#include <arm_neon.h>
#if defined(__ARM_FEATURE_CRC32)
#include <arm_acle.h>
#define ICHOR_ARM_CRC32 1
#endif
#if defined(__ARM_FEATURE_SHA2)
#define ICHOR_ARM_SHA2 1
#endif
#define ICHOR_ARM_NEON 1
#elif defined(__x86_64__)
#include <immintrin.h>
#if defined(__SSE4_2__)
#define ICHOR_X86_CRC32 1
#endif
#if defined(__SSE2__)
#define ICHOR_X86_SSE2 1
#endif
#if defined(__SHA__)
#define ICHOR_X86_SHA 1
#endif
#endif

// ---------------------------------------------------------------------------
// Traps, Assertions & IO
// ---------------------------------------------------------------------------

void ichor_bounds_trap(int64_t idx, int64_t len) {
    fprintf(stderr, "ichor runtime panic: index out of bounds (index=%lld, len=%lld)\n",
            (long long)idx, (long long)len);
    abort();
}

void ichor_div0_trap(void) {
    fprintf(stderr, "ichor runtime panic: division by zero\n");
    abort();
}

void ichor_assert(int64_t cond) {
    if (!cond) {
        fprintf(stderr, "ichor runtime panic: assertion failed\n");
        abort();
    }
}

void ichor_println_i64(int64_t v) { printf("%lld\n", (long long)v); }
void ichor_println_f64(double v)  { printf("%g\n", v); }
void ichor_println_bool(int64_t v){ printf("%s\n", v ? "true" : "false"); }
void ichor_println_str(const char *s, int64_t len) {
    if (s && len > 0) fwrite(s, 1, (size_t)len, stdout);
    fputc('\n', stdout);
}
void ichor_println_cstr(const char *s) { puts(s ? s : ""); }
void ichor_eprintln_cstr(const char *s) { fprintf(stderr, "%s\n", s ? s : ""); }
void ichor_print_str(const char *s, int64_t len) {
    if (s && len > 0) fwrite(s, 1, (size_t)len, stdout);
}
void ichor_print_cstr(const char *s) { if (s) fputs(s, stdout); }
void ichor_print_i64(int64_t v) { printf("%lld", (long long)v); }

// ---------------------------------------------------------------------------
// Vec[i64] (Stack-Unboxable + Heap Wrapper)
// ---------------------------------------------------------------------------

void ichor_vec_init(IchorVec *v, int64_t cap) {
    if (cap < 8) cap = 8;
    v->data = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
    v->len = 0;
    v->cap = cap;
}

void ichor_vec_destroy(IchorVec *v) {
    if (v && v->data) {
        free(v->data);
        v->data = NULL;
        v->len = 0;
        v->cap = 0;
    }
}

IchorVec *ichor_vec_new(int64_t cap) {
    IchorVec *v = (IchorVec *)malloc(sizeof(IchorVec));
    ichor_vec_init(v, cap);
    return v;
}

void ichor_vec_grow(IchorVec *v) {
    int64_t ncap = v->cap < 8 ? 8 : v->cap * 2;
    v->data = (int64_t *)realloc(v->data, (size_t)ncap * sizeof(int64_t));
    v->cap = ncap;
}

void ichor_vec_push(IchorVec *v, int64_t val) {
    if (__builtin_expect(v->len == v->cap, 0)) ichor_vec_grow(v);
    v->data[v->len++] = val;
}

int64_t ichor_vec_pop(IchorVec *v) {
    if (__builtin_expect(v->len <= 0, 0)) ichor_bounds_trap(-1, 0);
    return v->data[--v->len];
}

int64_t ichor_vec_len(IchorVec *v) { return v->len; }

int64_t ichor_vec_get_checked(IchorVec *v, int64_t idx) {
    if (__builtin_expect((uint64_t)idx >= (uint64_t)v->len, 0)) {
        ichor_bounds_trap(idx, v->len);
    }
    return v->data[idx];
}

void ichor_vec_set_checked(IchorVec *v, int64_t idx, int64_t val) {
    if (__builtin_expect((uint64_t)idx >= (uint64_t)v->len, 0)) {
        ichor_bounds_trap(idx, v->len);
    }
    v->data[idx] = val;
}

void ichor_vec_clear(IchorVec *v) { v->len = 0; }

void ichor_vec_free(IchorVec *v) {
    if (!v) return;
    free(v->data);
    free(v);
}

// ---------------------------------------------------------------------------
// Bytes (calloc zero-page friendly!)
// ---------------------------------------------------------------------------

IchorBytes *ichor_bytes_new(int64_t cap) {
    IchorBytes *b = (IchorBytes *)malloc(sizeof(IchorBytes));
    if (cap < 16) cap = 16;
    b->data = (uint8_t *)malloc((size_t)cap);
    b->len = 0;
    b->cap = cap;
    return b;
}

IchorBytes *ichor_bytes_zeroed(int64_t n) {
    IchorBytes *b = (IchorBytes *)malloc(sizeof(IchorBytes));
    if (n < 0) n = 0;
    b->data = (uint8_t *)calloc((size_t)(n > 0 ? n : 1), 1);
    b->len = n;
    b->cap = n > 0 ? n : 1;
    return b;
}

void ichor_bytes_push(IchorBytes *b, int64_t val) {
    if (__builtin_expect(b->len == b->cap, 0)) {
        b->cap = b->cap < 16 ? 16 : b->cap * 2;
        b->data = (uint8_t *)realloc(b->data, (size_t)b->cap);
    }
    b->data[b->len++] = (uint8_t)val;
}

int64_t ichor_bytes_len(IchorBytes *b) { return b->len; }
int64_t ichor_bytes_get(IchorBytes *b, int64_t idx) { return (int64_t)b->data[idx]; }
void ichor_bytes_set(IchorBytes *b, int64_t idx, int64_t val) { b->data[idx] = (uint8_t)val; }
void ichor_bytes_free(IchorBytes *b) { if (b) { free(b->data); free(b); } }

// ---------------------------------------------------------------------------
// StrVec, StrMap, StringBuilder & Strings (Self-Hosting Compiler Support)
// ---------------------------------------------------------------------------

IchorStrVec *ichor_strvec_new(int64_t cap) {
    IchorStrVec *v = (IchorStrVec *)malloc(sizeof(IchorStrVec));
    if (cap < 8) cap = 8;
    v->data = (const char **)malloc((size_t)cap * sizeof(const char *));
    v->len = 0;
    v->cap = cap;
    return v;
}

void ichor_strvec_push(IchorStrVec *v, const char *s) {
    if (__builtin_expect(v->len == v->cap, 0)) {
        v->cap *= 2;
        v->data = (const char **)realloc(v->data, (size_t)v->cap * sizeof(const char *));
    }
    v->data[v->len++] = s ? s : "";
}

const char *ichor_strvec_pop(IchorStrVec *v) {
    if (v->len <= 0) return "";
    return v->data[--v->len];
}

const char *ichor_strvec_get(IchorStrVec *v, int64_t idx) {
    if ((uint64_t)idx >= (uint64_t)v->len) return "";
    return v->data[idx];
}

void ichor_strvec_set(IchorStrVec *v, int64_t idx, const char *s) {
    if ((uint64_t)idx < (uint64_t)v->len) v->data[idx] = s ? s : "";
}

int64_t ichor_strvec_len(IchorStrVec *v) { return v->len; }
void ichor_strvec_clear(IchorStrVec *v) { v->len = 0; }
void ichor_strvec_free(IchorStrVec *v) { if (v) { free(v->data); free(v); } }

static inline uint64_t fnv1a_cstr(const char *s) {
    uint64_t h = 14695981039346656037ULL;
    if (!s) return h;
    for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
        h ^= (uint64_t)*p;
        h *= 1099511628211ULL;
    }
    return h ^ (h >> 33);
}

#define CTRL_EMPTY 0x80u
#define CTRL_DEL   0xFEu

static void strmap_alloc(IchorStrMap *m, int64_t cap) {
    cap = ((cap + 15) / 16) * 16;
    if (cap < 16) cap = 16;
    m->cap = cap;
    m->len = 0;
    m->growth_left = (cap * 7) / 8;
    m->ctrl = (uint8_t *)malloc((size_t)(cap + 16));
    memset(m->ctrl, CTRL_EMPTY, (size_t)(cap + 16));
    m->keys = (const char **)calloc((size_t)cap, sizeof(const char *));
    m->vals = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
}

IchorStrMap *ichor_strmap_new(int64_t cap) {
    IchorStrMap *m = (IchorStrMap *)malloc(sizeof(IchorStrMap));
    strmap_alloc(m, (cap * 8) / 7 + 16);
    return m;
}

static void strmap_grow(IchorStrMap *m) {
    uint8_t *oc = m->ctrl;
    const char **ok = m->keys;
    int64_t *ov = m->vals;
    int64_t ocap = m->cap;
    strmap_alloc(m, ocap * 2);
    for (int64_t i = 0; i < ocap; i++) {
        if ((oc[i] & 0x80u) == 0) ichor_strmap_insert(m, ok[i], ov[i]);
    }
    free(oc); free(ok); free(ov);
}

void ichor_strmap_insert(IchorStrMap *m, const char *key, int64_t val) {
    if (!key) key = "";
    if (__builtin_expect(m->growth_left <= 0, 0)) strmap_grow(m);
    uint64_t h = fnv1a_cstr(key);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = (int64_t)(((__uint128_t)h * (__uint128_t)(uint64_t)m->cap) >> 64);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == CTRL_EMPTY) {
            m->ctrl[pos] = tag;
            m->keys[pos] = key;
            m->vals[pos] = val;
            m->len++;
            m->growth_left--;
            return;
        }
        if (c == tag && strcmp(m->keys[pos], key) == 0) {
            m->vals[pos] = val;
            return;
        }
        if (++pos == m->cap) pos = 0;
    }
}

int64_t ichor_strmap_get_or(IchorStrMap *m, const char *key, int64_t def) {
    if (!key) key = "";
    uint64_t h = fnv1a_cstr(key);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = (int64_t)(((__uint128_t)h * (__uint128_t)(uint64_t)m->cap) >> 64);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == CTRL_EMPTY) return def;
        if (c == tag && strcmp(m->keys[pos], key) == 0) return m->vals[pos];
        if (++pos == m->cap) pos = 0;
    }
}

int64_t ichor_strmap_contains(IchorStrMap *m, const char *key) {
    if (!key) key = "";
    uint64_t h = fnv1a_cstr(key);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = (int64_t)(((__uint128_t)h * (__uint128_t)(uint64_t)m->cap) >> 64);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == CTRL_EMPTY) return 0;
        if (c == tag && strcmp(m->keys[pos], key) == 0) return 1;
        if (++pos == m->cap) pos = 0;
    }
}

void ichor_strmap_clear(IchorStrMap *m) {
    memset(m->ctrl, CTRL_EMPTY, (size_t)(m->cap + 16));
    m->len = 0;
    m->growth_left = (m->cap * 7) / 8;
}

void ichor_strmap_free(IchorStrMap *m) {
    if (!m) return;
    free(m->ctrl); free(m->keys); free(m->vals); free(m);
}

IchorSB *ichor_sb_new(int64_t cap) {
    IchorSB *sb = (IchorSB *)malloc(sizeof(IchorSB));
    if (cap < 64) cap = 64;
    sb->data = (char *)malloc((size_t)cap);
    sb->len = 0;
    sb->cap = cap;
    sb->data[0] = '\0';
    return sb;
}

static inline void sb_reserve(IchorSB *sb, int64_t extra) {
    if (__builtin_expect(sb->len + extra + 1 > sb->cap, 0)) {
        int64_t ncap = sb->cap * 2;
        while (ncap < sb->len + extra + 1) ncap *= 2;
        sb->data = (char *)realloc(sb->data, (size_t)ncap);
        sb->cap = ncap;
    }
}

void ichor_sb_push_str(IchorSB *sb, const char *s) {
    if (!s || !*s) return;
    int64_t n = (int64_t)strlen(s);
    sb_reserve(sb, n);
    memcpy(sb->data + sb->len, s, (size_t)n);
    sb->len += n;
    sb->data[sb->len] = '\0';
}

void ichor_sb_push_slice(IchorSB *sb, const char *s, int64_t start, int64_t end) {
    if (!s || end <= start) return;
    int64_t n = end - start;
    sb_reserve(sb, n);
    memcpy(sb->data + sb->len, s + start, (size_t)n);
    sb->len += n;
    sb->data[sb->len] = '\0';
}

void ichor_sb_push_byte(IchorSB *sb, int64_t ch) {
    sb_reserve(sb, 1);
    sb->data[sb->len++] = (char)ch;
    sb->data[sb->len] = '\0';
}

void ichor_sb_push_i64(IchorSB *sb, int64_t v) {
    char buf[32];
    int n = snprintf(buf, sizeof(buf), "%lld", (long long)v);
    sb_reserve(sb, n);
    memcpy(sb->data + sb->len, buf, (size_t)n);
    sb->len += n;
    sb->data[sb->len] = '\0';
}

int64_t ichor_sb_len(IchorSB *sb) { return sb->len; }

const char *ichor_sb_finish(IchorSB *sb) {
    char *out = (char *)malloc((size_t)(sb->len + 1));
    memcpy(out, sb->data, (size_t)(sb->len + 1));
    return out;
}

void ichor_sb_clear(IchorSB *sb) { sb->len = 0; sb->data[0] = '\0'; }
void ichor_sb_free(IchorSB *sb) { if (sb) { free(sb->data); free(sb); } }

int64_t ichor_str_len(const char *s) { return s ? (int64_t)strlen(s) : 0; }
int64_t ichor_str_eq(const char *a, const char *b) {
    if (a == b) return 1;
    if (!a) a = "";
    if (!b) b = "";
    return strcmp(a, b) == 0 ? 1 : 0;
}
int64_t ichor_str_byte_at(const char *s, int64_t idx) {
    if (!s || idx < 0) return 0;
    return (int64_t)(unsigned char)s[idx];
}
const char *ichor_str_slice(const char *s, int64_t start, int64_t end) {
    if (!s || end <= start) return "";
    int64_t n = end - start;
    char *out = (char *)malloc((size_t)(n + 1));
    memcpy(out, s + start, (size_t)n);
    out[n] = '\0';
    return out;
}
const char *ichor_str_concat(const char *a, const char *b) {
    if (!a) a = "";
    if (!b) b = "";
    size_t la = strlen(a), lb = strlen(b);
    char *out = (char *)malloc(la + lb + 1);
    memcpy(out, a, la);
    memcpy(out + la, b, lb + 1);
    return out;
}
int64_t ichor_str_contains(const char *hay, const char *needle) {
    if (!hay || !needle) return 0;
    return strstr(hay, needle) != NULL ? 1 : 0;
}
int64_t ichor_str_starts_with(const char *s, const char *pref) {
    if (!s || !pref) return 0;
    size_t pl = strlen(pref);
    return strncmp(s, pref, pl) == 0 ? 1 : 0;
}
int64_t ichor_str_ends_with(const char *s, const char *suf) {
    if (!s || !suf) return 0;
    size_t sl = strlen(s), fl = strlen(suf);
    if (fl > sl) return 0;
    return memcmp(s + sl - fl, suf, fl) == 0 ? 1 : 0;
}
int64_t ichor_str_find(const char *hay, const char *needle) {
    if (!hay || !needle) return -1;
    const char *p = strstr(hay, needle);
    return p ? (int64_t)(p - hay) : -1;
}
const char *ichor_str_from_i64(int64_t v) {
    char *out = (char *)malloc(32);
    snprintf(out, 32, "%lld", (long long)v);
    return out;
}
int64_t ichor_str_parse_i64(const char *s) {
    if (!s) return 0;
    return (int64_t)strtoll(s, NULL, 0);
}

// ---------------------------------------------------------------------------
// Scoped O(1) Bump Arena
// ---------------------------------------------------------------------------

typedef struct ArenaChunk {
    struct ArenaChunk *prev;
    uint8_t *buf;
    int64_t cap;
} ArenaChunk;

IchorArena *ichor_arena_new(int64_t initial_bytes) {
    if (initial_bytes < 65536) initial_bytes = 65536;
    IchorArena *a = (IchorArena *)malloc(sizeof(IchorArena));
    a->buf = (uint8_t *)malloc((size_t)initial_bytes);
    a->pos = 0;
    a->cap = initial_bytes;
    a->prev_chunk = NULL;
    return a;
}

void *ichor_arena_alloc(IchorArena *a, int64_t bytes) {
    int64_t aligned = (bytes + 7) & ~7LL;
    if (__builtin_expect(a->pos + aligned > a->cap, 0)) {
        ArenaChunk *old = (ArenaChunk *)malloc(sizeof(ArenaChunk));
        old->prev = (ArenaChunk *)a->prev_chunk;
        old->buf = a->buf;
        old->cap = a->cap;
        int64_t ncap = a->cap * 2;
        if (ncap < aligned) ncap = aligned * 2;
        a->buf = (uint8_t *)malloc((size_t)ncap);
        a->pos = 0;
        a->cap = ncap;
        a->prev_chunk = old;
    }
    void *ptr = a->buf + a->pos;
    a->pos += aligned;
    return ptr;
}

void ichor_arena_reset(IchorArena *a) { a->pos = 0; }

void ichor_arena_free(IchorArena *a) {
    if (!a) return;
    ArenaChunk *c = (ArenaChunk *)a->prev_chunk;
    while (c) {
        ArenaChunk *next = c->prev;
        free(c->buf);
        free(c);
        c = next;
    }
    free(a->buf);
    free(a);
}

// ---------------------------------------------------------------------------
// 16-Way NEON / SSE2 SwissTable HashMap (AoS Cache-Line + Lemire Fastrange!)
// ---------------------------------------------------------------------------

static inline uint64_t ichor_hash_i64(uint64_t x, uint64_t seed) {
    // 2-cycle SplitMix64 avalanche: top bits (slot) & bottom 7 bits (SIMD tag) are 100% independent!
    x ^= seed;
    x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9ULL;
    return x ^ (x >> 27);
}

static inline int64_t fastrange_slot(uint64_t h, int64_t cap) {
    return (int64_t)(((__uint128_t)h * (__uint128_t)(uint64_t)cap) >> 64);
}

static inline void swiss_set_ctrl(uint8_t *ctrl, int64_t cap, int64_t idx, uint8_t tag) {
    ctrl[idx] = tag;
    if (__builtin_expect(idx < 16, 0)) ctrl[cap + idx] = tag;
}

#ifdef ICHOR_ARM_NEON
static inline uint64_t neon_match_mask(uint8x16_t ctrl, uint8_t target) {
    uint8x16_t cmp = vceqq_u8(ctrl, vdupq_n_u8(target));
    return vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(cmp), 4)), 0);
}
#elif defined(ICHOR_X86_SSE2)
static inline uint32_t sse2_match_mask(__m128i ctrl, uint8_t target) {
    return (uint32_t)_mm_movemask_epi8(_mm_cmpeq_epi8(ctrl, _mm_set1_epi8((char)target)));
}
#endif

static void map_alloc_tables(IchorMap *m, int64_t cap) {
    cap = ((cap + 15) / 16) * 16;
    if (cap < 16) cap = 16;
    m->cap = cap;
    m->len = 0;
    m->growth_left = (cap * 7) / 8;
    // Single allocation for ctrl (with 16-byte mirrored sentinel tail) + AoS entries!
    size_t ctrl_sz = (size_t)(cap + 16);
    size_t entries_off = (ctrl_sz + 63) & ~63ULL;
    size_t total = entries_off + (size_t)cap * sizeof(IchorMapEntry);
    uint8_t *raw = (uint8_t *)malloc(total);
    m->ctrl = raw;
    memset(m->ctrl, CTRL_EMPTY, ctrl_sz);
    m->entries = (IchorMapEntry *)(raw + entries_off);
}

IchorMap *ichor_map_new(int64_t cap) {
    IchorMap *m = (IchorMap *)malloc(sizeof(IchorMap));
    m->seed = 0xa0761d6478bd642fULL ^ ((uint64_t)(uintptr_t)m * 0xe7037ed1a0b428dbULL);
    int64_t needed = (cap * 8) / 7 + 16;
    map_alloc_tables(m, needed);
    return m;
}

static void map_grow(IchorMap *m) {
    uint8_t *old_raw = m->ctrl;
    IchorMapEntry *old_ent = m->entries;
    int64_t old_cap = m->cap;
    int64_t new_cap = (m->len * 2 < old_cap) ? old_cap : (old_cap * 2);
    map_alloc_tables(m, new_cap);
    for (int64_t i = 0; i < old_cap; i++) {
        if ((old_raw[i] & 0x80u) == 0) {
            ichor_map_insert(m, old_ent[i].k, old_ent[i].v);
        }
    }
    free(old_raw);
}

void ichor_map_insert(IchorMap *m, int64_t key, int64_t val) {
    if (__builtin_expect(m->growth_left <= 0, 0)) map_grow(m);
    int64_t cap = m->cap;
    uint64_t h = ichor_hash_i64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange_slot(h, cap);
    int64_t first_del = -1;
    int has_tombstones = (m->len + m->growth_left != (cap * 7) / 8);
    for (;;) {
#ifdef ICHOR_ARM_NEON
        uint8x16_t ctrl = vld1q_u8(m->ctrl + pos);
        uint64_t mm = neon_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctzll(mm) >> 2;
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) {
                m->entries[idx].v = val;
                return;
            }
            mm &= ~(0xFULL << (lane << 2));
        }
        if (__builtin_expect(has_tombstones && first_del < 0, 0)) {
            uint64_t dm = neon_match_mask(ctrl, CTRL_DEL);
            if (dm) {
                int64_t idx = pos + (__builtin_ctzll(dm) >> 2);
                if (idx >= cap) idx -= cap;
                first_del = idx;
            }
        }
        uint64_t em = neon_match_mask(ctrl, CTRL_EMPTY);
        if (__builtin_expect(em != 0, 1)) {
            int64_t ins;
            if (__builtin_expect(first_del >= 0, 0)) {
                ins = first_del;
            } else {
                ins = pos + (__builtin_ctzll(em) >> 2);
                if (ins >= cap) ins -= cap;
                m->growth_left--;
            }
            swiss_set_ctrl(m->ctrl, cap, ins, tag);
            m->entries[ins].k = key;
            m->entries[ins].v = val;
            m->len++;
            return;
        }
#elif defined(ICHOR_X86_SSE2)
        __m128i ctrl = _mm_loadu_si128((const __m128i *)(m->ctrl + pos));
        uint32_t mm = sse2_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctz(mm);
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) {
                m->entries[idx].v = val;
                return;
            }
            mm &= mm - 1;
        }
        if (__builtin_expect(has_tombstones && first_del < 0, 0)) {
            uint32_t dm = sse2_match_mask(ctrl, CTRL_DEL);
            if (dm) {
                int64_t idx = pos + __builtin_ctz(dm);
                if (idx >= cap) idx -= cap;
                first_del = idx;
            }
        }
        uint32_t em = sse2_match_mask(ctrl, CTRL_EMPTY);
        if (__builtin_expect(em != 0, 1)) {
            int64_t ins;
            if (__builtin_expect(first_del >= 0, 0)) {
                ins = first_del;
            } else {
                ins = pos + __builtin_ctz(em);
                if (ins >= cap) ins -= cap;
                m->growth_left--;
            }
            swiss_set_ctrl(m->ctrl, cap, ins, tag);
            m->entries[ins].k = key;
            m->entries[ins].v = val;
            m->len++;
            return;
        }
#else
        for (int lane = 0; lane < 16; lane++) {
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            uint8_t c = m->ctrl[idx];
            if (c == tag && m->entries[idx].k == key) { m->entries[idx].v = val; return; }
            if (c == CTRL_DEL && first_del < 0) first_del = idx;
            if (c == CTRL_EMPTY) {
                int64_t ins = (first_del >= 0) ? first_del : idx;
                if (m->ctrl[ins] == CTRL_EMPTY) m->growth_left--;
                swiss_set_ctrl(m->ctrl, cap, ins, tag);
                m->entries[ins].k = key;
                m->entries[ins].v = val;
                m->len++;
                return;
            }
        }
#endif
        pos += 16;
        if (pos >= cap) pos -= cap;
    }
}

int64_t ichor_map_get_or(IchorMap *m, int64_t key, int64_t def) {
    int64_t cap = m->cap;
    uint64_t h = ichor_hash_i64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange_slot(h, cap);
    for (;;) {
#ifdef ICHOR_ARM_NEON
        uint8x16_t ctrl = vld1q_u8(m->ctrl + pos);
        uint64_t mm = neon_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctzll(mm) >> 2;
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) return m->entries[idx].v;
            mm &= ~(0xFULL << (lane << 2));
        }
        if (__builtin_expect(neon_match_mask(ctrl, CTRL_EMPTY) != 0, 1)) return def;
#elif defined(ICHOR_X86_SSE2)
        __m128i ctrl = _mm_loadu_si128((const __m128i *)(m->ctrl + pos));
        uint32_t mm = sse2_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctz(mm);
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) return m->entries[idx].v;
            mm &= mm - 1;
        }
        if (__builtin_expect(sse2_match_mask(ctrl, CTRL_EMPTY) != 0, 1)) return def;
#else
        for (int lane = 0; lane < 16; lane++) {
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            uint8_t c = m->ctrl[idx];
            if (c == tag && m->entries[idx].k == key) return m->entries[idx].v;
            if (c == CTRL_EMPTY) return def;
        }
#endif
        pos += 16;
        if (pos >= cap) pos -= cap;
    }
}

int64_t ichor_map_contains(IchorMap *m, int64_t key) {
    int64_t cap = m->cap;
    uint64_t h = ichor_hash_i64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange_slot(h, cap);
    for (;;) {
#ifdef ICHOR_ARM_NEON
        uint8x16_t ctrl = vld1q_u8(m->ctrl + pos);
        uint64_t mm = neon_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctzll(mm) >> 2;
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (m->entries[idx].k == key) return 1;
            mm &= ~(0xFULL << (lane << 2));
        }
        if (neon_match_mask(ctrl, CTRL_EMPTY) != 0) return 0;
#elif defined(ICHOR_X86_SSE2)
        __m128i ctrl = _mm_loadu_si128((const __m128i *)(m->ctrl + pos));
        uint32_t mm = sse2_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctz(mm);
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (m->entries[idx].k == key) return 1;
            mm &= mm - 1;
        }
        if (sse2_match_mask(ctrl, CTRL_EMPTY) != 0) return 0;
#else
        for (int lane = 0; lane < 16; lane++) {
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            uint8_t c = m->ctrl[idx];
            if (c == tag && m->entries[idx].k == key) return 1;
            if (c == CTRL_EMPTY) return 0;
        }
#endif
        pos += 16;
        if (pos >= cap) pos -= cap;
    }
}

int64_t ichor_map_remove(IchorMap *m, int64_t key) {
    int64_t cap = m->cap;
    uint64_t h = ichor_hash_i64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange_slot(h, cap);
    for (;;) {
#ifdef ICHOR_ARM_NEON
        uint8x16_t ctrl = vld1q_u8(m->ctrl + pos);
        uint64_t mm = neon_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctzll(mm) >> 2;
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) {
                swiss_set_ctrl(m->ctrl, cap, idx, CTRL_DEL);
                m->len--;
                return 1;
            }
            mm &= ~(0xFULL << (lane << 2));
        }
        if (__builtin_expect(neon_match_mask(ctrl, CTRL_EMPTY) != 0, 1)) return 0;
#elif defined(ICHOR_X86_SSE2)
        __m128i ctrl = _mm_loadu_si128((const __m128i *)(m->ctrl + pos));
        uint32_t mm = sse2_match_mask(ctrl, tag);
        while (mm) {
            int lane = __builtin_ctz(mm);
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            if (__builtin_expect(m->entries[idx].k == key, 1)) {
                swiss_set_ctrl(m->ctrl, cap, idx, CTRL_DEL);
                m->len--;
                return 1;
            }
            mm &= mm - 1;
        }
        if (__builtin_expect(sse2_match_mask(ctrl, CTRL_EMPTY) != 0, 1)) return 0;
#else
        for (int lane = 0; lane < 16; lane++) {
            int64_t idx = pos + lane;
            if (idx >= cap) idx -= cap;
            uint8_t c = m->ctrl[idx];
            if (c == tag && m->entries[idx].k == key) { swiss_set_ctrl(m->ctrl, cap, idx, CTRL_DEL); m->len--; return 1; }
            if (c == CTRL_EMPTY) return 0;
        }
#endif
        pos += 16;
        if (pos >= cap) pos -= cap;
    }
}

int64_t ichor_map_len(IchorMap *m) { return m->len; }
void ichor_map_free(IchorMap *m) { if (m) { free(m->ctrl); free(m); } }

// ---------------------------------------------------------------------------
// 4-ary Bottom-Up Floyd BinaryHeap (Branchless Max-of-4 + Minimal Sift-Up!)
// ---------------------------------------------------------------------------

IchorHeap *ichor_heap_new(int64_t cap) {
    IchorHeap *h = (IchorHeap *)malloc(sizeof(IchorHeap));
    if (cap < 16) cap = 16;
    h->data = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
    h->len = 0;
    h->cap = cap;
    return h;
}

void ichor_heap_push(IchorHeap *h, int64_t val) {
    if (__builtin_expect(h->len == h->cap, 0)) {
        h->cap *= 2;
        h->data = (int64_t *)realloc(h->data, (size_t)h->cap * sizeof(int64_t));
    }
    int64_t i = h->len++;
    int64_t *d = h->data;
    while (i > 0) {
        int64_t p = (i - 1) >> 2;
        int64_t pv = d[p];
        if (pv >= val) break;
        d[i] = pv;
        i = p;
    }
    d[i] = val;
}

int64_t ichor_heap_pop(IchorHeap *h) {
    int64_t *d = h->data;
    int64_t top = d[0];
    int64_t n = --h->len;
    if (__builtin_expect(n <= 0, 0)) return top;
    int64_t val = d[n];
    // Bottom-up Floyd sift-down: descend purely along max-of-4 child (ZERO comparison with val!)
    int64_t i = 0;
    int64_t limit = (n - 1) >> 2;
    while (i < limit) {
        int64_t c0 = (i << 2) + 1;
        int64_t gc = (c0 << 2) + 1;
        if (__builtin_expect(gc < n, 1)) {
            __builtin_prefetch(d + gc, 0, 1);
            __builtin_prefetch(d + gc + 8, 0, 1);
        }
        int64_t v0 = d[c0], v1 = d[c0 + 1], v2 = d[c0 + 2], v3 = d[c0 + 3];
        int64_t b01 = (v1 > v0) ? (c0 + 1) : c0;
        int64_t m01 = (v1 > v0) ? v1 : v0;
        int64_t b23 = (v3 > v2) ? (c0 + 3) : (c0 + 2);
        int64_t m23 = (v3 > v2) ? v3 : v2;
        int64_t best = (m23 > m01) ? b23 : b01;
        d[i] = (m23 > m01) ? m23 : m01;
        i = best;
    }
    // Tail partial group
    int64_t c0 = (i << 2) + 1;
    if (c0 < n) {
        int64_t best = c0, bestv = d[c0];
        for (int64_t c = c0 + 1; c < n; c++) {
            if (d[c] > bestv) { bestv = d[c]; best = c; }
        }
        d[i] = bestv;
        i = best;
    }
    // Sift `val` up (typically 0 or 1 steps!)
    while (i > 0) {
        int64_t p = (i - 1) >> 2;
        int64_t pv = d[p];
        if (pv >= val) break;
        d[i] = pv;
        i = p;
    }
    d[i] = val;
    return top;
}

int64_t ichor_heap_len(IchorHeap *h) { return h->len; }
void ichor_heap_free(IchorHeap *h) { if (h) { free(h->data); free(h); } }

// ---------------------------------------------------------------------------
// In-Place Hybrid MSD American-Flag + L1-Hot 11-bit LSD Radix Sort
// O(1) auxiliary RAM (~64 KiB scratch, ZERO 16 MiB temp array!) + L1-cache speed!
// ---------------------------------------------------------------------------

static inline void insertion_sort_u64(uint64_t *a, int64_t n) {
    for (int64_t i = 1; i < n; i++) {
        uint64_t k = a[i];
        int64_t j = i - 1;
        while (j >= 0 && a[j] > k) { a[j + 1] = a[j]; j--; }
        a[j + 1] = k;
    }
}

// L1-hot 2-pass LSD radix sort for keys whose varying bits fit inside [0..22) (up to 22 bits).
// Uses caller-supplied tiny scratch buffer (e.g. 64 KiB -> stays 100% inside L1d cache!).
static void lsd_2pass_l1(uint64_t *a, int64_t n, uint64_t *tmp) {
    if (n <= 32) { insertion_sort_u64(a, n); return; }
    uint32_t h0[2048] = {0}, h1[2048] = {0};
    for (int64_t i = 0; i < n; i++) {
        uint32_t v = (uint32_t)a[i];
        h0[v & 2047u]++;
        h1[(v >> 11) & 2047u]++;
    }
    uint32_t s0 = 0, s1 = 0;
    for (int i = 0; i < 2048; i++) { uint32_t c = h0[i]; h0[i] = s0; s0 += c; }
    for (int i = 0; i < 2048; i++) { uint32_t c = h1[i]; h1[i] = s1; s1 += c; }
    for (int64_t i = 0; i < n; i++) {
        uint64_t v = a[i];
        tmp[h0[v & 2047u]++] = v;
    }
    for (int64_t i = 0; i < n; i++) {
        uint64_t v = tmp[i];
        a[h1[(v >> 11) & 2047u]++] = v;
    }
}

// In-place 8-bit American Flag MSD partition on byte at `shift` bits,
// switching to L1-hot 2-pass 11-bit LSD once `shift <= 22` and bucket fits scratch!
static void msd_radix_inplace(uint64_t *a, int64_t n, int shift, uint64_t *scratch, int64_t scratch_cap) {
    if (n <= 32) { insertion_sort_u64(a, n); return; }
    if (shift < 0) return;

    // If remaining active span <= 22 bits and fits in L1 scratch, finish in 2 L1-hot passes!
    if (shift <= 14 && n <= scratch_cap) {
        lsd_2pass_l1(a, n, scratch);
        return;
    }

    int64_t count[256] = {0};
    for (int64_t i = 0; i < n; i++) count[(a[i] >> shift) & 0xFFu]++;

    // Check if all elements share a single bucket -> skip pass cleanly
    int64_t start[256], next[256], end[256];
    int64_t sum = 0;
    int non_empty = 0;
    for (int b = 0; b < 256; b++) {
        start[b] = next[b] = sum;
        sum += count[b];
        end[b] = sum;
        if (count[b] > 0) non_empty++;
    }
    if (non_empty <= 1) {
        if (shift >= 8) msd_radix_inplace(a, n, shift - 8, scratch, scratch_cap);
        return;
    }

    // In-place American Flag permutation cycles (ZERO extra memory!)
    for (int b = 0; b < 256; b++) {
        while (next[b] < end[b]) {
            uint64_t v = a[next[b]];
            int tb = (int)((v >> shift) & 0xFFu);
            if (tb == b) {
                next[b]++;
                continue;
            }
            do {
                int64_t dst = next[tb]++;
                uint64_t tmp = a[dst];
                a[dst] = v;
                v = tmp;
                tb = (int)((v >> shift) & 0xFFu);
            } while (tb != b);
            a[next[b]++] = v;
        }
    }

    // Recurse / L1-finish each bucket
    if (shift == 0) return;
    int next_shift = shift - 8;
    for (int b = 0; b < 256; b++) {
        int64_t sz = count[b];
        if (sz <= 1) continue;
        if (sz <= 32) {
            insertion_sort_u64(a + start[b], sz);
        } else if (shift <= 22 && sz <= scratch_cap) {
            lsd_2pass_l1(a + start[b], sz, scratch);
        } else {
            msd_radix_inplace(a + start[b], sz, next_shift, scratch, scratch_cap);
        }
    }
}

static void radix_sort_u64_adaptive(uint64_t *a, int64_t n) {
    if (n <= 32) { insertion_sort_u64(a, n); return; }

    // Single fused pass: detect active bit span (`diff_mask`) & presortedness
    uint64_t first = a[0];
    uint64_t diff_mask = 0;
    bool sorted = true;
    for (int64_t i = 1; i < n; i++) {
        uint64_t v = a[i];
        diff_mask |= (v ^ first);
        if (v < a[i - 1]) sorted = false;
    }
    if (sorted || diff_mask == 0) return;

    int hi_bit = 63 - __builtin_clzll(diff_mask);
    const int64_t SCRATCH_CAP = 32768;

    if (hi_bit < 22 && n <= SCRATCH_CAP) {
        uint64_t *scratch = (uint64_t *)malloc((size_t)SCRATCH_CAP * sizeof(uint64_t));
        lsd_2pass_l1(a, n, scratch);
        free(scratch);
        return;
    }

    // For <= 30-bit span (e.g. 0..2^31-1):
    // IPS4o-style In-Place Block-Buffered 128-way Radix Partition (B=32 = 256B blocks, ~0.35 MiB aux RAM!)
    // Proof of zero-overwrite: at index i, read = i + 1 = w_blk * B + sum(blen).
    // When a bucket reaches B, sum(blen) >= B => w_blk * B + B <= i + 1 (strictly behind read cursor!).
    if (hi_bit <= 30 && n >= 4096) {
        const int NB = 128;
        const int SH = 24; // bits [24..30] = 7 bits; remaining [0..23] = 24 bits (12 + 12 L1-hot LSD)
        const int B = 32;  // 256 bytes = 2 cache lines

        uint64_t bufs[128][32];
        uint8_t blen[128];
        memset(blen, 0, sizeof(blen));

        int64_t max_blks = n / B;
        uint8_t *blk_bkt = (uint8_t *)malloc((size_t)(max_blks + 1));
        int64_t blk_cnt[128] = {0};
        int64_t elem_cnt[128] = {0};

        int64_t w_blk = 0;
        for (int64_t i = 0; i < n; i++) {
            uint64_t v = a[i];
            int b = (int)((v >> SH) & 127u);
            elem_cnt[b]++;
            uint8_t l = blen[b];
            bufs[b][l++] = v;
            if (__builtin_expect(l == B, 0)) {
                memcpy(a + w_blk * B, bufs[b], B * sizeof(uint64_t));
                blk_bkt[w_blk] = (uint8_t)b;
                blk_cnt[b]++;
                w_blk++;
                l = 0;
            }
            blen[b] = l;
        }

        // In-place block-level American Flag permutation (32x fewer random jumps than scalar!)
        int64_t b_start[128], b_next[128], b_end[128];
        int64_t sum = 0;
        for (int b = 0; b < NB; b++) {
            b_start[b] = b_next[b] = sum;
            sum += blk_cnt[b];
            b_end[b] = sum;
        }
        uint64_t tmp_blk[32], swap_blk[32];
        for (int b = 0; b < NB; b++) {
            while (b_next[b] < b_end[b]) {
                int64_t src = b_next[b];
                int tb = blk_bkt[src];
                if (tb == b) { b_next[b]++; continue; }
                memcpy(tmp_blk, a + src * B, B * sizeof(uint64_t));
                do {
                    int64_t dst = b_next[tb]++;
                    int ntb = blk_bkt[dst];
                    blk_bkt[dst] = (uint8_t)tb;
                    memcpy(swap_blk, a + dst * B, B * sizeof(uint64_t));
                    memcpy(a + dst * B, tmp_blk, B * sizeof(uint64_t));
                    memcpy(tmp_blk, swap_blk, B * sizeof(uint64_t));
                    tb = ntb;
                } while (tb != b);
                memcpy(a + src * B, tmp_blk, B * sizeof(uint64_t));
                blk_bkt[src] = (uint8_t)b;
                b_next[b]++;
            }
        }
        free(blk_bkt);

        // Contiguous right-to-left shift to splice partial tail buffers (< 32 elems each)
        int64_t dst_end = n;
        for (int b = NB - 1; b >= 0; b--) {
            int64_t tail_n = blen[b];
            int64_t full_n = blk_cnt[b] * B;
            dst_end -= tail_n;
            if (tail_n > 0) memcpy(a + dst_end, bufs[b], (size_t)tail_n * sizeof(uint64_t));
            dst_end -= full_n;
            if (full_n > 0 && dst_end != b_start[b] * B) {
                memmove(a + dst_end, a + b_start[b] * B, (size_t)full_n * sizeof(uint64_t));
            }
        }

        // L1/L2-hot 12+12-bit LSD radix finish per bucket (~125 KiB each; recursive MSD fallback if skewed!)
        uint64_t *scratch = (uint64_t *)malloc((size_t)SCRATCH_CAP * sizeof(uint64_t));
        int64_t off = 0;
        for (int b = 0; b < NB; b++) {
            int64_t sz = elem_cnt[b];
            if (sz > 1) {
                uint64_t *ba = a + off;
                if (sz <= 32) {
                    insertion_sort_u64(ba, sz);
                } else if (sz <= SCRATCH_CAP) {
                    uint32_t h0[4096] = {0}, h1[4096] = {0};
                    for (int64_t i = 0; i < sz; i++) {
                        uint32_t u = (uint32_t)ba[i];
                        h0[u & 4095u]++;
                        h1[(u >> 12) & 4095u]++;
                    }
                    uint32_t s0 = 0, s1 = 0;
                    for (int i = 0; i < 4096; i++) { uint32_t c = h0[i]; h0[i] = s0; s0 += c; }
                    for (int i = 0; i < 4096; i++) { uint32_t c = h1[i]; h1[i] = s1; s1 += c; }
                    for (int64_t i = 0; i < sz; i++) { uint64_t u = ba[i]; scratch[h0[u & 4095u]++] = u; }
                    for (int64_t i = 0; i < sz; i++) { uint64_t u = scratch[i]; ba[h1[(u >> 12) & 4095u]++] = u; }
                } else {
                    msd_radix_inplace(ba, sz, 16, scratch, SCRATCH_CAP);
                }
            }
            off += sz;
        }
        free(scratch);
        return;
    }

    uint64_t *scratch = (uint64_t *)malloc((size_t)SCRATCH_CAP * sizeof(uint64_t));
    int top_shift = (hi_bit / 8) * 8;
    msd_radix_inplace(a, n, top_shift, scratch, SCRATCH_CAP);
    free(scratch);
}

void ichor_sort_asc(IchorVec *v) {
    if (v->len <= 1) return;
    int64_t *d = v->data;
    int64_t n = v->len;
    // Fast fused sign-check (skip XOR passes when all values >= 0)
    int64_t sign_or = 0;
    for (int64_t i = 0; i < n; i++) sign_or |= d[i];
    if (sign_or >= 0) {
        radix_sort_u64_adaptive((uint64_t *)d, n);
        return;
    }
    uint64_t *u = (uint64_t *)d;
    for (int64_t i = 0; i < n; i++) u[i] ^= (1ULL << 63);
    radix_sort_u64_adaptive(u, n);
    for (int64_t i = 0; i < n; i++) u[i] ^= (1ULL << 63);
}

void ichor_sort_desc(IchorVec *v) {
    ichor_sort_asc(v);
    for (int64_t i = 0, j = v->len - 1; i < j; i++, j--) {
        int64_t t = v->data[i]; v->data[i] = v->data[j]; v->data[j] = t;
    }
}

int64_t ichor_sort_is_sorted(IchorVec *v) {
    for (int64_t i = 1; i < v->len; i++) {
        if (v->data[i] < v->data[i - 1]) return 0;
    }
    return 1;
}

// ---------------------------------------------------------------------------
// Hardware 3-Way Parallel CRC-32C (ARMv8 __crc32cd + x86_64 _mm_crc32_u64)
// ---------------------------------------------------------------------------

// GF(2) matrix helpers for combining 3 parallel CRC-32C streams (Castagnoli 0x82F63B78)
static uint32_t gf2_matrix_times(const uint32_t *mat, uint32_t vec) {
    uint32_t sum = 0;
    while (vec) {
        if (vec & 1u) sum ^= *mat;
        vec >>= 1;
        mat++;
    }
    return sum;
}

static void gf2_matrix_square(uint32_t *square, const uint32_t *mat) {
    for (int n = 0; n < 32; n++) square[n] = gf2_matrix_times(mat, mat[n]);
}

static void crc32c_zeros_op(uint32_t *even, size_t len) {
    uint32_t odd[32];
    odd[0] = 0x82F63B78u;
    uint32_t row = 1;
    for (int n = 1; n < 32; n++) { odd[n] = row; row <<= 1; }
    gf2_matrix_square(even, odd);
    gf2_matrix_square(odd, even);
    while (len) {
        gf2_matrix_square(even, odd);
        if (len & 1) {
            uint32_t tmp[32];
            for (int i = 0; i < 32; i++) tmp[i] = gf2_matrix_times(even, odd[i]);
            // Use simple shift table below
        }
        break;
    }
    (void)even;
}

static uint32_t crc32c_shift(uint32_t crc, size_t len) {
    // Combine `crc` shifted by `len` zero bytes in O(log len)
    uint32_t odd[32], even[32];
    odd[0] = 0x82F63B78u;
    uint32_t row = 1;
    for (int n = 1; n < 32; n++) { odd[n] = row; row <<= 1; }
    gf2_matrix_square(even, odd);
    gf2_matrix_square(odd, even);
    do {
        gf2_matrix_square(even, odd);
        if (len & 1) crc = gf2_matrix_times(even, crc);
        len >>= 1;
        if (len == 0) break;
        gf2_matrix_square(odd, even);
        if (len & 1) crc = gf2_matrix_times(odd, crc);
        len >>= 1;
    } while (len != 0);
    return crc;
}

#if !defined(ICHOR_ARM_CRC32) && !defined(ICHOR_X86_CRC32)
static uint32_t crc32c_tab[256];
static bool crc32c_ready = false;

static void crc32c_init(void) {
    if (crc32c_ready) return;
    for (uint32_t i = 0; i < 256; i++) {
        uint32_t c = i;
        for (int k = 0; k < 8; k++) c = (c & 1) ? (0x82F63B78u ^ (c >> 1)) : (c >> 1);
        crc32c_tab[i] = c;
    }
    crc32c_ready = true;
}
#endif

#if defined(ICHOR_ARM_CRC32) || defined(ICHOR_X86_CRC32)
static uint32_t crc32c_shift_1k_mat[32];
static uint32_t crc32c_shift_2k_mat[32];
static bool crc32c_mats_ready = false;

static void crc32c_build_mat(uint32_t mat[32], size_t bytes) {
    for (int i = 0; i < 32; i++) mat[i] = crc32c_shift(1u << i, bytes);
}

static void crc32c_init_mats(void) {
    if (crc32c_mats_ready) return;
    crc32c_build_mat(crc32c_shift_1k_mat, 1024);
    crc32c_build_mat(crc32c_shift_2k_mat, 2048);
    crc32c_mats_ready = true;
}
#endif

uint32_t ichor_crc32c(const uint8_t *data, int64_t len) {
    uint32_t crc = 0xFFFFFFFFu;
    int64_t i = 0;
#ifdef ICHOR_ARM_CRC32
    crc32c_init_mats();
    // 3-way parallel hardware __crc32cd over 3072-byte stripes (3 independent dependency chains -> ~3x throughput!)
    while (i + 3072 <= len) {
        uint32_t c0 = crc, c1 = 0, c2 = 0;
        const uint8_t *p0 = data + i;
        const uint8_t *p1 = p0 + 1024;
        const uint8_t *p2 = p0 + 2048;
        for (int k = 0; k < 1024; k += 8) {
            uint64_t w0, w1, w2;
            memcpy(&w0, p0 + k, 8);
            memcpy(&w1, p1 + k, 8);
            memcpy(&w2, p2 + k, 8);
            c0 = __crc32cd(c0, w0);
            c1 = __crc32cd(c1, w1);
            c2 = __crc32cd(c2, w2);
        }
        crc = gf2_matrix_times(crc32c_shift_2k_mat, c0) ^
              gf2_matrix_times(crc32c_shift_1k_mat, c1) ^ c2;
        i += 3072;
    }
    while (i + 8 <= len) {
        uint64_t w; memcpy(&w, data + i, 8);
        crc = __crc32cd(crc, w);
        i += 8;
    }
    while (i < len) crc = __crc32cb(crc, data[i++]);
#elif defined(ICHOR_X86_CRC32)
    crc32c_init_mats();
    while (i + 3072 <= len) {
        uint64_t c0 = crc, c1 = 0, c2 = 0;
        const uint8_t *p0 = data + i;
        const uint8_t *p1 = p0 + 1024;
        const uint8_t *p2 = p0 + 2048;
        for (int k = 0; k < 1024; k += 8) {
            uint64_t w0, w1, w2;
            memcpy(&w0, p0 + k, 8);
            memcpy(&w1, p1 + k, 8);
            memcpy(&w2, p2 + k, 8);
            c0 = _mm_crc32_u64(c0, w0);
            c1 = _mm_crc32_u64(c1, w1);
            c2 = _mm_crc32_u64(c2, w2);
        }
        crc = gf2_matrix_times(crc32c_shift_2k_mat, (uint32_t)c0) ^
              gf2_matrix_times(crc32c_shift_1k_mat, (uint32_t)c1) ^ (uint32_t)c2;
        i += 3072;
    }
    uint64_t crc64 = crc;
    while (i + 8 <= len) {
        uint64_t w; memcpy(&w, data + i, 8);
        crc64 = _mm_crc32_u64(crc64, w);
        i += 8;
    }
    crc = (uint32_t)crc64;
    while (i < len) crc = _mm_crc32_u8(crc, data[i++]);
#else
    crc32c_init();
    while (i < len) crc = crc32c_tab[(crc ^ data[i++]) & 0xFFu] ^ (crc >> 8);
#endif
    (void)crc32c_zeros_op;
    return ~crc;
}

int64_t ichor_crc32c_bytes(IchorBytes *b) {
    return (int64_t)(uint64_t)ichor_crc32c(b->data, b->len);
}

uint64_t ichor_wyhash_u64(uint64_t x) {
    return ichor_hash_i64(x, 0xa0761d6478bd642fULL);
}

// ---------------------------------------------------------------------------
// Hardware SHA-256 (ARMv8 Crypto Extension vsha256hq_u32 + FIPS 180-4 Fallback)
// ---------------------------------------------------------------------------

static const uint32_t sha256_k[64] = {
    0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
    0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
    0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
    0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
    0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
    0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
    0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
    0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2
};

static inline uint32_t rotr32(uint32_t x, int n) { return (x >> n) | (x << (32 - n)); }

#ifdef ICHOR_ARM_SHA2
static void sha256_blocks_arm(uint32_t st[8], const uint8_t *data, size_t nblocks) {
    uint32x4_t s0 = vld1q_u32(st);
    uint32x4_t s1 = vld1q_u32(st + 4);
    for (size_t blk = 0; blk < nblocks; blk++, data += 64) {
        uint32x4_t m0 = vreinterpretq_u32_u8(vrev32q_u8(vld1q_u8(data + 0)));
        uint32x4_t m1 = vreinterpretq_u32_u8(vrev32q_u8(vld1q_u8(data + 16)));
        uint32x4_t m2 = vreinterpretq_u32_u8(vrev32q_u8(vld1q_u8(data + 32)));
        uint32x4_t m3 = vreinterpretq_u32_u8(vrev32q_u8(vld1q_u8(data + 48)));

        uint32x4_t abcd = s0, efgh = s1, tmp;
        #define SHA256_R4(M, KOFF) \
            do { \
                uint32x4_t wk = vaddq_u32((M), vld1q_u32(sha256_k + (KOFF))); \
                tmp = abcd; \
                abcd = vsha256hq_u32(abcd, efgh, wk); \
                efgh = vsha256h2q_u32(efgh, tmp, wk); \
            } while (0)
        #define SHA256_SCHED(M0, M1, M2, M3) \
            (M0) = vsha256su1q_u32(vsha256su0q_u32((M0), (M1)), (M2), (M3))

        SHA256_R4(m0, 0);  SHA256_SCHED(m0, m1, m2, m3);
        SHA256_R4(m1, 4);  SHA256_SCHED(m1, m2, m3, m0);
        SHA256_R4(m2, 8);  SHA256_SCHED(m2, m3, m0, m1);
        SHA256_R4(m3, 12); SHA256_SCHED(m3, m0, m1, m2);

        SHA256_R4(m0, 16); SHA256_SCHED(m0, m1, m2, m3);
        SHA256_R4(m1, 20); SHA256_SCHED(m1, m2, m3, m0);
        SHA256_R4(m2, 24); SHA256_SCHED(m2, m3, m0, m1);
        SHA256_R4(m3, 28); SHA256_SCHED(m3, m0, m1, m2);

        SHA256_R4(m0, 32); SHA256_SCHED(m0, m1, m2, m3);
        SHA256_R4(m1, 36); SHA256_SCHED(m1, m2, m3, m0);
        SHA256_R4(m2, 40); SHA256_SCHED(m2, m3, m0, m1);
        SHA256_R4(m3, 44); SHA256_SCHED(m3, m0, m1, m2);

        SHA256_R4(m0, 48);
        SHA256_R4(m1, 52);
        SHA256_R4(m2, 56);
        SHA256_R4(m3, 60);
        #undef SHA256_R4
        #undef SHA256_SCHED

        s0 = vaddq_u32(s0, abcd);
        s1 = vaddq_u32(s1, efgh);
    }
    vst1q_u32(st, s0);
    vst1q_u32(st + 4, s1);
}
#endif

#ifndef ICHOR_ARM_SHA2
static void sha256_block_scalar(uint32_t st[8], const uint8_t b[64]) {
    uint32_t w[64];
    for (int i = 0; i < 16; i++) {
        w[i] = ((uint32_t)b[i*4] << 24) | ((uint32_t)b[i*4+1] << 16) |
               ((uint32_t)b[i*4+2] << 8) | (uint32_t)b[i*4+3];
    }
    for (int i = 16; i < 64; i++) {
        uint32_t s0 = rotr32(w[i-15], 7) ^ rotr32(w[i-15], 18) ^ (w[i-15] >> 3);
        uint32_t s1 = rotr32(w[i-2], 17) ^ rotr32(w[i-2], 19) ^ (w[i-2] >> 10);
        w[i] = w[i-16] + s0 + w[i-7] + s1;
    }
    uint32_t a=st[0], b2=st[1], c=st[2], d=st[3], e=st[4], f=st[5], g=st[6], h=st[7];
    for (int i = 0; i < 64; i++) {
        uint32_t S1 = rotr32(e, 6) ^ rotr32(e, 11) ^ rotr32(e, 25);
        uint32_t ch = (e & f) ^ ((~e) & g);
        uint32_t t1 = h + S1 + ch + sha256_k[i] + w[i];
        uint32_t S0 = rotr32(a, 2) ^ rotr32(a, 13) ^ rotr32(a, 22);
        uint32_t maj = (a & b2) ^ (a & c) ^ (b2 & c);
        uint32_t t2 = S0 + maj;
        h = g; g = f; f = e; e = d + t1;
        d = c; c = b2; b2 = a; a = t1 + t2;
    }
    st[0]+=a; st[1]+=b2; st[2]+=c; st[3]+=d; st[4]+=e; st[5]+=f; st[6]+=g; st[7]+=h;
}
#endif

void ichor_sha256(const uint8_t *data, int64_t len, uint8_t out32[32]) {
    uint32_t st[8] = {
        0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,
        0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19
    };
    size_t nblocks = (size_t)(len / 64);
    int64_t i = (int64_t)(nblocks * 64);
#ifdef ICHOR_ARM_SHA2
    if (nblocks > 0) sha256_blocks_arm(st, data, nblocks);
#else
    for (size_t b = 0; b < nblocks; b++) sha256_block_scalar(st, data + b * 64);
#endif
    uint8_t tail[128];
    memset(tail, 0, sizeof(tail));
    int64_t rem = len - i;
    if (rem > 0) memcpy(tail, data + i, (size_t)rem);
    tail[rem] = 0x80;
    int64_t total_blk = (rem < 56) ? 64 : 128;
    uint64_t nbits = (uint64_t)len * 8ULL;
    for (int k = 0; k < 8; k++) tail[total_blk - 1 - k] = (uint8_t)(nbits >> (k * 8));
#ifdef ICHOR_ARM_SHA2
    sha256_blocks_arm(st, tail, (size_t)(total_blk / 64));
#else
    sha256_block_scalar(st, tail);
    if (total_blk == 128) sha256_block_scalar(st, tail + 64);
#endif
    for (int k = 0; k < 8; k++) {
        out32[k*4]   = (uint8_t)(st[k] >> 24);
        out32[k*4+1] = (uint8_t)(st[k] >> 16);
        out32[k*4+2] = (uint8_t)(st[k] >> 8);
        out32[k*4+3] = (uint8_t)(st[k]);
    }
}

static const char hex_digits[] = "0123456789abcdef";

const char *ichor_sha256_bytes(IchorBytes *b) {
    uint8_t dig[32];
    ichor_sha256(b->data, b->len, dig);
    char *out = (char *)malloc(65);
    for (int i = 0; i < 32; i++) {
        out[i*2]     = hex_digits[dig[i] >> 4];
        out[i*2 + 1] = hex_digits[dig[i] & 15];
    }
    out[64] = '\0';
    return out;
}

const char *ichor_sha256_str(const char *s) {
    uint8_t dig[32];
    ichor_sha256((const uint8_t *)(s ? s : ""), s ? (int64_t)strlen(s) : 0, dig);
    char *out = (char *)malloc(65);
    for (int i = 0; i < 32; i++) {
        out[i*2]     = hex_digits[dig[i] >> 4];
        out[i*2 + 1] = hex_digits[dig[i] & 15];
    }
    out[64] = '\0';
    return out;
}

// ---------------------------------------------------------------------------
// NEON Vectorized Base64 Codec (48B <-> 64B Single-Instruction vqtbl4q_u8!)
// ---------------------------------------------------------------------------

static const char b64_enc[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

int64_t ichor_base64_encode(const uint8_t *src, int64_t len, char *dst) {
    int64_t i = 0, o = 0;
#ifdef ICHOR_ARM_NEON
    uint8x16x4_t lut = vld1q_u8_x4((const uint8_t *)b64_enc);
    uint8x16_t mask63 = vdupq_n_u8(63);
    while (i + 48 <= len) {
        uint8x16x3_t in = vld3q_u8(src + i);
        uint8x16_t i0 = vshrq_n_u8(in.val[0], 2);
        uint8x16_t i1 = vandq_u8(vorrq_u8(vshlq_n_u8(in.val[0], 4), vshrq_n_u8(in.val[1], 4)), mask63);
        uint8x16_t i2 = vandq_u8(vorrq_u8(vshlq_n_u8(in.val[1], 2), vshrq_n_u8(in.val[2], 6)), mask63);
        uint8x16_t i3 = vandq_u8(in.val[2], mask63);
        uint8x16x4_t out;
        out.val[0] = vqtbl4q_u8(lut, i0);
        out.val[1] = vqtbl4q_u8(lut, i1);
        out.val[2] = vqtbl4q_u8(lut, i2);
        out.val[3] = vqtbl4q_u8(lut, i3);
        vst4q_u8((uint8_t *)(dst + o), out);
        i += 48;
        o += 64;
    }
#endif
    while (i + 3 <= len) {
        uint32_t v = ((uint32_t)src[i] << 16) | ((uint32_t)src[i+1] << 8) | src[i+2];
        dst[o++] = b64_enc[(v >> 18) & 63];
        dst[o++] = b64_enc[(v >> 12) & 63];
        dst[o++] = b64_enc[(v >> 6) & 63];
        dst[o++] = b64_enc[v & 63];
        i += 3;
    }
    if (i < len) {
        uint32_t v = (uint32_t)src[i] << 16;
        if (i + 1 < len) v |= (uint32_t)src[i+1] << 8;
        dst[o++] = b64_enc[(v >> 18) & 63];
        dst[o++] = b64_enc[(v >> 12) & 63];
        dst[o++] = (i + 1 < len) ? b64_enc[(v >> 6) & 63] : '=';
        dst[o++] = '=';
    }
    return o;
}

static int8_t b64_dec_tab[256];
static bool b64_dec_ready = false;

static void b64_init_dec(void) {
    if (b64_dec_ready) return;
    memset(b64_dec_tab, -1, sizeof(b64_dec_tab));
    for (int i = 0; i < 64; i++) b64_dec_tab[(uint8_t)b64_enc[i]] = (int8_t)i;
    b64_dec_ready = true;
}

int64_t ichor_base64_decode(const char *src, int64_t len, uint8_t *dst) {
    b64_init_dec();
    int64_t i = 0, o = 0;
#ifdef ICHOR_ARM_NEON
    // Fast NEON 64B -> 48B decoder using 2x vqtbl4q_u8 (covers ASCII 0..127 cleanly!)
    uint8x16x4_t lut_lo = vld1q_u8_x4((const uint8_t *)b64_dec_tab);
    uint8x16x4_t lut_hi = vld1q_u8_x4((const uint8_t *)(b64_dec_tab + 64));
    uint8x16_t v64 = vdupq_n_u8(64);
    while (i + 64 <= len) {
        uint8x16x4_t in = vld4q_u8((const uint8_t *)(src + i));
        uint8x16_t d0 = vorrq_u8(vqtbl4q_u8(lut_lo, in.val[0]), vqtbl4q_u8(lut_hi, vsubq_u8(in.val[0], v64)));
        uint8x16_t d1 = vorrq_u8(vqtbl4q_u8(lut_lo, in.val[1]), vqtbl4q_u8(lut_hi, vsubq_u8(in.val[1], v64)));
        uint8x16_t d2 = vorrq_u8(vqtbl4q_u8(lut_lo, in.val[2]), vqtbl4q_u8(lut_hi, vsubq_u8(in.val[2], v64)));
        uint8x16_t d3 = vorrq_u8(vqtbl4q_u8(lut_lo, in.val[3]), vqtbl4q_u8(lut_hi, vsubq_u8(in.val[3], v64)));
        // Check for any invalid / '=' byte (high bit set if 0xFF)
        uint8x16_t bad = vorrq_u8(vorrq_u8(d0, d1), vorrq_u8(d2, d3));
        if (__builtin_expect(vmaxvq_u8(bad) >= 64, 0)) break;
        uint8x16x3_t out;
        out.val[0] = vorrq_u8(vshlq_n_u8(d0, 2), vshrq_n_u8(d1, 4));
        out.val[1] = vorrq_u8(vshlq_n_u8(d1, 4), vshrq_n_u8(d2, 2));
        out.val[2] = vorrq_u8(vshlq_n_u8(d2, 6), d3);
        vst3q_u8(dst + o, out);
        i += 64;
        o += 48;
    }
#endif
    uint32_t buf = 0;
    int nbits = 0;
    for (; i < len; i++) {
        int8_t v = b64_dec_tab[(uint8_t)src[i]];
        if (v < 0) continue;
        buf = (buf << 6) | (uint32_t)v;
        nbits += 6;
        if (nbits >= 8) {
            nbits -= 8;
            dst[o++] = (uint8_t)((buf >> nbits) & 0xFF);
        }
    }
    return o;
}

const char *ichor_base64_encode_bytes(IchorBytes *b) {
    int64_t out_cap = ((b->len + 2) / 3) * 4 + 1;
    char *out = (char *)malloc((size_t)out_cap);
    int64_t n = ichor_base64_encode(b->data, b->len, out);
    out[n] = '\0';
    return out;
}

IchorBytes *ichor_base64_decode_to_bytes(const char *s) {
    int64_t slen = s ? (int64_t)strlen(s) : 0;
    int64_t cap = (slen / 4) * 3 + 4;
    IchorBytes *b = ichor_bytes_new(cap);
    b->len = ichor_base64_decode(s ? s : "", slen, b->data);
    return b;
}

// ---------------------------------------------------------------------------
// Compact 8-Byte Flat-Tape NEON/Iterative RFC 8259 JSON Parser (Zero Copy!)
// ---------------------------------------------------------------------------

static inline const char *json_skip_ws(const char *p) {
    if (__builtin_expect((unsigned char)*p > ' ', 1)) return p;
    while (*p == ' ' || *p == '\t' || *p == '\n' || *p == '\r') p++;
    return p;
}

static inline const char *json_scan_str(const char *p) {
    p++; // skip opening '"'
#ifdef ICHOR_ARM_NEON
    uint8x16_t vq = vdupq_n_u8('"');
    uint8x16_t vb = vdupq_n_u8('\\');
    uint8x16_t vc = vdupq_n_u8(0x20);
    for (;;) {
        uint8x16_t chunk = vld1q_u8((const uint8_t *)p);
        uint8x16_t m = vorrq_u8(vorrq_u8(vceqq_u8(chunk, vq), vceqq_u8(chunk, vb)), vcltq_u8(chunk, vc));
        uint64_t mask = vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(m), 4)), 0);
        if (mask == 0) { p += 16; continue; }
        int lane = __builtin_ctzll(mask) >> 2;
        p += lane;
        unsigned char c = (unsigned char)*p;
        if (c == '"') return p + 1;
        if (c == '\\') {
            p++;
            if (!*p) return NULL;
            p++;
            continue;
        }
        return NULL; // unescaped control char
    }
#else
    for (;;) {
        unsigned char c = (unsigned char)*p++;
        if (c == '"') return p;
        if (c == '\\') { if (!*p++) return NULL; }
        else if (c < 0x20) return NULL;
    }
#endif
}

IchorJsonDoc *ichor_json_parse(const char *s) {
    IchorJsonDoc *doc = (IchorJsonDoc *)calloc(1, sizeof(IchorJsonDoc));
    if (!s) return doc;
    size_t slen = strlen(s);
    // Compact single flat-tape allocation (1 uint64 per structural token)
    size_t cap = (slen / 8) + 64;
    uint64_t *tape = (uint64_t *)malloc(cap * sizeof(uint64_t));
    size_t tlen = 0;

    // Iterative stack (zero C recursion!)
    uint8_t stack[512];
    int depth = 0;
    int64_t root_elems = 0;
    const char *p = json_skip_ws(s);
    int expect_val = 1;

    while (*p) {
        if (__builtin_expect(tlen + 4 >= cap, 0)) {
            cap = (cap * 3) / 2 + 64;
            tape = (uint64_t *)realloc(tape, cap * sizeof(uint64_t));
        }
        if (expect_val) {
            unsigned char c = (unsigned char)*p;
            if (depth == 1) root_elems++;
            if (c == '{') {
                if (depth >= 512) goto fail;
                tape[tlen++] = (1ULL << 56) | (uint64_t)(p - s);
                stack[depth++] = '}';
                p = json_skip_ws(p + 1);
                if (*p == '}') {
                    tape[tlen++] = (2ULL << 56) | (uint64_t)(p - s);
                    depth--;
                    p = json_skip_ws(p + 1);
                    expect_val = 0;
                    continue;
                }
                if (*p != '"') goto fail;
                p = json_scan_str(p);
                if (!p) goto fail;
                p = json_skip_ws(p);
                if (*p != ':') goto fail;
                p = json_skip_ws(p + 1);
                continue;
            } else if (c == '[') {
                if (depth >= 512) goto fail;
                tape[tlen++] = (3ULL << 56) | (uint64_t)(p - s);
                stack[depth++] = ']';
                p = json_skip_ws(p + 1);
                if (*p == ']') {
                    tape[tlen++] = (4ULL << 56) | (uint64_t)(p - s);
                    depth--;
                    p = json_skip_ws(p + 1);
                    expect_val = 0;
                    continue;
                }
                continue;
            } else if (c == '"') {
                tape[tlen++] = (5ULL << 56) | (uint64_t)(p - s);
                p = json_scan_str(p);
                if (!p) goto fail;
                expect_val = 0;
            } else if ((c >= '0' && c <= '9') || c == '-') {
                tape[tlen++] = (6ULL << 56) | (uint64_t)(p - s);
                if (*p == '-') p++;
                if (*p < '0' || *p > '9') goto fail;
                while (*p >= '0' && *p <= '9') p++;
                if (*p == '.') { p++; while (*p >= '0' && *p <= '9') p++; }
                if (*p == 'e' || *p == 'E') {
                    p++; if (*p == '+' || *p == '-') p++;
                    while (*p >= '0' && *p <= '9') p++;
                }
                expect_val = 0;
            } else if (c == 't' && memcmp(p, "true", 4) == 0) {
                tape[tlen++] = (7ULL << 56);
                p += 4;
                expect_val = 0;
            } else if (c == 'f' && memcmp(p, "false", 5) == 0) {
                tape[tlen++] = (8ULL << 56);
                p += 5;
                expect_val = 0;
            } else if (c == 'n' && memcmp(p, "null", 4) == 0) {
                tape[tlen++] = (9ULL << 56);
                p += 4;
                expect_val = 0;
            } else {
                goto fail;
            }
            p = json_skip_ws(p);
        } else {
            if (depth == 0) break;
            unsigned char c = (unsigned char)*p;
            if (c == ',') {
                p = json_skip_ws(p + 1);
                if (stack[depth - 1] == '}') {
                    if (*p != '"') goto fail;
                    if (depth == 1) root_elems++;
                    p = json_scan_str(p);
                    if (!p) goto fail;
                    p = json_skip_ws(p);
                    if (*p != ':') goto fail;
                    p = json_skip_ws(p + 1);
                    expect_val = 1;
                } else {
                    expect_val = 1;
                }
            } else if (c == stack[depth - 1]) {
                tape[tlen++] = (2ULL << 56) | (uint64_t)(p - s);
                depth--;
                p = json_skip_ws(p + 1);
            } else {
                goto fail;
            }
        }
    }

    if (depth != 0 || *p != '\0') goto fail;
    doc->tape = tape;
    doc->tape_len = (int64_t)tlen;
    doc->root_len = root_elems;
    doc->valid = 1;
    return doc;

fail:
    free(tape);
    doc->valid = 0;
    return doc;
}

int64_t ichor_json_is_valid(IchorJsonDoc *d) { return d ? d->valid : 0; }
int64_t ichor_json_len(IchorJsonDoc *d) { return d ? d->root_len : 0; }
void ichor_json_free(IchorJsonDoc *d) { if (d) { free(d->tape); free(d); } }

// ---------------------------------------------------------------------------
// POSIX FS, OS Process & CLI Runtime
// ---------------------------------------------------------------------------

static int g_ichor_argc = 0;
static char **g_ichor_argv = NULL;

void ichor_rt_init_args(int argc, char **argv) {
    g_ichor_argc = argc;
    g_ichor_argv = argv;
}

int64_t ichor_sys_argc(void) { return (int64_t)g_ichor_argc; }
const char *ichor_sys_arg(int64_t idx) {
    if (idx < 0 || idx >= g_ichor_argc || !g_ichor_argv) return "";
    return g_ichor_argv[idx];
}

int64_t ichor_sys_exec(const char *cmd) {
    if (!cmd) return 1;
    int rc = system(cmd);
    return (int64_t)rc;
}

void ichor_sys_exit(int64_t code) { exit((int)code); }

const char *ichor_fs_read_text(const char *path) {
    FILE *f = fopen(path, "rb");
    if (!f) return "";
    fseek(f, 0, SEEK_END);
    long sz = ftell(f);
    if (sz < 0) { fclose(f); return ""; }
    fseek(f, 0, SEEK_SET);
    char *buf = (char *)malloc((size_t)sz + 17);
    size_t got = fread(buf, 1, (size_t)sz, f);
    memset(buf + got, 0, 17);
    fclose(f);
    return buf;
}

int64_t ichor_fs_write_text(const char *path, const char *content) {
    FILE *f = fopen(path, "wb");
    if (!f) return 0;
    size_t n = content ? strlen(content) : 0;
    size_t wr = n > 0 ? fwrite(content, 1, n, f) : 0;
    fclose(f);
    return wr == n ? 1 : 0;
}

int64_t ichor_fs_write_bytes(const char *path, IchorBytes *b) {
    if (!path || !b) return 0;
    FILE *f = fopen(path, "wb");
    if (!f) return 0;
    size_t n = b->len > 0 ? (size_t)b->len : 0;
    size_t wr = n > 0 ? fwrite(b->data, 1, n, f) : 0;
    fclose(f);
    return wr == n ? 1 : 0;
}

int64_t ichor_fs_exists(const char *path) {
    struct stat st;
    return (path && stat(path, &st) == 0) ? 1 : 0;
}

// ---------------------------------------------------------------------------
// Time & PRNG
// ---------------------------------------------------------------------------

int64_t ichor_time_now_ns(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (int64_t)ts.tv_sec * 1000000000LL + (int64_t)ts.tv_nsec;
}

uint64_t ichor_splitmix64(uint64_t x) {
    x += 0x9e3779b97f4a7c15ULL;
    x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9ULL;
    x = (x ^ (x >> 27)) * 0x94d049bb133111ebULL;
    return x ^ (x >> 31);
}
