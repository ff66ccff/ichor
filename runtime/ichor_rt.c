#define _POSIX_C_SOURCE 200809L
#include "ichor_rt.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#if defined(__aarch64__) && defined(__ARM_FEATURE_CRC32)
#include <arm_acle.h>
#define ICHOR_HW_CRC32C_ARM 1
#elif defined(__x86_64__) && defined(__SSE4_2__)
#include <nmmintrin.h>
#define ICHOR_HW_CRC32C_X86 1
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
void ichor_print_str(const char *s, int64_t len) {
    if (s && len > 0) fwrite(s, 1, (size_t)len, stdout);
}
void ichor_print_i64(int64_t v) { printf("%lld", (long long)v); }

// ---------------------------------------------------------------------------
// Vec[i64]
// ---------------------------------------------------------------------------

IchorVec *ichor_vec_new(int64_t cap) {
    IchorVec *v = (IchorVec *)malloc(sizeof(IchorVec));
    if (cap < 8) cap = 8;
    v->data = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
    v->len = 0;
    v->cap = cap;
    return v;
}

void ichor_vec_grow(IchorVec *v) {
    int64_t ncap = v->cap < 8 ? 8 : v->cap * 2;
    v->data = (int64_t *)realloc(v->data, (size_t)ncap * sizeof(int64_t));
    v->cap = ncap;
}

void ichor_vec_push(IchorVec *v, int64_t val) {
    if (__builtin_expect(v->len == v->cap, 0)) {
        ichor_vec_grow(v);
    }
    v->data[v->len++] = val;
}

int64_t ichor_vec_pop(IchorVec *v) {
    if (v->len <= 0) ichor_bounds_trap(-1, 0);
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
// Scoped O(1) Bump Arena (3-Instruction Fast Path!)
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
// Keyed SwissTable HashMap (HashDoS-safe + Lemire fastrange!)
// ---------------------------------------------------------------------------

#define MAP_EMPTY 0x80u
#define MAP_DEL   0xFEu

static inline uint64_t mix64(uint64_t x, uint64_t seed) {
    x ^= seed;
    x ^= x >> 33;
    x *= 0xff51afd7ed558ccdULL;
    x ^= x >> 33;
    x *= 0xc4ceb9fe1a85ec53ULL;
    x ^= x >> 33;
    return x;
}

static inline int64_t fastrange64(uint64_t h, int64_t cap) {
    return (int64_t)(((__uint128_t)h * (__uint128_t)(uint64_t)cap) >> 64);
}

static void map_alloc_tables(IchorMap *m, int64_t cap) {
    cap = ((cap + 15) / 16) * 16;
    if (cap < 16) cap = 16;
    m->cap = cap;
    m->len = 0;
    m->ctrl = (uint8_t *)malloc((size_t)cap);
    memset(m->ctrl, MAP_EMPTY, (size_t)cap);
    m->keys = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
    m->vals = (int64_t *)malloc((size_t)cap * sizeof(int64_t));
}

IchorMap *ichor_map_new(int64_t cap) {
    IchorMap *m = (IchorMap *)malloc(sizeof(IchorMap));
    // Randomized seed per table for HashDoS protection!
    m->seed = (uint64_t)ichor_time_now_ns() ^ ((uint64_t)(uintptr_t)m * 0x9e3779b97f4a7c15ULL);
    int64_t needed = (cap * 10) / 8 + 16;
    map_alloc_tables(m, needed);
    return m;
}

static void map_grow(IchorMap *m) {
    uint8_t *old_ctrl = m->ctrl;
    int64_t *old_keys = m->keys;
    int64_t *old_vals = m->vals;
    int64_t old_cap = m->cap;
    map_alloc_tables(m, (old_cap * 3) / 2 + 16);
    for (int64_t i = 0; i < old_cap; i++) {
        if ((old_ctrl[i] & 0x80u) == 0) {
            ichor_map_insert(m, old_keys[i], old_vals[i]);
        }
    }
    free(old_ctrl);
    free(old_keys);
    free(old_vals);
}

void ichor_map_insert(IchorMap *m, int64_t key, int64_t val) {
    if (__builtin_expect((m->len + 1) * 10 >= m->cap * 8, 0)) {
        map_grow(m);
    }
    uint64_t h = mix64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange64(h, m->cap);
    int64_t first_del = -1;
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == MAP_EMPTY) {
            int64_t ins = (first_del >= 0) ? first_del : pos;
            m->ctrl[ins] = tag;
            m->keys[ins] = key;
            m->vals[ins] = val;
            m->len++;
            return;
        }
        if (c == MAP_DEL) {
            if (first_del < 0) first_del = pos;
        } else if (c == tag && m->keys[pos] == key) {
            m->vals[pos] = val;
            return;
        }
        pos++;
        if (pos == m->cap) pos = 0;
    }
}

