const YTDLP_SITES = [
  { match: /(youtube\.com\/(watch|shorts|live)|youtu\.be\/)/i, label: "YouTube" },
  { match: /twitch\.tv\//i, label: "Twitch" },
  { match: /vimeo\.com\//i, label: "Vimeo" },
  { match: /(x\.com|twitter\.com)\/.*\/status\//i, label: "X / Twitter" },
  { match: /reddit\.com\/r\//i, label: "Reddit" },
  { match: /instagram\.com\/(reel|p)\//i, label: "Instagram" },
  { match: /tiktok\.com\//i, label: "TikTok" },
  { match: /soundcloud\.com\//i, label: "SoundCloud" }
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
  return GENERIC_TITLES.has(t) || /^https?:\/\//i.test(t);
}

function resolveDisplayTitle(itemTitle, tabTitle) {
  const t1 = (itemTitle || "").trim();
  if (!isGenericTitle(t1)) return t1;
  const t2 = (tabTitle || "").trim();
  if (!isGenericTitle(t2)) return t2;
  return t1 || t2 || "Video";
}

function detectYtDlpSite(url) {
  for (const s of YTDLP_SITES) {
    if (s.match.test(url || "")) return s.label;
  }
  return null;
}

function formatSize(bytes, estimated = false) {
  if (!bytes || bytes <= 0) return "";
  const units = ["B", "KB", "MB", "GB"];
  let i = 0;
  let val = bytes;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${estimated ? "~" : ""}${val.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function formatDuration(sec) {
  if (!sec || sec <= 0) return "";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = Math.floor(sec % 60);
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  return `${m}:${String(s).padStart(2, "0")}`;
}

function safeHost(url) {
  try {
    return new URL(url).hostname;
  } catch {
    return "";
  }
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined && text !== null) node.textContent = text;
  return node;
}

async function sendDownload(payload, buttonEl) {
  const orig = buttonEl.textContent;
  buttonEl.disabled = true;
  buttonEl.textContent = "Sending...";
  try {
    await browser.runtime.sendMessage({
      type: "SEND_TO_VELT",
      payload
    });
    buttonEl.classList.add("sent");
    buttonEl.textContent = "Sent ✓";
  } catch {
    buttonEl.textContent = "Open Velt first";
    setTimeout(() => {
      buttonEl.textContent = orig;
      buttonEl.disabled = false;
    }, 2000);
  }
}

async function sendInspect(url, buttonEl) {
  const orig = buttonEl.textContent;
  buttonEl.disabled = true;
  buttonEl.textContent = "Opening...";
  try {
    await browser.runtime.sendMessage({
      type: "INSPECT_IN_VELT",
      url
    });
    buttonEl.classList.add("sent");
    buttonEl.textContent = "Opened in Velt ✓";
  } catch {
    buttonEl.textContent = "Open Velt first";
    setTimeout(() => {
      buttonEl.textContent = orig;
      buttonEl.disabled = false;
    }, 2000);
  }
}

function buildYtDlpCard(activeTab, siteLabel) {
  const cleanTitle = (activeTab.title || "Video").replace(/\s*-\s*YouTube$/i, "");
  const card = el("div", "card");

  const top = el("div", "card-top");
  const badges = el("div", "badges");
  badges.appendChild(el("span", "badge ytdlp", siteLabel));
  badges.appendChild(el("span", "badge playing", "Ready"));
  top.appendChild(badges);
  top.appendChild(el("span", "size", "8K / 4K / MP3"));
  card.appendChild(top);

  const name = el("div", "name", cleanTitle);
  name.title = cleanTitle;
  card.appendChild(name);
  card.appendChild(el("div", "host", safeHost(activeTab.url)));

  const actions = el("div", "actions");
  const pickBtn = el("button", "btn", "Pick Quality in Velt");
  pickBtn.addEventListener("click", () => sendInspect(activeTab.url, pickBtn));

  const bestBtn = el("button", "btn btn-variant", "Best");
  bestBtn.addEventListener("click", () => {
    sendDownload(
      {
        url: activeTab.url,
        filename: cleanTitle,
        headers: {},
        engine: "ytdlp",
        audioOnly: false,
        quality: "best",
        formatId: ""
      },
      bestBtn
    );
  });

  const mp3Btn = el("button", "btn btn-variant", "MP3");
  mp3Btn.addEventListener("click", () => {
    sendDownload(
      {
        url: activeTab.url,
        filename: cleanTitle,
        headers: {},
        engine: "ytdlp",
        audioOnly: true,
        quality: "best",
        formatId: ""
      },
      mp3Btn
    );
  });

  actions.appendChild(pickBtn);
  actions.appendChild(bestBtn);
  actions.appendChild(mp3Btn);
  card.appendChild(actions);
  return card;
}

function buildStreamCard(item, activeTab) {
  const title = resolveDisplayTitle(item.title, activeTab.title);
  const host = safeHost(item.url);
  const sz = formatSize(item.size, item.sizeEstimated);
  const dur = formatDuration(item.duration);
  const rightMeta = [sz, dur].filter(Boolean).join(" · ") || (item.type === "HLS" ? "HLS Stream" : "Size unknown");

  const card = el("div", "card");

  const top = el("div", "card-top");
  const badges = el("div", "badges");
  badges.appendChild(el("span", `badge${item.type === "HLS" ? " hls" : ""}`, item.type));
  if (item.fromVisibleDom) {
    badges.appendChild(el("span", "badge playing", "Playing"));
  }
  top.appendChild(badges);
  top.appendChild(el("span", "size", rightMeta));
  card.appendChild(top);

  const name = el("div", "name", title);
  name.title = title;
  card.appendChild(name);

  const hostEl = el("div", "host", host);
  hostEl.title = item.url;
  card.appendChild(hostEl);

  const actions = el("div", "actions");
  const engine = item.type === "HLS" ? "hls" : "direct";

  const mainBtn = el("button", "btn", "Download in Velt");
  mainBtn.addEventListener("click", () => {
    const targetUrl =
      item.type === "HLS" && item.variants && item.variants.length > 0
        ? item.variants[0].url
        : item.url;
    sendDownload(
      {
        url: targetUrl,
        filename: `${title}.mp4`,
        headers: item.headers || { Referer: activeTab.url },
        engine,
        audioOnly: false,
        quality: "best",
        formatId: ""
      },
      mainBtn
    );
  });
  actions.appendChild(mainBtn);

  for (const v of (item.variants || []).slice(0, 4)) {
    const vBtn = el("button", "btn btn-variant", v.label);
    vBtn.addEventListener("click", () => {
      sendDownload(
        {
          url: v.url,
          filename: `${title}_${v.label}.mp4`,
          headers: item.headers || { Referer: activeTab.url },
          engine,
          audioOnly: false,
          quality: "best",
          formatId: ""
        },
        vBtn
      );
    });
    actions.appendChild(vBtn);
  }

  card.appendChild(actions);
  return card;
}

async function init() {
  const statusEl = document.getElementById("veltStatus");
  const ping = await browser.runtime.sendMessage({ type: "PING_VELT" });
  if (ping && ping.connected) {
    statusEl.textContent = "Velt Connected";
    statusEl.classList.add("ok");
  } else {
    statusEl.textContent = "Velt Offline";
    statusEl.classList.add("off");
  }

  const tabs = await browser.tabs.query({ active: true, currentWindow: true });
  const activeTab = tabs[0];
  if (!activeTab) return;

  document.getElementById("btnDownloadPage").addEventListener("click", (e) => {
    sendInspect(activeTab.url, e.currentTarget);
  });

  const res = await browser.runtime.sendMessage({
    type: "GET_TAB_MEDIA",
    tabId: activeTab.id
  });
  const list = (res && res.media) || [];
  const container = document.getElementById("mediaList");
  container.replaceChildren();

  const ytSite = detectYtDlpSite(activeTab.url);
  if (ytSite) {
    container.appendChild(buildYtDlpCard(activeTab, ytSite));
  }

  if (list.length === 0 && !ytSite) {
    const empty = el("div", "empty");
    empty.appendChild(document.createTextNode("No streams detected on this tab yet."));
    empty.appendChild(document.createElement("br"));
    empty.appendChild(document.createTextNode("Press "));
    const strong = el("strong", "", "Play");
    empty.appendChild(strong);
    empty.appendChild(document.createTextNode(" on the video and reopen this popup."));
    container.appendChild(empty);
    return;
  }

  for (const item of list) {
    container.appendChild(buildStreamCard(item, activeTab));
  }
}

init();
