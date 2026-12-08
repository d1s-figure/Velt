<div align="center">
  <img src="frontend/src/assets/images/velt-logo.png" alt="Velt Logo" width="84" height="84" />
  <h1>Velt</h1>
  <p><strong>All-in-one Video Downloader for Windows</strong></p>
  <p>A fast, lightweight desktop video downloader built with Go &amp; Wails v2, paired with a Mozilla-signed Firefox Companion extension for one-click HLS, multi-connection MP4, and YouTube downloads.</p>

  <p>
    <a href="https://github.com/d1s-figure/Velt/releases/latest"><img src="https://img.shields.io/github/v/release/d1s-figure/Velt?style=for-the-badge&color=4f46e5&label=Download" alt="Latest Release" /></a>
    <img src="https://img.shields.io/badge/Windows-10%20%2F%2011-0078D4?style=for-the-badge&logo=windows&logoColor=white" alt="Windows 10/11" />
    <img src="https://img.shields.io/badge/Go%20%2B%20Wails-v2-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go + Wails v2" />
    <img src="https://img.shields.io/badge/Firefox-MV3%20Signed-FF7139?style=for-the-badge&logo=firefox&logoColor=white" alt="Firefox MV3 Signed" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-10b981?style=for-the-badge" alt="MIT License" /></a>
  </p>

  <br />
  <img src="docs/screenshots/main.png" alt="Velt Main Window" width="92%" />
</div>

---

## Highlights

- **Three Native Download Engines in One App**
  - **Direct MP4 Engine:** Isolated per-worker TCP sockets with Firefox TLS fingerprinting, dynamic 4 MB work-stealing chunks, and automatic burst-riding socket recycling (with safe backoff on strict `401`/`403`/`429`/`503` hosts).
  - **HLS / AES-128 Engine:** Parallel segment downloading with isolated transports, adaptive header negotiation, live smoothed speed tracking, and silent FFmpeg remuxing into clean `.mp4` files.
  - **yt-dlp Integration:** Dynamic per-video quality probing (`8K`, `4K`, `2K`, `1080p`, `720p`, `Audio MP3`) with estimated file sizes, UTF-8 filename safety, and one-click in-app `yt-dlp` updates.
- **Velt Companion for Firefox (AMO-Signed MV3)**
  - Automatically detects HLS (`.m3u8`) and direct video streams on any page, forwards authenticated headers & cookies over loopback (`127.0.0.1:47391`), resolves real tab titles for embedded iframes, and sorts the largest stream first.
- **Obsidian Precision Desktop UI**
  - Seamless dark Windows 11 titlebar, Spotlight-style command bar, macOS-inspired segmented controls & grouped Settings sheet, zero-jitter tabular live stats, silent background execution (no flashing `cmd` windows), and a native Windows taskbar flash whenever Firefox sends a download.
- **100% Local & Private**
  - Zero analytics, zero telemetry, zero external servers. Extension traffic stays strictly on `127.0.0.1`.

---

## Screenshots

<table>
  <tr>
    <td width="50%" align="center">
      <strong>Dynamic Quality Picker</strong><br /><br />
      <img src="docs/screenshots/quality-picker.jpg" alt="Velt Quality Picker" width="100%" />
    </td>
    <td width="50%" align="center">
      <strong>Grouped Settings &amp; Bundled Tools</strong><br /><br />
      <img src="docs/screenshots/settings.png" alt="Velt Settings" width="100%" />
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <strong>Velt Companion Firefox Extension</strong><br /><br />
      <img src="docs/screenshots/extension.png" alt="Velt Companion Firefox Popup" width="420" />
    </td>
  </tr>
</table>

---

## Quick Install

Grab both files from the [**Latest Release**](https://github.com/d1s-figure/Velt/releases/latest):

### 1. Install the Velt Desktop App
1. Download **`Velt-Setup.exe`** from the latest release.
2. Run the installer — it installs Velt along with bundled `ffmpeg.exe` and `yt-dlp.exe` into your user directory (no admin privileges required).
3. Launch **Velt** from the Start Menu.

### 2. Install the Firefox Companion Extension
1. Download **`velt-companion-2.1.4.xpi`** from the latest release.
2. Open Firefox, go to `about:addons`, click the gear icon (**⚙**) → **Install Add-on From File...**, and select `velt-companion-2.1.4.xpi` *(or drag and drop the `.xpi` directly onto any Firefox window)*.
3. Pin **Velt Companion** to your toolbar — when Velt is running, the badge turns green (**Velt Connected**).

---

## Architecture

| Component | Stack | Role |
| :--- | :--- | :--- |
| **Desktop App** | Go + Wails v2 + Vite (Vanilla JS) | Native Windows GUI, task queue, settings, taskbar notifications |
| **Direct MP4 Engine** | `imroc/req/v3` | Isolated per-worker sockets, 4 MB work-stealing chunks, burst-riding |
| **HLS Engine** | Go + FFmpeg | Parallel AES-128/TS segment fetch, live speed smoothing, `-c copy` remux |
| **Extractor Sidecar** | `yt-dlp` | Multi-site format probing (`8K`/`4K`/`1080p`/`MP3`) & in-app self-update |
| **Browser Companion** | Firefox MV3 (`127.0.0.1:47391`) | Stream sniffing, authenticated header forwarding, iframe title resolution |

---

## Building from Source

### Prerequisites
- [Go](https://go.dev/) 1.24+
- [Wails CLI v2](https://wails.io/) (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- [Node.js](https://nodejs.org/) 20+
- [Inno Setup 6](https://jrsoftware.org/isinfo.php) *(only required to compile `Velt-Setup.exe`)*
- `ffmpeg.exe` and `yt-dlp.exe` placed in `release_bin/` *(for release packaging)* or available on `PATH`

### Development Mode
```powershell
git clone https://github.com/d1s-figure/Velt.git
cd Velt
wails dev
```

### Build Windows Installer
```powershell
powershell -ExecutionPolicy Bypass -File .uild_release.ps1
```
The compiled installer will be generated in `dist\Velt-Setup.exe`.

---

## License

Distributed under the **MIT License**. See [`LICENSE`](LICENSE) for details.
