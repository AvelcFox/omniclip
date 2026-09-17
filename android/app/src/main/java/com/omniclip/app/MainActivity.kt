package com.omniclip.app

import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity

class MainActivity : AppCompatActivity() {

    private lateinit var etPassphrase: EditText
    private lateinit var etServerUrl: EditText
    private lateinit var btnToggle: Button
    private lateinit var tvStatus: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        etPassphrase = findViewById(R.id.etPassphrase)
        etServerUrl = findViewById(R.id.etServerUrl)
        btnToggle = findViewById(R.id.btnToggle)
        tvStatus = findViewById(R.id.tvStatus)

        val prefs = getSharedPreferences("omniclip_prefs", Context.MODE_PRIVATE)
        etPassphrase.setText(prefs.getString("passphrase", ""))
        etServerUrl.setText(prefs.getString("server_url", "http://192.168.1.100:8080"))

        btnToggle.setOnClickListener {
            val pass = etPassphrase.text.toString().trim()
            val url = etServerUrl.text.toString().trim()

            if (pass.isEmpty()) {
                Toast.makeText(this, "Please enter an E2EE Passphrase", Toast.LENGTH_SHORT).show()
                return@setOnClickListener
            }

            prefs.edit()
                .putString("passphrase", pass)
                .putString("server_url", url)
                .apply()

            val intent = Intent(this, ClipboardService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                startForegroundService(intent)
            } else {
                startService(intent)
            }

            tvStatus.text = "Status: ACTIVE (Syncing in background)"
            Toast.makeText(this, "OmniClip Service Started", Toast.LENGTH_SHORT).show()
        }
    }
}
