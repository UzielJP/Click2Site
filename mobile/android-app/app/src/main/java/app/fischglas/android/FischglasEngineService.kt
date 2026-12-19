package app.fischglas.android

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.Binder
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import org.json.JSONObject
import java.io.BufferedReader
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Servicio en primer plano que supervisa el motor Go empaquetado (libfischglas.so)
 * estrictamente en 127.0.0.1:
 * - Drena stdout/stderr del proceso Go en un hilo aparte (evita deadlock de pipe 64 KB).
 * - Configura GOMEMLIMIT=64MiB, GOGC=50, TMPDIR y HOME en almacenamiento privado de la app.
 * - Verifica /health con token antes de confiar en daemon.json y borra daemon.json obsoleto.
 * - Notifica a MainActivity en vivo cada vez que el motor cambia de puerto/token tras un reinicio.
 * - Compatible con Android 12–15 (START_NOT_STICKY, startForeground seguro y onTimeout API 35).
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
    private val restartLock = Object()
    @Volatile private var engineProcess: Process? = null
    @Volatile private var currentEndpoint: EngineEndpoint? = null
    @Volatile private var lastRestartAtMs: Long = 0L
    @Volatile private var endpointListener: ((EngineEndpoint) -> Unit)? = null
    private var supervisorThread: Thread? = null
    private var watchdogThread: Thread? = null

    override fun onBind(intent: Intent?): IBinder = binder

    fun setEndpointListener(listener: ((EngineEndpoint) -> Unit)?) {
        endpointListener = listener
        currentEndpoint?.let { ep ->
            if (listener != null) listener(ep)
        }
    }

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        promoteForegroundSafely()
        startSupervisor()
        startWatchdog()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        promoteForegroundSafely()
        startSupervisor()
        return START_NOT_STICKY
    }

    // Android 15 (API 35): evita RemoteServiceException si vence la cuota de dataSync.
    override fun onTimeout(startId: Int, fgsType: Int) {
        try {
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_DETACH)
        } catch (_: Exception) {
        }
    }

    private fun promoteForegroundSafely() {
        try {
            val fgsType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
            } else {
                0
            }
            ServiceCompat.startForeground(
                this,
                NOTIFICATION_ID,
                buildNotification("Motor local Suiso activo en 127.0.0.1"),
                fgsType
            )
        } catch (_: Exception) {
            // Si Android 12–15 restringe la promoción a FGS en segundo plano,
            // seguimos operando enlazados a MainActivity sin cerrar la app.
        }
    }

    fun getEndpoint(): EngineEndpoint? = currentEndpoint

    fun waitForEndpoint(timeoutMs: Long = 12000L): EngineEndpoint? {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            currentEndpoint?.let { ep ->
                if (probeHealth(ep)) return ep
            }
            readDaemonJson()?.let { ep ->
                if (probeHealth(ep)) {
                    publishEndpoint(ep)
                    return ep
                }
            }
            try {
                Thread.sleep(100L)
            } catch (_: InterruptedException) {
                break
            }
        }
        return currentEndpoint
    }

    /**
     * Comprueba salud del motor en 127.0.0.1; si murió o quedó congelado, fuerza
     * un reinicio limpio y espera el nuevo puerto/token.
     */
    fun ensureHealthyEndpoint(timeoutMs: Long = 8000L): EngineEndpoint? {
        currentEndpoint?.let { ep ->
            if (probeHealth(ep)) return ep
        }
        triggerRestart()
        return waitForEndpoint(timeoutMs)
    }

    fun triggerRestart() {
        synchronized(restartLock) {
            val now = System.currentTimeMillis()
            // Evitar que múltiples hilos concurrentes maten un proceso recién arrancado.
            if (now - lastRestartAtMs < 2500L && engineProcess?.isAlive == true) {
                return
            }
            lastRestartAtMs = now
            currentEndpoint = null
            try {
                engineProcess?.destroy()
            } catch (_: Exception) {
            }
            restartLock.notifyAll()
        }
        startSupervisor()
    }

    private fun publishEndpoint(ep: EngineEndpoint) {
        val prev = currentEndpoint
        currentEndpoint = ep
        if (prev == null || prev.port != ep.port || prev.token != ep.token) {
            endpointListener?.invoke(ep)
        }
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

    private fun bundledPacksDir(): File = File(filesDir, "bundled-packs")

    private fun computeBundledPacksStamp(): String {
        return try {
            val info = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                packageManager.getPackageInfo(packageName, PackageManager.PackageInfoFlags.of(0))
            } else {
                @Suppress("DEPRECATION")
                packageManager.getPackageInfo(packageName, 0)
            }
            val vCode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                info.longVersionCode
            } else {
                @Suppress("DEPRECATION")
                info.versionCode.toLong()
            }
            "${vCode}:${info.versionName ?: ""}:${info.lastUpdateTime}"
        } catch (_: Exception) {
            "v1"
        }
    }

    /**
     * Sincroniza assets/packs del APK hacia filesDir/bundled-packs una sola vez por versión
     * instalada (siempre en hilo de fondo del supervisor, nunca en el hilo principal).
     */
    private fun syncBundledPacksFromApkIfNeeded(): File {
        val targetDir = bundledPacksDir()
        val stamp = computeBundledPacksStamp()
        val stampFile = File(targetDir, ".packs-stamp")
        try {
            if (targetDir.isDirectory && stampFile.isFile && stampFile.readText().trim() == stamp) {
                return targetDir
            }
            val topEntries = assets.list("packs")
            if (topEntries == null || topEntries.isEmpty()) {
                return targetDir
            }
            val stagingDir = File(filesDir, "bundled-packs.staging")
            if (stagingDir.exists()) {
                stagingDir.deleteRecursively()
            }
            stagingDir.mkdirs()
            copyAssetTree("packs", stagingDir)
            File(stagingDir, ".packs-stamp").writeText(stamp)

            val backupDir = File(filesDir, "bundled-packs.old")
            if (backupDir.exists()) {
                backupDir.deleteRecursively()
            }
            var hadOld = false
            if (targetDir.exists()) {
                hadOld = targetDir.renameTo(backupDir)
                if (!hadOld) {
                    targetDir.deleteRecursively()
                }
            }
            if (!stagingDir.renameTo(targetDir)) {
                if (hadOld) {
                    backupDir.renameTo(targetDir)
                }
                stagingDir.deleteRecursively()
            } else if (backupDir.exists()) {
                backupDir.deleteRecursively()
            }
        } catch (_: Exception) {
            // Si falla la extracción, el motor Go sigue arrancando limpio en modo degradado.
        }
        return targetDir
    }

    private fun copyAssetTree(assetPath: String, destDir: File) {
        val children = assets.list(assetPath) ?: return
        val buf = ByteArray(64 * 1024)
        for (name in children) {
            if (name.isEmpty() || name == "." || name == ".." || name.contains('/') || name.contains('\\') || name.contains('\u0000')) {
                continue
            }
            val childAsset = "$assetPath/$name"
            val childDest = File(destDir, name)
            val sub = assets.list(childAsset)
            if (sub != null && sub.isNotEmpty()) {
                childDest.mkdirs()
                copyAssetTree(childAsset, childDest)
            } else {
                try {
                    assets.open(childAsset).use { input ->
                        childDest.parentFile?.mkdirs()
                        FileOutputStream(childDest).use { output ->
                            while (true) {
                                val read = input.read(buf)
                                if (read <= 0) break
                                output.write(buf, 0, read)
                            }
                        }
                    }
                } catch (_: IOException) {
                    // Directorio vacío en assets: omitir sin fallar.
                }
            }
        }
    }

    private fun daemonJsonFile(): File = File(stateDir(), "daemon.json")

    private fun readDaemonJson(): EngineEndpoint? {
        val f = daemonJsonFile()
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

    private fun probeHealth(ep: EngineEndpoint): Boolean {
        var conn: HttpURLConnection? = null
        return try {
            conn = (URL("${ep.baseUrl}/health").openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                setRequestProperty("X-Fischglas-Token", ep.token)
                connectTimeout = 1500
                readTimeout = 2000
                useCaches = false
            }
            conn.responseCode == 200
        } catch (_: Exception) {
            false
        } finally {
            try { conn?.disconnect() } catch (_: Exception) {}
        }
    }

    private fun startSupervisor() {
        if (!running.compareAndSet(false, true)) return
        supervisorThread = Thread({
            var backoffMs = 350L
            while (running.get()) {
                val bin = File(applicationInfo.nativeLibraryDir, "libfischglas.so")
                if (!bin.exists()) {
                    try { Thread.sleep(2000L) } catch (_: InterruptedException) { break }
                    continue
                }
                val sDir = stateDir()
                val tmpDir = File(cacheDir, "go-tmp").apply { mkdirs() }
                val bundledDir = syncBundledPacksFromApkIfNeeded()

                // Si quedó un daemon.json de un proceso muerto por OOM/SIGKILL, borrarlo
                // antes de relanzar para jamás entregar un puerto muerto al WebView.
                val existing = readDaemonJson()
                if (existing != null && !probeHealth(existing)) {
                    try { daemonJsonFile().delete() } catch (_: Exception) {}
                }

                var drainThread: Thread? = null
                try {
                    val pb = ProcessBuilder(bin.absolutePath, "daemon")
                        .directory(sDir)
                        .redirectErrorStream(true)
                    val env = pb.environment()
                    env["SUISO_DIR"] = sDir.absolutePath
                    env["FISCHGLAS_DIR"] = sDir.absolutePath
                    env["CLICK2SITE_DIR"] = sDir.absolutePath
                    env["SUISO_BUNDLED_PACKS_DIR"] = bundledDir.absolutePath
                    env["TMPDIR"] = tmpDir.absolutePath
                    env["HOME"] = filesDir.absolutePath
                    env["XDG_CONFIG_HOME"] = filesDir.absolutePath
                    // Acotar memoria del runtime Go para que el LMKD de Android no mate el proceso.
                    env["GOMEMLIMIT"] = "64MiB"
                    env["GOGC"] = "50"

                    val proc = pb.start()
                    engineProcess = proc
                    backoffMs = 350L

                    // Drenar stdout/stderr en todo momento para evitar bloqueo del pipe (64 KB).
                    drainThread = Thread({
                        try {
                            BufferedReader(InputStreamReader(proc.inputStream)).use { br ->
                                while (br.readLine() != null) {
                                    // Descartar sin imprimir en Logcat (nunca filtrar rutas ni tokens).
                                }
                            }
                        } catch (_: Exception) {
                        }
                    }, "FischglasEngineDrain").apply {
                        isDaemon = true
                        start()
                    }

                    // Esperar publicación de daemon.json vivo verificando /health con token.
                    val readyDeadline = System.currentTimeMillis() + 10_000L
                    while (running.get() && proc.isAlive && System.currentTimeMillis() < readyDeadline) {
                        val ep = readDaemonJson()
                        if (ep != null && probeHealth(ep)) {
                            publishEndpoint(ep)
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
                    drainThread?.interrupt()
                }
                if (!running.get()) break
                synchronized(restartLock) {
                    try {
                        restartLock.wait(backoffMs)
                    } catch (_: InterruptedException) {
                        return@Thread
                    }
                }
                backoffMs = (backoffMs * 2L).coerceAtMost(8_000L)
            }
        }, "FischglasEngineSupervisor").apply {
            isDaemon = true
            start()
        }
    }

    private fun startWatchdog() {
        if (watchdogThread != null) return
        watchdogThread = Thread({
            while (running.get()) {
                try {
                    Thread.sleep(15_000L)
                } catch (_: InterruptedException) {
                    break
                }
                if (!running.get()) break
                val ep = currentEndpoint
                val proc = engineProcess
                if (ep != null && proc != null && proc.isAlive && !probeHealth(ep)) {
                    // El proceso quedó congelado o el socket murió: reiniciar limpio.
                    triggerRestart()
                }
            }
        }, "FischglasEngineWatchdog").apply {
            isDaemon = true
            start()
        }
    }

    override fun onDestroy() {
        running.set(false)
        endpointListener = null
        try { engineProcess?.destroy() } catch (_: Exception) {}
        engineProcess = null
        supervisorThread?.interrupt()
        supervisorThread = null
        watchdogThread?.interrupt()
        watchdogThread = null
        currentEndpoint = null
        super.onDestroy()
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val ch = NotificationChannel(
                CHANNEL_ID,
                "Motor local Suisō",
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
            .setContentTitle("Suisō")
            .setContentText(text)
            .setOngoing(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }
}