int64_t ichor_map_get_or(IchorMap *m, int64_t key, int64_t def) {
    uint64_t h = mix64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange64(h, m->cap);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == MAP_EMPTY) return def;
        if (c == tag && m->keys[pos] == key) return m->vals[pos];
        pos++;
        if (pos == m->cap) pos = 0;
    }
}

int64_t ichor_map_contains(IchorMap *m, int64_t key) {
    uint64_t h = mix64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange64(h, m->cap);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == MAP_EMPTY) return 0;
        if (c == tag && m->keys[pos] == key) return 1;
        pos++;
        if (pos == m->cap) pos = 0;
    }
}

int64_t ichor_map_remove(IchorMap *m, int64_t key) {
    uint64_t h = mix64((uint64_t)key, m->seed);
    uint8_t tag = (uint8_t)(h & 0x7Fu);
    int64_t pos = fastrange64(h, m->cap);
    for (;;) {
        uint8_t c = m->ctrl[pos];
        if (c == MAP_EMPTY) return 0;
        if (c == tag && m->keys[pos] == key) {
            m->ctrl[pos] = MAP_DEL;
            m->len--;
            return 1;
        }
        pos++;
        if (pos == m->cap) pos = 0;
    }
}

int64_t ichor_map_len(IchorMap *m) { return m->len; }

void ichor_map_free(IchorMap *m) {
    if (!m) return;
    free(m->ctrl);
    free(m->keys);
    free(m->vals);
    free(m);
}

// ---------------------------------------------------------------------------
// 4-ary Max-Heap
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
    while (i > 0) {
        int64_t p = (i - 1) >> 2;
        if (h->data[p] >= val) break;
        h->data[i] = h->data[p];
        i = p;
    }
    h->data[i] = val;
}

int64_t ichor_heap_pop(IchorHeap *h) {
    if (h->len <= 0) ichor_bounds_trap(-1, 0);
    int64_t top = h->data[0];
    int64_t val = h->data[--h->len];
    int64_t n = h->len;
    int64_t i = 0;
    for (;;) {
        int64_t c0 = (i << 2) + 1;
        if (c0 >= n) break;
        int64_t best = c0;
        int64_t bestv = h->data[c0];
        int64_t end = c0 + 4;
        if (end > n) end = n;
        for (int64_t c = c0 + 1; c < end; c++) {
            if (h->data[c] > bestv) { bestv = h->data[c]; best = c; }
        }
        if (val >= bestv) break;
        h->data[i] = bestv;
        i = best;
    }
    h->data[i] = val;
    return top;
}

int64_t ichor_heap_len(IchorHeap *h) { return h->len; }
void ichor_heap_free(IchorHeap *h) { if (h) { free(h->data); free(h); } }

// ---------------------------------------------------------------------------
// Hybrid Multi-Pass LSD Radix Sort (with constant-high-byte skipping!)
// ---------------------------------------------------------------------------

