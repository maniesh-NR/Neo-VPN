# neovpn core — build
#
# Targets:
#   make harness   — minimal tunnel test driver (libc/libdl only)
#   make neovpn    — full CLI (needs libcurl dev headers)
#
# LIBMIMIC: point to the libmimic shared library extracted from a Norton
# Neo installation (scripts/extract_libmimic.sh does this for you).

CC      ?= gcc
CFLAGS  ?= -O2 -g -Wall -Wextra
LDLIBS_HARNESS = -ldl
LDLIBS_CLI    = -lcurl -ldl

all: harness neovpn

harness: src/harness.c src/mimic_abi.h
	$(CC) $(CFLAGS) -Isrc -o $@ src/harness.c $(LDLIBS_HARNESS)

neovpn: src/neovpn_cli.c src/mimic_abi.h src/b64.h
	$(CC) $(CFLAGS) -Isrc -o $@ src/neovpn_cli.c $(LDLIBS_CLI)

clean:
	rm -f harness neovpn

.PHONY: all clean
