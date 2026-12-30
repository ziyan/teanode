#!/usr/bin/env python3
"""Read the last full scheduled iOS run without changing GitHub state."""

import json
import os
import subprocess
import sys


def github_json(path):
    return json.loads(subprocess.check_output(["gh", "api", path]))


def full_runs(runs, read_jobs):
    for run in runs:
        if run["status"] != "completed":
            continue
        if run["event"] not in ("schedule", "workflow_dispatch"):
            continue
        jobs = read_jobs(run["id"])["jobs"]
        app = next((job for job in jobs if job["name"] == "App on macOS"), None)
        has_pictures = any(job["name"].startswith("Screenshots (") and job["conclusion"] != "skipped" for job in jobs)
        if app and app["conclusion"] != "skipped" and (run["event"] == "schedule" or has_pictures):
            yield run, jobs


def summarize(runs):
    last = runs[0][0] if runs else None
    green = next((run for run, jobs in runs if run["conclusion"] == "success" and
                  any(job["name"].startswith("Screenshots (") and job["conclusion"] == "success" for job in jobs)), None)
    return {"last_url": last["html_url"] if last else "", "last_red": bool(last and last["conclusion"] not in ("success", "cancelled")),
            "green_sha": green["head_sha"] if green else ""}


def main():
    repository = os.environ["GITHUB_REPOSITORY"]
    data = github_json(f"repos/{repository}/actions/workflows/ios.yml/runs?branch=main&per_page=100")
    runs = list(full_runs(data["workflow_runs"], lambda run_id: github_json(f"repos/{repository}/actions/runs/{run_id}/jobs?per_page=100")))
    print(json.dumps(summarize(runs)))


if __name__ == "__main__":
    main()
