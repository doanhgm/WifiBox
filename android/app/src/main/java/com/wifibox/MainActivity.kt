package com.wifibox

import android.app.Activity
import android.app.AlertDialog
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.os.Bundle
import android.provider.DocumentsContract
import android.util.Log
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import java.io.File
import java.io.IOException
import java.net.URLConnection

class MainActivity : Activity() {
    private lateinit var status: TextView
    private lateinit var address: TextView
    private lateinit var networkHint: TextView
    private lateinit var toggle: Button
    private lateinit var choose: Button
    private lateinit var transferStatus: TextView
    private var pendingExport: String? = null

    private val changes = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = render()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        pendingExport = savedInstanceState?.getString("export")
        val content = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(18), dp(20), dp(18), dp(24))
        }
        val heading = LinearLayout(this).apply {
            gravity = Gravity.CENTER_VERTICAL
            orientation = LinearLayout.HORIZONTAL
            addView(android.widget.ImageView(this@MainActivity).apply {
                setImageResource(R.drawable.ic_wifibox)
            }, LinearLayout.LayoutParams(dp(40), dp(40)).apply { rightMargin = dp(10) })
            addView(text("WiFiBox", 25f, true))
        }
        content.addView(heading)
        content.addView(text("Truyền tệp trong cùng mạng Wi‑Fi", 14f).apply {
            setPadding(dp(1), dp(7), 0, dp(14))
        })

        val sharing = card()
        status = text("", 17f, true)
        sharing.addView(status)
        address = text("", 17f, true).apply {
            typeface = Typeface.MONOSPACE
            setTextIsSelectable(true)
            setPadding(0, dp(12), 0, dp(7))
        }
        sharing.addView(address)
        networkHint = text("Thiết bị cùng Wi‑Fi có thể dùng địa chỉ này để gửi và tải tệp.", 14f)
        sharing.addView(networkHint)
        toggle = action("Bật chia sẻ", true) {
            if (TransferService.state.ips.isEmpty()) {
                status.text = "Đang bật WiFiBox…"
                TransferService.start(this)
            } else {
                stopService(Intent(this, TransferService::class.java))
            }
        }
        sharing.addView(toggle)
        content.addView(sharing)

        val files = card()
        files.addView(text("Tệp chia sẻ", 17f, true))
        files.addView(text("TV, máy tính và iPhone có thể tải hoặc gửi tệp từ trình duyệt.", 14f).apply {
            setPadding(0, dp(5), 0, dp(7))
        })
        choose = action("Chọn tệp từ điện thoại") { selectFiles() }
        files.addView(choose)
        files.addView(action("Mở kho tệp") { showFiles() })
        transferStatus = text("", 14f)
        files.addView(transferStatus)
        content.addView(files)

        setContentView(ScrollView(this).apply {
            isFillViewport = true
            addView(content)
        })
        render()
    }

    override fun onStart() {
        super.onStart()
        val filter = IntentFilter(TransferService.STATUS_ACTION)
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(changes, filter, RECEIVER_NOT_EXPORTED)
        else registerReceiver(changes, filter)
        render()
    }

    override fun onStop() {
        unregisterReceiver(changes)
        super.onStop()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putString("export", pendingExport)
        super.onSaveInstanceState(outState)
    }

    private fun render() {
        val state = TransferService.state
        val on = state.ips.isNotEmpty()
        status.text = state.message
        address.text = state.ips.joinToString("\n") { "http://$it:${TransferService.PORT}" }
        address.visibility = if (on) View.VISIBLE else View.GONE
        networkHint.visibility = address.visibility
        toggle.text = if (on) "Dừng chia sẻ" else "Bật chia sẻ"
    }

    private fun selectFiles() {
        val intent = Intent(Intent.ACTION_OPEN_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType("*/*")
            .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
        startActivityForResult(intent, REQUEST_IMPORT)
    }

    private fun showFiles() {
        val files = FileStore.list(this)
        if (files.isEmpty()) {
            AlertDialog.Builder(this).setTitle("Kho tệp")
                .setMessage("Chưa có tệp nào. Tệp gửi từ trình duyệt sẽ xuất hiện ở đây.")
                .setPositiveButton("Đóng", null).show()
            return
        }
        AlertDialog.Builder(this).setTitle("Kho tệp")
            .setItems(files.map { "${it.name}  ·  ${android.text.format.Formatter.formatFileSize(this, it.length())}" }.toTypedArray()) { _, which ->
                fileActions(files[which])
            }.setNegativeButton("Đóng", null).show()
    }

    private fun fileActions(file: File) {
        AlertDialog.Builder(this).setTitle(file.name)
            .setItems(arrayOf("Lưu vào máy…", "Xóa khỏi WiFiBox…")) { _, action ->
                if (action == 0) export(file) else confirmDelete(file)
            }.setNegativeButton("Đóng", null).show()
    }

    private fun confirmDelete(file: File) {
        AlertDialog.Builder(this).setTitle("Xóa tệp khỏi WiFiBox?")
            .setMessage(file.name).setNegativeButton("Hủy", null)
            .setPositiveButton("Xóa") { _, _ ->
                notifyResult(if (file.delete()) "Đã xóa tệp khỏi WiFiBox." else "Không xóa được tệp.")
            }.show()
    }

    private fun export(file: File) {
        pendingExport = file.name
        val type = URLConnection.guessContentTypeFromName(file.name) ?: "application/octet-stream"
        val intent = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType(type).putExtra(Intent.EXTRA_TITLE, file.name)
        startActivityForResult(intent, REQUEST_EXPORT)
    }

    @Deprecated("Uses Android's system file picker")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (resultCode != RESULT_OK || data == null) return

        if (requestCode == REQUEST_IMPORT) {
            val clip = data.clipData
            val uris = if (clip == null) listOfNotNull(data.data) else
                (0 until clip.itemCount).map { clip.getItemAt(it).uri }
            if (uris.isEmpty()) return
            choose.isEnabled = false
            transferStatus.text = "Đang thêm tệp…"
            val app = applicationContext
            FileStore.worker.execute {
                val added = uris.count { uri ->
                    runCatching { FileStore.import(app, uri) }.onFailure {
                        Log.w(TAG, "Could not import selected file", it)
                    }.isSuccess
                }
                runOnUiThread {
                    choose.isEnabled = true
                    transferStatus.text = if (added == uris.size) "Đã thêm $added tệp vào WiFiBox."
                        else "Đã thêm $added/${uris.size} tệp. Kiểm tra dung lượng hoặc quyền đọc tệp."
                }
            }
        } else if (requestCode == REQUEST_EXPORT) {
            val uri = data.data ?: return
            val name = pendingExport ?: return
            pendingExport = null
            val app = applicationContext
            FileStore.worker.execute {
                val result = runCatching {
                    File(FileStore.folder(app), name).inputStream().use { source ->
                        val sink = app.contentResolver.openOutputStream(uri, "wt") ?: throw IOException("Cannot open destination")
                        sink.use { source.copyTo(it) }
                    }
                }
                if (result.isFailure) {
                    runCatching { DocumentsContract.deleteDocument(app.contentResolver, uri) }
                }
                runOnUiThread { notifyResult(if (result.isSuccess) "Đã lưu tệp." else "Không lưu được tệp.") }
            }
        }
    }

    private fun notifyResult(message: String) {
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show()
    }

    private fun card() = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        setPadding(dp(15), dp(15), dp(15), dp(15))
        background = GradientDrawable().apply {
            setColor(Color.WHITE)
            cornerRadius = dp(13).toFloat()
            setStroke(dp(1), Color.rgb(209, 219, 230))
        }
        layoutParams = LinearLayout.LayoutParams(-1, -2).apply { bottomMargin = dp(12) }
    }

    private fun text(label: String, size: Float, bold: Boolean = false) = TextView(this).apply {
        text = label
        textSize = size
        setTextColor(Color.rgb(24, 40, 59))
        if (bold) setTypeface(typeface, Typeface.BOLD)
    }

    private fun action(label: String, primary: Boolean = false, click: () -> Unit) = Button(this).apply {
        text = label
        isAllCaps = false
        minHeight = dp(48)
        backgroundTintList = ColorStateList.valueOf(
            if (primary) Color.rgb(22, 70, 113) else Color.rgb(225, 236, 248)
        )
        setTextColor(if (primary) Color.WHITE else Color.rgb(22, 70, 113))
        setOnClickListener { click() }
    }

    private fun dp(value: Int) = (value * resources.displayMetrics.density + 0.5f).toInt()

    companion object {
        private const val REQUEST_IMPORT = 102
        private const val REQUEST_EXPORT = 103
        private const val TAG = "WiFiBox"
    }
}
