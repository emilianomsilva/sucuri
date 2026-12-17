#include <sys/stat.h>
#include <sys/types.h>
#include <pwd.h>
#include <grp.h>
#include <time.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

int fb_stdin_avail(void);

typedef struct { unsigned char *data; long long len; } sl_u8;

static char *to_cstr(sl_u8 p) {
    char *s = (char *)malloc((size_t)p.len + 1);
    if (!s) return NULL;
    memcpy(s, p.data, (size_t)p.len);
    s[p.len] = '\0';
    return s;
}

int fb_stat(sl_u8 path, long long *size, long long *mtime, long long *ctime,
            long long *atime, long long *mode, long long *is_dir) {
    char *p = to_cstr(path);
    if (!p) return 0;
    struct stat st;
    int r = stat(p, &st);
    free(p);
    if (r != 0) return 0;
    if (size) *size = (long long)st.st_size;
    if (mtime) *mtime = (long long)st.st_mtime;
    if (ctime) *ctime = (long long)st.st_ctime;
    if (atime) *atime = (long long)st.st_atime;
    if (mode) *mode = (long long)st.st_mode;
    if (is_dir) *is_dir = S_ISDIR(st.st_mode) ? 1 : 0;
    return 1;
}

#include <stdlib.h>
#include <fcntl.h>
#include <signal.h>
#include <unistd.h>
#include <sys/wait.h>
#include <pty.h>
#include <stdio.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <fcntl.h>
#include <signal.h>

int fb_pty_spawn(sl_u8 shell, int *master_fd) {
    int mfd;
    pid_t pid = forkpty(&mfd, NULL, NULL, NULL);
    if (pid < 0) return -1;
    if (pid == 0) {
        // child
        const char *sh = "/bin/sh";
        char *buf = to_cstr(shell);
        if (buf && buf[0]) sh = buf;
        execlp(sh, sh, (char *)NULL);
        _exit(127);
    }
    *master_fd = mfd;
    // nonblocking
    fcntl(mfd, F_SETFL, O_NONBLOCK);
    return (int)pid;
}

static char pty_buf[4096];
static int pty_len = 0;
static int pty_pos = 0;

int fb_pty_read_byte(int fd) {
    if (pty_pos >= pty_len) {
        pty_len = read(fd, pty_buf, sizeof(pty_buf));
        pty_pos = 0;
        if (pty_len <= 0) { pty_len = 0; return -1; }
    }
    return (unsigned char)pty_buf[pty_pos++];
}

int fb_write_fd(int fd, sl_u8 data) {
    int n = write(fd, data.data, (size_t)data.len);
    return n;
}

void fb_close_fd(int fd) {
    close(fd);
}

static int tr_progress = 0;
static int tr_paused = 0;
static int tr_cancelled = 0;
static int tr_done = 0;
static int tr_ok = 0;
static int tr_conflict = 0;
static int tr_move = 0;
static char tr_src[4096];
static int tr_src_len = 0;
static char tr_dst[4096];
static int tr_dst_len = 0;

void fb_transfer_set_paths(sl_u8 src, sl_u8 dst, int move) {
    tr_src_len = (int)src.len;
    if (tr_src_len > 4095) tr_src_len = 4095;
    memcpy(tr_src, src.data, tr_src_len);
    tr_src[tr_src_len] = '\0';
    tr_dst_len = (int)dst.len;
    if (tr_dst_len > 4095) tr_dst_len = 4095;
    memcpy(tr_dst, dst.data, tr_dst_len);
    tr_dst[tr_dst_len] = '\0';
    __atomic_store_n(&tr_move, move, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_progress, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_paused, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_cancelled, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_ok, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_conflict, 0, __ATOMIC_RELAXED);
    __atomic_store_n(&tr_done, 0, __ATOMIC_RELEASE);
}
int fb_transfer_src_len() { return tr_src_len; }
int fb_transfer_src_char(int i) { return (i>=0 && i<tr_src_len) ? (unsigned char)tr_src[i] : 0; }
int fb_transfer_dst_len() { return tr_dst_len; }
int fb_transfer_dst_char(int i) { return (i>=0 && i<tr_dst_len) ? (unsigned char)tr_dst[i] : 0; }
int fb_transfer_move() { return __atomic_load_n(&tr_move, __ATOMIC_ACQUIRE); }
int fb_transfer_progress() { return __atomic_load_n(&tr_progress, __ATOMIC_ACQUIRE); }
void fb_transfer_set_progress(int v) { __atomic_store_n(&tr_progress, v, __ATOMIC_RELEASE); }
int fb_transfer_paused() { return __atomic_load_n(&tr_paused, __ATOMIC_ACQUIRE); }
void fb_transfer_set_paused(int v) { __atomic_store_n(&tr_paused, v, __ATOMIC_RELEASE); }
int fb_transfer_cancelled() { return __atomic_load_n(&tr_cancelled, __ATOMIC_ACQUIRE); }
void fb_transfer_set_cancelled(int v) { __atomic_store_n(&tr_cancelled, v, __ATOMIC_RELEASE); }
int fb_transfer_done() { return __atomic_load_n(&tr_done, __ATOMIC_ACQUIRE); }
int fb_transfer_ok() { return __atomic_load_n(&tr_ok, __ATOMIC_ACQUIRE); }
void fb_transfer_set_done(int ok) { __atomic_store_n(&tr_ok, ok, __ATOMIC_RELEASE); __atomic_store_n(&tr_done, 1, __ATOMIC_RELEASE); }

/* --- Sucuri protocol helpers -------------------------------------------
 * stdin polling for the framed main loop, argv exec without a shell,
 * a polling directory watcher thread, and transfer-conflict state. */

#include <sys/select.h>
#include <pthread.h>
#include <dirent.h>
#include <errno.h>
#include <limits.h>

/* statvfs-backed disk usage for system.drives (free/total bytes). */
#include <sys/statvfs.h>

/* --- Full entry metadata (portable/cross-backend canonical shape) --- */
static char fb_aux_buf[4096];
static int fb_aux_len_bytes = 0;

static void fb_aux_set(const char *s) {
    if (!s) s = "";
    size_t n = strlen(s);
    if (n >= sizeof(fb_aux_buf)) n = sizeof(fb_aux_buf) - 1;
    memcpy(fb_aux_buf, s, n);
    fb_aux_buf[n] = '\0';
    fb_aux_len_bytes = (int)n;
}

int fb_aux_len(void) { return fb_aux_len_bytes; }
int fb_aux_char(int i) {
    if (i < 0 || i >= fb_aux_len_bytes) return -1;
    return (unsigned char)fb_aux_buf[i];
}

/* lstat flags without following symlinks: 1 exists, 2 directory, 4 symlink. */
int fb_lstat_flags(sl_u8 path) {
    char *p = to_cstr(path);
    if (!p) return 0;
    struct stat st;
    int ok = lstat(p, &st) == 0;
    free(p);
    if (!ok) return 0;
    int flags = 1;
    if (S_ISDIR(st.st_mode)) flags |= 2;
    if (S_ISLNK(st.st_mode)) flags |= 4;
    return flags;
}

int fb_copy_symlink(sl_u8 src, sl_u8 dst) {
    char *s = to_cstr(src);
    char *d = to_cstr(dst);
    if (!s || !d) { free(s); free(d); return 0; }
    struct stat lst;
    size_t cap = 4096;
    if (lstat(s, &lst) == 0 && lst.st_size > 0) cap = (size_t)lst.st_size + 1;
    int ok = 0;
    for (int attempt = 0; attempt < 2 && !ok; attempt++) {
        char *target = (char *)malloc(cap + 1);
        if (!target) break;
        ssize_t n = readlink(s, target, cap);
        if (n < 0) { free(target); break; }
        if ((size_t)n < cap) {
            target[n] = '\0';
            ok = symlink(target, d) == 0;
            free(target);
        } else {
            cap = (size_t)n + 1;
            free(target);
        }
    }
    free(s); free(d);
    return ok;
}

