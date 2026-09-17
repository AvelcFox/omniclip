# 📋 OmniClip

> **Ultra-lightweight, cross-device clipboard synchronization (Windows, Linux, Android) with native Win+V integration, End-to-End Encryption (E2EE), and 3 interchangeable transport modes.**

---

## ⚡ Why OmniClip?

Most clipboard managers today are bloated Electron applications consuming 200–400 MB of RAM, or abandoned legacy tools that fail on modern Android 10+ versions.

**OmniClip was built from scratch in Go with extreme optimization in mind:**
- **~1.5 – 2 MB RAM in idle:** Uses Windows Win32 `SetProcessWorkingSetSize` / `EmptyWorkingSet` to purge unused memory pages while idle.
- **0.0% CPU overhead:** Completely event-driven via OS hooks (`AddClipboardFormatListener` on Windows, `wl-paste` on Linux Wayland, `xclip` on X11).
- **Native `Win + V` integration:** When a clip arrives from your phone, it is written directly to the OS clipboard, so **Windows 10 & 11 automatically insert it into the native Windows Clipboard History (`Win + V`)**. No custom heavy UI needed on PC!
- **End-to-End Encryption (E2EE):** All clip payloads are encrypted locally with AES-256-GCM and PBKDF2 before transmission. Neither local networks nor remote servers can inspect your data.
- **Pure Go Standard Library:** Zero external Go dependencies. Compiles to a single standalone executable.

---

## 🔄 3 Transport Modes

You can switch transports anytime in `config.json`:

```
                    ┌──────────────────────────────────────────────┐
                    │          OmniClip Core (E2EE + Win+V)        │
                    └──────────────────────┬───────────────────────┘
                                           │
             ┌─────────────────────────────┼─────────────────────────────┐
             ▼                             ▼                             ▼
 ┌───────────────────────────┐ ┌───────────────────────────┐ ┌───────────────────────────┐
 │    1. Server (Cloud)      │ │     2. LAN (Wi-Fi P2P)    │ │   3. Bluetooth (Offline)  │
 ├───────────────────────────┤ ├───────────────────────────┤ ├───────────────────────────┤
 │ • Sync over 4G/5G mobile  │ │ • Direct peer-to-peer     │ │ • Works without any Wi-Fi │
 │ • Long history (1000 items)│ │ • Zero-config UDP beacon  │ │ • Airplanes, trains, cafes│
 │ • Morning TikTok on PC    │ │ • Data stays inside router│ │ • Zero battery drain (BLE)│
 │ • Web UI in any browser   │ │ • No external server      │ │ • Proximity sync (5-10m)  │
 └───────────────────────────┘ └───────────────────────────┘ └───────────────────────────┘
```

### 1. Server Mode (`"mode": "server"`)
- Syncs across different networks (e.g. phone on 4G outside, desktop on home fiber).
- Keeps persistent history in `omniclip_history.json` (view links copied in the morning when you turn on your PC in the evening).
- Includes an embedded **Web UI** at `http://localhost:8080/` where you can unlock your history from any web browser without installing software.

### 2. LAN P2P Mode (`"mode": "lan"`)
- Devices discover each other on local Wi-Fi via UDP broadcast beacons on port `45123`.
- Direct encrypted HTTP transfers on port `45124`.
- No servers, no internet connection required.

### 3. Bluetooth Mode (`"mode": "bluetooth"`)
- Connects directly via Bluetooth RFCOMM / SPP.
- Ideal when traveling with a laptop without Wi-Fi (airplanes, trains, outdoors).

---

## 🚀 Building from Source

### Prerequisites
- [Go](https://go.dev/dl/) 1.22 or higher.

### Quick Build

```bash
# Build for Windows (produces bin/omniclip-client.exe and bin/omniclip-server.exe)
go build -ldflags="-s -w" -o bin/omniclip-client.exe cmd/client/main.go
go build -ldflags="-s -w" -o bin/omniclip-server.exe cmd/server/main.go

# Cross-compile for Linux from Windows
$env:GOOS="linux"; $env:GOARCH="amd64"
go build -ldflags="-s -w" -o bin/omniclip-client cmd/client/main.go
go build -ldflags="-s -w" -o bin/omniclip-server cmd/server/main.go
```

Or run `make` on Linux/macOS.

---

## ⚙️ Configuration (`config.json`)

```json
{
  "device_id": "desktop_pc_01",
  "device_name": "My Workstation",
  "mode": "lan",
  "e2ee_passphrase": "your_secure_master_passphrase",
  "server_url": "http://127.0.0.1:8080",
  "server_token": "",
  "bluetooth_mac": ""
}
```

- **`mode`**: Choose `"lan"`, `"server"`, or `"bluetooth"`.
- **`e2ee_passphrase`**: Set the same passphrase on all your devices. Data is encrypted before leaving the device.

---

## 📱 Android Client

The Android app is located in `android/`:
1. Open the `android/` directory in Android Studio.
2. Build and install the APK (`app-release.apk` ~2.5 MB).
3. Enter your **E2EE Passphrase** and choose your transport mode.
4. Tap **"Start Background Sync"**.
5. When text is copied on your PC, Android's system clipboard is instantly populated. When you copy text on Android, it is sent to your PC and added to `Win + V`.

---

## 🧩 Embedding into Larger Projects

OmniClip was designed modularly so you can reuse its packages in larger Go applications:

```go
import (
    "omniclip/pkg/clipboard"
    "omniclip/pkg/crypto"
    "omniclip/pkg/transport"
)

// 1. Native Windows/Linux clipboard hook
clip := clipboard.New()
clip.StartListener(func(text string) {
    fmt.Println("Copied:", text)
})

// 2. Client-side AES-256-GCM encryption
e2ee := crypto.NewE2EESecurity("master-password")
encrypted, _ := e2ee.Encrypt("secret text")

// 3. Drop memory down to ~1.5 MB in idle
clip.TrimMemory()
```

---

## 📄 License

Distributed under the [MIT License](LICENSE).
