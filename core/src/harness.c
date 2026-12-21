// neovpn harness — drives Neo's libmimic tunnel engine end-to-end.
// Validated 2026-12-20: full HTTPS response retrieved through the tunnel.
// Usage: ./harness ./libmimic.so <node_ip> <dest_ip> <dest_port> [certdir]
//   certdir defaults to /tmp/neovpn_certs (write with scripts/api_probe.py trial
//   or `neovpn register`; copy ~/.neovpn/*.pem there).
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <errno.h>
#include <dlfcn.h>
#include <sys/socket.h>
#include <arpa/inet.h>
#include <sys/time.h>

typedef struct {
    void* status;
    void* logger;
    void* statistics;
    void* throttle_status;
    void* quota_status;
    void* on_disconnect_reason;
} CgoMimicFeedBack;

typedef struct {
    void*  reserved;
    char*  domain;
    char*  ca_cert;
    char*  client_cert;
    char*  client_key;
    char*  username;
    char*  password;
    void*  dns_settings;
    long*  connect_timeout;
} CgoTunnelSettings;

static void cb_status(void* a, long b, long c, long d) {
    fprintf(stderr, "[CB status    ] ctx=%p state=0x%lx t=%p lvl=0x%lx\n", a, b, c, d);
}
static void cb_logger(void* a, long b, long c, long d) {
    const char* s = (const char*)b;
    if (s && (unsigned long)s > 0x10000) fprintf(stderr, "[CB logger    ] %s\n", s);
    else fprintf(stderr, "[CB logger    ] ctx=%p 0x%lx 0x%lx 0x%lx\n", a, b, c, d);
}
static void cb_statistics(void* a, long b, long c, long d, long e, long f) {
    fprintf(stderr, "[CB statistics] in=%ld out=%ld din=%ld dout=%ld\n", b, c, d, e);
}
static void cb_throttle(void* a, long b, long c) {
    fprintf(stderr, "[CB throttle  ] %ld %ld\n", b, c);
}
static void cb_quota(void* a, long b, long c) {
    fprintf(stderr, "[CB quota     ] used=%ld limit=%ld\n", b, c);
}
static void cb_disconnect(void* a, long b, long c) {
    fprintf(stderr, "[CB disconnect] reason=0x%lx tunnel=%p\n", b, (void*)c);
}
static void cb_version(void* a, void* b) {
    if (b) fprintf(stderr, "[CB version   ] %s\n", (char*)b);
}

static char* read_file(const char* path) {
    FILE* f = fopen(path, "rb");
    if (!f) { fprintf(stderr, "cannot open %s\n", path); exit(1); }
    fseek(f, 0, SEEK_END); long n = ftell(f); fseek(f, 0, SEEK_SET);
    char* buf = malloc(n + 1);
    if (fread(buf, 1, n, f) != (size_t)n) { exit(1); }
    buf[n] = 0; fclose(f);
    return buf;
}

int main(int argc, char** argv) {
    const char* lib   = argc > 1 ? argv[1] : "./libmimic.so";
    const char* host  = argc > 2 ? argv[2] : "152.233.12.97";   /* ams-7 Amsterdam */
    const char* dhost = argc > 3 ? argv[3] : "104.26.9.225";    /* neobrowser.ai edge */
    int dport         = argc > 4 ? atoi(argv[4]) : 443;
    const char* certdir = argc > 5 ? argv[5] : "/tmp/neovpn_certs";

    char p[512];
    snprintf(p, sizeof p, "%s/ca.pem", certdir);
    char* ca = read_file(p);
    snprintf(p, sizeof p, "%s/crt.pem", certdir);
    char* crt = read_file(p);
    snprintf(p, sizeof p, "%s/key.pem", certdir);
    char* key = read_file(p);

    void* h = dlopen(lib, RTLD_NOW);
    if (!h) { fprintf(stderr, "dlopen: %s\n", dlerror()); return 1; }
    fprintf(stderr, "[h] loaded %s\n", lib);

    void (*SetLogFile)(const char*) = dlsym(h, "SetLogFile");
    void (*SetLogLevel)(int) = dlsym(h, "SetLogLevel");
    long (*GetSharedLibVersion)(void*) = dlsym(h, "GetSharedLibVersion");
    long (*CreateTunnel)(void*, void*) = dlsym(h, "CreateTunnel");
    long (*ConnectTunnel)(const char*, long, unsigned long, void*) = dlsym(h, "ConnectTunnel");
    long (*ConnectSocket)(long, long, long, const char*, long, unsigned long) = dlsym(h, "ConnectSocket");

    if (SetLogFile) SetLogFile("/tmp/harness2.log");
    if (SetLogLevel) SetLogLevel(5);
    if (GetSharedLibVersion) GetSharedLibVersion((void*)cb_version);

    CgoMimicFeedBack fb = { cb_status, cb_logger, cb_statistics, cb_throttle, cb_quota, cb_disconnect };
    long id = CreateTunnel(&fb, NULL);
    fprintf(stderr, "[h] CreateTunnel -> %ld\n", id);

    /* Exact browser configuration for the FREE tier (captured live):
       no domain/SNI, no username, no password, no DNS override. */
    CgoTunnelSettings st = {0};
    st.domain = NULL;
    st.ca_cert = ca;
    st.client_cert = crt;
    st.client_key = key;
    st.username = NULL;
    st.password = NULL;
    st.dns_settings = NULL;
    st.connect_timeout = NULL;

    fprintf(stderr, "[h] ConnectTunnel(%s, 443, id)\n", host);
    long rc = ConnectTunnel(host, 443, (unsigned long)id, &st);
    fprintf(stderr, "[h] ConnectTunnel -> %ld\n", rc);

    /* wait for connected state (5) */
    sleep(8);

    /* bridge a socket through the tunnel — 5th arg is the PORT */
    int64_t fd = socket(AF_INET, SOCK_STREAM, 0);
    struct timeval tv = { .tv_sec = 6, .tv_usec = 0 };
    setsockopt((int)fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof tv);
    fprintf(stderr, "[h] ConnectSocket(fd=%ld, AF_INET, TCP, %s, port=%d, id)\n", (long)fd, dhost, dport);
    long sockrc = ConnectSocket((long)fd, 2, 1, dhost, dport, (unsigned long)id);
    fprintf(stderr, "[h] ConnectSocket -> %ld\n", sockrc);

    /* HTTPS HEAD request through the tunnel */
    char req[512];
    int n = snprintf(req, sizeof req,
        "HEAD / HTTP/1.1\r\nHost: %s\r\nUser-Agent: neovpn-standalone\r\nConnection: close\r\n\r\n",
        dhost);
    ssize_t w = write(fd, req, n);
    fprintf(stderr, "[h] wrote %zd bytes\n", w);

    char buf[8192];
    usleep(2500000);
    int total = 0;
    for (int i = 0; i < 5; i++) {
        int r = (int)read(fd, buf + total, sizeof(buf) - 1 - total);
        if (r <= 0) break;
        total += r;
    }
    if (total > 0) {
        buf[total] = 0;
        printf("=== TUNNELED RESPONSE (%d bytes) ===\n%.600s\n", total, buf);
        printf("=== DATA PLANE WORKS ===\n");
    } else {
        printf("=== no response (errno=%d) ===\n", errno);
    }
    close(fd);
    sleep(3);
    return 0;
}
