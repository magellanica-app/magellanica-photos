#define _GNU_SOURCE
#include <arpa/inet.h>
#include <limits.h>
#include <linux/audit.h>
#include <linux/filter.h>
#include <linux/seccomp.h>
#include <pthread.h>
#include <sched.h>
#include <poll.h>
#include <signal.h>
#include <stddef.h>
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/socket.h>
#include <sys/syscall.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#include <vips/vips.h>

/* Started by a replica of the media service, whose connection is file 3: one
 * disposable child per JPEG. */
enum { SETTINGS_COUNT = 6, MAX_BODY = 16 << 20, HEADER_SIZE = 40, TASK_MS = 20000 };
struct settings {
    int viewer, grid, quality, effort, rotation, max_megapixels;
};

static int single_threaded(void) {
    DIR *dir = opendir("/proc/self/task");
    if (!dir) return 0;
    int count = 0;
    struct dirent *entry;
    while ((entry = readdir(dir)))
        if (entry->d_name[0] != '.') count++;
    closedir(dir);
    return count == 1;
}

static int read_all(int fd, void *target, size_t size) {
    char *p = target;
    while (size) {
        ssize_t n = read(fd, p, size);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        p += n;
        size -= (size_t)n;
    }
    return 0;
}

static int receive_job(int socket, struct settings *s, int *input) {
    uint32_t values[SETTINGS_COUNT];
    unsigned char command;
    struct iovec iov = {&command, 1};
    union {
        struct cmsghdr align;
        char data[CMSG_SPACE(sizeof(int))];
    } control;
    struct msghdr msg = {0};
    msg.msg_iov = &iov;
    msg.msg_iovlen = 1;
    msg.msg_control = control.data;
    msg.msg_controllen = sizeof(control.data);
    ssize_t n;
    do { n = recvmsg(socket, &msg, MSG_CMSG_CLOEXEC); } while (n < 0 && errno == EINTR);
    if (!n) return 0;
    if (n != 1 || command != 'J' || msg.msg_flags & (MSG_TRUNC | MSG_CTRUNC))
        return -1;
    struct cmsghdr *cmsg = CMSG_FIRSTHDR(&msg);
    if (!cmsg || cmsg->cmsg_level != SOL_SOCKET || cmsg->cmsg_type != SCM_RIGHTS ||
        cmsg->cmsg_len != CMSG_LEN(sizeof(*input)) || CMSG_NXTHDR(&msg, cmsg))
        return -1;
    memcpy(input, CMSG_DATA(cmsg), sizeof(*input));
    if (read_all(socket, values, sizeof(values))) return -1;
    for (size_t i = 0; i < SETTINGS_COUNT; i++) {
        values[i] = ntohl(values[i]);
        if (values[i] > 4096) return -1;
    }
    *s = (struct settings){values[0], values[1], values[2], values[3], values[4], values[5]};
    return 1;
}

static int valid_settings(struct settings s) {
    return s.viewer >= 1024 && s.viewer <= 4096 && s.grid >= 200 && s.grid <= 800 &&
        s.quality >= 1 && s.quality <= 100 && s.effort <= 6 &&
        s.rotation <= 270 && s.rotation % 90 == 0 && s.max_megapixels > 0;
}

static int encode(VipsImage *image, const struct settings *s, void **bytes, size_t *size) {
    return vips_webpsave_buffer(image, bytes, size, "Q", s->quality,
        "reduction_effort", s->effort, "strip", TRUE, "profile", "none", NULL);
}

static int perceptual_hash(void *data, size_t size, uint64_t *hash) {
    VipsImage *image = vips_image_new_from_buffer(data, size, "", NULL);
    VipsImage *grey = NULL, *small = NULL;
    unsigned char *pixels = NULL;
    int status = -1;
    if (!image || vips_image_hasalpha(image) ||
        vips_colourspace(image, &grey, VIPS_INTERPRETATION_B_W, NULL))
        goto done;
    if (vips_resize(grey, &small, 9.0 / vips_image_get_width(grey),
        "vscale", 8.0 / vips_image_get_height(grey), "kernel", VIPS_KERNEL_LINEAR, NULL))
        goto done;
    if (vips_image_get_width(small) != 9 || vips_image_get_height(small) != 8 ||
        vips_image_get_bands(small) != 1 || vips_image_get_format(small) != VIPS_FORMAT_UCHAR)
        goto done;
    size_t pixel_count;
    pixels = vips_image_write_to_memory(small, &pixel_count);
    if (!pixels || pixel_count != 9 * 8) goto done;
    *hash = 0;
    for (int y = 0; y < 8; y++)
        for (int x = 0; x < 8; x++)
            *hash = (*hash << 1) | (pixels[y * 9 + x] > pixels[y * 9 + x + 1]);
    status = 0;
done:
    g_free(pixels);
    VIPS_UNREF(small);
    VIPS_UNREF(grey);
    VIPS_UNREF(image);
    return status;
}