/* Copy a regular file in bounded chunks (no whole-file allocation). */
int fb_copy_file_stream(sl_u8 src, sl_u8 dst) {
    char *s = to_cstr(src);
    char *d = to_cstr(dst);
    if (!s || !d) { free(s); free(d); return 0; }
    int in = open(s, O_RDONLY);
    if (in < 0) { free(s); free(d); return 0; }
    struct stat st;
    if (fstat(in, &st) != 0 || S_ISDIR(st.st_mode)) {
        close(in); free(s); free(d); return 0;
    }
    int out = open(d, O_WRONLY | O_CREAT | O_TRUNC, 0600);
    if (out < 0) { close(in); free(s); free(d); return 0; }
    char buf[65536];
    int ok = 1;
    for (;;) {
        ssize_t n = read(in, buf, sizeof(buf));
        if (n == 0) break;
        if (n < 0) {
            if (errno == EINTR) continue;
            ok = 0; break;
        }
        ssize_t off = 0;
        while (off < n) {
            ssize_t w = write(out, buf + off, (size_t)(n - off));
            if (w < 0) {
                if (errno == EINTR) continue;
                ok = 0; break;
            }
            if (w == 0) { ok = 0; break; }
            off += w;
        }
        if (!ok) break;
    }
    if (ok) {
        (void)fchmod(out, st.st_mode & 0777);
        (void)fchown(out, st.st_uid, st.st_gid);
        struct timespec ts[2];
        ts[0] = st.st_atim;
        ts[1] = st.st_mtim;
        (void)futimens(out, ts);
    }
    close(out);
    close(in);
    if (!ok) unlink(d);
    free(s); free(d);
    return ok;
}

int fb_create_symlink(sl_u8 target, sl_u8 linkpath) {
    char *t = to_cstr(target);
    char *l = to_cstr(linkpath);
    if (!t || !l) { free(t); free(l); return 0; }
    int ok = symlink(t, l) == 0;
    free(t); free(l);
    return ok;
}

int fb_create_hardlink(sl_u8 target, sl_u8 linkpath) {
    char *t = to_cstr(target);
    char *l = to_cstr(linkpath);
    if (!t || !l) { free(t); free(l); return 0; }
    int ok = link(t, l) == 0;
    free(t); free(l);
    return ok;
}

static int fb_chmod_tree(const char *path, mode_t mode, int recursive) {
    struct stat st;
    if (lstat(path, &st) != 0) return 0;
    if (S_ISLNK(st.st_mode)) return 1; /* never chmod symlink targets recursively */
    if (chmod(path, mode) != 0) return 0;
    if (!recursive || !S_ISDIR(st.st_mode)) return 1;
    DIR *d = opendir(path);
    if (!d) return 0;
    int ok = 1;
    struct dirent *de;
    while ((de = readdir(d)) != NULL) {
        if (strcmp(de->d_name, ".") == 0 || strcmp(de->d_name, "..") == 0) continue;
        size_t plen = strlen(path), nlen = strlen(de->d_name);
        char *child = (char *)malloc(plen + nlen + 2);
        if (!child) { ok = 0; continue; }
        memcpy(child, path, plen);
        child[plen] = '/';
        memcpy(child + plen + 1, de->d_name, nlen + 1);
        memcpy(child, path, plen);
        if (plen == 1 && path[0] == '/') {
            memcpy(child + 1, de->d_name, nlen + 1);
        }
        struct stat cst;
        if (lstat(child, &cst) == 0 && !S_ISLNK(cst.st_mode)) {
            if (!fb_chmod_tree(child, mode, 1)) ok = 0;
        }
        free(child);
    }
    closedir(d);
    return ok;
}

int fb_chmod_path(sl_u8 path, long long mode, int recursive) {
    char *p = to_cstr(path);
    if (!p) return 0;
    struct stat st;
    if (lstat(p, &st) != 0) { free(p); return 0; }
    int ok;
    if (S_ISLNK(st.st_mode) && !recursive) {
        ok = chmod(p, (mode_t)(mode & 07777)) == 0;
    } else {
        ok = fb_chmod_tree(p, (mode_t)(mode & 07777), recursive);
    }
    free(p);
    return ok;
}

long long fb_unique_id(void) {
    static unsigned long long counter = 0;
    struct timespec ts;
    clock_gettime(CLOCK_REALTIME, &ts);
    unsigned long long c = __atomic_add_fetch(&counter, 1, __ATOMIC_RELAXED);
    return (long long)(((unsigned long long)getpid() << 32) ^ (c << 16) ^ (unsigned long long)ts.tv_nsec ^ (unsigned long long)ts.tv_sec);
}

/* --- MD5 (RFC 1321) for thumbnail cache names; writes 32 hex bytes to aux --- */
static uint32_t fb_md5_rol(uint32_t x, int c) { return (x << c) | (x >> (32 - c)); }
static void fb_md5_transform(uint32_t state[4], const unsigned char block[64]) {
    static const uint32_t K[64] = {
        0xd76aa478u,0xe8c7b756u,0x242070dbu,0xc1bdceeeu,0xf57c0fafu,0x4787c62au,0xa8304613u,0xfd469501u,
        0x698098d8u,0x8b44f7afu,0xffff5bb1u,0x895cd7beu,0x6b901122u,0xfd987193u,0xa679438eu,0x49b40821u,
        0xf61e2562u,0xc040b340u,0x265e5a51u,0xe9b6c7aau,0xd62f105du,0x02441453u,0xd8a1e681u,0xe7d3fbc8u,
        0x21e1cde6u,0xc33707d6u,0xf4d50d87u,0x455a14edu,0xa9e3e905u,0xfcefa3f8u,0x676f02d9u,0x8d2a4c8au,
        0xfffa3942u,0x8771f681u,0x6d9d6122u,0xfde5380cu,0xa4beea44u,0x4bdecfa9u,0xf6bb4b60u,0xbebfbc70u,
        0x289b7ec6u,0xeaa127fau,0xd4ef3085u,0x04881d05u,0xd9d4d039u,0xe6db99e5u,0x1fa27cf8u,0xc4ac5665u,
        0xf4292244u,0x432aff97u,0xab9423a7u,0xfc93a039u,0x655b59c3u,0x8f0ccc92u,0xffeff47du,0x85845dd1u,
        0x6fa87e4fu,0xfe2ce6e0u,0xa3014314u,0x4e0811a1u,0xf7537e82u,0xbd3af235u,0x2ad7d2bbu,0xeb86d391u
    };
    static const int S[64] = {
        7,12,17,22,7,12,17,22,7,12,17,22,7,12,17,22,
        5,9,14,20,5,9,14,20,5,9,14,20,5,9,14,20,
        4,11,16,23,4,11,16,23,4,11,16,23,4,11,16,23,
        6,10,15,21,6,10,15,21,6,10,15,21,6,10,15,21
    };
    uint32_t M[16];
    for (int i = 0; i < 16; i++) {
        M[i] = (uint32_t)block[i*4] | ((uint32_t)block[i*4+1] << 8) |
               ((uint32_t)block[i*4+2] << 16) | ((uint32_t)block[i*4+3] << 24);
    }
    uint32_t a = state[0], b = state[1], c = state[2], d = state[3];
    for (int i = 0; i < 64; i++) {
        uint32_t f, g;
        if (i < 16) { f = (b & c) | (~b & d); g = (uint32_t)i; }
        else if (i < 32) { f = (d & b) | (~d & c); g = (uint32_t)((5*i + 1) & 15); }
        else if (i < 48) { f = b ^ c ^ d; g = (uint32_t)((3*i + 5) & 15); }
        else { f = c ^ (b | ~d); g = (uint32_t)((7*i) & 15); }
        uint32_t tmp = d;
        d = c;
        c = b;
        b = b + fb_md5_rol(a + f + K[i] + M[g], S[i]);
        a = tmp;
    }
    state[0] += a; state[1] += b; state[2] += c; state[3] += d;
}

