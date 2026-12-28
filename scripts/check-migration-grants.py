#!/usr/bin/env python3
"""Require runtime grants on tables introduced after the Flyway handoff."""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path


CREATE_TABLE = re.compile(
    r"\bCREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?"
    r"(?P<table>(?:[\w\"]+\.)?[\w\"]+)",
    re.IGNORECASE,
)
GRANT = re.compile(r"\bGRANT\b(?P<body>[^;]+);", re.IGNORECASE | re.DOTALL)
DEFAULT_RO = re.compile(
    r"\bALTER\s+DEFAULT\s+PRIVILEGES\b(?P<body>[^;]+)"
    r"\bGRANT\s+SELECT\s+ON\s+TABLES\s+TO\s+(?:\"?bflow_go_ro\"?)(?=\s|;|$)",
    re.IGNORECASE | re.DOTALL,
)


def normalized_identifier(value: str) -> str:
    return value.replace('"', "").split(".")[-1].lower()


def has_table_grant(sql: str, table: str, role: str) -> bool:
    expected_table = normalized_identifier(table)
    for match in GRANT.finditer(sql):
        body = match.group("body")
        if not re.search(
            rf"\bTO\s+(?:\"?{re.escape(role)}\"?)(?=\s|;|$)", body, re.I
        ):
            continue
        on_table = re.search(r"\bON\s+TABLE\s+([^\s,;]+)", body, re.I)
        if on_table and normalized_identifier(on_table.group(1)) == expected_table:
            return True
    return False


def check(migration_dir: Path, baseline_version: int) -> list[str]:
    errors: list[str] = []
    for path in sorted(migration_dir.glob("V*__*.sql")):
        version_match = re.match(r"V(\d+)__", path.name)
        if not version_match or int(version_match.group(1)) <= baseline_version:
            continue
        sql = re.sub(r"--[^\n]*|/\*.*?\*/", " ", path.read_text(encoding="utf-8"), flags=re.S)
        table_creates = list(CREATE_TABLE.finditer(sql))
        default_grants = list(DEFAULT_RO.finditer(sql))
        for create in table_creates:
            table = create.group("table")
            if not has_table_grant(sql, table, "bflow_go_rw"):
                errors.append(f"{path.name}: {table} needs an explicit GRANT to bflow_go_rw")
            default_grant_before_create = any(
                grant.start() < create.start() for grant in default_grants
            )
            if not has_table_grant(sql, table, "bflow_go_ro") and not default_grant_before_create:
                errors.append(
                    f"{path.name}: {table} needs a GRANT to bflow_go_ro or an ALTER DEFAULT PRIVILEGES grant"
                )
    return errors


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--directory", type=Path, default=Path("db/migrations"))
    parser.add_argument("--baseline-version", type=int, default=46)
    args = parser.parse_args()
    errors = check(args.directory, args.baseline_version)
    if errors:
        print("Migration runtime grants are missing:", file=sys.stderr)
        print("\n".join(f"- {error}" for error in errors), file=sys.stderr)
        return 1
    print(f"Migration grant check passed (new migrations after V{args.baseline_version}).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
