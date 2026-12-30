# -*- coding: utf-8 -*-
"""Verify the v3 portable zip before publishing.

v3 rules: one executable (teldrive.exe) plus the usage note. PostgreSQL, the
GUI executable, launcher scripts, configuration files and any runtime data are
forbidden: the SQLite database lives in %LOCALAPPDATA%\\Teldrive and is created
on first run, never shipped.

    python tools/verify_bundle.py dist/teldrive-2-win64.zip
"""
import sys
import zipfile

REQUIRED = ["teldrive.exe", "使用说明.txt"]
FORBIDDEN_SUFFIXES = (".bat", ".cmd", ".ps1", ".db", ".db-wal", ".db-shm", ".toml", ".log")
FORBIDDEN_PARTS = ("/pgsql/", "/pgdata/", "/data/", "/node_modules/")
FORBIDDEN_NAMES = {"teldrive-gui.exe", "postgres.exe", "initdb.exe", "pg_ctl.exe"}


def main(path: str) -> int:
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        bad_crc = z.testzip()
        roots = {name.split("/")[0] for name in names if "/" in name}
        root = next(iter(roots)) if len(roots) == 1 else ""

        def read(member: str) -> bytes:
            full = f"{root}/{member}"
            return z.read(full) if full in names else b""

        exe_size = len(read("teldrive.exe"))

    problems = []
    if bad_crc:
        problems.append(f"corrupt entry: {bad_crc}")
    if len(roots) != 1:
        problems.append(f"expected a single top-level folder, found {sorted(roots)}")
    for suffix in REQUIRED:
        if f"{root}/{suffix}" not in names:
            problems.append(f"missing required file: {suffix}")
    for name in names:
        lowered = name.lower()
        base = lowered.rsplit("/", 1)[-1]
        if base in FORBIDDEN_NAMES:
            problems.append(f"forbidden file in bundle: {name}")
        if any(lowered.endswith(suffix) for suffix in FORBIDDEN_SUFFIXES):
            problems.append(f"forbidden entry (config, data, log or script): {name}")
        if any(part in "/" + lowered for part in FORBIDDEN_PARTS):
            problems.append(f"forbidden directory in bundle: {name}")
    if exe_size < 20_000_000:
        problems.append(f"teldrive.exe looks too small ({exe_size} bytes)")

    print(f"entries       : {len(names)}")
    print(f"top-level     : {root}")
    print(f"teldrive.exe  : {exe_size / 1048576:.1f} MB")
    if problems:
        print("\nBUNDLE VERIFICATION FAILED:")
        for row in problems:
            print("  -", row)
        return 1
    print("\nbundle OK: single v3 executable, no PostgreSQL/GUI/config/runtime data")
    return 0


if __name__ == "__main__":
    if len(sys.argv) != 2:
        print(__doc__)
        sys.exit(2)
    sys.exit(main(sys.argv[1]))
