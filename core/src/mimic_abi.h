/*
 * mimic_abi.h — Recovered C ABI of Norton Neo's libmimic.so / libmimic.dll
 *
 * Reverse engineered from the Linux build of the Norton Neo browser
 * (neo-browser-stable, /opt/neo/neo/libmimic.so, v7.0.21-5f3fe27).
 *
 * libmimic is the Go-based "Mimic" VPN tunnel engine (Avast/Gen Digital),
 * compiled as a cgo shared library. The Neo browser dlopens it and calls
 * the exported functions below to create Mimic tunnels to Norton's VPN
 * nodes and bridge sockets through them.
 *
 * All offsets/signatures were recovered from:
 *   - GoReSym type metadata (CgoMimicFeedBack, DialerConfig structs)
 *   - Disassembly of main.* cgo export wrappers and mimic-core internals
 *   - Empirical validation against live nodes (see docs/ANALYSIS.md)
 *
 * Library: git.int.avast.com/mimic/mimic-vpn-browser/export
 * Engine:  git.int.avast.com/mimic/mimic-core  (Go "go-pqe" toolchain, TLS 1.3 + PQE)
 * Socket:  git.int.avast.com/mimic/mimic-socket
 *
 * License: MIT (this header). The library itself is (c) Gen Digital.
 */
#ifndef MIMIC_ABI_H
#define MIMIC_ABI_H

#include <stdint.h>
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

/* ------------------------------------------------------------------ */
/* Callbacks (struct CgoMimicFeedBack)                                */
/* ------------------------------------------------------------------ */
/*
 * Recovered from Go type metadata:
 *   type CgoMimicFeedBack struct {
 *       status              Status
 *       logger              Logger
 *       statistics          Statistics
 *       throttle_status     ThrottleStatus
 *       quota_status        QuotaStatus
 *       on_disconnect_reason OnDisconnectReason
 *   }
 * Order matters — these are 6 C function pointers in this exact order.
 * The context pointer given to CreateTunnel() is passed back as first arg.
 */

/* Tunnel state change: (ctx, state, tunnel_ptr, level). Observed states: 4=connecting, 5=connected. */
typedef void (*MimicStatusFn)(void* ctx, int64_t state, void* tunnel, int64_t level);

/* Log line: (ctx, char* message, ...). message is a C string, e.g. "[T-1] -- tunnel connected to [1.2.3.4:443]" */
typedef void (*MimicLoggerFn)(void* ctx, const char* message);

/* Traffic stats: (ctx, bytes_in, bytes_out, delta_in, delta_out) */
typedef void (*MimicStatisticsFn)(void* ctx, int64_t bytes_in, int64_t bytes_out,
                                   int64_t delta_in, int64_t delta_out);

/* Throttle notification: (ctx, throttled, max_bps?) */
typedef void (*MimicThrottleFn)(void* ctx, int64_t throttled, int64_t max_bps);

/* Quota notification: (ctx, used_bytes, limit_bytes?) */
typedef void (*MimicQuotaFn)(void* ctx, int64_t used_bytes, int64_t limit_bytes);

/* Disconnect reason: (ctx, reason_code, tunnel_ptr). Observed: 0x64=disconnect, 0x65=remote dial error */
typedef void (*MimicDisconnectFn)(void* ctx, int64_t reason, void* tunnel);

typedef struct CgoMimicFeedBack {
    MimicStatusFn    status;
    MimicLoggerFn    logger;
    MimicStatisticsFn statistics;
    MimicThrottleFn  throttle_status;
    MimicQuotaFn     quota_status;
    MimicDisconnectFn on_disconnect_reason;
} CgoMimicFeedBack;

/* ------------------------------------------------------------------ */
/* Tunnel settings (struct CgoTunnelSettings)                          */
/* ------------------------------------------------------------------ */
/*
 * Recovered from disassembly of main.makeDialerConfig (offsets exact):
 *   +0x00 void*  reserved (never read by makeDialerConfig)
 *   +0x08 char*  domain            -> DialerConfig.Domain (SNI / cert validation)
 *   +0x10 char*  ca_cert           -> DialerConfig.CACert  (PEM, "legacy" trust mode)
 *   +0x18 char*  client_cert       -> DialerConfig.ClientCert (PEM, mTLS)
 *   +0x20 char*  client_key        -> DialerConfig.ClientKey (PEM, mTLS)
 *   +0x28 char*  username          -> DialerCredentials.Username
 *   +0x30 char*  password          -> DialerCredentials.Password
 *   +0x38 void*  dns_settings      -> makeDNSConfig() (CgoDnsSettings*, optional)
 *   +0x40 int64_t* connect_timeout -> DialerConfig.ConnectTimeout (nullable pointer)
 * Notes:
 *   - "ECH and custom CA (CACert) are mutually exclusive" (mimic-core)
 *   - Domain mode = public PKI validation with optional ECH
 *   - StrictPQE is hard-coded true by the wrapper
 *   - Free tier (captured live from the browser): domain=NULL, username=NULL,
 *     password=NULL, dns=NULL — only the three PEM fields are set.
 */
