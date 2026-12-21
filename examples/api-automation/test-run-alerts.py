#!/usr/bin/env python3
"""Exercise the scheduled checks with synthetic API responses and fake delivery."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

LAUNCHER = Path(__file__).with_name("run-alerts.sh")


class ScheduledAlerts(unittest.TestCase):
    def test_checks_and_heartbeat(self):
        with tempfile.TemporaryDirectory() as directory:
            home = Path(directory)
            config = home / ".config/statlite-alerts/health.env"
            config.parent.mkdir(parents=True)
            (home / ".local/state/statlite-alerts").mkdir(parents=True)
            log = home / "requests"
            curl = home / "curl"
            curl.write_text('''#!/usr/bin/env python3
import json, os, sys, time
from pathlib import Path
args = sys.argv
now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
if "--get" in args:
    url = args[args.index("--get") + 1]
    if url.endswith("/api/v1/status"):
        if os.environ["HEALTH"] == "offline":
            sys.exit(7)
        print(json.dumps(dict(target="shop", collection_status=os.environ["HEALTH"],
                              last_poll_at=now, consecutive_collection_failures=1,
                              health_observed_at=now, application_health=os.environ.get("APP", "UP"),
                              dependency_health=os.environ.get("DEP"))))
    elif url.endswith("/api/v1/metrics"):
        if os.environ["RATE"] == "offline":
            sys.exit(7)
        observed = os.environ.get("OBSERVED", now)
        print(json.dumps(dict(target="shop", evaluated_at=now, latest_http_observation_at=observed,
                              points=[dict(requests=int(os.environ.get("COUNT", "20")), http_5xx_rate=json.loads(os.environ["RATE"]))])))
    else:
        sys.exit(1)
else:
    config = sys.stdin.read()
    assert "private" not in " ".join(args)
    if "private-ping" in config:
        message = "ping"
        print(os.environ["PING"])
    else:
        message = Path(args[args.index("--data-binary") + 1][1:]).read_text()
        if "sendMessage" in config:
            message = json.loads(message)["text"]
            Path(args[args.index("--output") + 1]).write_text('{"ok":true}')
        else:
            assert "private-topic" in config
            print(os.environ.get("DELIVERY", "200"))
    with open(Path.home() / "requests", "a") as log:
        print(message, file=log)
''')
            curl.chmod(0o700)

            def run(health, rate, expected=0, ping="200", **extra):
                log.write_text("")
                env = dict(os.environ, PATH=f"{home}:{os.environ['PATH']}", HOME=directory,
                           HEALTH=health, RATE=str(rate), PING=ping, **extra)
                if "ALERT_DETAIL" not in extra:
                    env.pop("ALERT_DETAIL", None)
                result = subprocess.run([LAUNCHER], env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertNotIn("private", result.stdout + result.stderr)
                messages = log.read_text().splitlines()
                self.assertNotIn("private", log.read_text())
                return messages

            for provider in ("ntfy", "telegram"):
                config.write_text(f"""NOTIFIER=notify-{provider}.sh
LABEL=Shop
TARGET=shop
NTFY_URL=https://example.org/private-topic
TELEGRAM_BOT_TOKEN=123:private
TELEGRAM_CHAT_ID=123
HEARTBEAT_URL=https://example.org/private-ping
""")
                self.assertEqual(run("ok", .05), ["ping"])
                self.assertEqual(run("ok", "null", 2), [])
                self.assertEqual(run("ok", "offline", 2), [])
                self.assertEqual(run("ok", .10, 2, COUNT="1", OBSERVED="2000-01-01T00:00:00Z"), [])
                self.assertEqual(run("ok", "null", COUNT="0"), ["ping"])
                self.assertEqual(run("offline", .10, 2), ["ALERT: Shop HTTP 5xx rate",
                                 "5xx rate 10% exceeds 5% across 20 requests"])
                self.assertEqual(run("ok", 0, COUNT="19"), ["ping"])
                self.assertEqual(run("error", .10), ["ALERT: Shop health",
                                 "latest collection failed (consecutive failures: 1)", "ping"])
                self.assertEqual(run("error", .10), ["ping"])
                recovery = "Application health is UP." if provider == "telegram" else "Health check passed."
                self.assertEqual(run("ok", .05), ["RECOVERY: Shop health",
                                 recovery, "RECOVERY: Shop HTTP 5xx rate",
                                 "5xx rate 5% across 20 requests", "ping"])
                self.assertEqual(run("ok", .05, 2, "503"), ["ping"])
                self.assertEqual(run("ok", "offline", CHECK_HTTP_5XX="false"), ["ping"])
                self.assertEqual(run("offline", .05, CHECK_HEALTH="false"), ["ping"])
                self.assertEqual(run("ok", .05, 2, CHECK_HEALTH="false", CHECK_HTTP_5XX="false"), [])
                self.assertEqual(run("ok", .05, 2, CHECK_HTTP_5XX="flase"), [])
                self.assertEqual(run("ok", .05, 2, ALERT_DETAIL="verbose"), [])
                self.assertEqual(run("ok", .05, ALERT_DETAIL="full", APP="UP", DEP="OUT_OF_SERVICE"),
                                 ["ALERT: Shop health",
                                  "Application health is UP; Dependency health is OUT_OF_SERVICE.", "ping"])
                self.assertEqual(run("ok", .05, ALERT_DETAIL="full"),
                                 ["RECOVERY: Shop health", "Application health is UP.", "ping"])
                self.assertEqual(run("ok", .05, ALERT_DETAIL="full", APP="123:private", DEP="DOWN"),
                                 ["ALERT: Shop health", "ping"])
                self.assertEqual(run("ok", .05, ALERT_DETAIL="summary"),
                                 ["RECOVERY: Shop health", "Health check passed.", "ping"])
                for mode in ("summary", "full"):
                    self.assertEqual(run("ok", .10, ALERT_DETAIL=mode),
                                     ["ALERT: Shop HTTP 5xx rate",
                                      "5xx rate 10% exceeds 5% across 20 requests", "ping"])
                    self.assertEqual(run("ok", .05, ALERT_DETAIL=mode),
                                     ["RECOVERY: Shop HTTP 5xx rate", "5xx rate 5% across 20 requests", "ping"])
                if provider == "ntfy":
                    self.assertEqual(run("ok", .05, 2, APP="DOWN", DELIVERY="500"),
                                     ["ALERT: Shop health", "Application health is DOWN."])
                    self.assertEqual(run("ok", .05, DEP="DOWN", APP="https://private/token"),
                                     ["ALERT: Shop health", "Dependency health is DOWN.", "ping"])
                    self.assertEqual(run("ok", .05), ["RECOVERY: Shop health",
                                     "Health check passed.", "ping"])
                    self.assertEqual(run("ok", .05, APP="private", UNHEALTHY_VALUES="private"),
                                     ["ALERT: Shop health", "Application reports unhealthy.", "ping"])

            check = LAUNCHER.with_name("check-http-5xx.sh")
            env = dict(os.environ, PATH=f"{home}:{os.environ['PATH']}", TARGET="shop",
                       COUNT="19", RATE="0")
            result = subprocess.run([check], env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 2)
            self.assertEqual(result.stdout.strip(), "UNKNOWN: recent HTTP point has insufficient requests")
            env.update(COUNT="20", RATE="0.1", ALERT_DETAIL="full")
            result = subprocess.run([check], env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 1)
            self.assertEqual(result.stdout.strip(), "ALERT: 5xx rate 0.1 exceeds 0.05 across 20 requests")


if __name__ == "__main__":
    unittest.main()
