#!/usr/bin/env python3
"""Download binary helpers required by Upload Assistant.

The upstream project vendors a handful of Windows-only utilities (BDInfo and
MediaInfo) that are distributed as binaries.  The sandbox we use to develop
uplink-go cannot transport binary blobs in patches, so we re-create the files
by fetching them straight from the canonical Upload Assistant repository when
needed.

Run this script once after cloning the repository or whenever the helper
binaries need to be refreshed.  The script is intentionally tiny and only pulls
from the upstream GitHub raw URLs so we keep the same artefacts that Upload
Assistant expects.
"""

from __future__ import annotations

import hashlib
import sys
from pathlib import Path
from urllib.request import urlopen
from urllib.error import URLError, HTTPError

BASE_URL = "https://raw.githubusercontent.com/Audionut/Upload-Assistant/master/"
FILES = {
    "bin/BDInfo/BDInfo.exe": "5f73816c29df86ba7b9fc2587ad654dd",
    "bin/BDInfo/DiscUtils.Common.dll": "bce7362d7dd70ec90fb26e48adafa956",
    "bin/BDInfo/DiscUtils.dll": "c35fbdb069596e7ea51f65647058c4e4",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.Shell.dll": "f6a0bdf17dbfdc16cec93537731571d4",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.ShellExtensions.dll": "7f616473bc928975d2d8e9897e41d1e3",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.dll": "3efd49b9b913c9fd0c334ac3f2f2f6ef",
    "bin/BDInfo/System.Resources.Extensions.dll": "57d4e55453d5ebc49adc5a9a5acc56ca",
    "bin/BDInfo/ZedGraph.dll": "dfe8a8fb91d159b3e9880336d0a17f0c",
    "bin/MI/windows/MediaInfo.exe": "d2a9b14f7484b38bd7603c5741256eae",
}


def _download(url: str) -> bytes:
    with urlopen(url) as response:  # nosec - trusted upstream repository
        return response.read()


def _write_file(target: Path, payload: bytes) -> None:
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes(payload)


def _md5(data: bytes) -> str:
    return hashlib.md5(data).hexdigest()


def main() -> int:
    repo_root = Path(__file__).resolve().parents[1]
    failures: list[str] = []

    for relative_path, expected_md5 in FILES.items():
        target = repo_root / relative_path
        url = f"{BASE_URL}{relative_path}"

        try:
            payload = _download(url)
        except (URLError, HTTPError) as exc:  # pragma: no cover - network failure
            failures.append(f"{relative_path}: download failed ({exc})")
            continue

        checksum = _md5(payload)
        if checksum != expected_md5:
            failures.append(
                f"{relative_path}: checksum mismatch (expected {expected_md5}, got {checksum})"
            )
            continue

        _write_file(target, payload)
        print(f"Fetched {relative_path}")

    if failures:
        print("\nThe following files could not be updated:")
        for item in failures:
            print(f"  - {item}")
        return 1

    return 0


if __name__ == "__main__":
    sys.exit(main())