void fb_md5_hex(sl_u8 data) {
    uint32_t state[4] = {0x67452301u, 0xefcdab89u, 0x98badcfeu, 0x10325476u};
    const unsigned char *p = data.data;
    size_t len = (size_t)data.len;
    size_t full = len / 64;
    for (size_t i = 0; i < full; i++) fb_md5_transform(state, p + i * 64);
    unsigned char block[128];
    size_t rem = len - full * 64;
    memset(block, 0, sizeof(block));
    if (rem) memcpy(block, p + full * 64, rem);
    block[rem] = 0x80;
    size_t pad_blocks = (rem >= 56) ? 2 : 1;
    uint64_t bits = (uint64_t)len * 8u;
    unsigned char *tail = block + (pad_blocks - 1) * 64 + 56;
    for (int i = 0; i < 8; i++) tail[i] = (unsigned char)((bits >> (8 * i)) & 0xffu);
    for (size_t i = 0; i < pad_blocks; i++) fb_md5_transform(state, block + i * 64);
    static const char hexd[] = "0123456789abcdef";
    char out[33];
    for (int i = 0; i < 4; i++) {
        for (int j = 0; j < 4; j++) {
            unsigned char byte = (unsigned char)((state[i] >> (8 * j)) & 0xffu);
            out[(i * 4 + j) * 2] = hexd[byte >> 4];
            out[(i * 4 + j) * 2 + 1] = hexd[byte & 15];
        }
    }
    out[32] = '\0';
    fb_aux_set(out);
}

void fb_format_mode(long long mode) {
    char out[11];
    unsigned int m = (unsigned int)mode;
    if (S_ISDIR(m)) out[0] = 'd';
    else if (S_ISLNK(m)) out[0] = 'l';
    else if (S_ISCHR(m)) out[0] = 'c';
    else if (S_ISBLK(m)) out[0] = 'b';
    else if (S_ISFIFO(m)) out[0] = 'p';
    else if (S_ISSOCK(m)) out[0] = 's';
    else out[0] = '-';
    const char *rwx = "rwxrwxrwx";
    for (int i = 0; i < 9; i++) out[1 + i] = (m & (1u << (8 - i))) ? rwx[i] : '-';
    if (m & S_ISUID) out[3] = (out[3] == 'x') ? 's' : 'S';
    if (m & S_ISGID) out[6] = (out[6] == 'x') ? 's' : 'S';
    if (m & S_ISVTX) out[9] = (out[9] == 'x') ? 't' : 'T';
    out[10] = '\0';
    fb_aux_set(out);
}

void fb_id_name(long long id, int is_group) {
    if (is_group) {
        struct group *g = getgrgid((gid_t)id);
        if (g && g->gr_name) { fb_aux_set(g->gr_name); return; }
    } else {
        struct passwd *pw = getpwuid((uid_t)id);
        if (pw && pw->pw_name) { fb_aux_set(pw->pw_name); return; }
    }
    char num[32];
    snprintf(num, sizeof(num), "%lld", id);
    fb_aux_set(num);
}

void fb_readlink_aux(sl_u8 path) {
    char *p = to_cstr(path);
    if (!p) { fb_aux_set(""); return; }
    char buf[1024];
    ssize_t n = readlink(p, buf, sizeof(buf) - 1);
    free(p);
    if (n < 0) { fb_aux_set(""); return; }
    buf[n] = '\0';
    fb_aux_set(buf);
}

int fb_stat2(sl_u8 path, long long *size, long long *mtime, long long *ctime,
             long long *atime, long long *mode, long long *is_dir,
             long long *is_symlink, long long *uid, long long *gid) {
    char *p = to_cstr(path);
    if (!p) return 0;
    struct stat lst;
    if (lstat(p, &lst) != 0) { free(p); return 0; }
    struct stat st = lst;
    int link = S_ISLNK(lst.st_mode) ? 1 : 0;
    if (link) {
        struct stat target;
        if (stat(p, &target) == 0) st = target;
    }
    free(p);
    if (size) *size = (long long)st.st_size;
    if (mtime) *mtime = (long long)st.st_mtime;
    if (ctime) *ctime = (long long)st.st_ctime;
    if (atime) *atime = (long long)st.st_atime;
    if (mode) *mode = (long long)lst.st_mode;
    if (is_dir) *is_dir = S_ISDIR(st.st_mode) ? 1 : 0;
    if (is_symlink) *is_symlink = link;
    if (uid) *uid = (long long)st.st_uid;
    if (gid) *gid = (long long)st.st_gid;
    return 1;
}


/* --- bounded, cancelable folder sizer (background thread + limits) ---
 * Defaults: max_depth=0 (unlimited up to a safety cap of 64), max_entries=
 * 200000, max_ms=2000. Symlinks are never followed; pseudo-filesystems and
 * well-known system dirs are skipped; ignore names come from settings. */
#define FB_SIZER_MAX_PATHS 256
#define FB_SIZER_MAX_DEPTH 64

typedef struct {
    char *path;
    int depth;
} fb_sizer_stack_item;

static pthread_mutex_t fb_sizer_mutex = PTHREAD_MUTEX_INITIALIZER;
static pthread_t fb_sizer_thread;
static int fb_sizer_thread_valid = 0;
static volatile int fb_sizer_cancel_req = 0;
static volatile int fb_sizer_running = 0;
static volatile int fb_sizer_cancelled = 0;
static int fb_sizer_count = 0;
static char fb_sizer_paths[FB_SIZER_MAX_PATHS][1024];
static long long fb_sizer_total[FB_SIZER_MAX_PATHS];
static long long fb_sizer_files[FB_SIZER_MAX_PATHS];
static long long fb_sizer_dirs[FB_SIZER_MAX_PATHS];
static int fb_sizer_state[FB_SIZER_MAX_PATHS]; /* 1 done, 2 truncated, 3 cancelled */
static char fb_sizer_ignores[4096];
static long long fb_sizer_max_depth = 0;
static long long fb_sizer_max_entries = 200000;
static long long fb_sizer_max_ms = 2000;

static int fb_sizer_cancel_get(void) { return __atomic_load_n(&fb_sizer_cancel_req, __ATOMIC_ACQUIRE); }
static void fb_sizer_cancel_set(int v) { __atomic_store_n(&fb_sizer_cancel_req, v, __ATOMIC_RELEASE); }
static int fb_sizer_running_get(void) { return __atomic_load_n(&fb_sizer_running, __ATOMIC_ACQUIRE); }
static void fb_sizer_running_set(int v) { __atomic_store_n(&fb_sizer_running, v, __ATOMIC_RELEASE); }
static int fb_sizer_cancelled_get(void) { return __atomic_load_n(&fb_sizer_cancelled, __ATOMIC_ACQUIRE); }
static void fb_sizer_cancelled_set(int v) { __atomic_store_n(&fb_sizer_cancelled, v, __ATOMIC_RELEASE); }

static int fb_sizer_ignore_name(const char *name) {
    if (strcmp(name, ".") == 0 || strcmp(name, "..") == 0) return 1;
    if (strcmp(name, "lost+found") == 0) return 1;
    if (strcmp(name, "$RECYCLE.BIN") == 0) return 1;
    if (strcmp(name, "System Volume Information") == 0) return 1;
    if (strncmp(name, ".Trash", 6) == 0) return 1;
    const char *p = fb_sizer_ignores;
    while (*p) {
        const char *nl = strchr(p, '\n');
        size_t len = nl ? (size_t)(nl - p) : strlen(p);
        if (len > 0 && strlen(name) == len && strncmp(p, name, len) == 0) return 1;
        if (!nl) break;
        p = nl + 1;
    }
    return 0;
}