static int write_all(int fd, const void *data, size_t size) {
    const char *p = data;
    while (size) {
        ssize_t n = write(fd, p, size);
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        p += n;
        size -= (size_t)n;
    }
    return 0;
}

static int render(int input, const struct settings *s, int output) {
    struct stat st;
    unsigned char signature[3];
    if (!valid_settings(*s) || fstat(input, &st) || !S_ISREG(st.st_mode) ||
        pread(input, signature, sizeof(signature), 0) != sizeof(signature) ||
        memcmp(signature, "\xff\xd8\xff", sizeof(signature))) return 1;
    char path[64];
    snprintf(path, sizeof(path), "/proc/self/fd/%d", input);
    /* A rejected file ends the disposable child, releasing all its resources. */
    VipsImage *header = NULL, *viewer = NULL, *grid = NULL;
    if (vips_jpegload(path, &header, NULL)) return 1;
    int width = vips_image_get_width(header), height = vips_image_get_height(header);
    if (vips_image_get_orientation(header) >= 5) {
        int swap = width;
        width = height;
        height = swap;
    }
    if ((uint64_t)width * height > (uint64_t)s->max_megapixels * 1000000) return 1;
    g_object_unref(header);

    if (vips_thumbnail(path, &viewer, s->viewer, "height", s->viewer,
        "size", VIPS_SIZE_DOWN, NULL)) return 1;
    if (s->rotation) {
        VipsImage *materialized = vips_image_copy_memory(viewer), *turned = NULL;
        if (!materialized || vips_rot(materialized, &turned, s->rotation / 90, NULL)) return 1;
        g_object_unref(materialized);
        g_object_unref(viewer);
        viewer = turned;
    }
    int vw = vips_image_get_width(viewer), vh = vips_image_get_height(viewer);
    void *view_bytes, *grid_bytes;
    size_t view_size, grid_size;
    if (encode(viewer, s, &view_bytes, &view_size)) return 1;
    int grid_width = vw >= vh ? vw : s->grid;
    int grid_height = vw >= vh ? s->grid : vh;
    if (vips_thumbnail_buffer(view_bytes, view_size, &grid, grid_width,
        "height", grid_height, "size", VIPS_SIZE_DOWN, NULL)) return 1;
    if (encode(grid, s, &grid_bytes, &grid_size)) return 1;
    if (view_size > MAX_BODY - HEADER_SIZE || grid_size > MAX_BODY - HEADER_SIZE - view_size) return 1;
    uint64_t hash;
    if (perceptual_hash(view_bytes, view_size, &hash)) return 1;
    uint32_t frame[HEADER_SIZE / 4] = {
        htonl(width), htonl(height), htonl(vw), htonl(vh),
        htonl(vips_image_get_width(grid)), htonl(vips_image_get_height(grid)),
        htonl(hash >> 32), htonl((uint32_t)hash),
        htonl(view_size), htonl(grid_size),
    };
    return write_all(output, frame, sizeof(frame)) ||
        write_all(output, view_bytes, view_size) || write_all(output, grid_bytes, grid_size);
}

static long now_ms(void) {
    struct timespec time;
    if (clock_gettime(CLOCK_MONOTONIC, &time)) _exit(1);
    return time.tv_sec * 1000L + time.tv_nsec / 1000000;
}

/* End the child of a file, which can start no other process, and wait for it. */
static int finish(pid_t pid) {
    kill(pid, SIGKILL);
    pid_t ended;
    do { ended = waitpid(pid, NULL, 0); } while (ended < 0 && errno == EINTR);
    return ended == pid ? 0 : -1;
}

#if defined(__x86_64__)
#define ARCHITECTURE AUDIT_ARCH_X86_64
#elif defined(__aarch64__)
#define ARCHITECTURE AUDIT_ARCH_AARCH64
#else
#error "unsupported architecture"
#endif

/* The child may start threads, which libvips does, but no process. It reaches no
 * other process: signals, limits and scheduling would outlast its file. */
