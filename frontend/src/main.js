import veltLogo from "./assets/images/velt-logo.png";
import "./style.css";
import {
  ProbeURL,
  StartDownload,
  CancelDownload,
  RemoveTask,
  ListTasks,
  GetSettings,
  SaveSettings,
  ChooseDownloadDir,
  OpenInExplorer,
  OpenDownloadFolder,
  GetToolStatus,
  UpdateYtDlp
} from "../wailsjs/go/main/App";
import { EventsOn, BrowserOpenURL } from "../wailsjs/runtime/runtime";

const state = {
  tasks: new Map(),
  knownIds: new Set(),
  filter: "all",
  settings: { downloadDir: "", connections: 8, hlsWorkers: 6 },
  tools: { ffmpeg: "", ytdlp: "" },
  probe: null
};

const ICONS = {
  github: `<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 0.5C5.37 0.5 0 5.87 0 12.5c0 5.3 3.44 9.8 8.2 11.39.6.11.82-.26.82-.58 0-.29-.01-1.05-.02-2.06-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.21.09 1.85 1.24 1.85 1.24 1.07 1.84 2.81 1.31 3.5 1 .11-.78.42-1.31.76-1.61-2.66-.3-5.47-1.33-5.47-5.93 0-1.31.47-2.38 1.24-3.22-.12-.3-.54-1.52.12-3.17 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 6.01 0c2.29-1.55 3.3-1.23 3.3-1.23.66 1.65.24 2.87.12 3.17.77.84 1.24 1.91 1.24 3.22 0 4.61-2.81 5.62-5.49 5.92.43.37.82 1.1.82 2.22 0 1.6-.01 2.89-.01 3.28 0 .32.22.7.83.58C20.57 22.3 24 17.8 24 12.5 24 5.87 18.63 0.5 12 0.5z"/></svg>`,
  settings: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`,
  link: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>`,
  sliders: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>`,
  download: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>`,
  folder: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`,
  trash: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>`,
  close: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`,
  stop: `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="6" width="12" height="12" rx="2.5"/></svg>`,
  refresh: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>`
};

function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return "";
  const units = ["B", "KB", "MB", "GB"];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(idx === 0 ? 0 : 1)} ${units[idx]}`;
}

function formatSpeed(bps) {
  if (!bps || bps <= 0) return "";
  return `${formatBytes(bps)}/s`;
}

function formatETA(sec) {
  if (sec === undefined || sec === null || sec < 0) return "";
  if (sec < 60) return `${sec}s left`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}m ${s}s left`;
}

function formatDuration(sec) {
  if (!sec || sec <= 0) return "";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = Math.floor(sec % 60);
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  return `${m}:${String(s).padStart(2, "0")}`;
}

function isDirectOrHLS(url) {
  const u = (url || "").toLowerCase();
  return /\.(mp4|webm|mkv|m3u8|mpd)(\?|$)/i.test(u);
}

function escapeHtml(str) {
  return String(str || "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function shortenPath(p) {
  if (!p) return "";
  const parts = p.split(/[\\/]/).filter(Boolean);
  if (parts.length <= 2) return p;
  return parts.slice(-2).join("\\");
}

let toastTimer = null;
function showToast(msg) {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = msg;
  el.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 2800);
}

let bridgePulseTimer = null;
function pulseBridgePill() {
  const pill = document.getElementById("bridgePill");
  if (!pill) return;
  pill.classList.remove("pulse");
  void pill.offsetWidth;
  pill.classList.add("pulse");
  clearTimeout(bridgePulseTimer);
  bridgePulseTimer = setTimeout(() => pill.classList.remove("pulse"), 1400);
}

