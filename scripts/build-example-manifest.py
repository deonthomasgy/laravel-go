#!/usr/bin/env python3
"""Build the manifest of Laravel reference examples used by the Go docs.

The manifest is intentionally explicit: every code example copied into the
Laravel Go documentation has a page, source index, language, and checksum.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path

SLUGS = [
    "installation", "development", "configuration", "structure", "prelude", "deployment",
    "lifecycle", "container", "context", "routing", "handlers", "middleware", "requests",
    "validation", "responses", "urls", "session", "cookies", "csrf", "errors", "logging",
    "tracing", "inertia", "views", "templates", "head", "broadcasting", "cache", "tasks",
    "console", "events", "feature-flags", "filesystem", "http-client", "packages",
    "processes", "queues", "rate-limiting", "scheduling", "websockets", "workflows",
    "database", "queries", "pagination", "schema", "migrations", "seeding", "redis",
    "models", "model-relationships", "factories", "search", "authentication",
    "authorization", "verification", "encryption", "hashing", "passwords", "social-login",
    "mail", "notifications", "slack", "sms", "time", "lottery", "strings", "testing",
]

AVAILABLE = {
    "installation", "development", "configuration", "structure", "routing", "handlers",
    "middleware", "requests", "responses", "errors", "logging", "testing",
}

CODE_BLOCK = re.compile(r"(```[^\n]*\n.*?```)", re.DOTALL)
INLINE_CODE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")


def checksum(value: str) -> str:
    return hashlib.sha256(value.encode("utf-8")).hexdigest()


def language(block: str) -> str:
    first_line = block.splitlines()[0]
    language_name = first_line[3:].strip().split()[0] if first_line[3:].strip() else "text"
    return language_name


def inline_examples(source: str) -> list[str]:
    examples = []
    for index, part in enumerate(CODE_BLOCK.split(source)):
        if index % 2 == 0:
            examples.extend(INLINE_CODE.findall(part))
    return examples


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--upstream",
        type=Path,
        default=Path(__file__).resolve().parents[2] / "laravel-rust-framework" / "docs",
        help="Path to the upstream Laravel Rust documentation directory.",
    )
    parser.add_argument(
        "--output",
        type=Path,
        default=Path(__file__).resolve().parents[1] / "docs" / "examples.manifest.json",
        help="Manifest output path.",
    )
    args = parser.parse_args()

    pages = []
    total_examples = 0

    for slug in SLUGS:
        source_path = args.upstream / f"{slug}.md"
        if not source_path.exists():
            raise SystemExit(f"missing upstream documentation: {source_path}")

        source = source_path.read_text()
        blocks = CODE_BLOCK.findall(source)
        title_match = re.search(r"^#\s+(.+)$", source, re.MULTILINE)
        title = title_match.group(1).strip() if title_match else slug.replace("-", " ").title()

        examples = []
        for index, block in enumerate(blocks, start=1):
            examples.append(
                {
                    "kind": "fenced",
                    "index": index,
                    "language": language(block),
                    "sha256": checksum(block),
                    "characters": len(block),
                }
            )

        inline = []
        for index, block in enumerate(inline_examples(source), start=1):
            inline.append(
                {
                    "kind": "inline",
                    "index": index,
                    "language": "text",
                    "sha256": checksum(block),
                    "characters": len(block),
                }
            )

        total_examples += len(examples) + len(inline)
        pages.append(
            {
                "slug": slug,
                "title": title,
                "source": f"laravel/rust-framework/docs/{slug}.md",
                "status": "available" if slug in AVAILABLE else "planned",
                "examples": examples,
                "inlineExamples": inline,
            }
        )

    manifest = {
        "version": 1,
        "source": "laravel/rust-framework@0.x/docs",
        "description": "Upstream Laravel Rust reference examples tracked as the source for the Laravel Go example catalog.",
        "totalPages": len(pages),
        "totalExamples": total_examples,
        "pages": pages,
    }

    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(manifest, indent=2) + "\n")
    print(f"Wrote {total_examples} examples across {len(pages)} pages to {args.output}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
