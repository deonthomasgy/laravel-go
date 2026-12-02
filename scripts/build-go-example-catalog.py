#!/usr/bin/env python3
"""Build the Laravel Go example catalog from the Laravel reference examples.

This maintenance script uses the Pi CLI to translate Rust reference examples
into idiomatic Go for Laravel Go. The generated catalog is committed so normal
documentation builds never require an AI model or network access.
"""

from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
UPSTREAM = Path(__file__).resolve().parents[2] / "laravel-rust-framework" / "docs"
MANIFEST = ROOT / "docs" / "examples.manifest.json"

FENCED = re.compile(r"(```[^\n]*\n.*?```)", re.DOTALL)
INLINE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")

RUST_INLINE_MARKERS = (
    "::", "#[", "fn ", "let ", "impl ", "pub ", "async ", ".await", "Option<",
    "Result<", "Vec<", "&mut ", "&self", " -> ", "mut ", "::None", "::Some",
    "::Ok", "::Err", "laravel::", "inertia::", "process::", "broadcast::",
    "task::", "db::", "client::", "Cache.toml", "Cargo.toml", "rustup",
    ".run(", ".rs", "_",
)

API_CONVENTIONS = r"""
Laravel Go conventions (Go 1.27):
- github.com/deonthomasgy/laravel-go/framework/httpx provides Request (embeds *net/http.Request, Params map[string]string), Param, Query, Header, Context, and Response helpers JSON, Text, HTML, JSONError, Redirect, WithHeader.
- github.com/deonthomasgy/laravel-go/framework/routing provides Handler func(*httpx.Request) *httpx.Response, Middleware func(Handler) Handler, and Router methods Get, Post, Put, Patch, Delete, Any, Use, Route.Use, Route.SetName.
- github.com/deonthomasgy/laravel-go/framework/middleware provides RequestID() and Recover(logger).
- github.com/deonthomasgy/laravel-go/framework/config provides Load(root) and Config.
- github.com/deonthomasgy/laravel-go/framework/foundation provides New(configure) and Application.
- github.com/deonthomasgy/laravel-go/framework/testing provides Request, AssertStatus, and AssertJSON.
- Planned subsystem packages live under github.com/deonthomasgy/laravel-go/framework/<topic>.
- Middleware has the shape: func Example(next routing.Handler) routing.Handler { return func(request *httpx.Request) *httpx.Response { ... } }.
- Use context.Context for long-running operations and return errors explicitly.
- Do not invent a Next type. Do not add package declarations unless the Rust example had a module declaration.
- Prefer focused snippets over repeated import blocks, but include imports when they are required for the snippet to make sense.
"""