function renderShell() {
  document.querySelector("#app").innerHTML = `
    <div class="shell">
      <header class="topbar">
        <div class="brand">
          <div class="logo-wrap">
            <img class="logo-img" src="${veltLogo}" alt="Velt" />
          </div>
          <div class="brand-text">
            <div class="brand-title">Velt</div>
            <div class="brand-sub">All-in-one Video Downloader</div>
          </div>
        </div>
        <div class="top-actions">
          <span class="pill" id="bridgePill" title="Firefox extension listens on 127.0.0.1:47391">
            <span class="dot"></span>
            Bridge Active
          </span>
          <button type="button" class="btn github-btn" id="btnGithub" title="Open Velt on GitHub" aria-label="GitHub">
            ${ICONS.github}
          </button>
          <button class="btn btn-topbar" id="btnSettings" title="Settings">
            ${ICONS.settings}
            <span>Settings</span>
          </button>
        </div>
      </header>

      <form class="command-bar" id="downloadForm">
        <span class="command-icon">${ICONS.link}</span>
        <input
          type="text"
          id="urlInput"
          class="command-input"
          placeholder="Paste a YouTube, HLS (.m3u8), or direct video URL — or capture from Firefox..."
          autocomplete="off"
          spellcheck="false"
        />
        <div class="command-actions">
          <button type="button" class="btn btn-ghost" id="btnFetchQualities" title="Inspect available resolutions">
            ${ICONS.sliders}
            <span>Qualities</span>
          </button>
          <button type="submit" class="btn btn-primary" id="btnQuickDownload">
            ${ICONS.download}
            <span>Download</span>
          </button>
        </div>
      </form>

      <section class="probe-card hidden" id="probeCard"></section>

      <div class="tabs-row">
        <div class="segmented" role="tablist">
          <button class="tab active" data-filter="all" role="tab">
            All <span class="tab-cnt" id="cntAll">0</span>
          </button>
          <button class="tab" data-filter="active" role="tab">
            Active <span class="tab-cnt" id="cntActive">0</span>
          </button>
          <button class="tab" data-filter="completed" role="tab">
            Completed <span class="tab-cnt" id="cntDone">0</span>
          </button>
        </div>
        <button type="button" class="folder-chip" id="folderHint" title="Open download folder">
          ${ICONS.folder}
          <span id="folderHintText"></span>
        </button>
      </div>

      <main class="task-list" id="taskList"></main>
    </div>

    <div class="modal-backdrop hidden" id="settingsModal">
      <div class="modal" role="dialog" aria-modal="true" aria-labelledby="settingsTitle">
        <div class="modal-head">
          <h2 id="settingsTitle">Settings</h2>
          <button type="button" class="icon-btn" id="btnCloseSettingsX" title="Close">${ICONS.close}</button>
        </div>

        <div class="settings-group">
          <div class="group-label">Storage</div>
          <div class="group-card">
            <div class="group-row">
              <div class="group-row-meta">
                <span class="row-title">Download Folder</span>
                <input type="text" id="setDir" class="sheet-input" readonly />
              </div>
              <button type="button" class="btn btn-subtle" id="btnBrowseDir">Browse</button>
            </div>
          </div>
        </div>

        <div class="settings-group">
          <div class="group-label">Download Engine</div>
          <div class="group-card">
            <div class="group-grid">
              <div class="group-cell">
                <label class="row-title" for="setConn">Direct MP4 Connections</label>
                <span class="row-desc">Parallel sockets (1–16)</span>
                <input type="number" id="setConn" class="sheet-input num-input" min="1" max="16" value="8" />
              </div>
              <div class="group-divider-v"></div>
              <div class="group-cell">
                <label class="row-title" for="setHls">HLS Segment Workers</label>
                <span class="row-desc">Concurrent streams (1–16)</span>
                <input type="number" id="setHls" class="sheet-input num-input" min="1" max="16" value="6" />
              </div>
            </div>
          </div>
        </div>

        <div class="settings-group">
          <div class="group-label">Bundled Tools</div>
          <div class="group-card">
            <div class="tool-box" id="toolBox">Checking tools...</div>
            <div class="update-status hidden" id="ytdlpUpdateStatus"></div>
          </div>
        </div>

        <div class="modal-foot">
          <button type="button" class="btn btn-subtle" id="btnUpdateYtdlp">
            ${ICONS.refresh}
            <span>Update yt-dlp</span>
          </button>
          <div class="modal-foot-right">
            <button type="button" class="btn btn-ghost" id="btnCloseSettings">Cancel</button>
            <button type="button" class="btn btn-primary" id="btnSaveSettings">Save</button>
          </div>
        </div>
      </div>
    </div>

    <div class="toast" id="toast"></div>
  `;

  bindEvents();
}

