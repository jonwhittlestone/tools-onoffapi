// Feature 22: the dashboard searches Giphy itself (Giphy requires search from
// the client) and shows a grid. giphyTiles turns a search reply into the
// tiles; lockLabel marks an animated countdown with 🎞.
// Run with `make test-js`.
"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { loadStaticScript, plain } = require("./load");

const raw = () => loadStaticScript("giphy.js");
const giphy = () => {
  const w = raw();
  return { giphyTiles: (r) => plain(w.giphyTiles(r)), giphySearchURL: w.giphySearchURL };
};
const lock = () => loadStaticScript("lock-image.js");

function gif(id, title, webp) {
  return { id, title, images: { fixed_width: webp === undefined ? {} : { webp, width: "200", height: "150" } } };
}

test("each result becomes a tile: its id, the 200 px WebP preview, its title", () => {
  const tiles = giphy().giphyTiles({ data: [gif("abc123", "Happy Dance GIF", "https://media1.giphy.com/media/abc123/200w.webp")] });
  assert.deepEqual(tiles, [{ id: "abc123", src: "https://media1.giphy.com/media/abc123/200w.webp", alt: "Happy Dance GIF" }]);
});

test("a result without a WebP preview is skipped", () => {
  const tiles = giphy().giphyTiles({ data: [gif("a1", "no preview"), gif("b2", "ok", "https://media2.giphy.com/b2/200w.webp")] });
  assert.deepEqual(tiles.map((t) => t.id), ["b2"]);
});

test("a preview not on Giphy's https hosts is skipped", () => {
  const tiles = giphy().giphyTiles({
    data: [
      gif("a1", "http", "http://media1.giphy.com/a1/200w.webp"),
      gif("b2", "elsewhere", "https://evil.example/b2.webp"),
      gif("c3", "lookalike", "https://media1.giphy.com.evil.example/c3.webp"),
      gif("d4", "fine", "https://i.giphy.com/d4/200w.webp"),
    ],
  });
  assert.deepEqual(tiles.map((t) => t.id), ["d4"]);
});

test("an id that isn't letters and digits is skipped", () => {
  const tiles = giphy().giphyTiles({ data: [gif("../x", "bad", "https://media1.giphy.com/x.webp")] });
  assert.deepEqual(tiles, []);
});

test("an empty, missing or error reply is no tiles", () => {
  const { giphyTiles } = giphy();
  assert.deepEqual(giphyTiles({ data: [] }), []);
  assert.deepEqual(giphyTiles({ meta: { status: 401 } }), []);
  assert.deepEqual(giphyTiles(null), []);
});

test("a title is never empty: it falls back to GIF", () => {
  const tiles = giphy().giphyTiles({ data: [gif("abc", "", "https://media1.giphy.com/abc.webp")] });
  assert.equal(tiles[0].alt, "GIF");
});

test("the search URL asks for rating g, 24 results, and encodes the words", () => {
  const u = new URL(giphy().giphySearchURL("k3y", "shoes & socks"));
  assert.equal(u.origin + u.pathname, "https://api.giphy.com/v1/gifs/search");
  assert.equal(u.searchParams.get("api_key"), "k3y");
  assert.equal(u.searchParams.get("q"), "shoes & socks");
  assert.equal(u.searchParams.get("rating"), "g");
  assert.equal(u.searchParams.get("limit"), "24");
});

test("the search words are cut to Giphy's 50 characters", () => {
  const u = new URL(giphy().giphySearchURL("k", "x".repeat(80)));
  assert.equal(u.searchParams.get("q").length, 50);
});

test("an animated countdown is labelled with 🎞, and GIF when there's no purpose", () => {
  const { lockLabel } = lock();
  assert.equal(lockLabel({ kind: "countdown", purpose: "Shoes on", image: "0123456789abcdef", animated: true, minutes: 30 }), "⏳ 🎞 Shoes on");
  assert.equal(lockLabel({ kind: "countdown", image: "0123456789abcdef", animated: true, minutes: 10 }), "⏳ 🎞 GIF");
  assert.equal(lockLabel({ kind: "countdown", image: "0123456789abcdef", minutes: 10 }), "⏳ 🖼 picture");
});
