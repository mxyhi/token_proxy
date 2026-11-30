"""Run the final click regression against the exact pre-fix app.js on Linux."""
from pathlib import Path
import os
import re
import subprocess

root = Path.cwd()
scratch = Path(os.environ["RUNNER_TEMP"])
before = "19a0ed00040427644d8bc91b84289598ab16a994"
override = scratch / "wheel-negative-app.js"
override.write_bytes(subprocess.check_output(["git", "show", before + ":internal/gui/assets/app.js"]))
source = (root / "internal/gui/tests/click-scroll.test.cjs").read_text()
source = source.replace('path.resolve(__dirname, "../assets")', repr(str(root / "internal/gui/assets")))
needle = "  const url = new URL(route.request().url());"
assert source.count(needle) == 1
source = source.replace(needle, needle + '\n  if (url.pathname === "/app.js") return route.fulfill({contentType:"text/javascript",body:await fs.readFile(' + repr(str(override)) + ')});')
test = scratch / "wheel-negative.test.cjs"
test.write_text(source)
run = subprocess.run(["node", "--test", "--test-reporter=tap", str(test)], capture_output=True, text=True, timeout=240)
(scratch / "wheel-negative.log").write_text(run.stdout + run.stderr)
print(run.stdout)
assert run.returncode == 1, run.returncode
for field, expected in [("tests", 26), ("pass", 24), ("fail", 2), ("cancelled", 0), ("skipped", 0), ("todo", 0)]:
    assert re.findall(rf"^# {field} (\d+)$", run.stdout, re.M) == [str(expected)], field
assert run.stdout.count("error: 'the late-heard wheel must scroll the view'") == 1
print("wheel_negative_source_sha=" + before)
print("wheel_negative_verified=true")
