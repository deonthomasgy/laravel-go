#!/usr/bin/env python3
"""Apply the Laravel Go example catalog to the documentation pages."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FENCED = re.compile(r"(```[^\n]*\n.*?```)", re.DOTALL)
INLINE = re.compile(r"(?<!`)`([^`\n]+)`(?!`)")

PAGE_PROSE_REPLACEMENTS = {
    "redis": {
        "`get`": "`Get`",
        "`lrange`": "`LRange`",
        "`incr`": "`Incr`",
        "`exists`": "`Exists`",
        "`hgetall`": "`HGetAll`",
        "`command`": "`Command`",
        "`arg`": "`Arg`",
        "`key`": "`Key`",
        "`publish`": "`Publish`",
        "`eval`": "`Eval`",
    },
}


PROSE_REPLACEMENTS = [
    ("cargo nextest run", "go test ./..."),
    ("cargo test", "go test ./..."),
    ("Laravel for Rust", "Laravel for Go"),
    ("Laravel Rust", "Laravel Go"),
    ("/rust/docs", "/docs"),
    ("laravel-rust", "laravel-go"),
    ("Cargo.lock", "go.sum"),
    ("Cargo.toml", "go.mod"),
    ("src/config/mod.rs", "src/config/config.go"),
    ("src/models/mod.rs", "src/models/models.go"),
    ("src/lib.rs", "src/app.go"),
    ("src/main.rs", "src/main.go"),
    ("src/app.rs", "src/app.go"),
    ("src/testing.rs", "src/testing.go"),
    ("src/routes/web.rs", "src/routes/web.go"),
    ("src/routes/api.rs", "src/routes/api.go"),
    ("src/routes/channels.rs", "src/routes/channels.go"),
    (r"((?:src|tests|database|resources)/[A-Za-z0-9_./-]+)/mod\.rs\b", r"\1/package.go"),
    (r"((?:src|tests|database|resources)/[A-Za-z0-9_./-]+)\.rs\b", r"\1.go"),
    (r"\b(web|api|channels|welcome|package|inspire|notifications|features|send_welcome_email|search_engines)\.rs\b", r"\1.go"),
    (r"build\.rs", "Go build configuration"),
    (r"\bRust\b", "Go"),
    (r"\brust-lang\b", "go-lang"),
    (r"\brust\b", "go"),
    (r"\bAxum\b", "Go's standard net/http package"),
    (r"\bTokio\b", "the Go runtime"),
    (r"\bCargo\b", "Go"),
    (r"\bcargo\b", "go"),
    (r"\bcrates\b", "packages"),
    (r"\bcrate\b", "package"),
    (r"\bderives\b", "implements"),
    (r"\bderived\b", "implemented"),
    (r"\bderive\b", "implementation"),
    (r"\basync\b", "asynchronous"),
    (r"\.await\b", "waits for"),
    (r"`impl` block", "method set"),
    (r"\bannotated with\b", "registered with"),
    (r"\bmarked with\b", "defined with"),
    (r"\bclap\b", "flag"),
    (r"\bMiniJinja\b", "Go template engine"),
    (r"\bJiff\b", "Go time package"),
    (r"\breqwest\b", "net/http"),
    (r"\bSQLx\b", "database/sql"),
    (r"\bthiserror\b", "standard errors package"),
    (r"\bSerde\b", "encoding/json"),
    (r"docs\.rs/axum", "pkg.go.dev/net/http"),
    (r"tokio\.rs", "go.dev"),
    (r"rustup\.rs", "go.dev/dl"),
    (r"docs\.rs/tracing", "pkg.go.dev/log/slog"),
    (r"docs\.rs/reqwest", "pkg.go.dev/net/http"),
    (r"docs\.rs/jiff", "pkg.go.dev/time"),
    (r"docs\.rs/minijinja", "pkg.go.dev/text/template"),
    (r"docs\.rs/regex", "pkg.go.dev/regex"),
    (r"docs\.rs/clap", "pkg.go.dev/flag"),
    (r"docs\.rs/thiserror", "pkg.go.dev/errors"),
    (r"docs\.rs/serde", "pkg.go.dev/encoding/json"),
    (r"docs\.rs/sqlx", "pkg.go.dev/database/sql"),
    (r"docs\.rs/redis", "github.com/redis/go-redis"),
    (r"docs\.rs/sha2", "pkg.go.dev/crypto/sha256"),
    (r"docs\.rs/hex", "pkg.go.dev/encoding/hex"),
    (r"docs\.rs/markdown", "github.com/yuin/goldmark"),
    (r"docs\.rs/log/slog", "pkg.go.dev/log/slog"),
    (r"docs\.rs/net/http", "pkg.go.dev/net/http"),
    (r"docs\.rs/standard errors package", "pkg.go.dev/errors"),
    (r"https://tokio\.rs", "https://go.dev"),
    (r"https://rustup\.rs", "https://go.dev/dl"),
    (r"cargo nextest run", "go test ./..."),
    (r"cargo test", "go test ./..."),
    (r"Go 1\.99", "Go 1.27"),
    (r"--rust\b", "--go"),
    (r"\[rustup\]\(https://rustup\.rs\)", "[the official Go installer](https://go.dev/dl)"),
    (r"\[rustup\.rs\]", "[go.dev/dl](https://go.dev/dl)"),
    ("[rustup]", "[the official Go installer]"),
    (r"\bRust tips\b", "Go tips"),
    (r"\bRust drafts\b", "Go drafts"),
    (r"Search\(\"rust\"\)", "Search(\"go\")"),
    (r"\?q=rust\b", "?q=go"),
    (r"tags\[\]=rust\b", "tags[]=go"),
    (r"rust-lang", "go-lang"),
    (r"tokio-rs", "golang"),
    (r"docs\.rs/flag", "pkg.go.dev/flag"),
    (r"docs\.rs/tokio", "pkg.go.dev/context"),
    (r"env!\(\"CARGO_CRATE_NAME\"\)", "\"app\""),
    (r"env!\(\"CARGO_MANIFEST_DIR\"\)", "\".\""),
    (r"migrations!", "go:embed"),
    (r"\bmod\.rs\b", "package.go"),
    (r"\b(database|cors|services)\.rs\b", r"\1.go"),
    (r"\bnamespace::\b", "namespace/"),
    (r"\bbilling::invoice\b", "billing/invoice"),
    (r"\bposts::show\b", "posts.show"),
    (r"\bjobs::", "jobs/"),
    (r"\bapp::", "app/"),
    (r"Post::comments", "Post.Comments"),
    (r"Photograph\.rs", "Photograph.go"),
    (r'"\.rs"', '".go"'),
    (r"`\.rs`", "`.go`"),
    (r"every `\.rs` file", "every `.go` file"),
    (r"without `\.rs`", "without `.go`"),
    (r"`Option`", "`*T`"),
    (r"`code: String`", "`code: string`"),
    (r"String helpers", "string helpers"),
    (r"`HashMap<String, String>`", "`map[string]string`"),
    (r"`Json<HashMap<K, V>>`", "`map[string]any`"),
    (r"`Encrypted<String>`", "`crypt.Encrypted[string]`"),
    (r"`Encrypted<HashMap<K, V>>`", "`crypt.Encrypted[map[string]any]`"),
    (r"`Sometimes<String>`", "`*string`"),
    (r"`PathBuf`", "`string`"),
    (r"`Display`", "`fmt.Stringer`"),
    (r"`Serialize`", "`json.Marshaler`"),
    (r"`&User`", "`*User`"),
    (r"`&Team`", "`*Team`"),
    (r"`&Invoice`", "`*Invoice`"),
    (r"`impl`", "method set"),
    (r"\bimpl\b", "implementation"),
    (r"`with\(pattern, result\)`", "`With(pattern, result)`"),
    (r"`&Invocation`", "`*Invocation`"),
    (r"`String`", "`string`"),
    (r"`Vec`", "`[]T`"),
    (r"`HashMap<K, V>`", "`map[K]V`"),
    (r"`HashMap`", "`map`"),
    (r"`Result`", "`(value, error)`"),
    (r"`None`", "`nil`"),
    (r"`Some\([^`]*\)`", "a non-nil value"),
    (r"`&str`", "`string`"),
    (r"`isize`", "`int`"),
    (r"`Arc<Stripe>`", "`*Stripe`"),
    (r"`Self`", "the receiver type"),
    (r"`values!`", "`Values`"),
    (r"`create!`", "`Create`"),
    (r"`keys\(\)`", "`Keys()`"),
    (r"\bOption field\b", "optional field"),
    (r"\bOption column\b", "pointer column"),
    (r"\bNone entries\b", "nil entries"),
    (r"`trait`", "interface"),
    (r"trait contract", "interface contract"),
    (r"trait-based", "interface-based"),
    (r"\bderiving\b", "implementing"),
    (r"\bderives\b", "implements"),
    (r"\bderived\b", "implemented"),
    (r"\battribute-based\b", "registration-based"),
    (r"`struct tags` attribute", "struct tags"),
    (r"\bpub\b", "exported"),
    (r"with `\?`", "by returning the error"),
    (r"propagating it with `\?`", "returning it"),
    (r"returns `None`", "returns nil"),
    (r"returns `Some\([^`]*\)`", "returns a value"),
]


def sha256(value: str) -> str:
    return hashlib.sha256(value.encode("utf-8")).hexdigest()


def adapt_prose(text: str) -> str:
    for old, new in PROSE_REPLACEMENTS:
        is_regex = "\\" in old or old.startswith("(")
        text = re.sub(old, new, text) if is_regex else text.replace(old, new)
    return text


def escape_vue_interpolation(value: str) -> str:
    return value.replace("{{", "&#123;&#123;").replace("}}", "&#125;&#125;")


def status_note(slug: str, status: str) -> str:
    if status == "available":
        return (
            "> **Laravel Go status:** The core behavior described here is available in the current release. "
            "All examples use Go APIs for the Laravel Go project."
        )
    return (
        "> **Laravel Go status:** This subsystem is planned. The examples show the intended Go APIs for "
        "Laravel Go and mirror the behavior of the Laravel reference implementation."
    )


def replace_inline(value: str, translations: dict[str, str]) -> str:
    return translations.get(value, value)


def adapt_prose_with_inline(text: str, translations: dict[str, str]) -> str:
    """Adapt prose while protecting inline examples from prose replacements."""

    protected: list[str] = []

    def protect(match: re.Match[str]) -> str:
        source = match.group(1)
        if source not in translations:
            return match.group(0)
        protected.append(f"`{replace_inline(source, translations)}`")
        return f"__INLINE_EXAMPLE_{len(protected) - 1}__"

    adapted = INLINE.sub(protect, text)
    adapted = adapt_prose(adapted)
    for index, value in enumerate(protected):
        adapted = adapted.replace(f"__INLINE_EXAMPLE_{index}__", value)
    return adapted


def strip_code_fences(value: str) -> str:
    value = value.strip()
    if value.startswith("```"):
        value = re.sub(r"^```[^\n]*\n", "", value)
        value = re.sub(r"\n```\s*$", "", value)
    return "\n".join(line.rstrip() for line in value.strip().splitlines())


def validate_catalog(manifest: dict, catalog: dict) -> None:
    """Validate the generated Go catalog before it is applied to the docs."""

    manifest_pages = {page["slug"] for page in manifest["pages"]}
    catalog_pages = {page["slug"] for page in catalog["pages"]}
    if manifest_pages != catalog_pages:
        missing = sorted(manifest_pages - catalog_pages)
        extra = sorted(catalog_pages - manifest_pages)
        raise SystemExit(
            f"catalog page mismatch: missing={missing or 'none'} extra={extra or 'none'}"
        )

    for page in catalog["pages"]:
        slug = page["slug"]
        for block in page["blocks"]:
            if sha256(block["code"]) != block["goSha256"]:
                raise SystemExit(f"{slug}: invalid Go checksum for block {block['index']}")
            if block["sourceLanguage"] == "rust" and block["targetLanguage"] != "go":
                raise SystemExit(
                    f"{slug}: Rust block {block['index']} was not converted to Go"
                )

        for inline in page["inline"]:
            if sha256(inline["source"]) != inline["sourceSha256"]:
                raise SystemExit(f"{slug}: invalid inline source checksum")
            if sha256(inline["target"]) != inline["targetSha256"]:
                raise SystemExit(f"{slug}: invalid inline target checksum")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=ROOT / "docs" / "examples.manifest.json")
    parser.add_argument("--catalog", type=Path, default=ROOT / "docs" / "examples.go.json")
    parser.add_argument(
        "--upstream",
        type=Path,
        default=Path(__file__).resolve().parents[2] / "laravel-rust-framework" / "docs",
    )
    parser.add_argument("--target", type=Path, default=ROOT / "docs")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()

    manifest = json.loads(args.manifest.read_text())
    catalog = json.loads(args.catalog.read_text())
    validate_catalog(manifest, catalog)
    catalog_pages = {page["slug"]: page for page in catalog["pages"]}
    changed = 0

    for page in manifest["pages"]:
        slug = page["slug"]
        source = (args.upstream / f"{slug}.md").read_text()
        go_page = catalog_pages[slug]
        source_blocks = FENCED.findall(source)

        if len(source_blocks) != len(go_page["blocks"]):
            raise SystemExit(f"{slug}: source and Go catalog block counts differ")

        for index, (source_block, metadata) in enumerate(zip(source_blocks, go_page["blocks"]), start=1):
            if sha256(source_block) != metadata["sourceSha256"]:
                raise SystemExit(f"{slug}: source checksum mismatch for block {index}")
            if sha256(metadata["code"]) != metadata["goSha256"]:
                raise SystemExit(f"{slug}: Go catalog checksum mismatch for block {index}")
            if metadata["sourceLanguage"] == "rust" and metadata["targetLanguage"] != "go":
                raise SystemExit(f"{slug}: Rust block {index} was not converted to Go")

        translations = {entry["source"]: entry["target"] for entry in go_page["inline"]}
        for inline in go_page["inline"]:
            if sha256(inline["source"]) != inline["sourceSha256"]:
                raise SystemExit(f"{slug}: inline source checksum mismatch")
            if sha256(inline["target"]) != inline["targetSha256"]:
                raise SystemExit(f"{slug}: inline target checksum mismatch")
        parts = FENCED.split(source)
        output_parts = []

        for index, part in enumerate(parts):
            if index % 2 == 0:
                adapted = adapt_prose_with_inline(part, translations)
                output_parts.append(escape_vue_interpolation(adapted))
            else:
                block_index = (index - 1) // 2
                metadata = go_page["blocks"][block_index]
                language = metadata["targetLanguage"]
                code = strip_code_fences(metadata["code"])
                output_parts.append(f"```{language}\n{code}\n```")

        output = status_note(slug, page["status"]) + "\n\n" + "".join(output_parts).strip() + "\n"
        if slug in {"architecture", "roadmap"}:
            output = output.replace("Laravel for Go", "Laravel for Rust")
        if slug == "architecture":
            output = output.replace("Go procedural macros", "Rust procedural macros")
        for old, new in PAGE_PROSE_REPLACEMENTS.get(slug, {}).items():
            output = output.replace(old, new)
        target_path = args.target / f"{slug}.md"

        if args.check:
            current = target_path.read_text() if target_path.exists() else ""
            if current != output:
                changed += 1
                print(f"needs update: {slug}")
        else:
            target_path.write_text(output)
            changed += 1
            print(f"updated: {slug}")

    action = "would update" if args.check else "updated"
    print(f"{action} {changed} documentation pages with Go examples.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
