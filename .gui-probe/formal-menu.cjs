const {spawnSync}=require("node:child_process");
const tests=["budget", "menu-scroll", "provider-levels-scroll", "omp-roles"];
const r=spawnSync(process.execPath,["--test","--test-concurrency=1","--test-reporter=tap",...tests.map(x=>"internal/gui/tests/"+x+".test.cjs")],{stdio:"inherit",env:process.env});if(r.status!==0)throw new Error("suite exit "+r.status);