static void radix_sort_u64(uint64_t *a, int64_t n) {
    if (n <= 32) {
        for (int64_t i = 1; i < n; i++) {
            uint64_t k = a[i];
            int64_t j = i - 1;
            while (j >= 0 && a[j] > k) { a[j + 1] = a[j]; j--; }
            a[j + 1] = k;
        }
        return;
    }
    uint64_t *tmp = (uint64_t *)malloc((size_t)n * sizeof(uint64_t));
    uint64_t *src = a;
    uint64_t *dst = tmp;

    // Single pass computes ALL 8 histograms at once -> skips constant bytes in O(1)!
    uint32_t hist[8][256];
    memset(hist, 0, sizeof(hist));
    for (int64_t i = 0; i < n; i++) {
        uint64_t v = a[i];
        hist[0][v & 0xFF]++;
        hist[1][(v >> 8) & 0xFF]++;
        hist[2][(v >> 16) & 0xFF]++;
        hist[3][(v >> 24) & 0xFF]++;
        hist[4][(v >> 32) & 0xFF]++;
        hist[5][(v >> 40) & 0xFF]++;
        hist[6][(v >> 48) & 0xFF]++;
        hist[7][(v >> 56) & 0xFF]++;
    }

    int passes = 0;
    for (int b = 0; b < 8; b++) {
        uint32_t *h = hist[b];
        bool skip = false;
        uint32_t sum = 0;
        for (int c = 0; c < 256; c++) {
            if (h[c] == (uint32_t)n) { skip = true; break; }
            uint32_t cnt = h[c];
            h[c] = sum;
            sum += cnt;
        }
        if (skip) continue;
        int shift = b * 8;
        for (int64_t i = 0; i < n; i++) {
            uint64_t v = src[i];
            dst[h[(v >> shift) & 0xFF]++] = v;
        }
        uint64_t *sw = src; src = dst; dst = sw;
        passes++;
    }
    if (passes & 1) {
        memcpy(a, src, (size_t)n * sizeof(uint64_t));
    }
    free(tmp);
}

void ichor_sort_asc(IchorVec *v) {
    if (v->len <= 1) return;
    // Flip sign bit so signed i64 ordering matches unsigned u64 ordering!
    uint64_t *u = (uint64_t *)v->data;
    for (int64_t i = 0; i < v->len; i++) u[i] ^= (1ULL << 63);
    radix_sort_u64(u, v->len);
    for (int64_t i = 0; i < v->len; i++) u[i] ^= (1ULL << 63);
}

void ichor_sort_desc(IchorVec *v) {
    ichor_sort_asc(v);
    for (int64_t i = 0, j = v->len - 1; i < j; i++, j--) {
        int64_t t = v->data[i];
        v->data[i] = v->data[j];
        v->data[j] = t;
    }
}

int64_t ichor_sort_is_sorted(IchorVec *v) {
    for (int64_t i = 1; i < v->len; i++) {
        if (v->data[i] < v->data[i - 1]) return 0;
    }
    return 1;
}

// ---------------------------------------------------------------------------
// Hardware CRC-32C (ARMv8 / SSE4.2 / Table Fallback) & WyHash
// ---------------------------------------------------------------------------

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

uint32_t ichor_crc32c(const uint8_t *data, int64_t len) {
    uint32_t crc = 0xFFFFFFFFu;
    int64_t i = 0;
#ifdef ICHOR_HW_CRC32C_ARM
    while (i + 8 <= len) {
        uint64_t w;
        memcpy(&w, data + i, 8);
        crc = __crc32cd(crc, w);
        i += 8;
    }
    while (i < len) crc = __crc32cb(crc, data[i++]);
#elif defined(ICHOR_HW_CRC32C_X86)
    uint64_t crc64 = crc;
    while (i + 8 <= len) {
        uint64_t w;
        memcpy(&w, data + i, 8);
        crc64 = _mm_crc32_u64(crc64, w);
        i += 8;
    }
    crc = (uint32_t)crc64;
    while (i < len) crc = _mm_crc32_u8(crc, data[i++]);
#else
    crc32c_init();
    while (i < len) {
        crc = crc32c_tab[(crc ^ data[i++]) & 0xFFu] ^ (crc >> 8);
    }
#endif
    return ~crc;
}

