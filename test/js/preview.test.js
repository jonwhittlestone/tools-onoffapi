// Feature 24: the "What the TV will show" preview counts down live. previewFrame
// is one second of it, drawn the way the TV app draws it: whole minutes rounded
// up (shownMinutes), "minute" at 1, and the ring's share left (Ring.sweep).
// Run with `make test-js`.
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { loadStaticScript, plain } = require("./load");

const frame = (secsLeft, minutes) => plain(loadStaticScript("lock-image.js").previewFrame(secsLeft, minutes));

test("at the start the ring is full", () => {
  assert.deepEqual(frame(600, 10), { number: "10", unit: "minutes", sweep: 1 });
});

test("minutes round up, as on the TV", () => {
  assert.equal(frame(61, 10).number, "2");
  assert.equal(frame(599, 10).number, "10");
});

test("under a minute it's 1 minute, singular", () => {
  const f = frame(59, 10);
  assert.equal(f.number, "1");
  assert.equal(f.unit, "minute");
  assert.ok(Math.abs(f.sweep - 59 / 600) < 1e-9);
});

test("at zero, and after it, the ring is empty", () => {
  assert.deepEqual(frame(0, 30), { number: "0", unit: "minutes", sweep: 0 });
  assert.deepEqual(frame(-5, 30), { number: "0", unit: "minutes", sweep: 0 });
});
