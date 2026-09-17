package com.omniclip.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.IBinder
import android.util.Log
import kotlinx.coroutines.*
import org.json.JSONObject
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

class ClipboardService : Service() {

    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private lateinit var clipboardManager: ClipboardManager
    private var e2ee: E2EESecurity? = null
    private var lastHash = ""
    private var serverUrl = ""
    private var isRunning = false

    override fun onCreate() {
        super.onCreate()
        clipboardManager = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        startForeground(1001, createNotification())

        val prefs = getSharedPreferences("omniclip_prefs", Context.MODE_PRIVATE)
        val pass = prefs.getString("passphrase", "") ?: ""
        serverUrl = prefs.getString("server_url", "http://10.0.2.2:8080") ?: ""
        if (pass.isNotEmpty()) {
            e2ee = E2EESecurity(pass)
        }

        clipboardManager.addPrimaryClipChangedListener {
            val clip = clipboardManager.primaryClip
            if (clip != null && clip.itemCount > 0) {
                val text = clip.getItemAt(0).text?.toString() ?: ""
                val hash = sha256(text)
                if (text.isNotEmpty() && hash != lastHash) {
                    lastHash = hash
                    onLocalClipCopied(text, hash)
                }
            }
        }

        isRunning = true
        startNetworkPolling()
    }

    private fun onLocalClipCopied(text: String, hash: String) {
        val security = e2ee ?: return
        scope.launch {
            try {
                val encrypted = security.encrypt(text)
                val json = JSONObject().apply {
                    put("id", System.currentTimeMillis().toString())
                    put("device_id", "android_" + Build.MODEL)
                    put("device_name", Build.MODEL)
                    put("encrypted_payload", encrypted)
                    put("content_hash", hash)
                    put("content_type", if (text.startsWith("http")) "link" else "text")
                    put("transport", "server")
                }

                val url = URL("$serverUrl/api/clip")
                val conn = (url.openConnection() as HttpURLConnection).apply {
                    requestMethod = "POST"
                    setRequestProperty("Content-Type", "application/json")
                    doOutput = true
                    connectTimeout = 3000
                }
                OutputStreamWriter(conn.outputStream).use { it.write(json.toString()) }
                conn.responseCode
                conn.disconnect()
            } catch (e: Exception) {
                Log.e("OmniClip", "Failed to send clip: ${e.message}")
            }
        }
    }

    private fun startNetworkPolling() {
        scope.launch {
            while (isRunning) {
                try {
                    val url = URL("$serverUrl/api/poll?since=${System.currentTimeMillis() - 5000}")
                    val conn = (url.openConnection() as HttpURLConnection).apply {
                        requestMethod = "GET"
                        connectTimeout = 25000
                        readTimeout = 25000
                    }
                    if (conn.responseCode == 200) {
                        val body = conn.inputStream.bufferedReader().readText()
                        if (body != "[]") {
                            // Parse incoming clips and update system clipboard
                            handleIncomingClips(body)
                        }
                    }
                    conn.disconnect()
                } catch (e: Exception) {
                    delay(3000)
                }
            }
        }
    }

    private suspend fun handleIncomingClips(jsonArrayStr: String) {
        val security = e2ee ?: return
        try {
            val arr = org.json.JSONArray(jsonArrayStr)
            for (i in 0 until arr.length()) {
                val obj = arr.getJSONObject(i)
                val deviceId = obj.optString("device_id")
                if (deviceId.startsWith("android_" + Build.MODEL)) continue

                val enc = obj.getString("encrypted_payload")
                val text = security.decrypt(enc)
                val hash = sha256(text)
                if (hash != lastHash) {
                    lastHash = hash
                    withContext(Dispatchers.Main) {
                        val clipData = ClipData.newPlainText("OmniClip", text)
                        clipboardManager.setPrimaryClip(clipData)
                    }
                }
            }
        } catch (e: Exception) {
            Log.e("OmniClip", "Error parsing clips: ${e.message}")
        }
    }

    private fun sha256(input: String): String {
        val bytes = MessageDigest.getInstance("SHA-256").digest(input.toByteArray())
        return bytes.joinToString("") { "%02x".format(it) }
    }

    private fun createNotification(): Notification {
        val channelId = "omniclip_channel"
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(channelId, "OmniClip Sync", NotificationManager.IMPORTANCE_LOW)
            val mgr = getSystemService(NotificationManager::class.java)
            mgr.createNotificationChannel(channel)
        }
        return Notification.Builder(this, channelId)
            .setContentTitle("OmniClip Active")
            .setContentText("Listening for clipboard changes...")
            .setSmallIcon(android.R.drawable.ic_menu_agenda)
            .build()
    }

    override fun onDestroy() {
        super.onDestroy()
        isRunning = false
        scope.cancel()
    }

    override fun onBind(intent: Intent?): IBinder? = null
}
