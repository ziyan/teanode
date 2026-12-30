#!/usr/bin/env python3
"""Choose iOS screenshots using the pull request's files and Screens line."""

import argparse
import csv
import json
from pathlib import Path
import re


FAMILY_STEMS = {
    "agent": ("Agent", "AIConsent", "Intents", "TurnActivities"),
    "calendar": ("Calendar", "FindATime"),
    "chat": ("Chat", "Conversation", "Compose", "VoiceCall", "VoiceMessage", "VoiceCue", "VoiceTiming", "Voice"),
    "circle": ("Circle", "Circles", "Relationship", "Sharing"),
    "coding": ("Coding",),
    "contact": ("Contact", "Contacts", "PersonCard", "PersonVisits"),
    "feed": ("Feed", "MediaViews"),
    "finance": ("Finance", "SharedAllFinance", "StatementImport"),
    "goal": ("Goal", "Goals", "Ideas"),
    "health": ("Health",),
    "journal": ("Journal",),
    "knowledge": ("Knowledge", "InMemory"),
    "location": ("Location",),
    "mail": ("Mail", "Mailbox", "ManageMail", "MessageReader", "MessagePresentations"),
    "oversight": ("Oversight",),
    "passwords": ("Passwords", "DevicePassword"),
    "photos": ("Photo", "Photos"),
    "provider": ("Services",),
    "recording": ("Recording", "Recordings", "MeetingRecorder"),
    "search": ("Search",),
    "settings": ("Settings", "DisplaySettings", "ManageServer", "AccountProfile", "AccountSecurity", "AccessManagement", "DeviceSetup"),
    "shopping": ("Shopping",),
}
SCREEN_PREFIXES = {
    "agent": ("agent-", "ai-consent"),
    "calendar": ("calendar",),
    "chat": ("chat-", "chats", "conversation", "tool-lines"),
    "circle": ("circle", "circles", "sharing", "skill-share"),
    "coding": ("coding",),
    "contact": ("contact", "contacts", "person-card", "people"),
    "feed": ("feed",),
    "finance": ("finance", "spending", "net-worth", "cash-flow"),
    "goal": ("goal", "goals", "dreams"),
    "health": ("health",),
    "journal": ("journal",),
    "knowledge": ("knowledge",),
    "location": ("location",),
    "mail": ("mail", "manage"),
    "oversight": ("oversight",),
    "passwords": ("passwords",),
    "photos": ("photos",),
    "provider": ("provider", "providers"),
    "recording": ("recording", "recordings"),
    "search": ("search",),
    "settings": ("settings", "server", "devices", "phones", "alerts", "storage-usage", "dns-records", "domain", "tab-bar", "rules", "activity-run", "device-setup", "sessions"),
    "shopping": ("shopping",),
}
SMOKE = frozenset("connect server-setup conversation chats mail mail-inbox more search calendar location photos-library finance coding-team feed settings recordings passwords shopping health journal contacts goals knowledge ai-consent".split())
PHONE_ALL_VARIANTS = frozenset("chats conversation mail calendar location coding-team photos-library feed".split())
IPAD_LIGHT = frozenset("connect chats mail calendar coding-team location photos-library settings".split())
IPAD_SIDEWAYS = frozenset("coding-team calendar".split())
EXCEPTION_SCREENS = frozenset(("connect", "more"))
SCREEN_TOKEN = re.compile(r"[a-z0-9]+(?:-[a-z0-9]+)*(?:-\*)?\Z")


def screen_id(name):
    if name.startswith(("store/", "store-ipad/")):
        return "store-" + name.split("/", 1)[1].removesuffix("-dark")
    for prefix in ("ipad-sideways-", "ipad-"):
        if name.startswith(prefix):
            name = name[len(prefix):]
            break
    for suffix in ("-largest-text", "-light", "-dark"):
        if name.endswith(suffix):
            return name[:-len(suffix)]
    return name


