// Feature 23: when a countdown lock reaches zero, it stays locked (the
// default) or unlocks the TV. The dashboard says which in its labels.
// Run with `make test-js`.
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { loadStaticScript } = require("./load");

const lock = () => loadStaticScript("lock-image.js");

test("a countdown that unlocks the TV says so", () => {
  assert.equal(lock().thenLabel({ kind: "countdown", purpose: "Shoes on", minutes: 10, then: "unlock" }), ", then 🔓");
});

test("staying locked is the default, and says nothing", () => {
  const { thenLabel } = lock();
  assert.equal(thenLabel({ kind: "countdown", purpose: "Shoes on", minutes: 10 }), "");
  assert.equal(thenLabel({ kind: "countdown", purpose: "Shoes on", minutes: 10, then: "lock" }), "");
});

test("the default lock has no countdown to end", () => {
  const { thenLabel } = lock();
  assert.equal(thenLabel({ kind: "default", then: "unlock" }), "");
  assert.equal(thenLabel(null), "");
});

test("unlocking doesn't change what a countdown needs", () => {
  assert.equal(lock().lockScreenProblem({ kind: "countdown", purpose: "", minutes: 10, then: "unlock" }),
    "Give the countdown a purpose or a picture.");
});
