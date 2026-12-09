const fs = require("node:fs");
const path = require("node:path");
const Module = require("node:module");

module.exports = function probe({ test, env = {}, assets = {}, replacements = [] }) {
  Object.assign(process.env, env);
  const replace = (text, pairs) => pairs.reduce((out, [from, to]) => {
    if (!out.includes(from)) throw new Error("Probe source missing: " + from);
    return out.replace(from, () => to);
  }, text);
  const read = fs.promises.readFile;
  fs.promises.readFile = async function (file, ...args) {
    const data = await read.call(this, file, ...args);
    const entry = Object.entries(assets).find(([suffix]) => String(file).endsWith(suffix));
    return entry ? replace(String(data), entry[1]) : data;
  };
  const filename = path.resolve("internal/gui/tests/" + test + ".test.cjs");
  const m = new Module(filename);
  m.filename = filename;
  m.paths = Module._nodeModulePaths(path.dirname(filename));
  m._compile(replace(fs.readFileSync(filename, "utf8"), replacements), filename);
};
