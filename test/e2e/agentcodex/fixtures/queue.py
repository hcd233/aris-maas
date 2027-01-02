#!/usr/bin/env python3
"""在独立工作目录重现 Codex 本地会话的写入互斥。"""

import fcntl
import json
import os
import sys
from pathlib import Path


thread = {
    "id": "01a2d51d-1234-7123-a321-123456789012",
    "cwd": os.getcwd(),
    "updatedAt": 1700000000,
    "source": "vscode",
    "modelProvider": "local",
    "status": {"type": "notLoaded"},
}

assert Path.cwd() == Path.home() and sys.argv[1:] == ["app-server"]
scenario = os.getenv("TEST_SCENARIO")
queued = None
experimental = False
if scenario in ("same-selection", "other-model", "other-effort", "removed-effort", "removed-model"):
    thread.update(model="native-a", reasoningEffort="high")
if scenario == "snapshot":
    path = Path(os.environ["CODEX_HOME"]) / "sessions" / f"rollout-{thread['id']}.jsonl"
    path.parent.mkdir(parents=True)
    path.write_text(json.dumps({"type": "event_msg", "payload": {"type": "task_started", "turn_id": "current"}}))
    thread["path"] = str(path)
polls = 0


def history():
    if queued is None:
        return []

    def turn(name, client, answer):
        return {
            "id": name, "status": "completed", "itemsView": "full", "startedAt": 1700000003,
            "items": [
                {"type": "userMessage", "id": name + "-u", "clientId": client, "content": queued["input"]},
                {"type": "agentMessage", "id": name + "-a", "text": answer},
            ],
        }

    # 外来回合有完全相同的用户文本，只有 clientId 能区分。
    latest = turn("other", "desktop", "不属于本次任务")
    own = turn("current", queued["clientUserMessageId"], "桌面回复")
    if scenario in ("waiting", "edited"):
        Path("waiting").touch()
        return []
    if scenario == "snapshot" and polls <= 2:
        own["status"] = "interrupted"
        own["items"][1]["text"] = "桌面"
        return [own]
    if scenario == "mismatch":
        own["items"][0]["content"] = [{"type": "text", "text": "不同的原文"}]
    if scenario == "multipart":
        own["items"][0]["content"] = queued["input"] + [{"type": "text", "text": "桌面补充"}]
    return [latest, own]


for line in sys.stdin:
    req = json.loads(line)
    method, params = req["method"], req["params"]
    with Path("calls").open("a") as log:
        print(method, file=log)
    if method == "initialize":
        experimental = params.get("capabilities", {}).get("experimentalApi")
        result = {"userAgent": "aris/0.180.0-alpha.5.1 (test)"}
    elif method == "initialized":
        continue
    elif method == "config/read":
        result = {"config": {"model_provider": "local"}}
    elif method == "model/list":
        efforts = ["medium"] if scenario == "removed-effort" else ["medium", "high"]
        result = {"data": [
            {"model": name, "modelProvider": "local", "displayName": name,
             "supportedReasoningEfforts": [{"reasoningEffort": level} for level in efforts]}
            for name in ("native-a", "native-b") if scenario != "removed-model" or name != "native-a"
        ], "nextCursor": None}
    elif method == "thread/list":
        result = {"data": [thread], "nextCursor": None}
    elif method == "thread/start":
        lock = Path("writer").open("w")
        fcntl.flock(lock, fcntl.LOCK_EX)
        result = {"thread": dict(thread, status={"type": "idle"}), "modelProvider": "local"}
    elif method == "thread/name/set":
        Path("title").write_text(params["name"])
        result = {}
    elif method == "thread/read":
        assert params["threadId"] == thread["id"]
        if Path("title").exists():
            thread["name"] = Path("title").read_text()
        result = {"thread": thread}
    elif method == "thread/resume":
        error = {"code": -32600, "message": f"thread {thread['id']} already has an active writer"}
        print(json.dumps({"id": req["id"], "error": error}), flush=True)
        continue
    elif method == "thread/queue/list":
        assert experimental
        if params["threadId"] == "!":
            error = {"code": -32600, "message": "invalid thread id: !"}
            if scenario == "no-queue":
                error = {"code": -32601, "message": "Method not found"}
            print(json.dumps({"id": req["id"], "error": error}), flush=True)
            continue
        assert params["threadId"] == thread["id"]
        result = {"data": [], "nextCursor": None}
        if scenario in ("waiting", "edited") and queued:
            draft = queued
            if scenario == "edited":
                # 用户在 Desktop 编辑排队项时，两个标识都不变。
                draft = dict(queued, input=[{"type": "text", "text": "用户改写", "text_elements": []}])
            result["data"] = [draft]
        if scenario == "provider-changed":
            # 桌面交接前配置已切换，不能仅信任先前的 thread/list。
            thread["modelProvider"] = "other"
        if scenario == "already-queued":
            if params.get("cursor") == "second":
                result["data"] = [{"id": "pending", "clientUserMessageId": "90f505a8-2a28-47ef-82d0-0bdf1442d41d"}]
            else:
                result["data"] = [{"id": "other", "clientUserMessageId": "foreign"}]
                result["nextCursor"] = "second"
    elif method == "thread/queue/add":
        assert experimental and Path("opened").exists() and params["threadId"] == thread["id"]
        assert params["clientUserMessageId"] == "90f505a8-2a28-47ef-82d0-0bdf1442d41d"
        assert params["input"][0]["text"] == "提交原文"
        if scenario == "lost-reply":
            sys.exit(0)
        queued = {"id": "01a2d51d-a33a-7db3-b263-38064fc8e22f",
                  "clientUserMessageId": params["clientUserMessageId"], "input": params["input"]}
        result = {"queuedSubmission": queued}
        if scenario == "invalid-ack":
            result = {"queuedSubmission": dict(queued, clientUserMessageId="other")}
    elif method == "thread/queue/delete":
        assert params["threadId"] == thread["id"]
        Path("deleted").write_text(params["queuedSubmissionId"])
        result = {"deleted": True}
    elif method == "thread/turns/list":
        assert params["threadId"] == thread["id"]
        if queued:
            polls += 1
        result = {"data": history(), "nextCursor": None}
        if queued and scenario == "normal" and not Path("title").exists():
            assert params["itemsView"] == "full"
            if params.get("cursor") == "older":
                result["data"] = result["data"][1:]
            else:
                assert params["limit"] == 1 and not params.get("cursor")
                result = {"data": result["data"][:1], "nextCursor": "older"}
    else:
        raise AssertionError(method)
    print(json.dumps({"id": req["id"], "result": result}), flush=True)
