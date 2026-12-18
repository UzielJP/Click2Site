package app.fischglas.android

import android.annotation.SuppressLint
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Build
import android.os.Bundle
import android.os.IBinder
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import org.json.JSONObject
import java.io.FilterInputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

/**
 * Actividad principal Android sobre el motor Go empaquetado (Suisō Móvil):
 * - Usa el mismo FileAdapter HTTP de PC contra 127.0.0.1:<puerto> con token privado.
 * - Actualiza en vivo puerto/token en la WebView si Android reinicia libfischglas.so.
 * - Reescribe peticiones de medios/miniaturas al puerto vivo actual, reenvía cabeceras Range
 *   para audio/video y cierra siempre cada HttpURLConnection sin fugas de sockets.
 * - Recupera el renderizador WebView ante OOM (onRenderProcessGone) y conserva la carpeta actual al volver.
 */
class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private lateinit var mediaController: FischglasMediaController
    private var engineService: FischglasEngineService? = null
    private var bound = false
    private var uiLoaded = false
    private var hadAllFilesAccess = false
    private var pendingIntent: Intent? = null

    private val pickReducedFolderLauncher =
        registerForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
            val fallback = (getExternalFilesDir(null) ?: filesDir).absolutePath
            if (uri != null) {
                try {
                    contentResolver.takePersistableUriPermission(
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION
                    )
                } catch (_: SecurityException) {
                }
            }
            runOnUiThread {
                val q = JSONObject.quote(fallback)
                webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($q, true);", null)
            }
        }

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as FischglasEngineService.LocalBinder).service()
            engineService = svc
            bound = true
            svc.setEndpointListener { ep ->
                runOnUiThread {
                    if (uiLoaded) {
                        pushEngineConfigToWebView(ep)
                    }
                }
            }
            Thread {
                val ep = svc.waitForEndpoint(12000L)
                runOnUiThread {
                    if (!uiLoaded) {
                        loadExplorerUI(ep)
                    } else if (ep != null) {
                        pushEngineConfigToWebView(ep)
                    }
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

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        mediaController = FischglasMediaController(this)
        hadAllFilesAccess = StoragePermissionHelper.hasAllFilesAccess()
        pendingIntent = intent

        createAndAttachWebView()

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

        startAndBindEngineService()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun createAndAttachWebView() {
        webView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(NativeBridge(), "FischglasNative")
            webViewClient = LoopbackAuthWebViewClient()
        }
        setContentView(webView)
    }

    private fun startAndBindEngineService() {
        val svcIntent = Intent(this, FischglasEngineService::class.java)
        try {
            ContextCompat.startForegroundService(this, svcIntent)
        } catch (_: Exception) {
            try { startService(svcIntent) } catch (_: Exception) {}
        }
        bindService(svcIntent, connection, Context.BIND_AUTO_CREATE)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleIncomingIntent(intent)
    }

    override fun onResume() {
        super.onResume()
        val nowHasAccess = StoragePermissionHelper.hasAllFilesAccess()
        val newlyGranted = nowHasAccess && !hadAllFilesAccess
        hadAllFilesAccess = nowHasAccess

        // Al volver del segundo plano, verificar que el motor siga vivo y actualizar puerto/token si cambió.
        val svc = engineService
        if (svc != null && uiLoaded) {
            Thread {
                val ep = svc.ensureHealthyEndpoint(6000L)
                runOnUiThread {
                    if (ep != null) {
                        pushEngineConfigToWebView(ep)
                    }
                    if (newlyGranted) {
                        val root = JSONObject.quote(StoragePermissionHelper.defaultExplorerRoot(this))
                        webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($root, false);", null)
                    }
                }
            }.start()
        } else if (newlyGranted && uiLoaded) {
            val root = JSONObject.quote(StoragePermissionHelper.defaultExplorerRoot(this))
            webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($root, false);", null)
        }
    }

    override fun onDestroy() {
        mediaController.release()
        engineService?.setEndpointListener(null)
        if (bound) {
            unbindService(connection)
            bound = false
        }
        super.onDestroy()
    }

    private fun buildEngineConfigJson(ep: FischglasEngineService.EngineEndpoint?): JSONObject {
        val defaultRoot = StoragePermissionHelper.defaultExplorerRoot(this)
        return JSONObject().apply {
            put("baseURL", ep?.baseUrl ?: "")
            put("token", ep?.token ?: "")
            put("tokenHeader", "X-Fischglas-Token")
            put("platform", "android")
            put("defaultRoot", if (StoragePermissionHelper.hasAllFilesAccess()) defaultRoot else "")
        }
    }

    private fun pushEngineConfigToWebView(ep: FischglasEngineService.EngineEndpoint) {
        val cfgObj = buildEngineConfigJson(ep)
        webView.evaluateJavascript("window.__FG_UPDATE_ENGINE__ && window.__FG_UPDATE_ENGINE__($cfgObj);", null)
    }

    private fun loadExplorerUI(ep: FischglasEngineService.EngineEndpoint?) {
        val rawHtml = assets.open("index.html").bufferedReader().use { it.readText() }
        val cfgObj = buildEngineConfigJson(ep)
        val injected = rawHtml.replace(
            "<head>",
            "<head><script>window.__FG_ENGINE__=${cfgObj};</script>"
        )
        val base = ep?.baseUrl?.plus("/") ?: "http://127.0.0.1/"
        uiLoaded = true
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
     * Cierra siempre la conexión HttpURLConnection cuando WebView termina de leer el stream.
     */
    private class ClosingHttpStream(
        input: InputStream,
        private val conn: HttpURLConnection
    ) : FilterInputStream(input) {
        override fun close() {
            try {
                super.close()
            } finally {
                try { conn.disconnect() } catch (_: Exception) {}
            }
        }
    }

    /**
     * Inyecta el token del demonio en peticiones de medios/miniaturas hacia 127.0.0.1
     * reescribiendo siempre al puerto vivo actual, y sirve los assets estáticos locales
     * (carpeta mobile/www) desde APK assets sin red.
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

            // Reenviar lecturas multimedia/miniaturas GET hacia el puerto vivo actual del motor Go.
            if (req.method == "GET" && (path == "/explorer/file" || path == "/explorer/ebook/cbz/page" || path == "/qr")) {
                val svc = engineService ?: return null
                val ep = svc.getEndpoint() ?: svc.ensureHealthyEndpoint(4000L) ?: return null
                val query = uri.encodedQuery
                val liveUrl = ep.baseUrl + path + (if (!query.isNullOrEmpty()) "?$query" else "")
                return proxyLoopbackGet(liveUrl, ep.token, req.requestHeaders)
                    ?: run {
                        // Si falló porque el motor justo se reinició, reintentar una vez con el nuevo endpoint.
                        val fresh = svc.ensureHealthyEndpoint(4000L) ?: return@run null
                        val retryUrl = fresh.baseUrl + path + (if (!query.isNullOrEmpty()) "?$query" else "")
                        proxyLoopbackGet(retryUrl, fresh.token, req.requestHeaders)
                    }
            }
            return null
        }

        private fun proxyLoopbackGet(
            liveUrl: String,
            token: String,
            reqHeaders: Map<String, String>?
        ): WebResourceResponse? {
            var conn: HttpURLConnection? = null
            return try {
                conn = (URL(liveUrl).openConnection() as HttpURLConnection).apply {
                    requestMethod = "GET"
                    setRequestProperty("X-Fischglas-Token", token)
                    reqHeaders?.get("Range")?.let { setRequestProperty("Range", it) }
                    connectTimeout = 3000
                    readTimeout = 20000
                    useCaches = false
                }
                val code = conn.responseCode
                val reason = conn.responseMessage?.takeIf { it.isNotBlank() } ?: "OK"
                val ct = conn.contentType ?: "application/octet-stream"
                val mime = ct.substringBefore(';').trim()
                val enc = when {
                    ct.contains("charset=") -> ct.substringAfter("charset=").substringBefore(';').trim()
                    mime.startsWith("text/") || mime == "image/svg+xml" || mime == "application/json" -> "utf-8"
                    else -> null
                }
                val rawStream = if (code >= 400) conn.errorStream else conn.inputStream
                val wrapped = if (rawStream != null) ClosingHttpStream(rawStream, conn) else {
                    conn.disconnect()
                    null
                }
                val respHeaders = mutableMapOf<String, String>()
                listOf("Accept-Ranges", "Content-Range", "Content-Length", "Cache-Control", "Content-Security-Policy")
                    .forEach { h -> conn.getHeaderField(h)?.let { respHeaders[h] = it } }
                WebResourceResponse(mime, enc, code, reason, respHeaders, wrapped)
            } catch (_: Exception) {
                try { conn?.disconnect() } catch (_: Exception) {}
                null
            }
        }

        override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                uiLoaded = false
                try { view?.destroy() } catch (_: Exception) {}
                createAndAttachWebView()
                Thread {
                    val ep = engineService?.ensureHealthyEndpoint(6000L)
                    runOnUiThread { loadExplorerUI(ep) }
                }.start()
                return true
            }
            return false
        }
    }

    private inner class NativeBridge {
        @JavascriptInterface
        fun getEngineConfig(): String {
            return buildEngineConfigJson(engineService?.getEndpoint()).toString()
        }

        @JavascriptInterface
        fun ensureEngine(): String {
            val ep = engineService?.ensureHealthyEndpoint(8000L)
            return buildEngineConfigJson(ep).toString()
        }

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
