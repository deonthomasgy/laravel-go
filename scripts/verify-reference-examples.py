#!/usr/bin/env python3
"""Verify that every Laravel reference example mirrors the upstream source.

Fenced examples must match byte-for-byte. Inline examples must match after
normalizing HTML entities used to prevent VitePress from interpreting template
braces as Vue expressions.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FENCED = re.compile(r"(```[^\n]*\n.*?```)", re.DOTALL)
INLINE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")


def sha256(value: str) -> str:
    return hashlib.sha256(value.encode("utf-8")).hexdigest()


def fenced_examples(source: str) -> list[str]:
    return FENCED.findall(source)


def inline_examples(source: str) -> list[str]:
    examples = []
    for index, part in enumerate(FENCED.split(source)):
        if index % 2 == 0:
            examples.extend(INLINE.findall(part))
    return examples


def normalize_inline(value: str) -> str:
    return (
        value.replace("&#123;", "{")
        .replace("&#125;", "}")
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--manifest",
        type=Path,
        default=ROOT / "docs" / "examples.manifest.json",
    )
    parser.add_argument(
        "--upstream",
        type=Path,
        default=Path(__file__).resolve().parents[2] / "laravel-rust-framework" / "docs",
    )
    parser.add_argument(
        "--target",
        type=Path,
        default=ROOT / "docs",
    )
    args = parser.parse_args()

    manifest = json.loads(args.manifest.read_text())
    errors: list[str] = []
    fenced_total = 0
    inline_total = 0
    escaped_inline_total = 0
    pages_checked = 0

    for page in manifest["pages"]:
        slug = page["slug"]
        source_path = args.upstream / f"{slug}.md"
        target_path = args.target / f"{slug}.md"

        if not source_path.exists():
            errors.append(f"{slug}: missing upstream source {source_path}")
            continue
        if not target_path.exists():
            errors.append(f"{slug}: missing documentation page {target_path}")
            continue

        source = source_path.read_text()
        target = target_path.read_text()
        source_fenced = fenced_examples(source)
        target_fenced = fenced_examples(target)
        source_inline = inline_examples(source)
        target_inline = inline_examples(target)

        fenced_total += len(source_fenced)
        inline_total += len(source_inline)
        escaped_inline_total += sum(
            1 for value in target_inline if value != normalize_inline(value)
        )

        if len(source_fenced) != len(page["examples"]):
            errors.append(
                f"{slug}: manifest has {len(page['examples'])} fenced examples, "
                f"source has {len(source_fenced)}"
            )
        if len(source_inline) != len(page.get("inlineExamples", [])):
            errors.append(
                f"{slug}: manifest has {len(page.get('inlineExamples', []))} inline examples, "
                f"source has {len(source_inline)}"
            )

        for index, (source_block, metadata) in enumerate(
            zip(source_fenced, page["examples"]), start=1
        ):
            digest = sha256(source_block)
            if digest != metadata["sha256"]:
                errors.append(f"{slug} fenced example {index}: upstream checksum mismatch")

        for index, (source_value, metadata) in enumerate(
            zip(source_inline, page.get("inlineExamples", [])), start=1
        ):
            digest = sha256(source_value)
            if digest != metadata["sha256"]:
                errors.append(f"{slug} inline example {index}: upstream checksum mismatch")

        if source_fenced != target_fenced:
            errors.append(f"{slug}: fenced examples differ from upstream")
        if source_inline != [normalize_inline(value) for value in target_inline]:
            errors.append(f"{slug}: inline examples differ from upstream")

        pages_checked += 1

    expected_total = sum(
        len(page["examples"]) + len(page.get("inlineExamples", []))
        for page in manifest["pages"]
    )
    if expected_total != manifest.get("totalExamples"):
        errors.append(
            f"manifest totalExamples is {manifest.get('totalExamples')}, "
            f"but page entries total {expected_total}"
        )

    print(f"Pages checked:             {pages_checked}")
    print(f"Fenced examples verified:  {fenced_total}")
    print(f"Inline examples verified:  {inline_total}")
    print(f"Vue-safe inline examples:  {escaped_inline_total}")
    print(f"Manifest examples:         {manifest.get('totalExamples')}")

    if errors:
        print("\nVerification failed:", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        return 1

    print("\nAll examples mirror the upstream Laravel reference documentation.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