static int fb_sizer_pseudo_path(const char *path) {
    static const char *prefixes[] = {
        "/proc", "/sys", "/dev", "/snap", "/run/user", "/run/systemd",
        "/var/lib/docker", "/var/lib/containers", NULL
    };
    for (int i = 0; prefixes[i]; i++) {
        size_t n = strlen(prefixes[i]);
        if (strncmp(path, prefixes[i], n) == 0 && (path[n] == '\0' || path[n] == '/')) return 1;
    }
    return 0;
}

static long long fb_sizer_now_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (long long)ts.tv_sec * 1000 + ts.tv_nsec / 1000000;
}

static void fb_sizer_scan_path(int index, long long *entries_seen, long long start_ms, int *truncated) {
    long long total = 0, files = 0, dirs = 0;
    fb_sizer_stack_item *stack = NULL;
    size_t stack_len = 0, stack_cap = 0;
    fb_sizer_total[index] = 0;
    fb_sizer_files[index] = 0;
    fb_sizer_dirs[index] = 0;
    fb_sizer_state[index] = 1;
    const char *root = fb_sizer_paths[index];

    struct stat root_st;
    if (lstat(root, &root_st) != 0) { fb_sizer_state[index] = 1; return; }
    if (S_ISLNK(root_st.st_mode)) { fb_sizer_files[index] = 1; return; }
    if (!S_ISDIR(root_st.st_mode)) {
        fb_sizer_files[index] = 1;
        fb_sizer_total[index] = root_st.st_size > 0 ? (long long)root_st.st_size : 0;
        return;
    }
    if (fb_sizer_pseudo_path(root)) { fb_sizer_state[index] = 1; return; }

    stack_cap = 64;
    stack = (fb_sizer_stack_item *)malloc(stack_cap * sizeof(fb_sizer_stack_item));
    if (!stack) { fb_sizer_state[index] = 1; return; }
    stack[0].path = strdup(root);
    stack[0].depth = 0;
    stack_len = 1;

    while (stack_len > 0 && !fb_sizer_cancel_get() && !*truncated) {
        fb_sizer_stack_item cur = stack[--stack_len];
        int cur_depth = cur.depth;
        char *dir_path = cur.path;
        DIR *d = opendir(dir_path);
        if (!d) { free(dir_path); continue; }
        struct dirent *de;
        while ((de = readdir(d)) != NULL) {
            int disposable = fb_sizer_ignore_name(de->d_name);
            if (disposable) continue;
            char child[1024];
            size_t plen = strlen(dir_path);
            if (plen + 1 + strlen(de->d_name) >= sizeof(child)) continue;
            memcpy(child, dir_path, plen);
            if (plen == 0 || dir_path[plen - 1] != '/') child[plen++] = '/';
            strcpy(child + plen, de->d_name);
            if (fb_sizer_pseudo_path(child)) { (*entries_seen)++; continue; }
            struct stat lst;
            if (lstat(child, &lst) != 0) continue;
            (*entries_seen)++;
            if (fb_sizer_cancel_get()) break;
            if ((*entries_seen & 63) == 0) {
                if ((long long)(fb_sizer_now_ms() - start_ms) >= fb_sizer_max_ms) { *truncated = 1; break; }
            }
            if (*entries_seen >= fb_sizer_max_entries) { *truncated = 1; break; }
            if (S_ISLNK(lst.st_mode)) {
                files++;
            } else if (S_ISDIR(lst.st_mode)) {
                dirs++;
                int max_d = (int)(fb_sizer_max_depth > 0 && fb_sizer_max_depth < FB_SIZER_MAX_DEPTH
                                  ? fb_sizer_max_depth : FB_SIZER_MAX_DEPTH);
                if (cur_depth + 1 < max_d) {
                    if (stack_len == stack_cap) {
                        size_t ncap = stack_cap * 2;
                        fb_sizer_stack_item *ns = (fb_sizer_stack_item *)realloc(stack, ncap * sizeof(fb_sizer_stack_item));
                        if (!ns) { *truncated = 1; break; }
                        stack = ns; stack_cap = ncap;
                    }
                    stack[stack_len].path = strdup(child);
                    stack[stack_len].depth = cur_depth + 1;
                    stack_len++;
                }
            } else {
                files++;
                if (lst.st_size > 0) total += (long long)lst.st_size;
            }
        }
        closedir(d);
        free(dir_path);
    }
    for (size_t i = 0; i < stack_len; i++) free(stack[i].path);
    free(stack);
    fb_sizer_total[index] = total;
    fb_sizer_files[index] = files;
    fb_sizer_dirs[index] = dirs;
    if (fb_sizer_cancel_get()) {
        fb_sizer_state[index] = 3;
        fb_sizer_cancelled_set(1);
    } else if (*truncated) {
        fb_sizer_state[index] = 2;
    } else {
        fb_sizer_state[index] = 1;
    }
}

static void *fb_sizer_thread_fn(void *arg) {
    (void)arg;
    long long entries_seen = 0;
    long long start_ms = fb_sizer_now_ms();
    for (int i = 0; i < fb_sizer_count; i++) {
        if (fb_sizer_cancel_get()) {
            fb_sizer_state[i] = 3;
            fb_sizer_cancelled_set(1);
            continue;
        }
        int truncated = 0;
        long long before = entries_seen;
        long long t = fb_sizer_now_ms();
        if (t - start_ms >= fb_sizer_max_ms || entries_seen >= fb_sizer_max_entries) truncated = 1;
        if (truncated) {
            fb_sizer_state[i] = 1; /* empty result, marked below as truncated */
        }
        fb_sizer_scan_path(i, &entries_seen, start_ms, &truncated);
        (void)before;
        if (truncated && fb_sizer_state[i] == 1) fb_sizer_state[i] = 2;
        if (fb_sizer_cancel_get()) { fb_sizer_cancelled_set(1); break; }
        if (fb_sizer_state[i] == 2) {
            /* mark remaining paths as truncated */
            for (int j = i + 1; j < fb_sizer_count; j++) {
                if (!fb_sizer_cancel_get()) fb_sizer_state[j] = 2;
            }
            break;
        }
    }
    if (fb_sizer_cancel_get()) {
        fb_sizer_cancelled_set(1);
        for (int i = 0; i < fb_sizer_count; i++) {
            if (fb_sizer_state[i] == 0) fb_sizer_state[i] = 3;
        }
    }
    fb_sizer_running_set(0);
    return NULL;
}

static void fb_sizer_join_existing(void) {
    if (fb_sizer_thread_valid) {
        pthread_join(fb_sizer_thread, NULL);
        fb_sizer_thread_valid = 0;
    }
}

int fb_sizer_start(sl_u8 paths_nl, sl_u8 ignore_nl, long long max_depth,
                   long long max_entries, long long max_ms) {
    fb_sizer_cancel_set(1);
    fb_sizer_join_existing();
    char *paths = to_cstr(paths_nl);
    char *ignores = to_cstr(ignore_nl);
    if (!paths) { free(ignores); return 0; }

    pthread_mutex_lock(&fb_sizer_mutex);
    fb_sizer_count = 0;
    fb_sizer_cancel_set(0);
    fb_sizer_cancelled_set(0);
    fb_sizer_max_depth = (max_depth > 0 && max_depth < FB_SIZER_MAX_DEPTH) ? max_depth : 0;
    fb_sizer_max_entries = max_entries > 0 ? max_entries : 200000;
    fb_sizer_max_ms = max_ms > 0 ? max_ms : 2000;
    if (ignores) snprintf(fb_sizer_ignores, sizeof(fb_sizer_ignores), "%s", ignores);
    else fb_sizer_ignores[0] = '\0';

    const char *p = paths;
    while (*p && fb_sizer_count < FB_SIZER_MAX_PATHS) {
        const char *nl = strchr(p, '\n');
        size_t len = nl ? (size_t)(nl - p) : strlen(p);
        if (len > 0 && len < 1024) {
            memcpy(fb_sizer_paths[fb_sizer_count], p, len);
            fb_sizer_paths[fb_sizer_count][len] = '\0';
            fb_sizer_total[fb_sizer_count] = 0;
            fb_sizer_files[fb_sizer_count] = 0;
            fb_sizer_dirs[fb_sizer_count] = 0;
            fb_sizer_state[fb_sizer_count] = 0;
            fb_sizer_count++;
        }
        if (!nl) break;
        p = nl + 1;
    }
    free(paths);
    free(ignores);
    fb_sizer_running_set(1);
    if (pthread_create(&fb_sizer_thread, NULL, fb_sizer_thread_fn, NULL) != 0) {
        fb_sizer_running_set(0);
        pthread_mutex_unlock(&fb_sizer_mutex);
        return 0;
    }
    fb_sizer_thread_valid = 1;
    pthread_mutex_unlock(&fb_sizer_mutex);
    return 1;
}

