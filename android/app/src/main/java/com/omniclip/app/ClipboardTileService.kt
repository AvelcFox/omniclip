package com.omniclip.app

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.service.quicksettings.TileService
import android.widget.Toast
import androidx.annotation.RequiresApi

@RequiresApi(Build.VERSION_CODES.N)
class ClipboardTileService : TileService() {

    override fun onClick() {
        super.onClick()
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val clip = cm.primaryClip
        if (clip != null && clip.itemCount > 0) {
            val text = clip.getItemAt(0).text?.toString() ?: ""
            if (text.isNotEmpty()) {
                val intent = Intent("com.omniclip.MANUAL_SEND").apply {
                    putExtra("text", text)
                    setPackage(packageName)
                }
                sendBroadcast(intent)
                Toast.makeText(this, "📋 Отправлено на ПК!", Toast.LENGTH_SHORT).show()
                return
            }
        }
        Toast.makeText(this, "Буфер обмена пуст", Toast.LENGTH_SHORT).show()
    }
}
