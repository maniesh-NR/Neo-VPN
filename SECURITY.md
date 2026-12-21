# Security policy

## Reporting a vulnerability

Please open a private security advisory on the GitHub repository
(Security tab, "Report a vulnerability") or contact the maintainers
directly. Do not open public issues for security problems.

## Notes for the current release

- Credentials (upstream SOCKS5 username/password) live in your config
  file. Keep it readable only by you (`chmod 600`). OS credential storage
  (Windows Credential Manager / libsecret / Android Keystore) integration
  is planned — see docs/ROADMAP.md.
- The local SOCKS5 server binds to `127.0.0.1` by default and does not
  authenticate clients. Do not expose it to a network; listener
  authentication is planned.
- The wg-quick backend executes the standard `wg-quick`/`wg` tools from
  `PATH` with a config path from your own config file. Treat your
  neovpn config with the same care as `/etc/wireguard/*.conf`.
