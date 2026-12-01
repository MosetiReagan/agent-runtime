#!/usr/bin/env python3
"""Check source formatting, documentation links, and the local API contract."""

import json
from pathlib import Path
import re
import os
import shutil
import subprocess
import sys
import tempfile
import zipfile
from urllib.parse import unquote, urlsplit


ROOT = Path(__file__).resolve().parents[1]


def files(pattern):
    paths = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", pattern], cwd=ROOT
    )
    return sorted({ROOT / name.decode() for name in paths.split(b"\0") if name and (ROOT / name.decode()).is_file()})


def format_go():
    formatted = subprocess.check_output(["gofmt", "-l", *files("*.go")], text=True, cwd=ROOT).strip()
    if formatted:
        print(formatted)
        return 1
    return 0


def check_contracts():
    errors = []
    version = (ROOT / "VERSION").read_text().strip()
    python_version = version.replace("-dev.", ".dev")
    sources = {
        "pkg/api/types.go": 'var Version = "' + version + '"',
        "sdk/python/pyproject.toml": 'version = "' + python_version + '"',
    }
    for source, marker in sources.items():
        if marker not in (ROOT / source).read_text():
            errors.append("Version differs from VERSION: " + source)
    for source in ("sdk/typescript/package.json", "sdk/typescript/package-lock.json"):
        if json.loads((ROOT / source).read_text())["version"] != version:
            errors.append("Version differs from VERSION: " + source)
    for path in files("*.md"):
        prose = re.sub(r"^\s*```[^\n]*\n.*?^\s*```\s*$", "", path.read_text(), flags=re.M | re.S)
        for raw in re.findall(r"\]\(([^) \n]+)\)", prose):
            target = urlsplit(raw)
            if target.scheme or target.netloc or not target.path or target.path.startswith("/"):
                continue
            if not (path.parent / unquote(target.path)).exists():
                errors.append(f"{path.relative_to(ROOT)}: broken link {raw}")
    for shell in files("*.sh"):
        subprocess.run(["bash", "-n", shell], check=True)
    for source in files("*.py"):
        compile(source.read_bytes(), str(source), "exec")
    document = json.loads((ROOT / "docs/api/openapi.json").read_text())
    if document["info"]["version"] != version:
        errors.append("OpenAPI version differs from VERSION")
    work = [document]
    ref_count = 0
    while work:
        value = work.pop()
        if isinstance(value, list):
            work.extend(value)
        elif isinstance(value, dict):
            work.extend(value.values())
            ref = value.get("$ref")
            if isinstance(ref, str) and ref.startswith("#/"):
                ref_count += 1
                target = document
                try:
                    for step in ref[2:].split("/"):
                        target = target[step.replace("~1", "/").replace("~0", "~")]
                except (KeyError, TypeError):
                    errors.append(f"Unresolved OpenAPI reference {ref}")
    expected = {
        "/v1/machines": ("get", "post"),
        "/v1/machines/{id}": ("get", "delete"),
        "/v1/machines/{id}/checkpoints/{checkpoint_id}": ("delete",),
        "/v1/machines/{id}/executions/{execution_id}/stream": ("get",),
        "/v1/nodes": ("get",),
    }
    for path, methods in expected.items():
        for method in methods:
            if method not in document["paths"].get(path, {}):
                errors.append(f"Missing OpenAPI operation {method.upper()} {path}")
    print(f"Checked {len(files('*.md'))} Markdown files and {ref_count} OpenAPI references")
    for error in errors:
        print(error)
    return int(bool(errors))


def hardware():
    binary = os.environ.get("RUNTIME_VERIFY_CLI")
    command = [binary] if binary else ["go", "run", "./cmd/cli"]
    storage = os.environ.get("RUNTIME_VERIFY_STORAGE", str(ROOT))
    return subprocess.run([*command, "doctor", "--json", "--storage-path", storage], cwd=ROOT).returncode


def python_sdk():
    if subprocess.run([sys.executable, "-m", "pip", "--version"], stdout=subprocess.DEVNULL).returncode:
        print("BLOCKED. pip is required to verify SDK installation.")
        return 77
    with tempfile.TemporaryDirectory(prefix="runtime-python-sdk-") as work:
        scratch = Path(work)
        source = scratch / "source"
        shutil.copytree(ROOT / "sdk/python", source, ignore=shutil.ignore_patterns("__pycache__", "*.egg-info", "build"))
        pip = [sys.executable, "-m", "pip", "--disable-pip-version-check"]
        subprocess.run([*pip, "wheel", "--no-deps", "--wheel-dir", scratch, source], cwd=scratch, check=True, timeout=90)
        wheel, = scratch.glob("*.whl")
        with zipfile.ZipFile(wheel) as archive:
            for filename in ("LICENSE", "NOTICE"):
                matches = [name for name in archive.namelist()
                           if ".dist-info/" in name and name.endswith("/" + filename)]
                if len(matches) != 1 or archive.read(matches[0]) != (ROOT / filename).read_bytes():
                    raise RuntimeError("Python wheel is missing the matching " + filename)
        target = scratch / "installed"
        subprocess.run([*pip, "install", "--no-deps", "--target", target, wheel], cwd=scratch, check=True, timeout=30)
        subprocess.run([sys.executable, "-c",
                        "import runstead, agent_runtime; "
                        "assert agent_runtime is runstead; "
                        "assert agent_runtime.Client is runstead.Client; "
                        "print(runstead.Client('fixture').base_url)"],
                       env=dict(os.environ, PYTHONPATH=str(target)), cwd=scratch, check=True, timeout=15)
    return 0


if __name__ == "__main__":
    raise SystemExit({"format": format_go, "contracts": check_contracts, "hardware": hardware,
                      "python-sdk": python_sdk}[sys.argv[1]]())
