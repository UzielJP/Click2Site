package app.fischglas.android

import android.annotation.SuppressLint
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Bundle
import android.os.IBinder
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * Actividad principal Android sobre el motor Go empaquetado (Paso 7).
 * - Usa el mismo FileAdapter HTTP de PC contra 127.0.0.1:<puerto> con token privado.
 * - Inyecta el token en cabeceras HTTP para recursos <img>/<audio>/<video> sin ponerlo en URLs ni logs.
 * - Soporta pantalla explicativa de permisos + modo reducido, content:// en caché de solo lectura,
 *   botón atrás navegando carpetas/visores, rotación y MediaSession en segundo plano.
 */
class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private lateinit var mediaController: FischglasMediaController
    private var engineService: FischglasEngineService? = null
    private var bound = false
    private var pendingIntent: Intent? = null

    private val pickReducedFolderLauncher =
        registerForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
            val fallback = (getExternalFilesDir(null) ?: filesDir).absolutePath
            val rootToUse = if (uri != null) {
                try {
                    contentResolver.takePersistableUriPermission(
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION
                    )
                } catch (_: SecurityException) {
                }
                fallback
            } else {
                fallback
            }
            runOnUiThread {
                val q = JSONObject.quote(rootToUse)
                webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($q, true);", null)
            }
        }

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as FischglasEngineService.LocalBinder).service()
            engineService = svc
            bound = true
            Thread {
                val ep = svc.waitForEndpoint(6000L)
                runOnUiThread {
                    loadExplorerUI(ep)
                    pendingIntent?.let {
                        handleIncomingIntent(it)
                        pendingIntent = null
                    }
                }
            }.start()
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            bound = false
            engineService = null
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        mediaController = FischglasMediaController(this)
        pendingIntent = intent

        webView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(NativeBridge(), "FischglasNative")
            webViewClient = LoopbackAuthWebViewClient()
        }
        setContentView(webView)

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                webView.evaluateJavascript("window.__FG_ON_BACK__ ? window.__FG_ON_BACK__() : false;") { result ->
                    if (result != "true") {
                        isEnabled = false
                        onBackPressedDispatcher.onBackPressed()
                        isEnabled = true
                    }
                }
            }
        })

        val svcIntent = Intent(this, FischglasEngineService::class.java)
        ContextCompat.startForegroundService(this, svcIntent)
        bindService(svcIntent, connection, Context.BIND_AUTO_CREATE)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        if (StoragePermissionHelper.hasAllFilesAccess()) {
            val root = JSONObject.quote(StoragePermissionHelper.defaultExplorerRoot(this))
            webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($root, false);", null)
        }
    }

    override fun onDestroy() {
        mediaController.release()
        if (bound) {
            unbindService(connection)
            bound = false
        }
        super.onDestroy()
    }

    private fun loadExplorerUI(ep: FischglasEngineService.EngineEndpoint?) {
        val rawHtml = assets.open("index.html").bufferedReader().use { it.readText() }
        val defaultRoot = StoragePermissionHelper.defaultExplorerRoot(this)
        val cfgObj = JSONObject().apply {
            put("baseURL", ep?.baseUrl ?: "")
            put("token", ep?.token ?: "")
            put("tokenHeader", "X-Fischglas-Token")
            put("platform", "android")
            put("defaultRoot", if (StoragePermissionHelper.hasAllFilesAccess()) defaultRoot else "")
        }
        val injected = rawHtml.replace(
            "<head>",
            "<head><script>window.__FG_ENGINE__=${cfgObj};</script>"
        )
        val base = ep?.baseUrl?.plus("/") ?: "http://127.0.0.1/"
        webView.loadDataWithBaseURL(base, injected, "text/html", "utf-8", null)
    }

    private fun handleIncomingIntent(intent: Intent) {
        val uris = StandaloneIntentHandler.extractUris(intent)
        if (uris.isEmpty()) return
        Thread {
            val staged = StandaloneIntentHandler.stageSingleUriReadOnly(this, intent, uris.first()) ?: return@Thread
            runOnUiThread {
                val dirQ = JSONObject.quote(staged.isolatedDir.absolutePath)
                val nameQ = JSONObject.quote(staged.fileName)
                webView.evaluateJavascript(
                    "window.__FG_OPEN_STANDALONE__ && window.__FG_OPEN_STANDALONE__($dirQ, $nameQ, ${staged.sizeBytes});",
                    null
                )
            }
        }.start()
    }

    /**
     * Inyecta el token del demonio en peticiones de medios hacia 127.0.0.1
     * y sirve los assets estáticos locales (carpeta shared y mobile.css) desde APK assets.
     */
    private inner class LoopbackAuthWebViewClient : WebViewClient() {
        override fun shouldInterceptRequest(
            view: WebView?,
            request: WebResourceRequest?
        ): WebResourceResponse? {
            val req = request ?: return null
            val uri = req.url ?: return null
            if (uri.host != "127.0.0.1" && uri.host != "localhost") return null
            val path = uri.path ?: return null

            // Servir assets web locales empaquetados (carpeta mobile/www) sin red.
            if (path == "/mobile.css" || path == "/icon-256.png" || path.startsWith("/shared/")) {
                val assetRel = path.trimStart('/')
                return try {
                    val mime = when {
                        assetRel.endsWith(".css") -> "text/css"
                        assetRel.endsWith(".js") -> "application/javascript"
                        assetRel.endsWith(".png") -> "image/png"
                        assetRel.endsWith(".svg") -> "image/svg+xml"
                        assetRel.endsWith(".ico") -> "image/x-icon"
                        else -> "application/octet-stream"
                    }
                    val enc = if (mime.startsWith("image/") && mime != "image/svg+xml") null else "utf-8"
                    WebResourceResponse(mime, enc, assets.open(assetRel))
                } catch (_: Exception) {
                    null
                }
            }

            // Reenviar lecturas multimedia GET hacia el motor Go adjuntando cabecera de token privada.
            if (req.method == "GET" && (path == "/explorer/file" || path == "/explorer/ebook/cbz/page" || path == "/qr")) {
                val ep = engineService?.getEndpoint() ?: return null
                return try {
                    val conn = URL(uri.toString()).openConnection() as HttpURLConnection
                    conn.requestMethod = "GET"
                    conn.setRequestProperty("X-Fischglas-Token", ep.token)
                    conn.connectTimeout = 3000
                    conn.readTimeout = 15000
                    val ct = conn.contentType ?: "application/octet-stream"
                    val mime = ct.substringBefore(';').trim()
                    val enc = if (ct.contains("charset=")) ct.substringAfter("charset=").trim() else "utf-8"
                    WebResourceResponse(mime, enc, conn.inputStream)
                } catch (_: Exception) {
                    null
                }
            }
            return null
        }
    }

    private inner class NativeBridge {
        @JavascriptInterface
        fun requestAllFilesAccess() {
            runOnUiThread {
                startActivity(StoragePermissionHelper.buildAllFilesSettingsIntent(this@MainActivity))
            }
        }

        @JavascriptInterface
        fun pickReducedFolder() {
            runOnUiThread {
                pickReducedFolderLauncher.launch(null)
            }
        }

        @JavascriptInterface
        fun updateMediaState(title: String, artist: String, playing: Boolean) {
            runOnUiThread {
                mediaController.updateNowPlaying(title, artist, playing)
            }
        }
    }
}