async function runProbe(url) {
  const card = document.getElementById("probeCard");
  const btn = document.getElementById("btnFetchQualities");
  card.classList.remove("hidden");
  card.innerHTML = `<div class="probe-loading"><span class="spinner"></span><span>Fetching available qualities for <strong>${escapeHtml(url)}</strong>...</span></div>`;
  btn.disabled = true;

  try {
    const info = await ProbeURL(url);
    state.probe = info;
    renderProbeCard(info);
  } catch (err) {
    card.innerHTML = `
      <div class="probe-head">
        <div class="probe-info">
          <div class="probe-title">Could not fetch qualities</div>
          <div class="probe-sub">${escapeHtml(err)}</div>
        </div>
        <button type="button" class="icon-btn" id="btnCloseProbe" title="Close">${ICONS.close}</button>
      </div>
    `;
    document.getElementById("btnCloseProbe").addEventListener("click", () => {
      card.classList.add("hidden");
    });
  } finally {
    btn.disabled = false;
  }
}

function renderProbeCard(info) {
  const card = document.getElementById("probeCard");
  const dur = formatDuration(info.duration);
  const metaParts = [info.uploader, dur].filter(Boolean).join(" · ");

  const chipsHtml = (info.formats || []).map((f, idx) => {
    const sz = f.sizeBytes > 0 ? `<span class="fmt-size">~${formatBytes(f.sizeBytes)}</span>` : "";
    return `
      <button type="button" class="fmt-chip ${f.audioOnly ? "audio" : ""}" data-fidx="${idx}">
        <span>${escapeHtml(f.label)}</span>
        ${sz}
      </button>
    `;
  }).join("");

  card.innerHTML = `
    <div class="probe-head">
      ${info.thumbnail ? `<img class="probe-thumb" src="${escapeHtml(info.thumbnail)}" alt="" />` : ""}
      <div class="probe-info">
        <div class="probe-title" title="${escapeHtml(info.title)}">${escapeHtml(info.title || "Video")}</div>
        <div class="probe-sub">${escapeHtml(metaParts || "Pick a quality below to download")}</div>
      </div>
      <button type="button" class="icon-btn" id="btnCloseProbe" title="Close">${ICONS.close}</button>
    </div>
    <div class="format-grid">${chipsHtml}</div>
  `;

  document.getElementById("btnCloseProbe").addEventListener("click", () => {
    card.classList.add("hidden");
    state.probe = null;
  });

  card.querySelectorAll("button[data-fidx]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const fmt = info.formats[parseInt(btn.dataset.fidx, 10)];
      if (!fmt) return;
      const req = {
        url: info.url,
        filename: info.title || "",
        headers: {},
        engine: "ytdlp",
        audioOnly: !!fmt.audioOnly,
        quality: "best",
        formatId: fmt.formatId || "",
        saveDir: ""
      };
      card.classList.add("hidden");
      state.probe = null;
      document.getElementById("urlInput").value = "";
      try {
        const task = await StartDownload(req);
        state.tasks.set(task.id, task);
        renderTasks();
      } catch (err) {
        showToast(`Error: ${err}`);
      }
    });
  });
}

function closeSettingsModal() {
  const modal = document.getElementById("settingsModal");
  if (modal) modal.classList.add("hidden");
}

