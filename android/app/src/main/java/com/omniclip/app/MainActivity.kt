package com.omniclip.app

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.*
import java.net.HttpURLConnection
import java.net.URL
import java.security.SecureRandom

class MainActivity : AppCompatActivity() {

    private lateinit var etPassphrase: EditText
    private lateinit var etServerUrl: EditText
    private lateinit var btnToggle: Button
    private lateinit var btnTestPing: Button
    private lateinit var btnOpenAccessibility: Button
    private lateinit var btnBatteryOpt: Button
    private lateinit var btnGenerateKey: Button
    private lateinit var tvStatus: TextView

    private val scope = CoroutineScope(Dispatchers.Main + Job())
    private var isServiceActive = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        etPassphrase = findViewById(R.id.etPassphrase)
        etServerUrl = findViewById(R.id.etServerUrl)
        btnToggle = findViewById(R.id.btnToggle)
        btnTestPing = findViewById(R.id.btnTestPing)
        btnOpenAccessibility = findViewById(R.id.btnOpenAccessibility)
        btnBatteryOpt = findViewById(R.id.btnBatteryOpt)
        btnGenerateKey = findViewById(R.id.btnGenerateKey)
        tvStatus = findViewById(R.id.tvStatus)

        // Request notification permission for Android 13+
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
                ActivityCompat.requestPermissions(this, arrayOf(Manifest.permission.POST_NOTIFICATIONS), 101)
            }
        }

        val prefs = getSharedPreferences("omniclip_prefs", Context.MODE_PRIVATE)
        etPassphrase.setText(prefs.getString("passphrase", "secret_passphrase"))
        etServerUrl.setText(prefs.getString("server_url", "http://192.168.1.100:8080"))

        // 1. Accessibility settings intent
        btnOpenAccessibility.setOnClickListener {
            val intent = Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)
            startActivity(intent)
            Toast.makeText(this, "Найдите OmniClip в списке и включите его", Toast.LENGTH_LONG).show()
        }

        // 2. Battery optimization ignore intent
        btnBatteryOpt.setOnClickListener {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                try {
                    val intent = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
                        data = Uri.parse("package:$packageName")
                    }
                    startActivity(intent)
                } catch (e: Exception) {
                    val intent = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
                    startActivity(intent)
                }
            }
        }

        // 3. Generate random key
        btnGenerateKey.setOnClickListener {
            val chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
            val random = SecureRandom()
            val sb = StringBuilder()
            for (i in 0 until 8) {
                sb.append(chars[random.nextInt(chars.length)])
            }
            val key = sb.toString()
            etPassphrase.setText(key)
            Toast.makeText(this, "Сгенерирован ключ: $key", Toast.LENGTH_SHORT).show()
        }

        // 4. Test connection (Ping)
        btnTestPing.setOnClickListener {
            val urlStr = etServerUrl.text.toString().trim().trimEnd('/')
            if (urlStr.isEmpty()) {
                Toast.makeText(this, "Введите адрес сервера", Toast.LENGTH_SHORT).show()
                return@setOnClickListener
            }

            tvStatus.text = "🟡 Проверка соединения..."
            scope.launch(Dispatchers.IO) {
                var success = false
                var message = ""
                try {
                    val pingUrl = URL("$urlStr/api/ping")
                    val conn = (pingUrl.openConnection() as HttpURLConnection).apply {
                        requestMethod = "GET"
                        connectTimeout = 3000
                        readTimeout = 3000
                    }
                    val code = conn.responseCode
                    if (code == 200) {
                        success = true
                        message = "🟢 Связь установлена! (Код 200 OK)"
                    } else {
                        message = "🔴 Ответ сервера: код $code"
                    }
                    conn.disconnect()
                } catch (e: Exception) {
                    message = "🔴 Не удалось подключиться: ${e.localizedMessage ?: "Timeout"}"
                }

                withContext(Dispatchers.Main) {
                    tvStatus.text = message
                    Toast.makeText(this@MainActivity, message, Toast.LENGTH_LONG).show()
                }
            }
        }

        // 5. Toggle service
        btnToggle.setOnClickListener {
            val pass = etPassphrase.text.toString().trim()
            val url = etServerUrl.text.toString().trim()

            if (pass.isEmpty()) {
                Toast.makeText(this, "Введите пароль шифрования (E2EE)", Toast.LENGTH_SHORT).show()
                return@setOnClickListener
            }

            prefs.edit()
                .putString("passphrase", pass)
                .putString("server_url", url)
                .apply()

            val serviceIntent = Intent(this, ClipboardService::class.java)
            if (!isServiceActive) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    startForegroundService(serviceIntent)
                } else {
                    startService(serviceIntent)
                }
                isServiceActive = true
                tvStatus.text = "🟢 Статус: Активен (Синхронизация работает)"
                btnToggle.text = "⏹ Остановить синхронизацию"
                Toast.makeText(this, "Служба OmniClip запущена!", Toast.LENGTH_SHORT).show()
            } else {
                stopService(serviceIntent)
                isServiceActive = false
                tvStatus.text = "⚪ Статус: Остановлен"
                btnToggle.text = "🚀 Запустить синхронизацию"
                Toast.makeText(this, "Служба OmniClip остановлена", Toast.LENGTH_SHORT).show()
            }
        }
    }

    override fun onDestroy() {
        super.onDestroy()
        scope.cancel()
    }
}
