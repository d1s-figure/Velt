const VELT_BRIDGE = "http://127.0.0.1:47391";
const tabMediaMap = new Map();
const tabVariantChildren = new Map();
const requestHeadersCache = new Map();

const MEDIA_EXTENSIONS = /\.(mp4|webm|mkv|m4v|mov|flv|mp3|m4a|aac|ogg|m3u8|mpd)(\?.*)?$/i;
const IGNORED_SEGMENTS = /\.(ts|m4s|cmfv|cmfa)(\?.*)?$/i;
const MEDIA_MIMES = [
  "video/",
  "audio/",
  "application/vnd.apple.mpegurl",
  "application/x-mpegurl",
  "application/dash+xml"
];

const GENERIC_TITLES = new Set([
  "",
  "video",
  "player",
  "video player",
  "embed",
  "embed player",
  "iframe",
  "stream",
  "media",
  "untitled",
  "loading",
  "loading..."
]);

function isGenericTitle(title) {
  const t = (title || "").trim().toLowerCase();
  if (GENERIC_TITLES.has(t)) return true;
  if (/^https?:\/\//i.test(t)) return true;
  return false;
}

function pickBestTitle(...candidates) {
  for (const c of candidates) {
    const trimmed = (c || "").trim();
    if (!isGenericTitle(trimmed)) {
      return trimmed;
    }
  }
  return "";
}

function isKnownAdMedia(url, pageUrl = "") {
  try {
    const u = new URL(url);
    const ref = (pageUrl || "").toLowerCase();
    if (
      ref.includes("lonefun.com") &&
      u.hostname.endsWith("xtreamwet.com") &&
      /\/[a-f0-9]{16,}\.mp4$/i.test(u.pathname)
    ) {
      return true;
    }
  } catch {}
  return false;
}

function getTabMedia(tabId) {
  if (!tabMediaMap.has(tabId)) {
    tabMediaMap.set(tabId, new Map());
  }
  return tabMediaMap.get(tabId);
}

function getVariantChildren(tabId) {
  if (!tabVariantChildren.has(tabId)) {
    tabVariantChildren.set(tabId, new Set());
  }
  return tabVariantChildren.get(tabId);
}

function updateBadge(tabId) {
  if (tabId < 0) return;
  const mediaList = tabMediaMap.get(tabId);
  const count = mediaList ? mediaList.size : 0;
  browser.action.setBadgeText({
    text: count > 0 ? String(count) : "",
    tabId
  });
  browser.action.setBadgeBackgroundColor({
    color: "#3b82f6",
    tabId
  });
}

// 1. Capture outgoing request headers
browser.webRequest.onSendHeaders.addListener(
  (details) => {
    if (details.tabId < 0) return;
    const headers = {};
    for (const h of details.requestHeaders || []) {
      const name = h.name.toLowerCase();
      if (["referer", "cookie", "origin", "authorization", "accept-language", "user-agent"].includes(name)) {
        headers[h.name] = h.value;
      }
    }
    if (!headers["Referer"] && !headers["referer"] && details.documentUrl) {
      headers["Referer"] = details.documentUrl;
    }
    requestHeadersCache.set(details.requestId, headers);
  },
  { urls: ["<all_urls>"] },
  ["requestHeaders"]
);

// 2. Inspect response headers (with Content-Range parsing & HLS variant deduplication)
browser.webRequest.onHeadersReceived.addListener(
  async (details) => {
    const { tabId, url, responseHeaders, requestId } = details;
    if (tabId < 0 || url.startsWith("blob:") || url.startsWith("data:")) return;

    const cleanUrl = url.split("#")[0].split("?")[0];
    if (IGNORED_SEGMENTS.test(cleanUrl)) {
      requestHeadersCache.delete(requestId);
      return;
    }

    // Skip duplicate HLS child variant playlists already merged into a Master Playlist card
    if (getVariantChildren(tabId).has(url)) {
      requestHeadersCache.delete(requestId);
      return;
    }

    let contentType = "";
    let contentLength = null;
    let totalRangeSize = null;

    for (const h of responseHeaders || []) {
      const name = h.name.toLowerCase();
      if (name === "content-type") contentType = h.value.toLowerCase();
      if (name === "content-length") {
        const parsed = parseInt(h.value, 10);
        if (!Number.isNaN(parsed)) contentLength = parsed;
      }
      if (name === "content-range") {
        const match = h.value.match(/\/(\d+)\s*$/);
        if (match) {
          const parsedTotal = parseInt(match[1], 10);
          if (!Number.isNaN(parsedTotal)) totalRangeSize = parsedTotal;
        }
      }
    }

    if (contentType.includes("mp2t")) {
      requestHeadersCache.delete(requestId);
      return;
    }

    const isMimeMatch = MEDIA_MIMES.some((m) => contentType.includes(m));
    const isExtMatch = MEDIA_EXTENSIONS.test(cleanUrl);
    if (!isMimeMatch && !isExtMatch) {
      requestHeadersCache.delete(requestId);
      return;
    }

    const isHLS = contentType.includes("mpegurl") || /\.m3u8(\?|$)/i.test(url);
    const isDASH = contentType.includes("dash+xml") || /\.mpd(\?|$)/i.test(url);
    const effectiveSize = totalRangeSize !== null ? totalRangeSize : contentLength;

    if (!isHLS && !isDASH && effectiveSize !== null && effectiveSize < 15360) {
      requestHeadersCache.delete(requestId);
      return;
    }

    const savedHeaders = requestHeadersCache.get(requestId) || {};
    requestHeadersCache.delete(requestId);

    const pageRef = details.documentUrl || savedHeaders["Referer"] || savedHeaders["referer"] || "";
    if (isKnownAdMedia(url, pageRef)) {
      return;
    }

    const streamType = isHLS ? "HLS" : isDASH ? "DASH" : "Direct";
    const mediaStore = getTabMedia(tabId);

    if (!mediaStore.has(url)) {
      let tabTitle = "";
      try {
        const tab = await browser.tabs.get(tabId);
        tabTitle = pickBestTitle(tab.title);
      } catch {}

      const item = {
        id: crypto.randomUUID(),
        url,
        type: streamType,
        contentType: contentType.split(";")[0] || "video/mp4",
        size: isHLS ? null : effectiveSize,
        duration: null,
        headers: savedHeaders,
        variants: [],
        timestamp: Date.now(),
        title: tabTitle,
        fromVisibleDom: false
      };

      mediaStore.set(url, item);
      updateBadge(tabId);

      if (isHLS) {
        parseHlsInfo(tabId, item).catch(() => {});
      }
    } else {
      const existing = mediaStore.get(url);
      if (!isHLS && effectiveSize !== null && (existing.size === null || effectiveSize > existing.size)) {
        existing.size = effectiveSize;
      }
      if (Object.keys(savedHeaders).length > 0) {
        existing.headers = { ...existing.headers, ...savedHeaders };
      }
      if (contentType) {
        existing.contentType = contentType.split(";")[0];
      }
      if (isGenericTitle(existing.title)) {
        try {
          const tab = await browser.tabs.get(tabId);
          const better = pickBestTitle(tab.title);
          if (better) existing.title = better;
        } catch {}
      }
    }
  },
  { urls: ["<all_urls>"] },
  ["responseHeaders"]
);

function parsePlaylistDuration(text) {
  let total = 0;
  const regex = /#EXTINF:\s*([\d.]+)/gi;
  let m;
  while ((m = regex.exec(text)) !== null) {
    total += parseFloat(m[1]) || 0;
  }
  return total > 0 ? Math.round(total) : null;
}

async function parseHlsInfo(tabId, item) {
  const response = await fetch(item.url, { credentials: "include" });
  if (!response.ok) return;
  const text = await response.text();

  // Case 1: Media Playlist directly (no master #EXT-X-STREAM-INF)
  if (!text.includes("#EXT-X-STREAM-INF")) {
    const dur = parsePlaylistDuration(text);
    if (dur) item.duration = dur;
    return;
  }

  // Case 2: Master Playlist — extract variants & deduplicate child variant cards
  const lines = text.split(/\r?\n/);
  const variants = [];
  const children = getVariantChildren(tabId);
  const mediaStore = getTabMedia(tabId);

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    if (line.startsWith("#EXT-X-STREAM-INF:")) {
      const resMatch = line.match(/RESOLUTION=(\d+x\d+)/i);
      const bwMatch = line.match(/BANDWIDTH=(\d+)/i);
      const bw = bwMatch ? parseInt(bwMatch[1], 10) : 0;

      let nextIdx = i + 1;
      while (nextIdx < lines.length && (!lines[nextIdx].trim() || lines[nextIdx].trim().startsWith("#"))) {
        nextIdx++;
      }
      if (nextIdx < lines.length) {
        const variantUrl = new URL(lines[nextIdx].trim(), item.url).href;
        let label = "Auto";
        if (resMatch) {
          const height = resMatch[1].split("x")[1];
          label = height ? `${height}p` : resMatch[1];
        } else if (bw) {
          label = `${Math.round(bw / 1000)}k`;
        }
        variants.push({
          label,
          resolution: resMatch ? resMatch[1] : "Auto",
          bwValue: bw,
          url: variantUrl
        });

        // Deduplicate: remember child URL and remove any already-captured duplicate card
        children.add(variantUrl);
        if (mediaStore.has(variantUrl) && variantUrl !== item.url) {
          const child = mediaStore.get(variantUrl);
          if (child.headers && Object.keys(child.headers).length > 0) {
            item.headers = { ...item.headers, ...child.headers };
          }
          mediaStore.delete(variantUrl);
        }
      }
    }
  }

  variants.sort((a, b) => b.bwValue - a.bwValue);
  item.variants = variants;
  updateBadge(tabId);

  // Estimate duration + total file size from the top variant playlist
  if (variants.length > 0) {
    try {
      const vResp = await fetch(variants[0].url, { credentials: "include" });
      if (vResp.ok) {
        const vText = await vResp.text();
        const dur = parsePlaylistDuration(vText);
        if (dur) {
          item.duration = dur;
          if (variants[0].bwValue > 0) {
            item.size = Math.round((variants[0].bwValue / 8) * dur);
            item.sizeEstimated = true;
          }
        }
      }
    } catch {}
  }
}