# Rust-specific examples that are not fenced as Rust still need a Go
# translation. Keep these overrides deterministic so catalog regeneration
# cannot reintroduce Cargo, rustup, or Rust framework paths.
PAGE_OVERRIDES = {
    "context": {
        9: "`url.To()` can only be used inside the application: while it handles a request or runs a command, in `Application.Scope`, or in a task spawned with `task.Spawn`",
    },
    "session": {
        5: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "logging": {
        15: "ERROR request{id=… method=GET path=/reports}: laravelgo/errors: open src/http/handlers/reports.go: no such file or directory type=\"fs.PathError\" location=src/http/handlers/reports.go:42:31\nERROR request{id=… method=GET path=/reports}: laravelgo/errors: panic: the disk is full type=\"laravelgo/errors::panic\" location=src/http/handlers/reports.go:42:9",
        16: "{\"time\": \"2026-11-25T15:02:58.476885Z\", \"level\": \"error\", \"message\": \"the report couldn't be read\", \"target\": \"laravelgo/errors\", \"error\": {\"type\": \"fs.PathError\", \"location\": \"src/http/handlers/reports.go:42:31\", \"causes\": [\"open src/http/handlers/reports.go: no such file or directory\"]}, \"request\": {\"id\": \"4bf92f…\", \"method\": \"GET\", \"path\": \"/reports\", \"route\": \"/reports\"}}",
        17: "LOG_LEVEL=info,laravelgo/cache=debug,database/sql=debug",
        18: "LOG_LEVEL=info,laravelgo/request=debug",
    },
    "tracing": {
        1: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "cache": {
        33: "LOG_LEVEL=info,laravelgo/cache=debug",
    },
    "filesystem": {
        5: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "packages": {
        23: "// Go packages include .go files automatically.\n// Keep views and built assets alongside the package as release artifacts.",
        24: "npx vite build\ngo list ./...",
    },
    "queues": {
        6: "require github.com/deonthomasgy/laravel-go v0.1.0",
        8: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "database": {
        2: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "redis": {
        1: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "search": {
        3: "require github.com/deonthomasgy/laravel-go v0.1.0",
    },
    "mail": {
        4: "require github.com/deonthomasgy/laravel-go v0.1.0",
        17: "<!-- resources/views/mail/order-shipped.html -->\n{% extends \"laravelgo/mail.message\" %}\n{% import \"laravelgo/mail.components\" as mail %}\n\n{% block content %}\n    <h1>Your order shipped</h1>\n    <p>\n        Thanks for shopping with us! We've packed up order #{{ order.id }} and handed it\n        to the carrier.\n    </p>\n    <p>\n        Use the tracking link below for the latest updates. It may take a few hours for\n        the first scan to appear.\n    </p>\n\n    {% call mail.panel() %}\n        <strong>Estimated delivery</strong><br>\n        {{ order.eta }}\n    {% endcall %}\n\n    {{ mail.button(\"Track your order\", url) }}\n{% endblock %}",
        19: "<!-- resources/views/mail/base.html -->\n{% extends \"laravelgo/mail.message\" %}\n{% import \"laravelgo/mail.components\" as mail %}\n\n{% block footer %}\n    {% call mail.footer() %}\n        Acme Inc. · <a href=\"{{ url('/settings/email') }}\">Email preferences</a>\n    {% endcall %}\n{% endblock %}\n\n{% block head %}\n    <style>.content h1 { font-size: 20px; }</style>\n{% endblock %}",
        20: "<!-- resources/views/mail/order-shipped.html -->\n{% extends \"mail.base\" %}\n{% import \"laravelgo/mail.components\" as mail %}\n\n{% block content %}\n    <h1>Your order shipped</h1>\n\n    {{ mail.button(\"Track your order\", url) }}\n{% endblock %}",
    },
    "sms": {
        1: "LOG_LEVEL=info,laravelgo/sms=debug",
    },
    "testing": {
        5: "go test ./...\n\ngo test ./... -run Invitations",
        43: "touch src/app.go && go test ./...",
    },
}

# The reviewed second-pass corrections live in a separate data file so the
# catalog can be regenerated without losing syntax fixes or deterministic
# translations for non-Rust fences.
OVERRIDES_PATH = ROOT / "scripts" / "go-example-overrides.json"
if OVERRIDES_PATH.exists():
    reviewed_overrides = json.loads(OVERRIDES_PATH.read_text())
    for slug, blocks in reviewed_overrides.items():
        PAGE_OVERRIDES.setdefault(slug, {}).update(
            {int(index): code for index, code in blocks.items()}
        )

INLINE_OVERRIDES_PATH = ROOT / "scripts" / "go-inline-overrides.json"
INLINE_OVERRIDES = (
    json.loads(INLINE_OVERRIDES_PATH.read_text())
    if INLINE_OVERRIDES_PATH.exists()
    else {}
)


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


def is_rust_inline(value: str) -> bool:
    return any(marker in value for marker in RUST_INLINE_MARKERS)


def language(block: str) -> str:
    value = block[3:].split("\n", 1)[0].strip().split()
    return value[0] if value else "text"


def extract_json(output: str) -> dict:
    output = output.strip()
    if output.startswith("```"):
        output = re.sub(r"^```(?:json)?\s*", "", output)
        output = re.sub(r"\s*```$", "", output)

    start = output.find("{")
    if start < 0:
        raise ValueError("model output did not contain a JSON object")

    depth = 0
    in_string = False
    escaped = False
    for index in range(start, len(output)):
        character = output[index]
        if in_string:
            if escaped:
                escaped = False
            elif character == "\\":
                escaped = True
            elif character == '"':
                in_string = False
            continue
        if character == '"':
            in_string = True
        elif character == "{":
            depth += 1
        elif character == "}":
            depth -= 1
            if depth == 0:
                return json.loads(output[start : index + 1])
    raise ValueError("model output contained an incomplete JSON object")


def strip_code_fences(value: str) -> str:
    value = value.strip()
    if value.startswith("```"):
        value = re.sub(r"^```[^\n]*\n", "", value)
        value = re.sub(r"\n```\s*$", "", value)
    return value.strip()


def severe_rust_markers(value: str) -> list[str]:
    markers = []
    patterns = {
        "Rust function": r"\bfn\s+\w+",
        "Rust let": r"\blet\s+(?:mut\s+)?\w+",
        "Rust path": r"\b(?:laravel|std|tokio|serde|inertia|process|broadcast|task|db|client|cache|queue|session|workflow)::\w+",
        "Rust attribute": r"^\s*#\[",
        "Rust await": r"\.await\b",
        "Rust Result": r"\bResult\s*<",
        "Rust Option": r"\bOption\s*<",
        "Rust visibility": r"\bpub\b",
        "Rust use": r"^\s*use\s+",
        "Rust implementation": r"\bimpl\b",
        "Rust trait": r"\btrait\b",
        "Rust enum": r"\benum\b",
        "Rust match": r"^\s*match\b",
        "Rust mutable": r"\bmut\b",
        "Rust macro": r"\b(?:println|print|format|vec|some|ok|err|panic|assert|assert_eq|assert_ne|write|writeln|todo|unimplemented|unreachable)!",
        "Rust collection": r"\b(?:Vec|String|Box|Arc|Rc|Cow)\s*<",
    }
    for name, pattern in patterns.items():
        if re.search(pattern, value, re.MULTILINE):
            markers.append(name)
    return markers


def normalize_import_paths(code: str) -> str:
    """Use complete module paths for application-local Go imports."""

    def normalize_block(match: re.Match[str]) -> str:
        return match.group(0).replace(
            '"app/', '"github.com/deonthomasgy/laravel-go/app/'
        ).replace(
            '"laravel-go/app/', '"github.com/deonthomasgy/laravel-go/app/'
        )

    code = re.sub(r"(?ms)^import\s*\(.*?^\)", normalize_block, code)
    code = re.sub(
        r'(?m)^(import\s+(?:_\s+)?)"(?:laravel-go/)?app/',
        r'\1"github.com/deonthomasgy/laravel-go/app/',
        code,
    )
    return code


def normalize_inline_target(target: str) -> str:
    """Remove Rust placeholder syntax from a translated inline expression."""

    target = target.replace("func Test...", "func TestFeature(t *testing.T)")
    target = target.replace("[]string{..}", "[]string{\"value\"}")
    target = target.replace("[]any{..}", "[]any{\"value\"}")
    return target.replace("...", "value").replace("..", "value")


def apply_page_overrides(slug: str, translated_blocks: list[str]) -> list[str]:
    """Apply deterministic translations for Rust examples without a rust fence."""

    result = list(translated_blocks)
    for index, code in PAGE_OVERRIDES.get(slug, {}).items():
        if index < 1 or index > len(result):
            raise ValueError(f"override for block {index} is out of range")
        result[index - 1] = code
    return [normalize_import_paths(code) for code in result]


def validate_catalog_page(page: dict, source_blocks: list[str], source_inline: list[str]) -> None:
    """Validate one cached or newly generated catalog page."""

    if len(page.get("blocks", [])) != len(source_blocks):
        raise ValueError(
            f"expected {len(source_blocks)} blocks, received {len(page.get('blocks', []))}"
        )

    for index, (source_block, metadata) in enumerate(
        zip(source_blocks, page["blocks"]), start=1
    ):
        if not isinstance(metadata.get("code"), str):
            raise ValueError(f"block {index} is not a string")
        if sha256(source_block) != metadata.get("sourceSha256"):
            raise ValueError(f"block {index} has an invalid source checksum")
        if sha256(metadata["code"]) != metadata.get("goSha256"):
            raise ValueError(f"block {index} has an invalid Go checksum")
        override = PAGE_OVERRIDES.get(page.get("slug", ""), {}).get(index)
        if override is not None and metadata["code"] != override:
            raise ValueError(f"block {index} does not match its deterministic override")
        if metadata.get("sourceLanguage") == "rust":
            if metadata.get("targetLanguage") != "go":
                raise ValueError(f"block {index} was not converted to Go")
            if metadata["code"].strip() == strip_code_fences(source_block).strip():
                raise ValueError(f"block {index} was not translated")
            found = severe_rust_markers(metadata["code"])
            if found:
                raise ValueError(f"block {index} contains {', '.join(found)}")

    source_position = 0
    for index, metadata in enumerate(page.get("inline", []), start=1):
        source_value = metadata.get("source")
        override = INLINE_OVERRIDES.get(page.get("slug", ""), {}).get(source_value)
        expected = override if override is not None else normalize_inline_target(metadata.get("target", ""))
        if metadata.get("target") != expected:
            raise ValueError(f"inline example {index} does not match its deterministic normalization")
        try:
            source_position = source_inline.index(source_value, source_position) + 1
        except ValueError as error:
            raise ValueError(f"inline example {index} does not match the source") from error
        if metadata["source"] == metadata["target"] and severe_rust_markers(metadata["source"]):
            raise ValueError(f"inline example {index} was not translated")


def translate_page(page: dict, model: str, attempts: int) -> tuple[str, dict]:
    slug = page["slug"]
    cache_directory = Path("/tmp/laravel-go-catalog-cache")
    cache_directory.mkdir(parents=True, exist_ok=True)
    cache_path = cache_directory / f"{slug}.json"
    source = (UPSTREAM / f"{slug}.md").read_text()
    blocks = fenced_examples(source)
    inline = inline_examples(source)

    if cache_path.exists():
        cached = json.loads(cache_path.read_text())
        validate_catalog_page(cached, blocks, inline)
        print(f"cached: {slug}")
        return slug, cached

    rust_inline_indexes = [index for index, value in enumerate(inline) if is_rust_inline(value)]
    rust_inline = [inline[index] for index in rust_inline_indexes]

    prompt = f"""
Translate the Laravel Rust documentation examples into idiomatic Go 1.27 for the Laravel Go project.

Requirements:
1. Preserve the exact number and order of code blocks.
2. Translate every Rust block to Go. Also translate Rust-specific shell, TOML, and configuration examples. Keep unrelated non-Rust blocks byte-for-byte unchanged.
3. Preserve the intent, behavior, names, and important details of every example.
4. Use the Laravel Go package conventions below. Never use Rust syntax or Rust-only APIs.
5. Translate the listed Rust-specific inline expressions to concise Go equivalents. Keep the same inline count and order.
6. If an upstream subsystem is not implemented yet, use its planned framework/<topic> package and a clear Go API. Do not leave Rust code.
7. Return only one JSON object with exactly these keys: "blocks" (array of strings) and "inline" (array of strings). Do not include markdown fences around individual examples.

{API_CONVENTIONS}

Input JSON:
{{"blocks": {json.dumps(blocks)}, "inline": {json.dumps(rust_inline)}}}
""".strip()

    last_error = ""
    for attempt in range(1, attempts + 1):
        started = time.monotonic()
        try:
            process = subprocess.run(
                [
                    "pi", "-p", "--no-session", "--no-tools", "--model", model,
                ],
                input=prompt,
                text=True,
                capture_output=True,
                timeout=600,
                check=False,
            )
            if process.returncode != 0:
                raise RuntimeError(process.stderr[-1000:] or f"pi exited {process.returncode}")
            result = extract_json(process.stdout)
            translated_blocks = result.get("blocks")
            if isinstance(translated_blocks, list):
                translated_blocks = [
                    strip_code_fences(value) if isinstance(value, str) else value
                    for value in translated_blocks
                ]
            translated_inline = result.get("inline")
            if not isinstance(translated_blocks, list) or len(translated_blocks) != len(blocks):
                raise ValueError(
                    f"expected {len(blocks)} blocks, received {len(translated_blocks) if isinstance(translated_blocks, list) else 'invalid output'}"
                )
            translated_blocks = apply_page_overrides(slug, translated_blocks)
            if not isinstance(translated_inline, list) or len(translated_inline) != len(rust_inline):
                raise ValueError(
                    f"expected {len(rust_inline)} inline examples, received {len(translated_inline) if isinstance(translated_inline, list) else 'invalid output'}"
                )
            translated_inline = [normalize_inline_target(value) for value in translated_inline]
            for source, code in INLINE_OVERRIDES.get(slug, {}).items():
                try:
                    index = rust_inline.index(source)
                except ValueError as error:
                    raise ValueError(f"inline override source not found: {source}") from error
                translated_inline[index] = code

            issues = []
            for index, (source_block, translated) in enumerate(zip(blocks, translated_blocks), start=1):
                if not isinstance(translated, str):
                    issues.append(f"block {index} is not a string")
                    continue
                if language(source_block) == "rust":
                    found = severe_rust_markers(translated)
                    if found:
                        issues.append(f"block {index} contains {', '.join(found)}")
            for index, (source_value, translated) in enumerate(zip(rust_inline, translated_inline), start=1):
                if not isinstance(translated, str):
                    issues.append(f"inline {index} is not a string")
                    continue
                if source_value == translated and severe_rust_markers(source_value):
                    issues.append(f"inline {index} was not translated")

            if issues:
                raise ValueError("; ".join(issues[:12]))

            catalog = {
                "slug": slug,
                "source": f"laravel/rust-framework/docs/{slug}.md",
                "blocks": [
                    {
                        "index": index,
                        "sourceLanguage": language(block),
                        "targetLanguage": "go" if language(block) == "rust" else language(block),
                        "sourceSha256": sha256(block),
                        "goSha256": sha256(translated),
                        "code": translated,
                    }
                    for index, (block, translated) in enumerate(zip(blocks, translated_blocks), start=1)
                ],
                "inline": [
                    {
                        "index": index,
                        "source": source_value,
                        "target": translated,
                        "sourceSha256": sha256(source_value),
                        "targetSha256": sha256(translated),
                    }
                    for index, (source_value, translated) in enumerate(zip(rust_inline, translated_inline), start=1)
                ],
            }
            validate_catalog_page(catalog, blocks, inline)
            elapsed = time.monotonic() - started
            cache_path.write_text(json.dumps(catalog, indent=2) + "\n")
            print(f"translated: {slug} ({len(blocks)} blocks, {len(rust_inline)} inline, {elapsed:.1f}s)")
            return slug, catalog
        except Exception as error:  # noqa: BLE001 - retry malformed model output
            last_error = str(error)
            print(f"retry {attempt}/{attempts}: {slug}: {last_error}", file=sys.stderr)
            if attempt < attempts:
                time.sleep(attempt * 2)

    raise RuntimeError(f"{slug}: translation failed after {attempts} attempts: {last_error}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", default="google/gemini-3-flash-preview")
    parser.add_argument("--workers", type=int, default=4)
    parser.add_argument("--attempts", type=int, default=3)
    parser.add_argument(
        "--output",
        type=Path,
        default=ROOT / "docs" / "examples.go.json",
    )
    args = parser.parse_args()

    manifest = json.loads(MANIFEST.read_text())
    pages = manifest["pages"]
    results = {}

    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as executor:
        futures = {
            executor.submit(translate_page, page, args.model, args.attempts): page["slug"]
            for page in pages
        }
        for future in concurrent.futures.as_completed(futures):
            slug, catalog = future.result()
            results[slug] = catalog

    catalog = {
        "version": 1,
        "source": "laravel/rust-framework@0.x/docs",
        "target": "github.com/deonthomasgy/laravel-go",
        "model": args.model,
        "totalPages": len(results),
        "totalBlocks": sum(len(page["blocks"]) for page in results.values()),
        "totalInline": sum(len(page["inline"]) for page in results.values()),
        "pages": [results[page["slug"]] for page in pages],
    }
    args.output.write_text(json.dumps(catalog, indent=2) + "\n")
    print(
        f"Wrote {catalog['totalBlocks']} Go blocks and {catalog['totalInline']} translated inline examples "
        f"across {catalog['totalPages']} pages to {args.output}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
