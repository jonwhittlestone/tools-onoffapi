// Feature 21: a countdown lock needs a purpose, a picture or both. The
// dashboard checks before it sends anything (the server checks again), and
// labels a picture-only countdown "🖼 picture".
// Run with `make test-js`.
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { loadStaticScript } = require("./load");

const lock = () => loadStaticScript("lock-image.js");
const NEED = "Give the countdown a purpose or a picture.";

test("a countdown with neither purpose nor picture is a problem", () => {
  assert.equal(lock().lockScreenProblem({ kind: "countdown", purpose: "", minutes: 10 }), NEED);
});

test("a blank purpose counts as none", () => {
  assert.equal(lock().lockScreenProblem({ kind: "countdown", purpose: "   ", minutes: 10 }), NEED);
});

test("a purpose alone, a picture alone, or both, are fine", () => {
  const { lockScreenProblem } = lock();
  assert.equal(lockScreenProblem({ kind: "countdown", purpose: "Bath time", minutes: 10 }), null);
  assert.equal(lockScreenProblem({ kind: "countdown", image: "0123456789abcdef", minutes: 10 }), null);
  assert.equal(lockScreenProblem({ kind: "countdown", purpose: "Shoes on", image: "0123456789abcdef", minutes: 30 }), null);
});

test("the default lock needs nothing", () => {
  const { lockScreenProblem } = lock();
  assert.equal(lockScreenProblem({ kind: "default" }), null);
  assert.equal(lockScreenProblem(null), null);
});

test("the label names the purpose, or says picture when there's none", () => {
  const { lockLabel } = lock();
  assert.equal(lockLabel({ kind: "countdown", purpose: "Bath time", minutes: 10 }), "⏳ Bath time");
  assert.equal(lockLabel({ kind: "countdown", purpose: "Shoes on", image: "0123456789abcdef", minutes: 30 }), "⏳ 🖼 Shoes on");
  assert.equal(lockLabel({ kind: "countdown", image: "0123456789abcdef", minutes: 10 }), "⏳ 🖼 picture");
});
