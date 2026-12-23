// Runs a static/ script in a fresh sandbox with a bare window, and returns the
// window so tests can call what the script put on it. No npm, no jsdom: the
// scripts tested this way are pure functions.
"use strict";

const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function loadStaticScript(name) {
  const window = {};
  // The browser globals the scripts use; a vm context has none of them.
  const context = vm.createContext({ window, URL, URLSearchParams });
  const source = fs.readFileSync(path.join(__dirname, "..", "..", "static", name), "utf8");
  vm.runInContext(source, context, { filename: name });
  return window;
}

// Values made inside the sandbox have the sandbox's own Array/Object
// prototypes, so deepStrictEqual rejects them however equal: copy them out.
function plain(v) {
  return JSON.parse(JSON.stringify(v));
}

module.exports = { loadStaticScript, plain };
