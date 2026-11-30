#!/usr/bin/env python3
"""Backfill created_at on boardctl board rows that lack it (BT-IMP-20261130012004).

Only target lines are re-serialized; every other line stays byte-identical.
Values are the commits that introduced each row (git log -S), i.e. honest
approximate creation times, except RELEASE-2026-10-22-01 which has a real
task_created event timestamp.
"""
import json
import sys

BOARD = "/home/kara/coding-hermes-boardctl/.coding-hermes/board/tasks.jsonl"

TARGETS = {
    "DF-BOARDCTL-41": "2026-10-15T19:38:22-05:00",
    "DF-BOARDCTL-42": "2026-10-15T19:38:22-05:00",
    "QA-BOARDCTL-FOREMAN-1": "2026-10-25T10:13:03-05:00",
    "QA-BOARDCTL-FOREMAN-2": "2026-10-25T10:13:03-05:00",
    "QA-BOARDCTL-FOREMAN-3": "2026-10-29T03:16:26-05:00",
    "RELEASE-2026-10-22-01": "2026-10-22 03:19:48",
    "RELEASE-2026-10-25-01": "2026-10-25T10:13:03-05:00",
    "QA-BOARDCTL-RELENG-1": "2026-10-25T10:13:03-05:00",
    "QA-BOARDCTL-RELENG-2": "2026-10-25T10:13:03-05:00",
    "QA-BOARDCTL-REVIEW-1": "2026-10-25T09:53:17-05:00",
    "QA-BOARDCTL-REVIEW-2": "2026-10-25T09:53:17-05:00",
    "QA-BOARDCTL-FOREMAN-4": "2026-10-30T12:58:52-05:00",
    "QA-BOARDCTL-FOREMAN-5": "2026-10-29T04:38:17-05:00",
    "QA-BOARDCTL-FOREMAN-6": "2026-10-29T04:38:17-05:00",
    "BT-096": "2026-11-06T23:28:01-05:00",
}

with open(BOARD, "rb") as fh:
    raw = fh.read()

lines = raw.split(b"\n")
changed = []
out = []
for line in lines:
    stripped = line.strip()
    if not stripped.startswith(b"{"):
        out.append(line)
        continue
    try:
        obj = json.loads(line)
    except Exception:
        out.append(line)
        continue
    if not isinstance(obj, dict):
        out.append(line)
        continue
    tid = obj.get("id")
    if tid in TARGETS and "created_at" not in obj:
        obj["created_at"] = TARGETS[tid]
        out.append(json.dumps(obj, separators=(",", ":"), ensure_ascii=True).encode())
        changed.append(tid)
    else:
        out.append(line)

with open(BOARD, "wb") as fh:
    fh.write(b"\n".join(out))

print("changed rows:", len(changed))
for tid in changed:
    print("  ", tid)
