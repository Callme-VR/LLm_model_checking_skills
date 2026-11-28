"""Repeatable daily job-search automation using Firecrawl Search & Scrape APIs.

Discovers entry-level (0-2 years / fresher / intern) Software, AI, and Backend
Engineer openings in India and Remote posted within the last 24-72 hours,
verifies active links, deduplicates against job_tracker.json, scores skill
matches, and writes a daily markdown summary.

Usage:
    set FIRECRAWL_API_KEY=fc-your-key
    python daily_job_search.py
"""

from __future__ import annotations

import datetime as dt
import json
import os
import re
import sys
import urllib.error
import urllib.request
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parent
TRACKER_PATH = BASE_DIR / "job_tracker.json"
DAILY_REPORT_PATH = BASE_DIR / f"daily_summary_{dt.date.today().isoformat()}.md"

FIRECRAWL_SEARCH_URL = "https://api.firecrawl.dev/v1/search"
FIRECRAWL_SCRAPE_URL = "https://api.firecrawl.dev/v1/scrape"

TARGET_QUERIES = [
    (
        '("AI Engineer" OR "Generative AI Engineer" OR "LLM Engineer") '
        '("0-2" OR "0-1" OR "fresher" OR "junior" OR "entry level") '
        '(India OR Remote) '
        '(site:apply.workable.com OR site:jobs.lever.co OR '
        'site:job-boards.greenhouse.io OR site:wellfound.com/jobs)'
    ),
    (
        '("Backend Engineer" OR "Python Developer" OR "FastAPI" OR "Django") '
        '("0-2" OR "0-1" OR "fresher" OR "junior" OR "associate") '
        '(India OR Remote) '
        '(site:apply.workable.com OR site:jobs.lever.co OR '
        'site:job-boards.greenhouse.io OR site:wellfound.com/jobs)'
    ),
    (
        '("Associate Software Engineer" OR "Graduate Software Engineer" OR "Junior Software Engineer") '
        '(India OR Bengaluru OR Hyderabad OR Pune OR Noida OR Remote) '
        '(site:jobs.lever.co OR site:job-boards.greenhouse.io OR '
        'site:jobs.ashbyhq.com OR site:workatastartup.com)'
    ),
]

CORE_SKILLS = {
    "python", "javascript", "typescript", "java", "fastapi", "django", "flask",
    "node.js", "express", "rest", "graphql", "microservices", "postgresql",
    "mysql", "mongodb", "redis", "docker", "kubernetes", "aws", "azure", "gcp",
    "git", "linux", "pytorch", "tensorflow", "scikit-learn", "langchain",
    "langgraph", "rag", "llm", "llms", "ai agents", "vector", "system design",
}

EXCLUDE_EXPERIENCE_RE = re.compile(
    r"\b(?:[3-9]|1\d)\+\s*years?\b|\b[4-9]\s*-\s*\d+\s*years?\b",
    re.IGNORECASE,
)


def firecrawl_post(endpoint: str, payload: dict, api_key: str) -> dict:
    """Send an authenticated JSON POST request to Firecrawl."""
    data = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(
        endpoint,
        data=data,
        headers={
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=45) as resp:
        return json.loads(resp.read().decode("utf-8"))


def load_existing_links(tracker_path: Path) -> set[str]:
    """Load already-tracked normalized job URLs to avoid duplicates."""
    if not tracker_path.exists():
        return set()
    data = json.loads(tracker_path.read_text(encoding="utf-8"))
    jobs = data.get("jobs", []) if isinstance(data, dict) else data
    return {
        (row.get("link") or row.get("Link") or "").strip().rstrip("/")
        for row in jobs
        if row.get("link") or row.get("Link")
    }


def score_posting(text: str) -> tuple[int, list[str]]:
    """Compute a simple 0-100 match score based on target skills and seniority."""
    lowered = text.lower()
    matched = sorted(skill for skill in CORE_SKILLS if skill in lowered)
    skill_score = min(60, len(matched) * 6)

    entry_markers = ("0-2", "0-1", "0–2", "0–1", "fresher", "junior", "associate", "intern", "graduate")
    exp_score = 25 if any(m in lowered for m in entry_markers) else 10
    loc_score = 15 if any(loc in lowered for loc in ("india", "bengaluru", "bangalore", "hyderabad", "pune", "noida", "mumbai", "remote")) else 0

    return min(100, skill_score + exp_score + loc_score), matched


def verify_and_evaluate(url: str, title: str, api_key: str) -> dict | None:
    """Scrape a posting URL to confirm it is live and meets 0-2 yr criteria."""
    try:
        resp = firecrawl_post(
            FIRECRAWL_SCRAPE_URL,
            {"url": url, "formats": ["markdown"], "maxAge": 0},
            api_key,
        )
    except (urllib.error.URLError, TimeoutError):
        return None

    meta = resp.get("data", {}).get("metadata", {}) or resp.get("metadata", {})
    status_code = meta.get("statusCode", 200)
    markdown = resp.get("data", {}).get("markdown", "") or resp.get("markdown", "")
    if status_code >= 400 or not markdown or "404 error" in markdown.lower():
        return None

    # Skip roles explicitly demanding senior experience unless entry markers also appear.
    if EXCLUDE_EXPERIENCE_RE.search(markdown) and not any(
        k in markdown.lower() for k in ("0-2 years", "0–2 years", "fresher", "intern", "junior")
    ):
        return None

    score, matched_skills = score_posting(f"{title}\n{markdown}")
    return {
        "title": title,
        "url": url,
        "score": score,
        "skills": ", ".join(matched_skills[:10]),
    }


def main() -> int:
    """Run daily discovery, verification, deduplication, and summary export."""
    api_key = os.environ.get("FIRECRAWL_API_KEY", "").strip()
    if not api_key:
        print("Error: FIRECRAWL_API_KEY environment variable is not set.", file=sys.stderr)
        return 1

    seen_urls = load_existing_links(TRACKER_PATH)
    candidates: list[dict] = []

    for query in TARGET_QUERIES:
        try:
            res = firecrawl_post(
                FIRECRAWL_SEARCH_URL,
                {"query": query, "limit": 8, "tbs": "qdr:w"},
                api_key,
            )
        except (urllib.error.URLError, TimeoutError) as exc:
            print(f"Search failed for query: {exc}", file=sys.stderr)
            continue

        for item in res.get("data", []):
            url = (item.get("url") or "").strip().rstrip("/")
            if not url or url in seen_urls or "google.com/goto" in url:
                continue
            seen_urls.add(url)
            candidates.append({"url": url, "title": item.get("title", "Untitled Role")})

    verified: list[dict] = []
    for cand in candidates:
        evaluated = verify_and_evaluate(cand["url"], cand["title"], api_key)
        if evaluated:
            verified.append(evaluated)

    verified.sort(key=lambda r: r["score"], reverse=True)
    top_10 = verified[:10]

    lines = [
        f"# Daily Job Search Summary ({dt.date.today().isoformat()})",
        "",
        f"New candidate URLs checked: {len(candidates)} | Verified active 0–2 yr matches: {len(verified)}",
        "",
        "| Rank | Role | Match Score | Matched Skills | URL |",
        "|---|---|---|---|---|",
    ]
    for idx, row in enumerate(top_10, start=1):
        lines.append(f"| {idx} | {row['title']} | {row['score']}% | {row['skills']} | {row['url']} |")

    DAILY_REPORT_PATH.write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"Wrote daily summary to {DAILY_REPORT_PATH} ({len(top_10)} top roles).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