static int restrict_calls(void) {
    uint32_t self = (uint32_t)getpid();
#define LOAD(offset) BPF_STMT(BPF_LD | BPF_W | BPF_ABS, offset)
#define RETURN(action) BPF_STMT(BPF_RET | BPF_K, action)
#define IF_EQUAL(value, yes, no) BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, value, yes, no)
#define FAIL(nr, error) IF_EQUAL(nr, 0, 1), RETURN(SECCOMP_RET_ERRNO | (error))
#define DENY(nr) FAIL(nr, EPERM)
    struct sock_filter filter[] = {
        LOAD(offsetof(struct seccomp_data, arch)),
        IF_EQUAL(ARCHITECTURE, 1, 0),
        RETURN(SECCOMP_RET_KILL_PROCESS),
        LOAD(offsetof(struct seccomp_data, nr)),
#ifdef __x86_64__
        /* The x32 calls. */
        BPF_JUMP(BPF_JMP | BPF_JSET | BPF_K, 0x40000000, 0, 1),
        RETURN(SECCOMP_RET_KILL_PROCESS),
        DENY(SYS_fork),
        DENY(SYS_vfork),
#endif
        /* clone3 hides its flags: as if the kernel lacked it, and glibc uses clone. */
        FAIL(SYS_clone3, ENOSYS),
        DENY(SYS_socket),
        DENY(SYS_socketpair),
        DENY(SYS_connect),
        DENY(SYS_io_uring_setup),
        DENY(SYS_pidfd_getfd),
        DENY(SYS_execve),
        DENY(SYS_execveat),
        DENY(SYS_kill),
        DENY(SYS_tkill),
        DENY(SYS_rt_sigqueueinfo),
        DENY(SYS_rt_tgsigqueueinfo),
        DENY(SYS_pidfd_send_signal),
        DENY(SYS_setpriority),
        DENY(SYS_ioprio_set),
        DENY(SYS_sched_setaffinity),
        DENY(SYS_sched_setparam),
        DENY(SYS_sched_setscheduler),
        DENY(SYS_sched_setattr),
        /* Signals to its own threads, and its own limits. */
        IF_EQUAL(SYS_tgkill, 0, 4),
        LOAD(offsetof(struct seccomp_data, args[0])),
        IF_EQUAL(self, 1, 0),
        RETURN(SECCOMP_RET_ERRNO | EPERM),
        RETURN(SECCOMP_RET_ALLOW),
        IF_EQUAL(SYS_prlimit64, 0, 5),
        LOAD(offsetof(struct seccomp_data, args[0])),
        IF_EQUAL(0, 2, 0),
        IF_EQUAL(self, 1, 0),
        RETURN(SECCOMP_RET_ERRNO | EPERM),
        RETURN(SECCOMP_RET_ALLOW),
        IF_EQUAL(SYS_clone, 0, 4),
        LOAD(offsetof(struct seccomp_data, args[0])),
        BPF_JUMP(BPF_JMP | BPF_JSET | BPF_K, CLONE_THREAD, 1, 0),
        RETURN(SECCOMP_RET_ERRNO | EPERM),
        RETURN(SECCOMP_RET_ALLOW),
        RETURN(SECCOMP_RET_ALLOW),
    };
    struct sock_fprog program = {sizeof(filter) / sizeof(*filter), filter};
    return prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) ||
        prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, &program);
#undef LOAD
#undef RETURN
#undef IF_EQUAL
#undef FAIL
#undef DENY
}

static int restrict_child(int input, int output) {
    DIR *dir = opendir("/proc/self/fd");
    if (!dir) return -1;
    int directory = dirfd(dir);
    struct dirent *entry;
    while ((entry = readdir(dir))) {
        char *end;
        long fd = strtol(entry->d_name, &end, 10);
        if (!*end && fd > 2 && fd != input && fd != output && fd != directory)
            close((int)fd);
    }
    closedir(dir);
    return restrict_calls();
}

static void *nothing(void *argument) { return argument; }

/* Reports whether a call of the check was refused with the error. */
static int refused(const char *name, long result, int error) {
    if (result == -1 && errno == error) return 1;
    fprintf(stderr, "%s was not refused: %ld, %s\n", name, result, strerror(errno));
    return 0;
}

/* Tries in a restricted child what it must not do, and what it must. */
static int check(void) {
    pid_t parent = getpid(), pid = fork();
    if (pid < 0) return 1;
    if (!pid) {
        pthread_t thread;
        char *arguments[] = {"true", NULL};
        if (restrict_calls()) _exit(1);
        if (pthread_create(&thread, NULL, nothing, NULL) || pthread_join(thread, NULL)) {
            fprintf(stderr, "no thread could start\n");
            _exit(1);
        }
        pid_t other = fork();
        if (!other) _exit(0);
        int ok = refused("fork", other, EPERM);
        ok &= refused("execve", execve("/bin/true", arguments, arguments + 1), EPERM);
        ok &= refused("socket", socket(AF_UNIX, SOCK_STREAM, 0), EPERM);
        ok &= refused("kill", kill(parent, 0), EPERM);
        ok &= refused("tgkill", syscall(SYS_tgkill, parent, parent, 0), EPERM);
        ok &= refused("prlimit", syscall(SYS_prlimit64, parent, 7, NULL, NULL), EPERM);
        ok &= refused("clone3", syscall(SYS_clone3, NULL, 0), ENOSYS);
        if (syscall(SYS_tgkill, getpid(), syscall(SYS_gettid), 0) ||
            syscall(SYS_prlimit64, 0, 7, NULL, NULL)) {
            fprintf(stderr, "its own process was refused\n");
            ok = 0;
        }
        _exit(ok ? 0 : 1);
    }
    int status;
    if (waitpid(pid, &status, 0) != pid) return 1;
    return !(WIFEXITED(status) && !WEXITSTATUS(status));
}

