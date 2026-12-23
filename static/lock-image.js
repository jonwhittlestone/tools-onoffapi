// Feature 21: a countdown lock shows a purpose, a picture or both. Pure
// helpers the dashboard uses before it sends anything; the server checks too.
(function () {
  "use strict";

  function isCountdown(ls) {
    return !!ls && ls.kind === "countdown";
  }

  function hasPurpose(ls) {
    return !!(ls.purpose && ls.purpose.trim());
  }

  // The message to show, or null when the lock screen can be sent.
  function lockScreenProblem(ls) {
    if (!isCountdown(ls) || hasPurpose(ls) || ls.image) return null;
    return "Give the countdown a purpose or a picture.";
  }

  // How a countdown lock reads in the dashboard: "⏳ Bath time",
  // "⏳ 🖼 Shoes on", or "⏳ 🖼 picture" when there's no purpose.
  function lockLabel(ls) {
    var words = hasPurpose(ls) ? ls.purpose.trim() : "picture";
    return "⏳ " + (ls.image ? "🖼 " : "") + words;
  }

  window.lockScreenProblem = lockScreenProblem;
  window.lockLabel = lockLabel;
})();
