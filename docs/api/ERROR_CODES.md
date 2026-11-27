# Diagnostic error codes

CLI doctor: 0 = SUPPORTED or SUPPORTED_WITH_LIMITATIONS preflight; 1 = UNSUPPORTED
or output failure; 2 = invalid arguments. --help returns 0. Proof: 0 = actual guest
echo VERIFIED; 1 = FAILED attempt; 2 = BLOCKED preconditions/usage error. The JSON
checks give specific reasons. No HTTP/protocol error registry is implemented.

New artifacts verifier (unexecuted): intended exits 0 for verified content,
1 for invalid manifest/content/I/O, 2 for usage errors. Publisher authentication
reports VERIFIED when the detached publisher signature passes. Invalid manifest errors use stderr text.
