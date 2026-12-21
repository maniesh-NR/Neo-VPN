/* b64.h — minimal base64 decoder (RFC 4648). MIT. */
#ifndef NEOVPN_B64_H
#define NEOVPN_B64_H
#include <stdlib.h>
#include <string.h>

static int b64_val(char c) {
    if (c >= 'A' && c <= 'Z') return c - 'A';
    if (c >= 'a' && c <= 'z') return c - 'a' + 26;
    if (c >= '0' && c <= '9') return c - '0' + 52;
    if (c == '+') return 62;
    if (c == '/') return 63;
    return -1;
}

static unsigned char* b64_decode(const char* in, size_t len, size_t* outlen) {
    while (len > 0 && (in[len - 1] == '\n' || in[len - 1] == '\r')) len--;
    size_t cap = len / 4 * 3 + 4;
    unsigned char* out = malloc(cap);
    size_t o = 0;
    int acc = 0, bits = 0;
    for (size_t i = 0; i < len; i++) {
        if (in[i] == '=') break;
        int v = b64_val(in[i]);
        if (v < 0) continue;
        acc = (acc << 6) | v;
        bits += 6;
        if (bits >= 8) {
            bits -= 8;
            out[o++] = (unsigned char)((acc >> bits) & 0xff);
        }
    }
    *outlen = o;
    return out;
}
#endif
