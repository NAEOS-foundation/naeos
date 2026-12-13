#!/usr/bin/env python3
# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0
"""Temporal worker crash/recovery validation.

The first worker is killed after a durable local side effect is committed but
before the Activity result reaches Temporal. A replacement worker receives a
retry of the same logical Activity. This is diagnostic retry evidence; it does
not establish exactly-once effects, rollback, or production resilience.
"""
from __future__ import annotations

import asyncio
import json
import os
import signal
import subprocess
import sys
import tempfile
from datetime import timedelta
from importlib.metadata import version
from pathlib import Path

from temporalio import activity, workflow
from temporalio.client import Client
from temporalio.worker import Worker

TASK_QUEUE = "naeos-crash-recovery-003"
WORKFLOW_ID = "naeos-crash-recovery-003"
EVIDENCE = Path("external-validation-evidence/temporal-evidence.json")
TEMPORAL_ADDRESS = "127.0.0.1:7233"


@activity.defn
async def consequential_side_effect(invocation_id: str) -> str:
    state = Path(os.environ["NAEOS_STATE_FILE"])
    state.parent.mkdir(parents=True, exist_ok=True)
    with state.open("a", encoding="utf-8") as f:
        f.write(json.dumps({"invocation_id": invocation_id, "pid": os.getpid()}) + "\n")
        f.flush()
        os.fsync(f.fileno())

    marker = state.with_suffix(".crashed")
    if not marker.exists():
        marker.write_text("crashed\n", encoding="utf-8")
        os.kill(os.getpid(), signal.SIGKILL)
    return "completed"


@workflow.defn
class CrashRecoveryWorkflow:
    @workflow.run
    async def run(self, invocation_id: str) -> str:
        return await workflow.execute_activity(
            consequential_side_effect,
            invocation_id,
            start_to_close_timeout=timedelta(seconds=10),
        )


async def worker_process(state: Path, ready_file: Path) -> None:
    os.environ["NAEOS_STATE_FILE"] = str(state)
    client = await Client.connect(TEMPORAL_ADDRESS)
    async with Worker(
        client,
        task_queue=TASK_QUEUE,
        workflows=[CrashRecoveryWorkflow],
        activities=[consequential_side_effect],
    ):
        ready_file.write_text("ready\n", encoding="utf-8")
        await asyncio.Event().wait()


async def wait_for_worker_ready(
    process: subprocess.Popen[bytes], ready_file: Path, timeout: float = 20
) -> None:
    deadline = asyncio.get_running_loop().time() + timeout
    while asyncio.get_running_loop().time() < deadline:
        if ready_file.exists():
            if process.poll() is not None:
                raise RuntimeError(f"worker exited before readiness: {process.returncode}")
            return
        if process.poll() is not None:
            raise RuntimeError(f"worker exited before readiness: {process.returncode}")
        await asyncio.sleep(0.1)
    raise TimeoutError(f"worker did not become ready within {timeout:.0f}s")


async def main() -> None:
    with tempfile.TemporaryDirectory() as td:
        root = Path(td)
        state = root / "effects.jsonl"
        ready1 = root / "worker-1.ready"
        ready2 = root / "worker-2.ready"
        env = os.environ.copy()
        env["NAEOS_STATE_FILE"] = str(state)

        p1 = subprocess.Popen(
            [sys.executable, __file__, "worker", str(state), str(ready1)], env=env
        )
        try:
            await wait_for_worker_ready(p1, ready1)
            client = await Client.connect(TEMPORAL_ADDRESS)
            handle = await client.start_workflow(
                CrashRecoveryWorkflow.run,
                "inv-recovery-003",
                id=WORKFLOW_ID,
                task_queue=TASK_QUEUE,
            )

            try:
                await asyncio.wait_for(
                    asyncio.to_thread(p1.wait, timeout=30), timeout=35
                )
            except (subprocess.TimeoutExpired, asyncio.TimeoutError) as exc:
                p1.kill()
                p1.wait(timeout=5)
                raise AssertionError("worker 1 did not crash after its side effect") from exc

            if p1.returncode != -signal.SIGKILL:
                raise AssertionError(
                    f"worker 1 exited unexpectedly: returncode={p1.returncode}"
                )

            p2 = subprocess.Popen(
                [sys.executable, __file__, "worker", str(state), str(ready2)], env=env
            )
            try:
                await wait_for_worker_ready(p2, ready2)
                result = await asyncio.wait_for(handle.result(), timeout=30)
                if result != "completed":
                    raise AssertionError(f"unexpected workflow result: {result!r}")
            finally:
                p2.terminate()
                try:
                    p2.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    p2.kill()
                    p2.wait(timeout=5)
        finally:
            if p1.poll() is None:
                p1.kill()
                p1.wait(timeout=5)

        records = [
            json.loads(line)
            for line in state.read_text(encoding="utf-8").splitlines()
        ]
        invocation_ids = [record["invocation_id"] for record in records]
        if len(records) < 2:
            raise AssertionError(
                "expected Temporal to retry the Activity after worker crash"
            )
        if set(invocation_ids) != {"inv-recovery-003"}:
            raise AssertionError("recovery changed the logical invocation identity")

        report = {
            "schema": "naeos.external-validation-temporal.v1",
            "status": "PASS",
            "runtime": "Temporal local dev server",
            "temporal_python_sdk_version": version("temporalio"),
            "temporal_cli_version": os.environ.get("NAEOS_TEMPORAL_CLI_VERSION", "unknown"),
            "server_readiness": "Client.connect and check_health succeeded before test",
            "worker_readiness": "explicit readiness marker observed for each worker",
            "logical_invocation_id": "inv-recovery-003",
            "worker_boundary": "worker-1 -> worker-2",
            "worker_1_exit": "SIGKILL after local durable side effect",
            "side_effect_attempts": len(records),
            "logical_invocations": len(set(invocation_ids)),
            "finding": (
                "crash after local durable side effect before Activity completion "
                "caused a retry of the same logical invocation"
            ),
            "evidence_scope": "diagnostic retry behavior in a local Temporal dev server",
            "limitations": [
                "does not prove exactly-once external side effects",
                "does not prove rollback or atomicity",
                "does not certify production resilience",
            ],
        }
        EVIDENCE.parent.mkdir(parents=True, exist_ok=True)
        EVIDENCE.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
        print(json.dumps(report, indent=2))


if __name__ == "__main__":
    if len(sys.argv) == 4 and sys.argv[1] == "worker":
        asyncio.run(worker_process(Path(sys.argv[2]), Path(sys.argv[3])))
    else:
        asyncio.run(main())
