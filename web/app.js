let cryptoKey = null;

async function deriveKey(passphrase) {
    const enc = new TextEncoder();
    const salt = enc.encode("omniclip_e2ee_salt_v1");
    let keyMaterial = await crypto.subtle.importKey(
        "raw",
        enc.encode(passphrase),
        { name: "PBKDF2" },
        false,
        ["deriveKey"]
    );

    return crypto.subtle.deriveKey(
        {
            name: "PBKDF2",
            salt: salt,
            iterations: 50000,
            hash: "SHA-256"
        },
        keyMaterial,
        { name: "AES-GCM", length: 256 },
        false,
        ["encrypt", "decrypt"]
    );
}

async function decryptPayload(b64) {
    if (!cryptoKey) return "[Passphrase Required]";
    try {
        const raw = Uint8Array.from(atob(b64), c => c.charCodeAt(0));
        const nonce = raw.slice(0, 12);
        const ciphertext = raw.slice(12);

        const decrypted = await crypto.subtle.decrypt(
            { name: "AES-GCM", iv: nonce },
            cryptoKey,
            ciphertext
        );
        return new TextDecoder().decode(decrypted);
    } catch (e) {
        return "[Decryption Failed - Check Passphrase]";
    }
}

async function encryptPayload(text) {
    const enc = new TextEncoder();
    const nonce = crypto.getRandomValues(new Uint8Array(12));
    const encrypted = await crypto.subtle.encrypt(
        { name: "AES-GCM", iv: nonce },
        cryptoKey,
        enc.encode(text)
    );

    const full = new Uint8Array(nonce.length + encrypted.byteLength);
    full.set(nonce, 0);
    full.set(new Uint8Array(encrypted), nonce.length);

    return btoa(String.fromCharCode.apply(null, full));
}

document.getElementById("btnUnlock").addEventListener("click", async () => {
    const pass = document.getElementById("passphrase").value;
    if (!pass) return alert("Please enter passphrase");

    cryptoKey = await deriveKey(pass);
    document.getElementById("authBox").classList.add("hidden");
    document.getElementById("mainContent").classList.remove("hidden");
    loadHistory();
});

async function loadHistory() {
    const res = await fetch("/api/history?limit=50");
    if (!res.ok) return;
    const items = await res.json();
    const container = document.getElementById("clipsList");
    container.innerHTML = "";

    if (items.length === 0) {
        container.innerHTML = '<div class="empty-state">No clips found in history.</div>';
        return;
    }

    // Newest first
    items.reverse();
    for (const item of items) {
        const plainText = await decryptPayload(item.encrypted_payload);
        const card = document.createElement("div");
        card.className = "clip-card";
        const date = new Date(item.timestamp).toLocaleTimeString();

        card.innerHTML = `
            <div class="clip-meta">
                <span>📱 ${item.device_name} (${item.transport || "sync"})</span>
                <span>${date}</span>
            </div>
            <div class="clip-content">${escapeHtml(plainText)}</div>
            <div class="clip-actions">
                <button class="btn-copy">Copy to Clipboard</button>
            </div>
        `;

        card.querySelector(".btn-copy").addEventListener("click", () => {
            navigator.clipboard.writeText(plainText);
            alert("Copied to clipboard!");
        });

        container.appendChild(card);
    }
}

document.getElementById("btnRefresh").addEventListener("click", loadHistory);

document.getElementById("btnSend").addEventListener("click", async () => {
    const input = document.getElementById("clipInput");
    const text = input.value.trim();
    if (!text) return;

    const encrypted = await encryptPayload(text);
    const payload = {
        id: String(Date.now()),
        device_id: "web_browser",
        device_name: "Web Browser",
        timestamp: new Date().toISOString(),
        encrypted_payload: encrypted,
        content_hash: "",
        content_type: "text",
        transport: "server"
    };

    const res = await fetch("/api/clip", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
    });

    if (res.ok) {
        input.value = "";
        loadHistory();
    } else {
        alert("Failed to send clip");
    }
});

function escapeHtml(text) {
    const div = document.createElement("div");
    div.innerText = text;
    return div.innerHTML;
}
