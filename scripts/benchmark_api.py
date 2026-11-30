#!/usr/bin/env python3
"""Record API latency without following authenticated redirects."""

import argparse
import json
import math
import os
import platform
import time
import urllib.parse
import urllib.request


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, file, code, message, headers, target):
        return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", required=True)
    parser.add_argument("--samples", type=int, default=100)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()
    if not 1 <= args.samples <= 10000:
        parser.error("samples must be 1..10000")
    url = urllib.parse.urlsplit(args.url)
    if (url.username is not None or url.password is not None or url.fragment or not url.hostname or
            not (url.scheme == "https" or (url.scheme == "http" and url.hostname in ("127.0.0.1", "localhost", "::1")))):
        parser.error("use HTTPS or explicit loopback HTTP without embedded credentials")
    key = os.environ.get("RUNSTEAD_API_KEY") or os.environ.get("AGENT_RUNTIME_API_KEY", "")
    if not key:
        parser.error("set RUNSTEAD_API_KEY")
    opener = urllib.request.build_opener(NoRedirect())
    samples, failures = [], []
    for index in range(args.samples):
        started = time.perf_counter()
        try:
            request = urllib.request.Request(args.url, headers={"Authorization": "Bearer " + key})
            with opener.open(request, timeout=10) as response:
                if len(response.read(65537)) > 65536:
                    raise ValueError("benchmark response exceeds 64 KiB")
            samples.append((time.perf_counter() - started) * 1000)
        except Exception as error:
            failures.append({"sample": index, "error": type(error).__name__})
    ordered = sorted(samples)

    def percentile(q):
        return ordered[min(len(ordered)-1, max(0, math.ceil(q*len(ordered))-1))] if ordered else None

    result = {"observed_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "client_platform": platform.platform(),
              "sample_count": args.samples, "successful": len(samples), "failures": failures, "milliseconds": samples,
              "p50_ms": percentile(.5), "p95_ms": percentile(.95), "p99_ms": percentile(.99),
              "scope": "API endpoint latency only; not server hardware or guest/storage qualification"}
    with open(args.output, "x") as output:
        json.dump(result, output, indent=2)
        output.write("\n")
    print(json.dumps({key: value for key, value in result.items() if key != "milliseconds"}, indent=2))
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