int fb_sizer_stop(void) {
    fb_sizer_cancel_set(1);
    fb_sizer_join_existing();
    fb_sizer_running_set(0);
    fb_sizer_cancelled_set(1);
    return 1;
}

int fb_sizer_poll(void) {
    /* 0 running, 1 done, 2 cancelled */
    if (fb_sizer_running_get()) return 0;
    return fb_sizer_cancelled_get() ? 2 : 1;
}

int fb_sizer_item_count(void) { return fb_sizer_count; }
int fb_sizer_item_path_len(int i) {
    if (i < 0 || i >= fb_sizer_count) return -1;
    return (int)strlen(fb_sizer_paths[i]);
}
int fb_sizer_item_path_char(int i, int pos) {
    if (i < 0 || i >= fb_sizer_count) return -1;
    size_t n = strlen(fb_sizer_paths[i]);
    if (pos < 0 || (size_t)pos >= n) return -1;
    return (unsigned char)fb_sizer_paths[i][pos];
}
long long fb_sizer_item_total(int i) { return (i >= 0 && i < fb_sizer_count) ? fb_sizer_total[i] : 0; }
long long fb_sizer_item_files(int i) { return (i >= 0 && i < fb_sizer_count) ? fb_sizer_files[i] : 0; }
long long fb_sizer_item_dirs(int i) { return (i >= 0 && i < fb_sizer_count) ? fb_sizer_dirs[i] : 0; }
int fb_sizer_item_state(int i) { return (i >= 0 && i < fb_sizer_count) ? fb_sizer_state[i] : 0; }

int fb_statfs(sl_u8 path, long long *total, long long *free_out) {
    char *p = to_cstr(path);
    if (!p) return 0;
    struct statvfs st;
    int r = statvfs(p, &st);
    free(p);
    if (r != 0) return 0;
    unsigned long long bs = st.f_frsize ? st.f_frsize : st.f_bsize;
    if (total) *total = (long long)(st.f_blocks * bs);
    if (free_out) *free_out = (long long)(st.f_bavail * bs);
    return 1;
}

int fb_stdin_ready(int timeout_ms) {
    /* Buffered bytes count as ready: frames already read() into fb_stdin_buf
     * must not wait for the fd to become readable again. */
    if (fb_stdin_avail() > 0) return 1;
    fd_set rfds;
    struct timeval tv;
    FD_ZERO(&rfds);
    FD_SET(0, &rfds);
    tv.tv_sec = timeout_ms / 1000;
    tv.tv_usec = (timeout_ms % 1000) * 1000;
    int r = select(1, &rfds, NULL, NULL, &tv);
    return r > 0 ? 1 : 0;
}

/* Raw stdin buffer owned by the shim. The Goose runtime's read_stdin buffers
 * internally, which strands pipelined frames behind a poll() on fd 0 (the
 * bytes are in userspace, the fd looks empty). The main loop therefore reads
 * frames exclusively through this buffer: fb_stdin_ready stays truthful and
 * back-to-back frames in a single write are all delivered. */
static unsigned char fb_stdin_buf[1 << 18];
static int fb_stdin_len_bytes = 0;
static int fb_stdin_off = 0; /* read cursor: consume is O(1) amortized */

int fb_stdin_avail(void) { return fb_stdin_len_bytes - fb_stdin_off; }

int fb_stdin_fill(void) {
    if (fb_stdin_len_bytes >= (int)sizeof(fb_stdin_buf)) return fb_stdin_len_bytes;
    ssize_t n = read(0, fb_stdin_buf + fb_stdin_len_bytes,
                     sizeof(fb_stdin_buf) - (size_t)fb_stdin_len_bytes);
    if (n <= 0) return -1;
    fb_stdin_len_bytes += (int)n;
    return fb_stdin_len_bytes;
}

int fb_stdin_peek_char(int i) {
    if (i < 0 || i >= fb_stdin_len_bytes - fb_stdin_off) return -1;
    return fb_stdin_buf[fb_stdin_off + i];
}

void fb_stdin_consume(int n) {
    if (n <= 0) return;
    fb_stdin_off += n;
    if (fb_stdin_off >= fb_stdin_len_bytes) {
        fb_stdin_off = 0;
        fb_stdin_len_bytes = 0;
    } else if (fb_stdin_off > 65536) {
        memmove(fb_stdin_buf, fb_stdin_buf + fb_stdin_off,
                (size_t)(fb_stdin_len_bytes - fb_stdin_off));
        fb_stdin_len_bytes -= fb_stdin_off;
        fb_stdin_off = 0;
    }
}

static int split_lines(const char *text, char ***out) {
    int count = 0;
    for (const char *p = text; *p; p++) if (*p == '\n') count++;
    char **argv = calloc((size_t)count + 2, sizeof(char *));
    if (!argv) return -1;
    int i = 0;
    const char *start = text;
    for (const char *p = text; ; p++) {
        if (*p == '\n' || *p == '\0') {
            size_t len = (size_t)(p - start);
            char *tok = malloc(len + 1);
            if (!tok) { for (int j = 0; j < i; j++) free(argv[j]); free(argv); return -1; }
            memcpy(tok, start, len);
            tok[len] = '\0';
            argv[i++] = tok;
            if (*p == '\0') break;
            start = p + 1;
        }
    }
    argv[i] = NULL;
    *out = argv;
    return i;
}

static void free_argv(char **argv, int n) {
    for (int i = 0; i < n; i++) free(argv[i]);
    free(argv);
}


static int fb_waitpid_retry(pid_t pid, int *status) {
    for (;;) {
        pid_t r = waitpid(pid, status, 0);
        if (r >= 0) return (int)r;
        if (errno == EINTR) continue;
        return -1;
    }
}

/* Spawn a detached process without leaving zombies or changing SIGCHLD
 * disposition (ignoring SIGCHLD broke later waitpid() captures). */
static int spawn_detached_argv(char **argv, const char *cwd) {
    if (!argv || !argv[0]) return 0;
    pid_t mid = fork();
    if (mid < 0) return 0;
    if (mid == 0) {
        pid_t pid = fork();
        if (pid < 0) _exit(1);
        if (pid > 0) _exit(0);
        if (cwd && cwd[0] && chdir(cwd) != 0) _exit(126);
        (void)setsid();
        int devnull = open("/dev/null", O_RDWR);
        if (devnull >= 0) { dup2(devnull, 0); dup2(devnull, 1); dup2(devnull, 2); }
        execvp(argv[0], argv);
        _exit(127);
    }
    int status = 0;
    if (fb_waitpid_retry(mid, &status) < 0) return 0;
    return (WIFEXITED(status) && WEXITSTATUS(status) == 0) ? 1 : 0;
}

/* Run `gio launch <desktop_file> <paths...>` synchronously.
 * paths arrive '\n'-separated. Returns child exit code, -1 on spawn error. */
