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
  // "⏳ 🖼 Shoes on", or "⏳ 🖼 picture" when there's no purpose; a Giphy
  // GIF (Feature 22) is "⏳ 🎞 Shoes on" or "⏳ 🎞 GIF".
  function lockLabel(ls) {
    var animated = !!(ls.image && ls.animated);
    var words = hasPurpose(ls) ? ls.purpose.trim() : (animated ? "GIF" : "picture");
    return "⏳ " + (ls.image ? (animated ? "🎞 " : "🖼 ") : "") + words;
  }

  // Feature 23: ", then 🔓" when a countdown unlocks the TV at zero; nothing when it
  // stays locked (the default) or for the default lock, which has no countdown.
  function thenLabel(ls) {
    return ls && ls.kind === "countdown" && ls.then === "unlock" ? ", then 🔓" : "";
  }

  // Feature 24: one second of the live preview, as the TV draws it: whole minutes rounded
  // up (the app's shownMinutes), "minute" at 1, and the ring's share left (Ring.sweep).
  function previewFrame(secsLeft, minutes) {
    var s = Math.max(0, secsLeft), m = Math.ceil(s / 60);
    return { number: String(m), unit: m === 1 ? "minute" : "minutes", sweep: Math.min(1, s / (minutes * 60)) };
  }

  window.previewFrame = previewFrame;
  window.thenLabel = thenLabel;
  window.lockScreenProblem = lockScreenProblem;
  window.lockLabel = lockLabel;
})();