def picture_kind(name):
    if name.startswith(("store/", "store-ipad/")):
        return "store"
    if name.startswith("ipad-"):
        return "ipad"
    return "phone"


def family(path):
    if not path.endswith(".swift"):
        return None
    stem = Path(path).stem
    matches = [name for name, starts in FAMILY_STEMS.items() if any(stem.startswith(start) for start in starts)]
    return matches[0] if len(matches) == 1 else None


def matches_family(screen, family_name):
    return any(screen == prefix or screen.startswith(prefix if prefix.endswith("-") else prefix + "-")
               for prefix in SCREEN_PREFIXES[family_name])


def requested_screens(body, known_ids):
    lines = body.splitlines()
    matches = [(index, line) for index, line in enumerate(lines) if re.match(r"\s*Screens\s*:", line)]
    if not matches:
        return set(), False
    if len(matches) != 1:
        raise ValueError("Use exactly one Screens: line")
    index, line = matches[0]
    if not line.startswith("Screens: ") or (index + 1 < len(lines) and lines[index + 1].strip()):
        raise ValueError("Screens: must be one complete line followed by a blank line")
    tokens = line[len("Screens: "):].split(", ")
    if tokens == ["all"]:
        return known_ids, True
    if not tokens or "all" in tokens:
        raise ValueError("Screens: all must stand alone")
    selected = set()
    for token in tokens:
        if not SCREEN_TOKEN.fullmatch(token):
            raise ValueError(f"Invalid screen name: {token!r}")
        if token.endswith("-*"):
            expanded = {name for name in known_ids if name.startswith(token[:-1])}
        else:
            expanded = {token} if token in known_ids else set()
        if not expanded:
            raise ValueError(f"Unknown screen name: {token}")
        selected.update(expanded)
    return selected, False


def read_catalog(path):
    with open(path, newline="") as file:
        rows = list(csv.DictReader(file))
    names = [row["screen"] for row in rows]
    if len(names) != len(set(names)):
        raise ValueError("Screenshot catalog contains a duplicate screen")
    known_ids = {screen_id(name) for name in names}
    if not SMOKE <= known_ids or not PHONE_ALL_VARIANTS <= SMOKE or not IPAD_LIGHT <= SMOKE:
        raise ValueError("A smoke screen is missing from the catalog")
    if any(name not in EXCEPTION_SCREENS and not name.startswith("store-") and
           not any(matches_family(name, family_name) for family_name in SCREEN_PREFIXES) for name in known_ids):
        raise ValueError("A screen has no filename family or exception")
    return rows, known_ids


def select(rows, paths, body, mode, new_ids=frozenset()):
    known_ids = {screen_id(row["screen"]) for row in rows}
    explicit, is_all = requested_screens(body, known_ids) if mode == "pr" else (set(), True)
    families = {family(path) for path in paths}
    families.discard(None)
    store_file_changed = any(path.startswith("ios/scripts/store-") or path.startswith("ios/AppStore/") for path in paths)
    chosen = []
    family_extra = False
    for row in rows:
        name = row["screen"]
        base = screen_id(name)
        kind = picture_kind(name)
        by_family = kind != "store" and any(matches_family(base, name) for name in families)
        by_smoke = (kind == "phone" and base in SMOKE and
                    (name.endswith("-light") or base in PHONE_ALL_VARIANTS))
        by_smoke |= kind == "ipad" and ((name == f"ipad-{base}-light" and base in IPAD_LIGHT)
                                           or (name == f"ipad-sideways-{base}-light" and base in IPAD_SIDEWAYS))
        if (by_family or base in new_ids) and not by_smoke:
            family_extra = True
        if is_all or base in explicit or base in new_ids or by_family or by_smoke or (kind == "store" and store_file_changed):
            chosen.append(row)
    warning = not is_all and not explicit and not store_file_changed and not family_extra and any(
        path.startswith("ios/") and path.endswith(".swift") for path in paths)
    return chosen, warning


def seconds(row, column):
    if row[column]:
        return float(row[column])
    return float(row["quiet_seconds"]) * 1.2 if row["quiet_seconds"] else 10.0