uint64_t ichor_wyhash_u64(uint64_t x) {
    return mix64(x, 0xa0761d6478bd642fULL);
}

// ---------------------------------------------------------------------------
// SHA-256 (NIST FIPS 180-4)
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

static void sha256_block(uint32_t st[8], const uint8_t b[64]) {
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
    uint32_t a=st[0], c_b=st[1], c=st[2], d=st[3], e=st[4], f=st[5], g=st[6], h=st[7];
    for (int i = 0; i < 64; i++) {
        uint32_t S1 = rotr32(e, 6) ^ rotr32(e, 11) ^ rotr32(e, 25);
        uint32_t ch = (e & f) ^ ((~e) & g);
        uint32_t t1 = h + S1 + ch + sha256_k[i] + w[i];
        uint32_t S0 = rotr32(a, 2) ^ rotr32(a, 13) ^ rotr32(a, 22);
        uint32_t maj = (a & c_b) ^ (a & c) ^ (c_b & c);
        uint32_t t2 = S0 + maj;
        h = g; g = f; f = e; e = d + t1;
        d = c; c = c_b; c_b = a; a = t1 + t2;
    }
    st[0]+=a; st[1]+=c_b; st[2]+=c; st[3]+=d; st[4]+=e; st[5]+=f; st[6]+=g; st[7]+=h;
}

void ichor_sha256(const uint8_t *data, int64_t len, uint8_t out32[32]) {
    uint32_t st[8] = {
        0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,
        0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19
    };
    int64_t i = 0;
    while (i + 64 <= len) { sha256_block(st, data + i); i += 64; }
    uint8_t tail[128];
    memset(tail, 0, sizeof(tail));
    int64_t rem = len - i;
    if (rem > 0) memcpy(tail, data + i, (size_t)rem);
    tail[rem] = 0x80;
    int64_t total_blk = (rem < 56) ? 64 : 128;
    uint64_t bits = (uint64_t)len * 8ULL;
    for (int k = 0; k < 8; k++) tail[total_blk - 1 - k] = (uint8_t)(bits >> (k * 8));
    sha256_block(st, tail);
    if (total_blk == 128) sha256_block(st, tail + 64);
    for (int k = 0; k < 8; k++) {
        out32[k*4]   = (uint8_t)(st[k] >> 24);
        out32[k*4+1] = (uint8_t)(st[k] >> 16);
        out32[k*4+2] = (uint8_t)(st[k] >> 8);
        out32[k*4+3] = (uint8_t)(st[k]);
    }
}

// ---------------------------------------------------------------------------
// Fast Base64 Codec
// ---------------------------------------------------------------------------

static const char b64_enc[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

int64_t ichor_base64_encode(const uint8_t *src, int64_t len, char *dst) {
    int64_t i = 0, o = 0;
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

int64_t ichor_base64_decode(const char *src, int64_t len, uint8_t *dst) {
    static int8_t dec[256];
    static bool ready = false;
    if (!ready) {
        memset(dec, -1, sizeof(dec));
        for (int i = 0; i < 64; i++) dec[(uint8_t)b64_enc[i]] = (int8_t)i;
        ready = true;
    }
    int64_t o = 0;
    uint32_t buf = 0;
    int bits = 0;
    for (int64_t i = 0; i < len; i++) {
        int8_t v = dec[(uint8_t)src[i]];
        if (v < 0) continue;
        buf = (buf << 6) | (uint32_t)v;
        bits += 6;
        if (bits >= 8) {
            bits -= 8;
            dst[o++] = (uint8_t)((buf >> bits) & 0xFF);
        }
    }
    return o;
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