async function probeSizeIfMissing(item) {
  if (item.size !== null || item.type === "HLS" || item.type === "DASH") return;
  try {
    const resp = await fetch(item.url, {
      method: "GET",
      headers: { Range: "bytes=0-0" },
      credentials: "include"
    });
    const cr = resp.headers.get("content-range") || "";
    const m = cr.match(/\/(\d+)\s*$/);
    if (m) {
      item.size = parseInt(m[1], 10);
    } else {
      const cl = resp.headers.get("content-length");
      if (cl && resp.status === 200) item.size = parseInt(cl, 10);
    }
  } catch {}
}

browser.tabs.onRemoved.addListener((tabId) => {
  tabMediaMap.delete(tabId);
  tabVariantChildren.delete(tabId);
});

browser.tabs.onUpdated.addListener((tabId, changeInfo) => {
  if (changeInfo.status === "loading") {
    tabMediaMap.delete(tabId);
    tabVariantChildren.delete(tabId);
    updateBadge(tabId);
    return;
  }

  // If the page sets its real title after the video started loading (common on SPAs),
  // backfill any captured streams that still have an empty or generic title.
  if (changeInfo.title && !isGenericTitle(changeInfo.title)) {
    const store = tabMediaMap.get(tabId);
    if (store) {
      const clean = changeInfo.title.trim();
      for (const item of store.values()) {
        if (isGenericTitle(item.title)) {
          item.title = clean;
        }
      }
    }
  }
});