def assign(chosen):
    phone = [row for row in chosen if picture_kind(row["screen"]) == "phone"]
    ipad = [row for row in chosen if picture_kind(row["screen"]) != "phone"]
    for shard_count in (1, 2, 3):
        shards = [[] for _ in range(shard_count)]
        for row in sorted(phone, key=lambda row: max(seconds(row, "quiet_seconds"), seconds(row, "loaded_seconds")), reverse=True):
            shard = min(shards, key=lambda items: sum(max(seconds(item, "quiet_seconds"), seconds(item, "loaded_seconds")) for item in items))
            shard.append(row)
        phone_quiet = max(8 + sum(seconds(row, "quiet_seconds") for row in shard) / 60 for shard in shards)
        phone_loaded = max(8.4 + sum(seconds(row, "loaded_seconds") for row in shard) / 60 for shard in shards)
        quiet, loaded = phone_quiet, phone_loaded
        if ipad:
            quiet = max(quiet, 13.5 + sum(seconds(row, "quiet_seconds") for row in ipad) / 60)
            loaded = max(loaded, 14.5 + sum(seconds(row, "loaded_seconds") for row in ipad) / 60)
        if max(phone_quiet, phone_loaded) <= 23 or shard_count == 3:
            break
    if ipad:
        shards.append(ipad)
    return shards, quiet, loaded


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--catalog", type=Path, required=True)
    parser.add_argument("--base-catalog", type=Path)
    parser.add_argument("--paths", type=Path, required=True)
    parser.add_argument("--description", type=Path)
    parser.add_argument("--mode", choices=("pr", "full"), required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if args.mode == "pr" and args.description is None:
        parser.error("pull request selection needs its API description")
    rows, _ = read_catalog(args.catalog)
    base_names = set()
    if args.base_catalog and args.base_catalog.is_file():
        with args.base_catalog.open(newline="") as file:
            base_names = {row["screen"] for row in csv.DictReader(file)}
    new_ids = {screen_id(row["screen"]) for row in rows if row["screen"] not in base_names} if args.mode == "pr" and base_names else set()
    paths = [path.decode() for path in args.paths.read_bytes().split(b"\0") if path]
    body = (json.loads(args.description.read_text()).get("body") or "") if args.description else ""
    chosen, warning = select(rows, paths, body, args.mode, new_ids)
    shards, quiet, loaded = assign(chosen)
    args.output.mkdir(parents=True, exist_ok=True)
    for index, shard in enumerate(shards):
        (args.output / f"shard-{index}.txt").write_text("".join(row["screen"] + "\n" for row in shard))
    (args.output / "catalog.txt").write_text("".join(row["screen"] + "\n" for row in rows))
    plan = {"shards": list(range(len(shards))), "ipad_shard": len(shards) - 1 if any(picture_kind(row["screen"]) != "phone" for row in chosen) else None,
            "has_store": any(picture_kind(row["screen"]) == "store" for row in chosen),
            "selected": len(chosen), "total": len(rows), "quiet_minutes": round(quiet, 1), "loaded_minutes": round(loaded, 1), "needs_screens_line": warning}
    (args.output / "plan.json").write_text(json.dumps(plan, indent=2) + "\n")
    selected_names = {row["screen"] for row in chosen}
    with (args.output / "summary.md").open("w") as file:
        file.write(f"### iOS screenshots: {len(chosen)} of {len(rows)}\n\n")
        file.write(f"{len(shards)} jobs; estimated {quiet:.1f} quiet / {loaded:.1f} loaded minutes.\n\n")
        for title, names in (("Taken", selected_names), ("Left out", {row["screen"] for row in rows} - selected_names)):
            file.write(f"<details><summary>{title}: {len(names)}</summary>\n\n")
            file.write("\n".join(sorted(names)) + "\n\n</details>\n\n")
    print(json.dumps(plan))


if __name__ == "__main__":
    main()
