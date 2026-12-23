// Feature 22: search Giphy from the browser (Giphy requires search from the
// client) for an animated GIF on the TV's countdown lock. The server then
// fetches the chosen GIF by its id, so only ids leave this page.
(function () {
  "use strict";

  var GIPHY_ID = /^[A-Za-z0-9]{1,40}$/;

  // Only Giphy's own https hosts are shown, as the server only fetches from them.
  function onGiphy(src) {
    try {
      var u = new URL(src);
      return u.protocol === "https:" && (u.hostname === "giphy.com" || /\.giphy\.com$/.test(u.hostname));
    } catch (e) {
      return false;
    }
  }

  // A search reply → [{id, src, alt}], the 200 px WebP previews for the grid.
  function giphyTiles(reply) {
    var data = (reply && Array.isArray(reply.data)) ? reply.data : [];
    var tiles = [];
    data.forEach(function (g) {
      var fw = g && g.images && g.images.fixed_width;
      var src = fw && fw.webp;
      if (!src || !onGiphy(src) || !GIPHY_ID.test(g.id || "")) return;
      tiles.push({ id: g.id, src: src, alt: (g.title || "").trim() || "GIF" });
    });
    return tiles;
  }

  // Rating g only (the TVs are the children's); 24 for a 3-column grid; Giphy
  // takes at most 50 characters.
  function giphySearchURL(key, words) {
    var q = new URLSearchParams({ api_key: key, q: String(words).slice(0, 50), limit: "24", rating: "g", lang: "en" });
    return "https://api.giphy.com/v1/gifs/search?" + q.toString();
  }

  window.giphyTiles = giphyTiles;
  window.giphySearchURL = giphySearchURL;
})();