typedef struct CgoTunnelSettings {
    void*   reserved;
    char*   domain;
    char*   ca_cert;
    char*   client_cert;
    char*   client_key;
    char*   username;
    char*   password;
    void*   dns_settings;      /* NULL = library defaults */
    int64_t* connect_timeout;   /* NULL = library default */
} CgoTunnelSettings;

/* ------------------------------------------------------------------ */
/* Exported API                                                        */
/* ------------------------------------------------------------------ */

/* Returns library version, e.g. "v7.0.21-5f3fe27", via callback. */
typedef void (*MimicVersionFn)(const char* version);
void GetSharedLibVersion(MimicVersionFn cb);

/* Global logging. Level 10 = verbose debug. */
void SetLogLevel(int level);
void SetLogFile(const char* path);

/*
 * Create a tunnel handle and register callbacks.
 * Returns a tunnel id (>0) used by all other calls, 0/-1 on failure.
 */
int64_t CreateTunnel(const CgoMimicFeedBack* feedback, void* context);

/* Destroy a tunnel handle. */
void ReleaseTunnel(int64_t tunnel_id);

/*
 * Connect the tunnel to a Mimic node.
 * host/port: node IP + port (443 = Mimic, 8989 = "frisky" ECH front, resets without ECH).
 * settings:  certs/credentials as above.
 * ech/ech_len: optional ECH config blob (from VPN Center api/v1/nodes), max 65537 bytes.
 * Returns 0 on success (connection proceeds async; watch status callback).
 *
 * V1: ConnectTunnel(host, port, tunnel_id, settings) — same, without ECH.
 */
int64_t ConnectTunnel(const char* host, int64_t port, uint64_t tunnel_id,
                      const CgoTunnelSettings* settings);
int64_t ConnectTunnelV2(const char* host, int64_t port, uint64_t tunnel_id,
                        const CgoTunnelSettings* settings,
                        const void* ech, int32_t ech_len);

/* Disconnect a tunnel. reason: opaque 16-byte struct passed by value. */
int64_t DisconnectTunnel(uint64_t tunnel_id, void* reason /* 16 bytes by value */);

/*
 * Bridge a raw TCP (or UDP) socket through the tunnel to a destination.
 *
 * fd:       a fresh socket() you created (family must match `af`)
 * domain:   2 = AF_INET, 10 = AF_INET6 (validated: anything else -> "invalid socket domain")
 * nettype:  1 = TCP, 2 = UDP
 * host:     destination host — the browser passes a RESOLVED IPv4 literal
 *           (it does its own DNS and hands the IP to the engine).
 * port:     destination port — a separate uint16 argument (NOT part of the
 *           host string; this was the single bug that blocked the data plane).
 * tunnel_id: from CreateTunnel
 *
 * The library bind()s your fd to a loopback port, connects it to its internal
 * bridge, dials host:port through the Mimic tunnel, and pipes data both ways.
 * After a successful call, just read()/write() the fd. Close with DetachSocket.
 * Returns a positive socket number on success (e.g. 115), error codes on failure.
 *
 * Signature validated live against the Neo browser (see docs/ANALYSIS.md §6):
 *   ConnectSocket(fd=23, af=2, net=1, dest="104.26.9.225", port=443, id)
 */
int64_t ConnectSocket(int64_t fd, int64_t domain, int64_t nettype,
                      const char* host, int64_t port, uint64_t tunnel_id);

/* Release a bridged socket. */
int64_t DetachSocket(int64_t fd_or_socketnum, uint64_t tunnel_id);

/*
 * Override tunnel DNS. CgoDnsSettings layout (from makeDNSConfig):
 *   char** dns_ips; int64_t dns_ip_count; char** dns_hostnames; int64_t hostname_count;
 *   int32_t mode; int32_t dnssec; int32_t vtls;  (enum values TBD)
 */
int64_t SetDNSConfig(uint64_t tunnel_id, void* dns_settings);

/*
 * Probe a list of servers, return the fastest.
 * CgoServerProbingInfo (from Go metadata):
 *   { char* address; char* protocol; int fport; int port; int result; }
 * The probing result arrives via a probing callback.
 */
int64_t GetFastestServer(void* probing_info_array, int64_t count);

#ifdef __cplusplus
}
#endif

#endif /* MIMIC_ABI_H */