int fb_gio_launch(sl_u8 desktop_file, sl_u8 paths_nl) {
    char *df = to_cstr(desktop_file);
    char *paths = to_cstr(paths_nl);
    if (!df || !paths) { free(df); free(paths); return -1; }
    char **rest = NULL;
    int nrest = split_lines(paths, &rest);
    if (nrest < 0) { free(df); free(paths); return -1; }
    pid_t pid = fork();
    if (pid == 0) {
        char **argv = calloc((size_t)nrest + 4, sizeof(char *));
        argv[0] = "gio"; argv[1] = "launch"; argv[2] = df;
        for (int i = 0; i < nrest; i++) argv[3 + i] = rest[i];
        argv[3 + nrest] = NULL;
        execvp("gio", argv);
        _exit(127);
    }
    free_argv(rest, nrest);
    free(df); free(paths);
    if (pid < 0) return -1;
    int status = 0;
    if (fb_waitpid_retry(pid, &status) < 0) return -1;
    return WIFEXITED(status) ? WEXITSTATUS(status) : -1;
}

/* Run `gio open <paths...>` synchronously. Returns exit code or -1. */
int fb_gio_open(sl_u8 paths_nl) {
    char *paths = to_cstr(paths_nl);
    if (!paths) return -1;
    char **rest = NULL;
    int nrest = split_lines(paths, &rest);
    if (nrest < 0) { free(paths); return -1; }
    pid_t pid = fork();
    if (pid == 0) {
        char **argv = calloc((size_t)nrest + 3, sizeof(char *));
        argv[0] = "gio"; argv[1] = "open";
        for (int i = 0; i < nrest; i++) argv[2 + i] = rest[i];
        argv[2 + nrest] = NULL;
        execvp("gio", argv);
        _exit(127);
    }
    free_argv(rest, nrest);
    free(paths);
    if (pid < 0) return -1;
    int status = 0;
    if (fb_waitpid_retry(pid, &status) < 0) return -1;
    return WIFEXITED(status) ? WEXITSTATUS(status) : -1;
}

/* Spawn an argv (newline-separated, argv[0] first) detached. Returns 1 on
 * successful spawn, 0 otherwise. */
int fb_spawn_argv(sl_u8 argv_nl) {
    char *joined = to_cstr(argv_nl);
    if (!joined) return 0;
    char **argv = NULL;
    int n = split_lines(joined, &argv);
    free(joined);
    if (n <= 0) { free_argv(argv, n > 0 ? n : 0); return 0; }
    int ok = spawn_detached_argv(argv, NULL);
    free_argv(argv, n);
    return ok;
}

/* --- directory watcher: inotify with polling fallback ------------------- */
#include <sys/inotify.h>
#include <poll.h>

#define FB_WATCH_MAX 64
#define FB_WATCH_QUEUE 128

typedef struct {
    char sub[128];
    char path[1024];
    long long dir_mtime;
    unsigned long long signature;
    int active;
    int wd;
    int queued;
} fb_watch_slot;

static fb_watch_slot fb_watches[FB_WATCH_MAX];
static char fb_watch_queue[FB_WATCH_QUEUE][128];
static int fb_watch_qhead = 0, fb_watch_qtail = 0;
static pthread_mutex_t fb_watch_mutex = PTHREAD_MUTEX_INITIALIZER;
static int fb_watch_thread_started = 0;
static int fb_inotify_fd = -1;

static unsigned long long fb_dir_signature(const char *path, long long *mtime_out) {
    struct stat st;
    if (stat(path, &st) != 0) { if (mtime_out) *mtime_out = 0; return 0; }
    if (mtime_out) *mtime_out = (long long)st.st_mtime;
    unsigned long long h = (unsigned long long)st.st_mtime * 1315423911ULL + (unsigned long long)st.st_ino;
    DIR *d = opendir(path);
    if (!d) return h;
    struct dirent *de;
    while ((de = readdir(d)) != NULL) {
        if (de->d_name[0] == '.' && (de->d_name[1] == '\0' || (de->d_name[1] == '.' && de->d_name[2] == '\0'))) continue;
        const char *p = de->d_name;
        while (*p) { h = h * 33ULL + (unsigned char)*p; p++; }
        h ^= (unsigned long long)de->d_type << 56;
    }
    closedir(d);
    return h;
}

/* Caller holds fb_watch_mutex. */
static void fb_watch_mark_locked(int i) {
    if (i < 0 || i >= FB_WATCH_MAX || !fb_watches[i].active || fb_watches[i].queued) return;
    int next = (fb_watch_qtail + 1) % FB_WATCH_QUEUE;
    if (next == fb_watch_qhead) return;
    snprintf(fb_watch_queue[fb_watch_qtail], 128, "%s", fb_watches[i].sub);
    fb_watch_qtail = next;
    fb_watches[i].queued = 1;
}

static void *fb_watch_thread(void *arg) {
    (void)arg;
    for (;;) {
        if (fb_inotify_fd >= 0) {
            struct pollfd pfd;
            pfd.fd = fb_inotify_fd;
            pfd.events = POLLIN;
            pfd.revents = 0;
            int pr = poll(&pfd, 1, 150);
            if (pr > 0 && (pfd.revents & POLLIN)) {
                char buf[16384] __attribute__((aligned(__alignof__(struct inotify_event))));
                for (;;) {
                    ssize_t n = read(fb_inotify_fd, buf, sizeof(buf));
                    if (n < 0 && errno == EINTR) continue;
                    if (n <= 0) break;
                    for (char *ptr = buf; ptr < buf + n; ) {
                        struct inotify_event *ev = (struct inotify_event *)ptr;
                        pthread_mutex_lock(&fb_watch_mutex);
                        if (ev->mask & IN_Q_OVERFLOW) {
                            for (int i = 0; i < FB_WATCH_MAX; i++) {
                                if (fb_watches[i].active) fb_watch_mark_locked(i);
                            }
                        } else {
                            for (int i = 0; i < FB_WATCH_MAX; i++) {
                                if (!fb_watches[i].active) continue;
                                if (ev->wd >= 0 && fb_watches[i].wd == ev->wd) {
                                    fb_watch_mark_locked(i);
                                    if (ev->mask & IN_IGNORED) fb_watches[i].wd = -1;
                                }
                            }
                        }
                        pthread_mutex_unlock(&fb_watch_mutex);
                        ptr += sizeof(struct inotify_event) + ev->len;
                    }
                }
            }
        } else {
            usleep(200000);
        }

        /* Polling fallback for watched paths without an inotify descriptor. */
        for (int i = 0; i < FB_WATCH_MAX; i++) {
            char path[1024];
            unsigned long long old_sig = 0;
            int active = 0;
            pthread_mutex_lock(&fb_watch_mutex);
            if (fb_watches[i].active && fb_watches[i].wd < 0) {
                active = 1;
                snprintf(path, sizeof(path), "%s", fb_watches[i].path);
                old_sig = fb_watches[i].signature;
            }
            pthread_mutex_unlock(&fb_watch_mutex);
            if (!active) continue;
            /* Filesystem I/O runs WITHOUT the mutex: a slow FUSE/NTFS mount
             * must not block fb_watch_peek_len()/watch.start/stop. */
            long long mt = 0;
            unsigned long long sig = fb_dir_signature(path, &mt);
            if (sig == old_sig) continue;
            pthread_mutex_lock(&fb_watch_mutex);
            if (fb_watches[i].active && fb_watches[i].wd < 0 &&
                strcmp(fb_watches[i].path, path) == 0 && sig != fb_watches[i].signature) {
                fb_watches[i].signature = sig;
                fb_watches[i].dir_mtime = mt;
                fb_watch_mark_locked(i);
            }
            pthread_mutex_unlock(&fb_watch_mutex);
        }
    }
    return NULL;
}