async function pingVelt() {
  try {
    const resp = await fetch(`${VELT_BRIDGE}/ping`);
    if (!resp.ok) return { connected: false };
    const data = await resp.json();
    return { connected: !!data.ok, version: data.version || "2.1" };
  } catch {
    return { connected: false };
  }
}

async function sendToVelt(payload) {
  const resp = await fetch(`${VELT_BRIDGE}/download`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload)
  });
  if (!resp.ok) {
    throw new Error(`Velt returned HTTP ${resp.status}`);
  }
  return resp.json();
}

async function inspectInVelt(url) {
  const resp = await fetch(`${VELT_BRIDGE}/inspect`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url })
  });
  if (!resp.ok) {
    throw new Error(`Velt returned HTTP ${resp.status}`);
  }
  return resp.json();
}

browser.runtime.onMessage.addListener((msg, sender) => {
  if (msg.type === "DOM_MEDIA_FOUND" && sender.tab) {
    const tabId = sender.tab.id;
    const tabUrl = sender.tab.url || "";
    const tabTitle = sender.tab.title || "";
    const mediaStore = getTabMedia(tabId);
    const children = getVariantChildren(tabId);

    for (const m of msg.media) {
      if (isKnownAdMedia(m.url, tabUrl) || children.has(m.url)) continue;
      // Always prefer the real top-level tab title over an embedded iframe's empty/generic title
      const bestTitle = pickBestTitle(m.isTopFrame ? m.title : "", tabTitle, m.title);

      if (!mediaStore.has(m.url)) {
        const item = {
          id: crypto.randomUUID(),
          url: m.url,
          type: m.url.includes(".m3u8") ? "HLS" : "Direct",
          contentType: "video/mp4",
          size: null,
          duration: null,
          headers: { Referer: tabUrl },
          variants: [],
          timestamp: Date.now(),
          title: bestTitle,
          fromVisibleDom: !!m.visible
        };
        mediaStore.set(m.url, item);
        probeSizeIfMissing(item).catch(() => {});
      } else {
        const existing = mediaStore.get(m.url);
        if (m.visible) existing.fromVisibleDom = true;
        if (isGenericTitle(existing.title) && bestTitle) {
          existing.title = bestTitle;
        }
      }
    }
    updateBadge(tabId);
    return Promise.resolve({ ok: true });
  }

  if (msg.type === "GET_TAB_MEDIA") {
    const store = tabMediaMap.get(msg.tabId);
    const list = store ? Array.from(store.values()) : [];
    list.sort((a, b) => {
      // Rank largest/main video first so small pre-roll ads don't sit above the main video
      const sizeDiff = (b.size || 0) - (a.size || 0);
      if (sizeDiff !== 0) return sizeDiff;
      if (!!b.fromVisibleDom !== !!a.fromVisibleDom) {
        return b.fromVisibleDom ? 1 : -1;
      }
      return (b.timestamp || 0) - (a.timestamp || 0);
    });
    return Promise.resolve({ media: list });
  }

  if (msg.type === "PING_VELT") {
    return pingVelt();
  }

  if (msg.type === "SEND_TO_VELT") {
    return sendToVelt(msg.payload);
  }

  if (msg.type === "INSPECT_IN_VELT") {
    return inspectInVelt(msg.url);
  }
});
