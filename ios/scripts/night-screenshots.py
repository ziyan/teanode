#!/usr/bin/env python3
"""Find the latest full iOS screenshot run without reading every run's jobs."""

import json
import os
import subprocess


def github_json(path):
    return json.loads(subprocess.check_output(["gh", "api", path]))


def summarize(runs, screenshot_run_ids):
    last = None
    green = None
    for run in runs:
        if run["status"] != "completed" or run["event"] not in ("schedule", "workflow_dispatch"):
            continue
        has_screenshots = run["id"] in screenshot_run_ids
        # A scheduled failure can happen before its screenshot artifact exists.
        if last is None and (has_screenshots or run["event"] == "schedule" and run["conclusion"] not in ("success", "cancelled")):
            last = run
        if green is None and has_screenshots and run["conclusion"] == "success":
            green = run
        if last and green:
            break
    return {"last_url": last["html_url"] if last else "", "last_red": bool(last and last["conclusion"] not in ("success", "cancelled")),
            "green_sha": green["head_sha"] if green else ""}


def main():
    repository = os.environ["GITHUB_REPOSITORY"]
    runs = github_json(f"repos/{repository}/actions/workflows/ios.yml/runs?branch=main&per_page=100")["workflow_runs"]
    screenshot_run_ids = set()
    for page in range(1, 6):
        artifacts = github_json(f"repos/{repository}/actions/artifacts?name=screenshots-0&per_page=100&page={page}")["artifacts"]
        screenshot_run_ids.update(artifact["workflow_run"]["id"] for artifact in artifacts
                                  if artifact.get("workflow_run") and artifact["workflow_run"].get("head_branch") == "main")
        state = summarize(runs, screenshot_run_ids)
        if state["green_sha"] or len(artifacts) < 100:
            break
    print(json.dumps(state))


if __name__ == "__main__":
    main()