function bindEvents() {
  document.getElementById("btnFetchQualities").addEventListener("click", () => {
    const url = document.getElementById("urlInput").value.trim();
    if (!url) return;
    runProbe(url);
  });

  document.getElementById("downloadForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const input = document.getElementById("urlInput");
    const url = input.value.trim();
    if (!url) return;

    if (!isDirectOrHLS(url)) {
      runProbe(url);
      return;
    }

    input.value = "";
    try {
      const task = await StartDownload({
        url,
        filename: "",
        headers: {},
        engine: "auto",
        audioOnly: false,
        quality: "best",
        formatId: "",
        saveDir: ""
      });
      state.tasks.set(task.id, task);
      renderTasks();
    } catch (err) {
      showToast(`Error: ${err}`);
    }
  });

  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      state.filter = btn.dataset.filter;
      renderTasks();
    });
  });

  document.getElementById("folderHint").addEventListener("click", () => {
    OpenDownloadFolder().catch(() => {});
  });

  document.getElementById("btnGithub").addEventListener("click", () => {
    BrowserOpenURL("https://github.com/d1s-figure/Velt");
  });

  const modal = document.getElementById("settingsModal");
  document.getElementById("btnSettings").addEventListener("click", async () => {
    const statusEl = document.getElementById("ytdlpUpdateStatus");
    if (statusEl) {
      statusEl.textContent = "";
      statusEl.className = "update-status hidden";
    }
    await refreshSettingsAndTools();
    modal.classList.remove("hidden");
  });

  document.getElementById("btnCloseSettings").addEventListener("click", closeSettingsModal);
  document.getElementById("btnCloseSettingsX").addEventListener("click", closeSettingsModal);

  modal.addEventListener("click", (e) => {
    if (e.target === modal) closeSettingsModal();
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !modal.classList.contains("hidden")) {
      closeSettingsModal();
    }
  });

  document.getElementById("btnBrowseDir").addEventListener("click", async () => {
    const dir = await ChooseDownloadDir();
    if (dir) {
      state.settings.downloadDir = dir;
      document.getElementById("setDir").value = dir;
      updateFolderHint();
    }
  });

  document.getElementById("btnSaveSettings").addEventListener("click", async () => {
    const next = {
      downloadDir: document.getElementById("setDir").value,
      connections: parseInt(document.getElementById("setConn").value, 10) || 8,
      hlsWorkers: parseInt(document.getElementById("setHls").value, 10) || 6
    };
    await SaveSettings(next);
    state.settings = next;
    updateFolderHint();
    closeSettingsModal();
    showToast("Settings saved");
  });

  document.getElementById("btnUpdateYtdlp").addEventListener("click", async () => {
    const btn = document.getElementById("btnUpdateYtdlp");
    const statusEl = document.getElementById("ytdlpUpdateStatus");
    btn.disabled = true;
    btn.innerHTML = `<span class="spinner"></span><span>Checking...</span>`;
    if (statusEl) {
      statusEl.textContent = "Checking for yt-dlp updates...";
      statusEl.className = "update-status";
    }
    try {
      const out = await UpdateYtDlp();
      const msg = out || "yt-dlp is up to date.";
      if (statusEl) {
        statusEl.textContent = msg;
        statusEl.className = "update-status success";
      }
      showToast(msg);
      await refreshSettingsAndTools();
    } catch (err) {
      const msg = `Update failed: ${err}`;
      if (statusEl) {
        statusEl.textContent = msg;
        statusEl.className = "update-status error";
      }
      showToast(msg);
    } finally {
      btn.disabled = false;
      btn.innerHTML = `${ICONS.refresh}<span>Update yt-dlp</span>`;
    }
  });
}

function updateFolderHint() {
  const chip = document.getElementById("folderHint");
  const textEl = document.getElementById("folderHintText");
  const dir = state.settings.downloadDir || "";
  if (textEl) textEl.textContent = shortenPath(dir) || dir;
  if (chip) chip.title = dir ? `Open folder: ${dir}` : "Open download folder";
}

async function refreshSettingsAndTools() {
  state.settings = await GetSettings();
  state.tools = await GetToolStatus();
  document.getElementById("setDir").value = state.settings.downloadDir || "";
  document.getElementById("setConn").value = state.settings.connections || 8;
  document.getElementById("setHls").value = state.settings.hlsWorkers || 6;

  const ffOk = Boolean(state.tools.ffmpeg);
  const ytOk = Boolean(state.tools.ytdlp);
  document.getElementById("toolBox").innerHTML = `
    <div class="tool-row">
      <div class="tool-name"><span class="tool-dot ${ffOk ? "ok" : "miss"}"></span>ffmpeg</div>
      <div class="tool-path" title="${escapeHtml(state.tools.ffmpeg || "")}">${escapeHtml(state.tools.ffmpeg || "Not found (add to Velt\\bin or PATH)")}</div>
    </div>
    <div class="tool-divider"></div>
    <div class="tool-row">
      <div class="tool-name"><span class="tool-dot ${ytOk ? "ok" : "miss"}"></span>yt-dlp</div>
      <div class="tool-path" title="${escapeHtml(state.tools.ytdlp || "")}">${escapeHtml(state.tools.ytdlp || "Not found (add to Velt\\bin or PATH)")}</div>
    </div>
  `;
  updateFolderHint();
}

