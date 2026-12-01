#!/usr/bin/env python3
"""Check the built TypeScript SDK's npm publication contents without publishing."""
import json
import subprocess


def main():
    result = subprocess.run(['npm', 'pack', '--dry-run', '--ignore-scripts', '--json'],
                            check=True, text=True, capture_output=True, timeout=60)
    packages = json.loads(result.stdout)
    if len(packages) != 1:
        raise RuntimeError('expected exactly one SDK package')
    paths = {item['path'] for item in packages[0]['files']}
    metadata = {'LICENSE', 'NOTICE', 'README.md', 'package.json'}
    if not metadata | {'dist/index.js', 'dist/index.d.ts'} <= paths:
        raise RuntimeError('compiled SDK, documentation or license notices are missing')
    if any(not path.startswith('dist/') and path not in metadata for path in paths):
        raise RuntimeError('unexpected source, test, credential or tooling file in npm package')
    print('Verified npm dry-run contents:', ', '.join(sorted(paths)))
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
