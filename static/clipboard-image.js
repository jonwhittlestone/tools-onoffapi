// Pick an image off a paste event. Copied from tools-randoread (main-randoread.md
// 05.08) for Feature 21: pasting an image while a countdown's fields are open
// attaches it as the lock's picture, the same as choosing one with 📎.
//
// clipboardData is a DataTransfer. Browsers expose a pasted image in
// .files, and/or as an .items entry with kind "file" (getAsFile() turns it
// into a File). Checking both covers browsers that fill only one of them.
// Returns null when there is no image, so the caller lets the browser's
// normal text paste go ahead.
(function () {
  "use strict";

  function isImage(file) {
    return !!file && /^image\//.test(file.type || "");
  }

  function imageFromClipboard(clipboardData) {
    if (!clipboardData) return null;

    var files = Array.prototype.slice.call(clipboardData.files || []);
    for (var i = 0; i < files.length; i++) {
      if (isImage(files[i])) return files[i];
    }

    var items = Array.prototype.slice.call(clipboardData.items || []);
    for (var j = 0; j < items.length; j++) {
      if (items[j].kind !== "file") continue;
      var file = items[j].getAsFile();
      if (isImage(file)) return file;
    }

    return null;
  }

  window.imageFromClipboard = imageFromClipboard;
})();
