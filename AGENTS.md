This is a contract, not a suggestion.

This file holds what agents need to know of qr alone. The rules every
lixenwraith repository shares are in [AGENTS-COMMON.md](AGENTS-COMMON.md), and
they bind every repository in the task: read them before this file. Line 1 of each
copy is its version; `head -n1 ../*/AGENTS-COMMON.md` lists the copies in the
task's checkouts, and where another lixenwraith repository's copy is higher than
this one's, read that copy first. Where this file and AGENTS-COMMON.md disagree,
this file holds for qr.

# qr

QR code symbols (ISO/IEC 18004) for short text such as a link: byte mode at
error correction level M, versions 1 to 10, so up to 213 bytes, drawn as SVG on
an optional pale backdrop. A Go package with no dependencies, and `web/qr.js`,
the same for a page.
