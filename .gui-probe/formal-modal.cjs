const {spawnSync}=require("node:child_process");
const tests=["key-switch", "plugin-checkin", "checkin-now-account", "codex-client-editor", "warm-now", "egress-line", "egress-ways-out", "providers-reset-use"];
const r=spawnSync(process.execPath,["--test","--test-concurrency=1","--test-reporter=tap",...tests.map(x=>"internal/gui/tests/"+x+".test.cjs")],{stdio:"inherit",env:process.env});if(r.status!==0)throw new Error("suite exit "+r.status);
