# Contributing

Contributions to Runstead's code, tests, and documentation are welcome. For a substantial change, open an issue first so the scope can be discussed.

Keep changes focused. Update documentation when behavior or configuration changes, and include steps to reproduce bug fixes. Do not commit credentials, private keys, customer data, machine-specific logs, or generated release artifacts.

Run the relevant checks before opening a pull request:

    make test vet

For the broader verification suite and its prerequisites, see [docs/VERIFYING.md](docs/VERIFYING.md). Tests that use simulated guests do not establish Firecracker isolation or qualify a deployment host.

Runstead is licensed under Apache-2.0. Preserve applicable third-party notices and licensing information when adding or updating dependencies. See [distribution licensing](docs/DISTRIBUTION_LICENSING.md).