int fb_watch_add(sl_u8 sub, sl_u8 path) {
    char *sub_c = to_cstr(sub);
    char *path_c = to_cstr(path);
    if (!sub_c || !path_c) { free(sub_c); free(path_c); return 0; }
    long long mt = 0;
    unsigned long long sig = fb_dir_signature(path_c, &mt);
    pthread_mutex_lock(&fb_watch_mutex);
    if (fb_inotify_fd < 0) {
        fb_inotify_fd = inotify_init1(IN_NONBLOCK | IN_CLOEXEC);
    }
    if (!fb_watch_thread_started) {
        pthread_t th;
        if (pthread_create(&th, NULL, fb_watch_thread, NULL) == 0) {
            pthread_detach(th);
            fb_watch_thread_started = 1;
        }
    }
    int slot = -1;
    for (int i = 0; i < FB_WATCH_MAX; i++) {
        if (!fb_watches[i].active) { slot = i; break; }
    }
    if (slot >= 0) {
        snprintf(fb_watches[slot].sub, sizeof(fb_watches[slot].sub), "%s", sub_c);
        snprintf(fb_watches[slot].path, sizeof(fb_watches[slot].path), "%s", path_c);
        fb_watches[slot].signature = sig;
        fb_watches[slot].dir_mtime = mt;
        fb_watches[slot].queued = 0;
        fb_watches[slot].active = 1;
        fb_watches[slot].wd = -1;
        if (fb_inotify_fd >= 0) {
            uint32_t mask = IN_CREATE | IN_DELETE | IN_MODIFY | IN_ATTRIB |
                            IN_CLOSE_WRITE | IN_MOVED_FROM | IN_MOVED_TO |
                            IN_DELETE_SELF | IN_MOVE_SELF;
            int wd = inotify_add_watch(fb_inotify_fd, path_c, mask);
            if (wd >= 0) fb_watches[slot].wd = wd;
        }
    }
    pthread_mutex_unlock(&fb_watch_mutex);
    free(sub_c); free(path_c);
    return slot >= 0 ? 1 : 0;
}

int fb_watch_remove(sl_u8 sub) {
    char *sub_c = to_cstr(sub);
    if (!sub_c) return 0;
    pthread_mutex_lock(&fb_watch_mutex);
    int removed = 0;
    for (int i = 0; i < FB_WATCH_MAX; i++) {
        if (fb_watches[i].active && strcmp(fb_watches[i].sub, sub_c) == 0) {
            if (fb_watches[i].wd >= 0 && fb_inotify_fd >= 0) {
                (void)inotify_rm_watch(fb_inotify_fd, fb_watches[i].wd);
            }
            fb_watches[i].active = 0;
            fb_watches[i].wd = -1;
            fb_watches[i].queued = 0;
            removed = 1;
        }
    }
    pthread_mutex_unlock(&fb_watch_mutex);
    free(sub_c);
    return removed;
}

/* Peek/pop the changed-sub queue (accessor pattern like transfer paths):
 * fb_watch_peek_len() -> length of head sub id or -1 when empty;
 * fb_watch_peek_char(i) -> byte i; fb_watch_pop() drops the head. */
int fb_watch_peek_len() {
    pthread_mutex_lock(&fb_watch_mutex);
    int n = (fb_watch_qhead == fb_watch_qtail) ? -1 : (int)strlen(fb_watch_queue[fb_watch_qhead]);
    pthread_mutex_unlock(&fb_watch_mutex);
    return n;
}
int fb_watch_peek_char(int i) {
    pthread_mutex_lock(&fb_watch_mutex);
    int c = -1;
    if (fb_watch_qhead != fb_watch_qtail) {
        const char *sub = fb_watch_queue[fb_watch_qhead];
        if (i >= 0 && (size_t)i < strlen(sub)) c = (unsigned char)sub[i];
    }
    pthread_mutex_unlock(&fb_watch_mutex);
    return c;
}
void fb_watch_pop() {
    pthread_mutex_lock(&fb_watch_mutex);
    if (fb_watch_qhead != fb_watch_qtail) {
        char popped[128];
        snprintf(popped, sizeof(popped), "%s", fb_watch_queue[fb_watch_qhead]);
        fb_watch_qhead = (fb_watch_qhead + 1) % FB_WATCH_QUEUE;
        for (int i = 0; i < FB_WATCH_MAX; i++) {
            if (fb_watches[i].active && strcmp(fb_watches[i].sub, popped) == 0) {
                fb_watches[i].queued = 0;
            }
        }
    }
    pthread_mutex_unlock(&fb_watch_mutex);
}

/* Length of the watched path for a sub id, or -1 when not watched. */
static int fb_watch_path_len_cached = -1;
static char fb_watch_path_cached[1024];
int fb_watch_path_len(sl_u8 sub) {
    char *sub_c = to_cstr(sub);
    if (!sub_c) return -1;
    pthread_mutex_lock(&fb_watch_mutex);
    int found = -1;
    for (int i = 0; i < FB_WATCH_MAX; i++) {
        if (fb_watches[i].active && strcmp(fb_watches[i].sub, sub_c) == 0) {
            snprintf(fb_watch_path_cached, sizeof(fb_watch_path_cached), "%s", fb_watches[i].path);
            fb_watch_path_len_cached = (int)strlen(fb_watch_path_cached);
            found = fb_watch_path_len_cached;
            break;
        }
    }
    pthread_mutex_unlock(&fb_watch_mutex);
    free(sub_c);
    return found;
}
int fb_watch_path_char(int i) {
    if (fb_watch_path_len_cached < 0 || i < 0 || i >= fb_watch_path_len_cached) return -1;
    return (unsigned char)fb_watch_path_cached[i];
}

/* --- transfer conflict state -------------------------------------------
 * 0 none, 1 pending (worker paused), 2 overwrite, 3 skip. */
int fb_transfer_conflict() { return __atomic_load_n(&tr_conflict, __ATOMIC_ACQUIRE); }
void fb_transfer_set_conflict(int v) { __atomic_store_n(&tr_conflict, v, __ATOMIC_RELEASE); }

/* --- extra helpers for the Sucuri protocol worker ---------------------- */

#include <sys/ioctl.h>

/* Spawn with cwd ("" = inherit), detached. argv is '\n'-separated. */
int fb_spawn_argv_cwd(sl_u8 argv_nl, sl_u8 cwd) {
    char *joined = to_cstr(argv_nl);
    char *cwd_c = to_cstr(cwd);
    if (!joined) { free(cwd_c); return 0; }
    char **argv = NULL;
    int n = split_lines(joined, &argv);
    free(joined);
    if (n <= 0) { free_argv(argv, n > 0 ? n : 0); free(cwd_c); return 0; }
    int ok = spawn_detached_argv(argv, cwd_c ? cwd_c : "");
    free_argv(argv, n);
    free(cwd_c);
    return ok;
}

/* Run argv (newline-separated) capturing stdout through a pipe into a
 * process-local buffer. stderr goes to /dev/null. Returns exit status or -1. */
#define FB_CAPTURE_MAX (128u * 1024u * 1024u)
static pthread_mutex_t fb_capture_lock = PTHREAD_MUTEX_INITIALIZER;
static unsigned char *fb_capture_buf = NULL;
static size_t fb_capture_bytes = 0;

