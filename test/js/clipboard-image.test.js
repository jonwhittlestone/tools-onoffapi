// Copied from tools-randoread (main-randoread.md 05.08), Feature 21: paste a
// picture for the TV's countdown lock. imageFromClipboard picks the first image File off a paste
// event's clipboardData (a DataTransfer), or returns null so the browser's
// normal text paste goes ahead.
// Run with `make test-js` (or `node --test "test/js/*.test.js"`).
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { loadStaticScript } = require("./load");

function imageFromClipboard(clipboardData) {
  return loadStaticScript("clipboard-image.js").imageFromClipboard(clipboardData);
}

// Stand-ins for File and DataTransferItem: only the fields the helper reads.
function fakeFile(name, type) {
  return { name, type };
}

function fileItem(file) {
  return { kind: "file", type: file.type, getAsFile: () => file };
}

function stringItem(type) {
  return {
    kind: "string",
    type,
    getAsFile: () => null,
  };
}

test("returns the image when it is in clipboardData.files", () => {
  const png = fakeFile("image.png", "image/png");
  const result = imageFromClipboard({ files: [png], items: [fileItem(png)] });
  assert.equal(result, png);
});

test("falls back to clipboardData.items when files is empty", () => {
  const jpeg = fakeFile("", "image/jpeg");
  const result = imageFromClipboard({
    files: [],
    items: [stringItem("text/html"), fileItem(jpeg)],
  });
  assert.equal(result, jpeg);
});

test("returns null for a text-only paste", () => {
  const result = imageFromClipboard({
    files: [],
    items: [stringItem("text/plain"), stringItem("text/html")],
  });
  assert.equal(result, null);
});

test("returns null when the only file is not an image", () => {
  const pdf = fakeFile("doc.pdf", "application/pdf");
  const result = imageFromClipboard({ files: [pdf], items: [fileItem(pdf)] });
  assert.equal(result, null);
});

test("skips a non-image file and returns the image after it", () => {
  const pdf = fakeFile("doc.pdf", "application/pdf");
  const gif = fakeFile("anim.gif", "image/gif");
  const result = imageFromClipboard({ files: [pdf, gif], items: [] });
  assert.equal(result, gif);
});

test("returns null when clipboardData is missing", () => {
  assert.equal(imageFromClipboard(null), null);
  assert.equal(imageFromClipboard(undefined), null);
});

test("returns null when files and items are absent", () => {
  assert.equal(imageFromClipboard({}), null);
});
