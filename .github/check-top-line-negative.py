"""Prove the geometric assertion rejects keeping a tall inserted line at top."""
from pathlib import Path
import os
import re
import subprocess

root = Path.cwd()
scratch = Path(os.environ["RUNNER_TEMP"])
old = "if (h.top && want > 0 && Math.abs(d) < h.height) want = 0;"
app = (root / "internal/gui/assets/app.js").read_text()
assert app.count(old) == 1
override = scratch / "top-line-negative-app.js"
override.write_text(app.replace(old, "if (h.top && want > 0) want = 0;"))
source = (root / "internal/gui/tests/update-auto.test.cjs").read_text()
source = source.replace('path.resolve(__dirname, "../assets")', repr(str(root / "internal/gui/assets")))
source = source.replace('require("./reader.cjs")', "require(" + repr(str(root / "internal/gui/tests/reader.cjs")) + ")")
needle = "    const req = route.request(), url = new URL(req.url());"
assert source.count(needle) == 1
source = source.replace(needle, needle + '\n    if (url.pathname === "/app.js") return route.fulfill({contentType:"text/javascript",body:await fs.readFile(' + repr(str(override)) + ')});')
test = scratch / "top-line-negative.test.cjs"
test.write_text(source)
run = subprocess.run(["node", "--test", "--test-reporter=tap", str(test)], capture_output=True, text=True, timeout=180)
(scratch / "top-line-negative.log").write_text(run.stdout + run.stderr)
print(run.stdout)
assert run.returncode == 1, run.returncode
for field, expected in [("tests", 10), ("pass", 6), ("fail", 4), ("cancelled", 0), ("skipped", 0), ("todo", 0)]:
    assert re.findall(rf"^# {field} (\d+)$", run.stdout, re.M) == [str(expected)], field
assert run.stdout.count("error: 'a taller line leaves the switch where it was pressed'") == 2
print("top_line_negative_verified=true")