static int run_capture_mem(const char *joined, const char *cwd,
                           unsigned char **out_buf, size_t *out_len) {
    if (out_buf) *out_buf = NULL;
    if (out_len) *out_len = 0;
    char **argv = NULL;
    int n = split_lines(joined, &argv);
    if (n <= 0) { free_argv(argv, n > 0 ? n : 0); return -1; }
    int pipefd[2];
    if (pipe(pipefd) != 0) { free_argv(argv, n); return -1; }
    pid_t pid = fork();
    if (pid == 0) {
        if (cwd && cwd[0] && chdir(cwd) != 0) _exit(126);
        int devnull = open("/dev/null", O_RDWR);
        dup2(pipefd[1], 1);
        if (devnull >= 0) dup2(devnull, 2);
        close(pipefd[0]);
        close(pipefd[1]);
        execvp(argv[0], argv);
        _exit(127);
    }
    close(pipefd[1]);
    if (pid < 0) { close(pipefd[0]); free_argv(argv, n); return -1; }
    free_argv(argv, n);
    size_t cap = 0, len = 0;
    unsigned char *buf = NULL;
    int drain = 0;
    char scratch[65536];
    for (;;) {
        if (drain) {
            ssize_t r = read(pipefd[0], scratch, sizeof(scratch));
            if (r < 0 && errno == EINTR) continue;
            if (r <= 0) break;
            continue;
        }
        if (len == cap) {
            size_t ncap = cap ? cap * 2 : 65536;
            if (ncap > FB_CAPTURE_MAX) ncap = FB_CAPTURE_MAX;
            if (ncap > cap) {
                unsigned char *nb = (unsigned char *)realloc(buf, ncap);
                if (nb) { buf = nb; cap = ncap; }
                else drain = 1;
            }
            if (cap >= FB_CAPTURE_MAX && len >= cap) drain = 1;
        }
        if (drain) continue;
        ssize_t r = read(pipefd[0], buf + len, cap - len);
        if (r < 0 && errno == EINTR) continue;
        if (r <= 0) break;
        len += (size_t)r;
    }
    close(pipefd[0]);
    int status = 0;
    int waited = fb_waitpid_retry(pid, &status);
    if (out_buf) *out_buf = buf; else free(buf);
    if (out_len) *out_len = len;
    if (waited < 0) return -1;
    return WIFEXITED(status) ? WEXITSTATUS(status) : -1;
}

int fb_capture_argv(sl_u8 argv_nl, sl_u8 cwd) {
    char *joined = to_cstr(argv_nl);
    char *cwd_c = to_cstr(cwd);
    if (!joined) { free(cwd_c); return -1; }
    unsigned char *buf = NULL;
    size_t len = 0;
    pthread_mutex_lock(&fb_capture_lock);
    int rc = run_capture_mem(joined, cwd_c ? cwd_c : "", &buf, &len);
    free(fb_capture_buf);
    fb_capture_buf = buf;
    fb_capture_bytes = len;
    pthread_mutex_unlock(&fb_capture_lock);
    free(joined);
    free(cwd_c);
    return rc;
}

int fb_capture_len(void) {
    return fb_capture_bytes > (size_t)0x7fffffff ? 0x7fffffff : (int)fb_capture_bytes;
}

int fb_capture_char(int i) {
    if (i < 0 || (size_t)i >= fb_capture_bytes || !fb_capture_buf) return -1;
    return fb_capture_buf[i];
}

/* Compatibility helpers: capture to memory first, then atomically write the
 * requested output path (no shared hard-coded temp names). */
static int run_capture_impl(const char *joined, const char *out, const char *cwd) {
    unsigned char *buf = NULL;
    size_t len = 0;
    int rc = run_capture_mem(joined, cwd, &buf, &len);
    if (out && out[0]) {
        int fd = open(out, O_WRONLY | O_CREAT | O_TRUNC, 0600);
        if (fd >= 0) {
            size_t off = 0;
            while (off < len) {
                ssize_t w = write(fd, buf + off, len - off);
                if (w < 0) { if (errno == EINTR) continue; break; }
                if (w == 0) break;
                off += (size_t)w;
            }
            close(fd);
        }
    }
    free(buf);
    return rc;
}

int fb_run_capture(sl_u8 argv_nl, sl_u8 outfile) {
    char *joined = to_cstr(argv_nl);
    char *out = to_cstr(outfile);
    if (!joined || !out) { free(joined); free(out); return -1; }
    int rc = run_capture_impl(joined, out, NULL);
    free(joined);
    free(out);
    return rc;
}

/* Write text (or a text/uri-list payload when is_files) to the clipboard
 * via wl-copy (Wayland) or xclip (X11). Returns 1 on spawn. */
int fb_clipboard_write(sl_u8 text, int is_files) {
    char *data = to_cstr(text);
    if (!data) return 0;
    const char *prog = getenv("WAYLAND_DISPLAY") && getenv("WAYLAND_DISPLAY")[0] ? "wl-copy" : "xclip";
    int pipefd[2];
    if (pipe(pipefd) != 0) { free(data); return 0; }
    pid_t pid = fork();
    if (pid == 0) {
        dup2(pipefd[0], 0);
        close(pipefd[0]); close(pipefd[1]);
        if (strcmp(prog, "wl-copy") == 0) {
            if (is_files) execlp(prog, prog, "--type", "text/uri-list", (char *)NULL);
            else execlp(prog, prog, (char *)NULL);
        } else {
            execlp(prog, prog, "-selection", "clipboard", (char *)NULL);
        }
        _exit(127);
    }
    close(pipefd[0]);
    if (pid > 0) {
        ssize_t total = (ssize_t)strlen(data);
        ssize_t off = 0;
        while (off < total) {
            ssize_t w = write(pipefd[1], data + off, (size_t)(total - off));
            if (w <= 0) break;
            off += w;
        }
    }
    close(pipefd[1]);
    free(data);
    return pid > 0 ? 1 : 0;
}

/* PTY spawn with working directory + window size. */
int fb_pty_spawn2(sl_u8 shell, sl_u8 cwd, int cols, int rows, int *master_fd) {
    struct winsize ws;
    memset(&ws, 0, sizeof(ws));
    ws.ws_col = (unsigned short)(cols > 0 ? cols : 80);
    ws.ws_row = (unsigned short)(rows > 0 ? rows : 24);
    int mfd;
    pid_t pid = forkpty(&mfd, NULL, NULL, &ws);
    if (pid < 0) return -1;
    if (pid == 0) {
        char *cwd_c = to_cstr(cwd);
        if (cwd_c && cwd_c[0]) { if (chdir(cwd_c) != 0) _exit(126); }
        free(cwd_c);
        const char *sh = "/bin/sh";
        char *buf = to_cstr(shell);
        if (buf && buf[0]) sh = buf;
        execlp(sh, sh, (char *)NULL);
        _exit(127);
    }
    *master_fd = mfd;
    fcntl(mfd, F_SETFL, O_NONBLOCK);
    return (int)pid;
}

void fb_pty_set_winsize(int fd, int cols, int rows) {
    struct winsize ws;
    memset(&ws, 0, sizeof(ws));
    ws.ws_col = (unsigned short)(cols > 0 ? cols : 80);
    ws.ws_row = (unsigned short)(rows > 0 ? rows : 24);
    ioctl(fd, TIOCSWINSZ, &ws);
}

/* Run argv synchronously capturing stdout+stderr to outfile (see above). */

/* Set an environment variable in this process (hosts pass HOME/XDG_*
 * per-request in params.env; the Goose stdlib only reads the inherited
 * process environment). Returns 1 on success. */
int fb_setenv(sl_u8 name, sl_u8 value) {
    char *n = to_cstr(name);
    char *v = to_cstr(value);
    if (!n || !v) { free(n); free(v); return 0; }
    int rc = setenv(n, v, 1);
    free(n); free(v);
    return rc == 0 ? 1 : 0;
}

/* Run argv synchronously with a cwd, capturing stdout+stderr to outfile.
 * Returns the exit code, -1 on spawn error. */
int fb_run_capture_cwd(sl_u8 argv_nl, sl_u8 outfile, sl_u8 cwd) {
    char *joined = to_cstr(argv_nl);
    char *out = to_cstr(outfile);
    char *dir = to_cstr(cwd);
    if (!joined || !out || !dir) { free(joined); free(out); free(dir); return -1; }
    int rc = run_capture_impl(joined, out, dir);
    free(joined);
    free(out);
    free(dir);
    return rc;
}

/* True when the pty master is readable but has no bytes available
 * (slave side closed -> EOF), distinguishing it from "no data yet". */
int fb_pty_eof(int fd) {
    fd_set rfds;
    struct timeval tv;
    FD_ZERO(&rfds);
    FD_SET(fd, &rfds);
    tv.tv_sec = 0;
    tv.tv_usec = 0;
    if (select(fd + 1, &rfds, NULL, NULL, &tv) <= 0) return 0;
    int avail = 0;
    if (ioctl(fd, FIONREAD, &avail) != 0) return 0;
    return avail == 0 ? 1 : 0;
}