static int serve_task(int socket, int input, const struct settings *settings) {
    int result[2];
    if (!single_threaded() || pipe2(result, O_CLOEXEC)) {
        close(input);
        return -1;
    }
    pid_t pid = fork();
    if (pid == 0) {
        close(result[0]);
        close(socket);
        if (restrict_child(input, result[1])) _exit(1);
        _exit(render(input, settings, result[1]) ? 1 : 0);
    }
    close(input);
    close(result[1]);
    if (pid < 0) {
        close(result[0]);
        return -1;
    }
    const char *status = "FAILED";
    int reaped = 0;
    int disconnected = write_all(socket, "START\n", 6);
    GByteArray *body = g_byte_array_new();
    long deadline = now_ms() + TASK_MS;
    if (!disconnected) {
        struct pollfd fds[] = {{socket, POLLIN, 0}, {result[0], POLLIN, 0}};
        for (;;) {
            long remaining = deadline - now_ms();
            if (remaining <= 0) break;
            int n = poll(fds, 2, (int)remaining);
            if (n < 0 && errno == EINTR) continue;
            if (n <= 0) break;
            if (fds[0].revents) {
                disconnected = 1;
                break;
            }
            if (!fds[1].revents) continue;
            unsigned char chunk[65536];
            ssize_t count = read(result[0], chunk, sizeof(chunk));
            if (count < 0 && errno == EINTR) continue;
            if (count < 0 || count > MAX_BODY - body->len) break;
            if (!count) {
                int child_status;
                pid_t ended;
                do {
                    ended = waitpid(pid, &child_status, WNOHANG);
                    if (ended == 0) usleep(1000);
                } while ((ended == 0 || (ended < 0 && errno == EINTR)) && now_ms() < deadline);
                reaped = ended == pid;
                if (reaped && WIFEXITED(child_status) && !WEXITSTATUS(child_status))
                    status = "OK";
                break;
            }
            g_byte_array_append(body, chunk, (guint)count);
        }
    }
    close(result[0]);
    if ((!reaped && finish(pid)) || disconnected) {
        g_byte_array_unref(body);
        return -1;
    }
    if (strcmp(status, "OK")) g_byte_array_set_size(body, 0);
    char header[64];
    int length = snprintf(header, sizeof(header), "%s %u\n", status, body->len);
    int err = write_all(socket, header, (size_t)length) || write_all(socket, body->data, body->len);
    g_byte_array_unref(body);
    return err ? -1 : 0;
}

int main(int argc, char **argv) {
    if (argc == 2 && !strcmp(argv[1], "--check")) return check();
    if (argc != 1) return 1;
    /* When memory runs out, this process and its children go before the replica.
     * Written while the process is not yet hidden, which it could not be after. */
    int score = open("/proc/self/oom_score_adj", O_WRONLY | O_CLOEXEC);
    if (score >= 0) {
        if (write(score, "1000", 4) != 4) perror("oom_score_adj");
        close(score);
    }
    if (prctl(PR_SET_DUMPABLE, 0, 0, 0, 0)) return 1;
    const char *given = getenv("TMPDIR");
    char temporary[PATH_MAX];
    snprintf(temporary, sizeof(temporary), "%s", given ? given : "/var/tmp");
    int peer = 3;
    struct timeval send_timeout = {.tv_sec = 2};
    if (clearenv() || setenv("HOME", "/nonexistent", 1) || setenv("TMPDIR", temporary, 1) ||
        chdir("/") || signal(SIGPIPE, SIG_IGN) == SIG_ERR || VIPS_INIT("warm-jpeg")) return 1;
    vips_block_untrusted_set(TRUE);
    vips_concurrency_set(1);
    vips_cache_set_max(0);
    if (fcntl(peer, F_SETFD, FD_CLOEXEC) ||
        setsockopt(peer, SOL_SOCKET, SO_SNDTIMEO, &send_timeout, sizeof(send_timeout)) ||
        write_all(peer, "READY\n", 6)) return 1;
    for (;;) {
        struct settings settings;
        int input;
        int n = receive_job(peer, &settings, &input);
        if (n <= 0) return n < 0;
        if (serve_task(peer, input, &settings)) return 1;
    }
}
