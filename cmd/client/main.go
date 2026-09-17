package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"omniclip/pkg/clipboard"
	"omniclip/pkg/crypto"
	"omniclip/pkg/protocol"
	"omniclip/pkg/transport"
)

type Config struct {
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name"`
	Mode           string `json:"mode"` // "lan", "server", "bluetooth"
	E2EEPassphrase string `json:"e2ee_passphrase"`
	ServerURL      string `json:"server_url"`
	ServerToken    string `json:"server_token"`
	BluetoothMAC   string `json:"bluetooth_mac"`
}

type EventLog struct {
	Time    string `json:"time"`
	Type    string `json:"type"` // "sent", "received", "info"
	Content string `json:"content"`
}

var (
	cfgMutex   sync.RWMutex
	appConfig  *Config
	configPath string
	eventsMu   sync.RWMutex
	eventsList []EventLog

	activeTransport transport.Transport
	e2ee            *crypto.E2EESecurity
	clipMgr         clipboard.Clipboard
)

func addEvent(eventType, content string) {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	if len(content) > 80 {
		content = content[:80] + "..."
	}
	eventsList = append([]EventLog{{
		Time:    time.Now().Format("15:04:05"),
		Type:    eventType,
		Content: content,
	}}, eventsList...)
	if len(eventsList) > 30 {
		eventsList = eventsList[:30]
	}
}

func getLocalIPs() []string {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				if ipnet.IP.To4() != nil {
					ips = append(ips, ipnet.IP.String())
				}
			}
		}
	}
	return ips
}

func getConfigPath() string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		return filepath.Join(dir, "config.json")
	}
	return "config.json"
}

func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		hostname, _ := os.Hostname()
		cfg := &Config{
			DeviceID:       fmt.Sprintf("pc_%d", time.Now().Unix()),
			DeviceName:     hostname,
			Mode:           "server",
			E2EEPassphrase: "secret_passphrase",
			ServerURL:      "http://127.0.0.1:8080",
		}
		_ = saveConfig(path, cfg)
		return cfg, nil
	}
	var cfg Config
	err = json.Unmarshal(data, &cfg)
	return &cfg, err
}

func saveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func restartTransport() {
	cfgMutex.RLock()
	mode := appConfig.Mode
	serverURL := appConfig.ServerURL
	token := appConfig.ServerToken
	btMAC := appConfig.BluetoothMAC
	pass := appConfig.E2EEPassphrase
	cfgMutex.RUnlock()

	if activeTransport != nil {
		_ = activeTransport.Stop()
	}

	e2ee = crypto.NewE2EESecurity(pass)

	switch mode {
	case "server":
		activeTransport = transport.NewServerTransport(serverURL, token)
	case "bluetooth":
		activeTransport = transport.NewBluetoothTransport(btMAC)
	default:
		activeTransport = transport.NewLanTransport(appConfig.DeviceID, appConfig.DeviceName)
	}

	var lastProcessedHash string

	_ = activeTransport.Start(func(item *protocol.ClipItem) {
		if item.DeviceID == appConfig.DeviceID {
			return
		}
		plainText, err := e2ee.Decrypt(item.EncryptedPayload)
		if err != nil {
			addEvent("info", fmt.Sprintf("Ошибка расшифровки от %s", item.DeviceName))
			return
		}

		currentHash := protocol.ComputeHash(plainText)
		if currentHash == lastProcessedHash {
			return
		}
		lastProcessedHash = currentHash

		addEvent("received", fmt.Sprintf("Получено с [%s]: %s", item.DeviceName, plainText))
		_ = clipMgr.SetText(plainText)
	})

	addEvent("info", fmt.Sprintf("Транспорт запущен: %s", mode))
}

