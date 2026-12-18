package app.fischglas.android

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Binder
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import org.json.JSONObject
import java.io.File
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Servicio en primer plano que supervisa el motor Go empaquetado (libfischglas.so)
 * estrictamente en 127.0.0.1 (Paso 7.2):
 * - Muestra notificación persistente mientras el motor está activo.
 * - Reinicia el proceso con backoff si Android lo termina.
 * - Guarda state/daemon.json y token únicamente en almacenamiento privado (filesDir, 0600)
 *   y jamás imprime el token en Logcat ni archivos legibles por otras apps.
 */
class FischglasEngineService : Service() {

    companion object {
        const val CHANNEL_ID = "fischglas_engine_channel"
        const val NOTIFICATION_ID = 4101
    }

    data class EngineEndpoint(val port: Int, val token: String) {
        val baseUrl: String get() = "http://127.0.0.1:$port"
    }

    inner class LocalBinder : Binder() {
        fun service(): FischglasEngineService = this@FischglasEngineService
    }

    private val binder = LocalBinder()
    private val running = AtomicBoolean(false)
    @Volatile private var engineProcess: Process? = null
    @Volatile private var currentEndpoint: EngineEndpoint? = null
    private var supervisorThread: Thread? = null

    override fun onBind(intent: Intent?): IBinder = binder

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        val fgsType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        } else {
            0
        }
        ServiceCompat.startForeground(
            this,
            NOTIFICATION_ID,
            buildNotification("Motor local Fischglas activo en 127.0.0.1"),
            fgsType
        )
        startSupervisor()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        startSupervisor()
        return START_STICKY
    }

    fun getEndpoint(): EngineEndpoint? = currentEndpoint

    fun waitForEndpoint(timeoutMs: Long = 5000L): EngineEndpoint? {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            currentEndpoint?.let { return it }
            readDaemonJson()?.let {
                currentEndpoint = it
                return it
            }
            try {
                Thread.sleep(100L)
            } catch (_: InterruptedException) {
                break
            }
        }
        return currentEndpoint
    }

    private fun stateDir(): File {
        val dir = File(filesDir, "fischglas-state")
        if (!dir.exists()) {
            dir.mkdirs()
            dir.setReadable(true, true)
            dir.setWritable(true, true)
            dir.setExecutable(true, true)
        }
        return dir
    }

    private fun readDaemonJson(): EngineEndpoint? {
        val f = File(stateDir(), "daemon.json")
        if (!f.exists()) return null
        return try {
            val obj = JSONObject(f.readText())
            val port = obj.optInt("port", 0)
            val token = obj.optString("token", "")
            if (port in 1..65535 && token.isNotEmpty()) EngineEndpoint(port, token) else null
        } catch (_: Exception) {
            null
        }
    }

    private fun startSupervisor() {
        if (!running.compareAndSet(false, true)) return
        supervisorThread = Thread({
            var backoffMs = 500L
            while (running.get()) {
                val bin = File(applicationInfo.nativeLibraryDir, "libfischglas.so")
                if (!bin.exists()) {
                    // Binario no empaquetado todavía; evitar bucle apretado.
                    try { Thread.sleep(3000L) } catch (_: InterruptedException) { break }
                    continue
                }
                val sDir = stateDir()
                try {
                    val pb = ProcessBuilder(bin.absolutePath, "daemon")
                        .directory(sDir)
                    pb.environment()["FISCHGLAS_DIR"] = sDir.absolutePath
                    pb.environment()["CLICK2SITE_DIR"] = sDir.absolutePath
                    val proc = pb.start()
                    engineProcess = proc
                    backoffMs = 500L

                    // Esperar publicación de daemon.json privado sin loguear el token.
                    val readyDeadline = System.currentTimeMillis() + 5000L
                    while (running.get() && proc.isAlive && System.currentTimeMillis() < readyDeadline) {
                        val ep = readDaemonJson()
                        if (ep != null) {
                            currentEndpoint = ep
                            break
                        }
                        Thread.sleep(100L)
                    }
                    proc.waitFor()
                } catch (_: InterruptedException) {
                    break
                } catch (_: Exception) {
                    // Reintento controlado con backoff acotado si el SO mató el proceso.
                } finally {
                    currentEndpoint = null
                    engineProcess = null
                }
                if (!running.get()) break
                try {
                    Thread.sleep(backoffMs)
                } catch (_: InterruptedException) {
                    break
                }
                backoffMs = (backoffMs * 2L).coerceAtMost(15_000L)
            }
        }, "FischglasEngineSupervisor").apply {
            isDaemon = true
            start()
        }
    }

    override fun onDestroy() {
        running.set(false)
        engineProcess?.destroy()
        engineProcess = null
        supervisorThread?.interrupt()
        supervisorThread = null
        currentEndpoint = null
        super.onDestroy()
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val ch = NotificationChannel(
                CHANNEL_ID,
                "Motor local Fischglas",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Mantiene activo el explorador local y la reproducción en segundo plano."
            }
            nm.createNotificationChannel(ch)
        }
    }

    private fun buildNotification(text: String): Notification {
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.ic_menu_compass)
            .setContentTitle("Fischglas")
            .setContentText(text)
            .setOngoing(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }
}
