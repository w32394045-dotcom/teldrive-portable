"""Remove imports that became unused after the pgx -> SQLite migration.

Only touches blank-line import blocks; safe to re-run.
"""
import os
import re

PATTERNS = {
    '"github.com/jackc/pgx/v5/pgxpool"': r"\bpgxpool\.",
    '"github.com/jackc/pgx/v5"': r"\bpgx\.",
    '"github.com/jackc/pgx/v5/pgconn"': r"\bpgconn\.",
    '"github.com/jackc/pgx/v5/pgtype"': r"\bpgtype\.",
}


def strip_strings(text: str) -> str:
    # Rough: drop double-quoted strings so import paths do not count as usage.
    return re.sub(r'"(?:\\.|[^"\\])*"', '""', text)


def main() -> None:
    changed = []
    for base in ("internal", "cmd"):
        for dp, _dn, fn in os.walk(base):
            if "sqlcgen" in dp or os.sep + "gen" in dp:
                continue
            for f in fn:
                if not f.endswith(".go"):
                    continue
                p = os.path.join(dp, f)
                t = open(p, encoding="utf-8").read()
                o = t
                body = strip_strings(t)
                for imp, use in PATTERNS.items():
                    if imp in t and not re.search(use, body):
                        t = re.sub(r"(?m)^\s*(?:\w+\s+)?%s\s*$\n" % re.escape(imp), "", t)
                if t != o:
                    open(p, "w", encoding="utf-8", newline="\n").write(t)
                    changed.append(p)
    print("cleaned", len(changed))
    for c in changed:
        print(" ", c)


if __name__ == "__main__":
    main()