const dashboardHTML = `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>OmniClip Desktop Dashboard</title>
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0F172A; color: #F8FAFC; margin: 0; padding: 24px; }
        .card { background: #1E293B; border-radius: 12px; padding: 20px; max-width: 650px; margin: 0 auto 20px auto; border: 1px solid #334155; }
        h1 { margin-top: 0; font-size: 22px; display: flex; align-items: center; gap: 10px; }
        .badge { display: inline-block; padding: 4px 10px; border-radius: 12px; font-size: 12px; font-weight: 600; }
        .badge-green { background: rgba(34, 197, 94, 0.2); color: #22C55E; border: 1px solid #22C55E; }
        label { display: block; margin-top: 14px; font-size: 13px; color: #94A3B8; }
        input, select { width: 100%; box-sizing: border-box; padding: 10px; background: #0F172A; border: 1px solid #334155; border-radius: 8px; color: #F8FAFC; font-size: 14px; margin-top: 6px; }
        button { cursor: pointer; background: #38BDF8; color: #0F172A; border: none; border-radius: 8px; font-weight: bold; padding: 10px 18px; margin-top: 16px; transition: 0.2s; }
        button:hover { background: #0284C7; }
        .log-item { padding: 8px 12px; border-bottom: 1px solid #334155; font-size: 13px; display: flex; gap: 10px; }
        .log-item:last-child { border-bottom: none; }
        .log-time { color: #64748B; font-family: monospace; }
        .log-sent { color: #38BDF8; }
        .log-recv { color: #22C55E; }
        .ip-badge { background: #334155; padding: 4px 8px; border-radius: 6px; font-family: monospace; font-size: 13px; margin-right: 6px; }
    </style>
</head>
<body>
    <div class="card">
        <h1>📋 OmniClip Desktop <span class="badge badge-green">🟢 Работает (Win+V активен)</span></h1>
        <p style="color: #94A3B8; font-size: 13px; margin: 4px 0 16px 0;">
            Память в простое: ~1.5 МБ (EmptyWorkingSet). Процесс слушает буфер Windows и телефон.
        </p>

        <div style="background: #0F172A; padding: 12px; border-radius: 8px; margin-bottom: 16px;">
            <strong style="font-size: 13px; color: #38BDF8;">Ваш IP для ввода в приложение на телефоне:</strong>
            <div style="margin-top: 8px;">
                {{range .LocalIPs}}
                    <span class="ip-badge">http://{{.}}:8080</span>
                {{end}}
            </div>
        </div>

        <form method="POST" action="/save">
            <label>Режим работы (Transport):</label>
            <select name="mode">
                <option value="server" {{if eq .Config.Mode "server"}}selected{{end}}>Сервер (Cloud / Relay Hub + История)</option>
                <option value="lan" {{if eq .Config.Mode "lan"}}selected{{end}}>Локальный Wi-Fi (P2P)</option>
                <option value="bluetooth" {{if eq .Config.Mode "bluetooth"}}selected{{end}}>Bluetooth (Оффлайн)</option>
            </select>

            <label>Адрес сервера (Server URL):</label>
            <input type="text" name="server_url" value="{{.Config.ServerURL}}">

            <label>Ключ шифрования E2EE (должен совпадать на ПК и телефоне):</label>
            <input type="text" name="e2ee_passphrase" value="{{.Config.E2EEPassphrase}}">

            <button type="submit">💾 Сохранить и применить</button>
        </form>
    </div>

    <div class="card">
        <h2 style="font-size: 16px; margin-top: 0;">Журнал синхронизации (Live Events)</h2>
        <div style="max-height: 250px; overflow-y: auto;">
            {{range .Events}}
                <div class="log-item">
                    <span class="log-time">[{{.Time}}]</span>
                    <span class="{{if eq .Type "sent"}}log-sent{{else if eq .Type "received"}}log-recv{{end}}">{{.Content}}</span>
                </div>
            {{else}}
                <div style="color: #64748B; font-size: 13px; padding: 10px;">Событий пока нет. Скопируйте любой текст на ПК или телефоне.</div>
            {{end}}
        </div>
    </div>
</body>
</html>`

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "linux":
		_ = exec.Command("xdg-open", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	}
}

func main() {
	headless := flag.Bool("headless", false, "Run in background without opening dashboard in browser")
	flag.Parse()

	configPath = getConfigPath()
	var err error
	appConfig, err = loadConfig(configPath)
	if err != nil {
		log.Fatalf("Error loading configuration: %v", err)
	}

	clipMgr = clipboard.New()
	addEvent("info", fmt.Sprintf("OmniClip запущен на [%s]", appConfig.DeviceName))

	// Start transport
	restartTransport()

	// Listen for local copy events on PC
	var lastLocalHash string
	_ = clipMgr.StartListener(func(copiedText string) {
		currentHash := protocol.ComputeHash(copiedText)
		if currentHash == lastLocalHash {
			return
		}
		lastLocalHash = currentHash

		encrypted, err := e2ee.Encrypt(copiedText)
		if err != nil {
			return
		}

		item := protocol.ClipItem{
			ID:               fmt.Sprintf("%d", time.Now().UnixNano()),
			DeviceID:         appConfig.DeviceID,
			DeviceName:       appConfig.DeviceName,
			Timestamp:        time.Now(),
			EncryptedPayload: encrypted,
			ContentHash:      currentHash,
			ContentType:      protocol.DetectContentType(copiedText),
			Transport:        activeTransport.Name(),
		}

		addEvent("sent", fmt.Sprintf("Скопировано на ПК -> отправка: %s", copiedText))
		_ = activeTransport.Send(&item)
	})

	// Memory trim
	clipMgr.TrimMemory()

	// Local Web Dashboard on http://127.0.0.1:45125
	tmpl := template.Must(template.New("dashboard").Parse(dashboardHTML))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cfgMutex.RLock()
		data := struct {
			Config   *Config
			LocalIPs []string
			Events   []EventLog
		}{
			Config:   appConfig,
			LocalIPs: getLocalIPs(),
			Events:   eventsList,
		}
		cfgMutex.RUnlock()
		_ = tmpl.Execute(w, data)
	})

	http.HandleFunc("/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			cfgMutex.Lock()
			appConfig.Mode = strings.TrimSpace(r.FormValue("mode"))
			appConfig.ServerURL = strings.TrimSpace(r.FormValue("server_url"))
			appConfig.E2EEPassphrase = strings.TrimSpace(r.FormValue("e2ee_passphrase"))
			_ = saveConfig(configPath, appConfig)
			cfgMutex.Unlock()

			restartTransport()
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	})

	go func() {
		dashboardURL := "http://127.0.0.1:45125"
		log.Printf("Панель управления доступна по адресу: %s", dashboardURL)
		if !*headless {
			time.Sleep(500 * time.Millisecond)
			openBrowser(dashboardURL)
		}
		_ = http.ListenAndServe("127.0.0.1:45125", nil)
	}()

	log.Println("OmniClip работает. Нажмите Ctrl+C для выхода.")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	clipMgr.StopListener()
	if activeTransport != nil {
		_ = activeTransport.Stop()
	}
}
