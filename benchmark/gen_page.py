#!/usr/bin/env python3
"""Builds benchmark/index.html from results.ndjson and results_chirper.ndjson (mintage-host-6 runs)."""
import json
import datetime
import pathlib

HERE = pathlib.Path(__file__).parent
rows = [json.loads(l) for l in (HERE / "results.ndjson").read_text().splitlines() if l.strip()]
rows = [r for r in rows if "scenario" in r or r.get("event") == "memory"]

host = "mintage-host-6"
env = json.load(open(HERE / "host_env.json")) if (HERE / "host_env.json").exists() else {}

# Chirper API test (run_chirper.sh), shown when its results are present.
chirper_file = HERE / "results_chirper.ndjson"
chirper = [json.loads(l) for l in chirper_file.read_text().splitlines() if l.strip()] if chirper_file.exists() else []

data = {"generated": datetime.datetime.now().strftime("%Y-%m-%d %H:%M %Z").strip(),
        "host": host, "env": env, "rows": rows, "chirper": chirper}

template = (HERE / "page.template.html").read_text()
out = template.replace("__DATA__", json.dumps(data))
(HERE / "index.html").write_text(out)

# Publish on the documentation site (Netlify serves docs/.vitepress/dist,
# and docs/public is copied verbatim into it).
site = HERE.parent / "docs" / "public" / "benchmark"
site.mkdir(parents=True, exist_ok=True)
(site / "index.html").write_text(out)
print(f"wrote {HERE / 'index.html'} and {site / 'index.html'} ({len(out)} bytes)")