function renderTasks() {
  const all = Array.from(state.tasks.values()).sort((a, b) => (b.createdAt || 0) - (a.createdAt || 0));
  const active = all.filter((t) => ["queued", "downloading", "merging"].includes(t.status));
  const done = all.filter((t) => t.status === "completed");

  document.getElementById("cntAll").textContent = String(all.length);
  document.getElementById("cntActive").textContent = String(active.length);
  document.getElementById("cntDone").textContent = String(done.length);

  let visible = all;
  if (state.filter === "active") visible = active;
  if (state.filter === "completed") visible = done;

  const container = document.getElementById("taskList");
  if (visible.length === 0) {
    const emptyTitle =
      state.filter === "active"
        ? "No active downloads"
        : state.filter === "completed"
        ? "No completed downloads yet"
        : "Ready for your next video";
    const emptySub =
      state.filter === "all"
        ? "Paste a link above or capture any stream from Velt Companion in Firefox."
        : "Switch back to All to see your other items.";
    container.innerHTML = `
      <div class="empty-state">
        <div class="empty-icon">${ICONS.download}</div>
        <h3>${emptyTitle}</h3>
        <p>${emptySub}</p>
      </div>
    `;
    return;
  }

  container.innerHTML = visible.map((t) => {
    const pct = Math.max(0, Math.min(100, t.progress || 0));
    const isRunning = ["queued", "downloading", "merging"].includes(t.status);
    const isNew = !state.knownIds.has(t.id);
    if (isNew) state.knownIds.add(t.id);

    const engineLabel =
      t.engine === "direct" && t.connections > 1
        ? `DIRECT · ${t.connections}x`
        : (t.engine || "auto").toUpperCase();

    const sizePart =
      t.totalSize > 0
        ? `${formatBytes(t.downloaded)} / ${formatBytes(t.totalSize)}`
        : t.downloaded > 0
        ? formatBytes(t.downloaded)
        : "";
    const speedPart = formatSpeed(t.speed);
    const etaPart = formatETA(t.eta);
    const rightMeta = [sizePart, speedPart, etaPart, `${pct.toFixed(1)}%`]
      .filter(Boolean)
      .join(" · ");

    return `
      <div class="task-card ${isNew ? "card-enter" : ""}" data-id="${escapeHtml(t.id)}">
        <div class="task-head">
          <div class="task-name-wrap">
            <span class="badge ${escapeHtml(t.engine)}">${escapeHtml(engineLabel)}</span>
            <span class="task-name" title="${escapeHtml(t.filename)}">${escapeHtml(t.filename)}</span>
          </div>
          <div class="task-actions">
            ${isRunning ? `<button class="icon-btn danger" data-act="cancel" data-id="${escapeHtml(t.id)}" title="Cancel download">${ICONS.stop}</button>` : ""}
            ${t.status === "completed" ? `<button class="icon-btn" data-act="open" data-path="${escapeHtml(t.filePath)}" title="Show in Explorer">${ICONS.folder}</button>` : ""}
            ${!isRunning ? `<button class="icon-btn danger" data-act="remove" data-id="${escapeHtml(t.id)}" title="Remove from list">${ICONS.trash}</button>` : ""}
          </div>
        </div>
        <div class="progress-track">
          <div class="progress-fill ${escapeHtml(t.status)} ${isRunning ? "active" : ""}" style="width: ${pct.toFixed(1)}%"></div>
        </div>
        <div class="task-meta">
          <span class="task-msg ${t.status === "failed" ? "error" : ""}" title="${escapeHtml(t.message)}">${escapeHtml(t.message)}</span>
          <span class="task-stats">${escapeHtml(rightMeta)}</span>
        </div>
      </div>
    `;
  }).join("");

  container.querySelectorAll("button[data-act]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const act = btn.dataset.act;
      if (act === "cancel") {
        await CancelDownload(btn.dataset.id);
      } else if (act === "open") {
        await OpenInExplorer(btn.dataset.path);
      } else if (act === "remove") {
        await RemoveTask(btn.dataset.id);
        state.tasks.delete(btn.dataset.id);
        state.knownIds.delete(btn.dataset.id);
        renderTasks();
      }
    });
  });
}

async function init() {
  renderShell();
  await refreshSettingsAndTools();
  const initialTasks = await ListTasks();
  for (const t of initialTasks || []) {
    state.tasks.set(t.id, t);
    state.knownIds.add(t.id);
  }
  renderTasks();

  EventsOn("download:update", (task) => {
    if (!task || !task.id) return;
    state.tasks.set(task.id, task);
    renderTasks();
  });

  EventsOn("bridge:received", () => {
    pulseBridgePill();
  });

  EventsOn("bridge:inspect", (url) => {
    if (!url) return;
    document.getElementById("urlInput").value = url;
    runProbe(url);
  });
}

init();
