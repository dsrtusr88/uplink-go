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
    "bin/BDInfo/BDInfo.exe": "10a3cc9ef1c9b3d964f03187f2e4c2d5",
    "bin/BDInfo/DiscUtils.Common.dll": "33eb783ab9f89c3f2fa2b631bd339f12",
    "bin/BDInfo/DiscUtils.dll": "0998ba7bdcaa06444a8e17826bad1c9c",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.Shell.dll": "dfd92f40f0d6c13d6093eab8c8f7fb04",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.ShellExtensions.dll": "afc86be1c6e7c666f3cd96e4db0a741d",
    "bin/BDInfo/Microsoft.WindowsAPICodePack.dll": "c77c2cfa1a80615d6415d88b2df0eb8d",
    "bin/BDInfo/System.Resources.Extensions.dll": "5d7143f4a938b1b5b3ca698c843eae2c",
    "bin/BDInfo/ZedGraph.dll": "2b1569fd084b81d1f908a08a1af19e1d",
    "bin/MI/windows/MediaInfo.exe": "890688746c0ee9ac498ec390f9863b94",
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
