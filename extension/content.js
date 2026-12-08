function isElementVisible(el) {
  const target = el.tagName === "SOURCE" ? (el.closest("video, audio") || el) : el;
  if (target.tagName === "AUDIO") return true;

  const style = window.getComputedStyle(target);
  if (
    style.display === "none" ||
    style.visibility === "hidden" ||
    parseFloat(style.opacity) === 0
  ) {
    return false;
  }

  const rect = target.getBoundingClientRect();
  return rect.width > 0 && rect.height > 0;
}

function scanPageForMedia() {
  const seen = new Set();
  const found = [];
  const isTopFrame = window === window.top;
  const frameTitle = (document.title || "").trim();
  const mediaElements = document.querySelectorAll("video, audio, video source, audio source");

  mediaElements.forEach((el) => {
    const src = el.currentSrc || el.src;
    if (!src || src.startsWith("blob:") || src.startsWith("data:") || seen.has(src)) {
      return;
    }
    if (!isElementVisible(el)) {
      return;
    }

    seen.add(src);
    found.push({
      url: src,
      title: isTopFrame ? frameTitle : "",
      isTopFrame,
      visible: true
    });
  });

  if (found.length > 0) {
    browser.runtime.sendMessage({
      type: "DOM_MEDIA_FOUND",
      media: found
    }).catch(() => {});
  }
}

let scanTimer = null;
function scheduleScan() {
  if (scanTimer) clearTimeout(scanTimer);
  scanTimer = setTimeout(scanPageForMedia, 150);
}

scanPageForMedia();

const observer = new MutationObserver(scheduleScan);
observer.observe(document.documentElement, {
  childList: true,
  subtree: true,
  attributes: true,
  attributeFilter: ["src"]
});

for (const evt of ["loadstart", "loadedmetadata", "play", "playing"]) {
  document.addEventListener(evt, scheduleScan, true);
}
