package com.wifibox

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.IBinder
import java.net.Inet4Address

internal object NativeBridge {
    init { System.loadLibrary("wifibox") }
    external fun start(folder: String, port: Int, ipv4: String): Boolean
    external fun stop()
}

internal data class Sharing(
    val ips: List<String> = emptyList(),
    val message: String = "Chia sẻ đang tắt"
)

class TransferService : Service() {
    private val network by lazy { getSystemService(ConnectivityManager::class.java) }
    private var nativeStarted = false
    private var watchingNetwork = false
    private var stopMessage = "Chia sẻ đang tắt"

    private val changes = object : ConnectivityManager.NetworkCallback() {
        override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) = checkNetwork()
        override fun onLost(network: Network) = checkNetwork()

        private fun checkNetwork() {
            mainExecutorCompat {
                if (nativeStarted && localAddresses() != state.ips) {
                    stopMessage = "Mạng đã đổi. Hãy bật chia sẻ lại để lấy địa chỉ mới."
                    stopSelf()
                }
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (nativeStarted) return START_NOT_STICKY

        openChannel()
        startForeground(NOTIFICATION_ID, notification())
        val ips = localAddresses()
        if (ips.isEmpty()) {
            stopMessage = "Hãy kết nối Wi‑Fi trước khi bật chia sẻ."
            stopSelf()
            return START_NOT_STICKY
        }

        val started = try {
            NativeBridge.start(FileStore.folder(this).absolutePath, PORT, ips.joinToString(" "))
        } catch (_: LinkageError) {
            false
        }
        if (!started) {
            stopMessage = "Không bật được WiFiBox. Kiểm tra dung lượng và thử mở lại app."
            stopSelf()
            return START_NOT_STICKY
        }

        nativeStarted = true
        publish(Sharing(ips, "Đang chia sẻ qua Wi‑Fi"))
        val request = NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .addTransportType(NetworkCapabilities.TRANSPORT_ETHERNET)
            .build()
        network.registerNetworkCallback(request, changes)
        watchingNetwork = true
        return START_NOT_STICKY
    }

    private fun mainExecutorCompat(action: () -> Unit) {
        android.os.Handler(mainLooper).post { action() }
    }

    private fun localAddresses(): List<String> {
        return network.allNetworks.flatMap { connection ->
            val caps = network.getNetworkCapabilities(connection) ?: return@flatMap emptyList()
            if (!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) &&
                !caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
            ) return@flatMap emptyList()
            network.getLinkProperties(connection)?.linkAddresses.orEmpty()
                .map { it.address }.filterIsInstance<Inet4Address>()
                .filter { it.isSiteLocalAddress }.mapNotNull { it.hostAddress }
        }.distinct().sorted()
    }

    private fun openChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(CHANNEL, "Chia sẻ tệp", NotificationManager.IMPORTANCE_LOW)
            getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
        }
    }

    private fun notification(): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val stop = PendingIntent.getService(
            this, 1, Intent(this, TransferService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) Notification.Builder(this, CHANNEL)
            else Notification.Builder(this)
        return builder.setContentTitle("WiFiBox đang chia sẻ")
            .setContentText("Mở WiFiBox để xem địa chỉ chia sẻ.")
            .setSmallIcon(R.drawable.ic_transfer_status)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, "Dừng", stop).build())
            .build()
    }

    private fun publish(newState: Sharing) {
        state = newState
        sendBroadcast(Intent(STATUS_ACTION).setPackage(packageName))
    }

    override fun onDestroy() {
        if (watchingNetwork) network.unregisterNetworkCallback(changes)
        if (nativeStarted) {
            nativeStarted = false
            NativeBridge.stop()
        }
        publish(Sharing(message = stopMessage))
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        internal var state = Sharing()
            private set
        internal const val PORT = 8787
        internal const val STATUS_ACTION = "com.wifibox.STATUS"
        private const val ACTION_STOP = "com.wifibox.STOP"
        private const val CHANNEL = "sharing"
        private const val NOTIFICATION_ID = 21

        internal fun start(context: Context) {
            val intent = Intent(context, TransferService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) context.startForegroundService(intent)
            else context.startService(intent)
        }
    }
}
