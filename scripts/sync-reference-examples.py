#!/usr/bin/env python3
"""Synchronize Laravel reference examples into the Laravel Go documentation.

The script reads docs/examples.manifest.json, verifies every source example by
checksum, and rewrites the corresponding documentation pages. Fenced examples
are copied byte-for-byte; only surrounding prose is adapted for Laravel Go.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CODE_BLOCK = re.compile(r"(```[^\n]*\n.*?```)", re.DOTALL)
INLINE_CODE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")
EXAMPLE_TOKEN = re.compile(r"(```[^\n]*\n.*?```|`[^`\n]+`)", re.DOTALL)

PROSE_REPLACEMENTS = [
    ("Laravel for Rust", "Laravel for Go"),
    ("Laravel Rust", "Laravel Go"),
    ("/rust/docs", "/docs"),
    ("laravel-rust", "laravel-go"),
    ("Cargo.toml", "go.mod"),
    (r"\bRust\b", "Go"),
    (r"\brust\b", "go"),
    (r"\bAxum\b", "Go's standard net/http package"),
    (r"\bTokio\b", "the Go runtime"),
    (r"\bCargo\b", "Go tooling"),
    (r"\bcargo\b", "go"),
]


def checksum(value: str) -> str:
    return hashlib.sha256(value.encode("utf-8")).hexdigest()


def adapt_prose(text: str) -> str:
    for old, new in PROSE_REPLACEMENTS:
        text = re.sub(old, new, text) if old.startswith(r"\b") else text.replace(old, new)

    # VitePress uses double braces for Vue interpolation. Escape interpolation
    # in prose while leaving fenced examples untouched.
    text = text.replace("{{", "&#123;&#123;").replace("}}", "&#125;&#125;")
    return text


def status_note(slug: str, status: str) -> str:
    if status == "available":
        return (
            "> **Laravel Go status:** The core behavior described here is available in the current release. "
            "Reference examples are preserved exactly from the Laravel documentation as requested."
        )
    return (
        "> **Laravel Go status:** This subsystem is planned. The reference examples are preserved exactly "
        "from the Laravel documentation so the intended behavior remains clear while the Go API is developed."
    )


def load_manifest(path: Path) -> dict:
    manifest = json.loads(path.read_text())
    if manifest.get("version") != 1:
        raise SystemExit(f"unsupported manifest version: {manifest.get('version')}")
    return manifest


def source_blocks(source: str) -> list[str]:
    return CODE_BLOCK.findall(source)


def source_inline_examples(source: str) -> list[str]:
    examples = []
    for index, part in enumerate(CODE_BLOCK.split(source)):
        if index % 2 == 0:
            examples.extend(INLINE_CODE.findall(part))
    return examples


def escape_vue_interpolation(value: str) -> str:
    return value.replace("{{", "&#123;&#123;").replace("}}", "&#125;&#125;")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--manifest",
        type=Path,
        default=ROOT / "docs" / "examples.manifest.json",
        help="Path to the example manifest.",
    )
    parser.add_argument(
        "--upstream",
        type=Path,
        default=Path(__file__).resolve().parents[2] / "laravel-rust-framework" / "docs",
        help="Path to the upstream Laravel Rust documentation directory.",
    )
    parser.add_argument(
        "--target",
        type=Path,
        default=ROOT / "docs",
        help="Path to the Laravel Go documentation directory.",
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify destination examples without writing files.",
    )
    args = parser.parse_args()

    manifest = load_manifest(args.manifest)
    changed_pages = 0
    copied_examples = 0

    for page in manifest["pages"]:
        slug = page["slug"]
        source_path = args.upstream / f"{slug}.md"
        target_path = args.target / f"{slug}.md"

        if not source_path.exists():
            raise SystemExit(f"missing upstream documentation: {source_path}")

        source = source_path.read_text()
        blocks = source_blocks(source)
        expected = page["examples"]

        if len(blocks) != len(expected):
            raise SystemExit(
                f"{slug}: manifest lists {len(expected)} examples but source contains {len(blocks)}"
            )

        for block, metadata in zip(blocks, expected):
            actual = checksum(block)
            if actual != metadata["sha256"]:
                raise SystemExit(
                    f"{slug} example {metadata['index']}: checksum mismatch\n"
                    f"expected {metadata['sha256']}, got {actual}"
                )

        inline = source_inline_examples(source)
        expected_inline = page.get("inlineExamples", [])
        if len(inline) != len(expected_inline):
            raise SystemExit(
                f"{slug}: manifest lists {len(expected_inline)} inline examples "
                f"but source contains {len(inline)}"
            )

        for block, metadata in zip(inline, expected_inline):
            actual = checksum(block)
            if actual != metadata["sha256"]:
                raise SystemExit(
                    f"{slug} inline example {metadata['index']}: checksum mismatch\n"
                    f"expected {metadata['sha256']}, got {actual}"
                )

        copied_examples += len(blocks) + len(inline)
        parts = EXAMPLE_TOKEN.split(source)
        adapted_parts = []

        for index, part in enumerate(parts):
            if index % 2 == 0:
                adapted_parts.append(adapt_prose(part))
            elif part.startswith("```"):
                adapted_parts.append(part)
            else:
                adapted_parts.append(escape_vue_interpolation(part))

        output = status_note(slug, page["status"]) + "\n\n" + "".join(adapted_parts).strip() + "\n"

        if args.check:
            current = target_path.read_text() if target_path.exists() else ""
            if current != output:
                changed_pages += 1
                print(f"needs update: {slug}")
        else:
            target_path.parent.mkdir(parents=True, exist_ok=True)
            if not target_path.exists() or target_path.read_text() != output:
                target_path.write_text(output)
                changed_pages += 1
                print(f"updated: {slug}")

    action = "would update" if args.check else "updated"
    print(
        f"Verified {copied_examples} examples from {len(manifest['pages'])} pages; "
        f"{action} {changed_pages} documentation pages."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
