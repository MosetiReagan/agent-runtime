# Runstead TypeScript SDK

The @runstead/client package provides an authenticated HTTP client for Runstead machine, execution, file, checkpoint, and backup APIs. It uses fetch and supports HTTPS endpoints and loopback HTTP for development. It does not connect to a Unix socket directly; use an authenticated gateway or the Python client for local socket access.

Build and run the package tests from this directory:

    npm ci --ignore-scripts
    npm test

The package requires a compatible Node.js runtime. Build output and TypeScript declarations are generated under dist. Keep API tokens in protected runtime configuration, never in source code, URLs, or public logs.
