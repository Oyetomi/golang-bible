# Claims Audit — `appendix/46-embedded-ssh-servers-subprocess-pipelines`

## Proofread pass (2026-12-26)
- **Git `pkt-line` & OpenSSH wire format:**
  - Verified pkt-line framing rules (4-hex-digit total length including prefix, max `65520` / `0xfff0`, `0000` flush, `0001` delim, `0002` response-end; sideband channels 1/2/3).
  - **Fixed runtime panic in Exercise 1 (line 1111):** `"000bref-prefix "` declared length 11 (7 payload bytes) for an 11-byte payload (`"ref-prefix "`), leaving `"fix 0000"` on the stream and panicking at runtime. Corrected to `"000fref-prefix "` (15 = 11+4) and appended `"0002"` so all three sentinels (`0001`, `0000`, `0002`) run and decode cleanly.
  - Fixed `sideband_writer.go` (`%c` rune formatting → raw `byte(band)` write) for binary safety.
  - Verified Exercise 4's sample OpenSSH `authorized_keys` base64 blob decodes to a valid 51-byte `ssh-ed25519` wire blob (4B len + 11B `"ssh-ed25519"` + 4B len + 32B pubkey).
- **Security & code quality fixes:**
  - Removed 6 unused imports from Stop 1 `ssh_server.go` (`crypto/rand`, `crypto/rsa`, `crypto/x509`, `encoding/pem`, `io`, `net`) and marked the demo `PublicKeyCallback` clearly as `DEMO ONLY`.
  - Fixed 32-bit overflow safety on `cmdLen` in `channel_dispatcher.go` (`uint32` / `uint64` bounds check).
  - Removed unused `clientArgs` parameter and added leading-`-` rejection + `"--"` separator in `BuildSecureGitCommand` to prevent git flag injection.
  - Added the `sync.Pool` of 64 KB buffers + `io.CopyBuffer` in Exercise 3 to match its prompt.
- **Formatting & references:** fixed `<SpacedRecall>` chapter numbers (`part 2, ch01` → `part 1, ch15` for `Networking & How the Web Actually Works`; `part 1, ch03` → `part 2, ch10` for `Performance Engineering`), replaced raw LaTeX (`$K$`, `$H$`, `$16 \times 4096 = 65,536$`), tightened Stop 4 `<CodeWalk>` ranges (`10-35`, `46-74`, `76-103`), and expanded `PAM`, `LDAP`, `MACs`, and `ECDH`.
- **Lab & Snippets:** ran Exercise 1, Exercise 3, and the `<Lab>` reference program under `-race` (`ALL CHECKS PASS`), plus `lint-mdx.mjs`, `test-snippets.mjs --strict --vet --file`, and `validate-content.mjs` on `go1.27.4`.
