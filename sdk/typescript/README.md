# Runstead TypeScript client

Client source for Runstead's authenticated machine, execution, file-transfer,
checkpoint and backup API. Use the package with the matching Runstead API version.
Build with `npm ci --ignore-scripts` and `npm test` before `npm pack`.

The published package contains compiled `dist`, TypeScript declarations, LICENSE
and NOTICE. Source/reproducibility inputs and behavioral contracts are retained
in the Runstead repository. Tokens belong in private configuration, not source,
URLs or public logs. Local Unix-socket callers should use the CLI/Python client
or an authenticated gateway supported by their deployment.
