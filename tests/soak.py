#!/usr/bin/env python3
"""Measure a continuous SSH stream and independent fresh sessions, without replay."""
import argparse
import json
from pathlib import Path
import shlex
import statistics
import subprocess
import time


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--minutes", type=int, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not 1 <= args.minutes <= 345:
        parser.error("minutes must be 1..345")
    args.output.mkdir(parents=True, exist_ok=True)
    duration = args.minutes * 60
    ticks = duration // 5
    command = ["ssh", "-n", "-F", ".runraft/instances/runraft/ssh_config", "runraft"]
    remote = ("import time\nfor i in range(" + str(ticks) +
              "):\n print(i, flush=True)\n time.sleep(5)\nprint('COMPLETE', flush=True)")
    report = {"requested_seconds": duration, "fresh_connections": [],
              "stream_pass": False, "result": "failure"}
    start = time.monotonic()
    process = None
    stdout = args.output / "stream.txt"
    try:
        with stdout.open("w") as out, (args.output / "stream-stderr.txt").open("w") as err:
            process = subprocess.Popen(command + ["python3 -u -c " + shlex.quote(remote)],
                                       stdin=subprocess.DEVNULL, stdout=out, stderr=err)
            deadline = start + duration + 60
            next_probe = start
            while process.poll() is None:
                now = time.monotonic()
                if now >= deadline:
                    raise RuntimeError("continuous stream exceeded its deadline")
                if now >= next_probe:
                    t0 = time.monotonic()
                    try:
                        result = subprocess.run(command + ["true"], timeout=35,
                                                stdin=subprocess.DEVNULL, capture_output=True, text=True)
                        sample = {"seconds": round(time.monotonic() - t0, 3),
                                  "ok": result.returncode == 0}
                        if not sample["ok"]:
                            sample["error"] = result.stderr[-500:]
                    except subprocess.TimeoutExpired:
                        sample = {"seconds": round(time.monotonic() - t0, 3),
                                  "ok": False, "error": "timeout"}
                    report["fresh_connections"].append(sample)
                    print("Fresh SSH sample:", json.dumps(sample), flush=True)
                    next_probe = time.monotonic() + 15
                time.sleep(1)
            if process.returncode != 0:
                raise RuntimeError("continuous SSH stream failed with " + str(process.returncode))
        expected = [str(i) for i in range(ticks)] + ["COMPLETE"]
        report["stream_pass"] = stdout.read_text().splitlines() == expected
        if not report["stream_pass"]:
            raise RuntimeError("missing or out-of-order stream messages")
        if not report["fresh_connections"] or not all(s["ok"] for s in report["fresh_connections"]):
            raise RuntimeError("one or more fresh SSH connections failed")
        report["result"] = "success"
    finally:
        if process is not None and process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
        report["elapsed_seconds"] = round(time.monotonic() - start, 3)
        samples = sorted(s["seconds"] for s in report["fresh_connections"] if s["ok"])
        if samples:
            report["median_connect_seconds"] = statistics.median(samples)
            report["max_connect_seconds"] = max(samples)
        (args.output / "summary.json").write_text(json.dumps(report, indent=2) + "\n")
        print(json.dumps(report, indent=2), flush=True)


if __name__ == "__main__":
    main()
