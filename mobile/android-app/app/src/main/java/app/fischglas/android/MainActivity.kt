package app.fischglas.android

import android.annotation.SuppressLint
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.net.Uri
import android.os.Bundle
import android.os.Environment
import android.os.IBinder
import android.provider.DocumentsContract
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import org.json.JSONObject
import java.io.File

/**
 * Actividad principal del Explorador Suiso Móvil sobre el motor Go empaquetado:
 * - Usa el mismo FileAdapter HTTP de PC contra 127.0.0.1:<puerto> con token privado.
 * - Comparte LoopbackWebViewClient con ViewerActivity (assets offline, vendor JS/WASM y Range).
 * - Actualiza en vivo puerto/token en la WebView si Android reinicia libfischglas.so.
 * - "Abrir con Suiso" y "Compartir hacia Suiso" viven en ViewerActivity (Opción B).
 */
class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private lateinit var mediaController: FischglasMediaController
    private var engineService: FischglasEngineService? = null
    private var bound = false
    private var uiLoaded = false
    private var pageReady = false
    private var hadAllFilesAccess = false
    private var pendingStandaloneScript: String? = null

    private val pickReducedFolderLauncher =
        registerForActivityResult(ActivityResultContracts.OpenDocumentTree()) { uri ->
            val fallback = (getExternalFilesDir(null) ?: filesDir).absolutePath
            var resolved = fallback
            if (uri != null) {
                try {
                    contentResolver.takePersistableUriPermission(
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION
                    )
                } catch (_: SecurityException) {
                }
                resolveTreeUriToReadablePath(uri)?.let { resolved = it }
            }
            runOnUiThread {
                val q = JSONObject.quote(resolved)
                webView.evaluateJavascript("window.__FG_SET_ROOT__ && window.__FG_SET_ROOT__($q, true);", null)
            }
        }

    private fun resolveTreeUriToReadablePath(treeUri: Uri): String? {
        return try {
            val docId = DocumentsContract.getTreeDocumentId(treeUri) ?: return null
            val parts = docId.split(':', limit = 2)
            if (parts.size == 2 && parts[0].equals("primary", ignoreCase = true)) {
                val rel = parts[1].trimStart('/')
                val base = Environment.getExternalStorageDirectory()
                val target = if (rel.isEmpty()) base else File(base, rel)
                if (target.isDirectory && target.canRead()) target.absolutePath else null
            } else {
                null
            }
        } catch (_: Exception) {
            null
        }
    }

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as FischglasEngineService.LocalBinder).service()
            engineService = svc
            bound = true
            svc.setEndpointListener { ep ->
                runOnUiThread {
                    if (pageReady) {
                        pushEngineConfigToWebView(ep)
                    }
                }
            }
            Thread {
                val ep = svc.waitForEndpoint(12000L)
                runOnUiThread {
                    if (!uiLoaded) {
                        loadExplorerUI(ep)
                    } else if (ep != null && pageReady) {
                        pushEngineConfigToWebView(ep)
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

        createAndAttachWebView()

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (!pageReady) {
                    isEnabled = false
                    onBackPressedDispatcher.onBackPressed()
                    isEnabled = true
                    return
                }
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
        pageReady = false
        webView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(NativeBridge(), "FischglasNative")
            webViewClient = LoopbackWebViewClient(
                assets = assets,
                engineProvider = { engineService },
                onReady = {
                    pageReady = true
                    pendingStandaloneScript?.let { js ->
                        pendingStandaloneScript = null
                        webView.evaluateJavascript(js, null)
                    }
                },
                onRendererCrash = {
                    uiLoaded = false
                    pageReady = false
                    createAndAttachWebView()
                    Thread {
                        val ep = engineService?.ensureHealthyEndpoint(6000L)
                        runOnUiThread { loadExplorerUI(ep) }
                    }.start()
                }
            )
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

    override fun onResume() {
        super.onResume()
        val nowHasAccess = StoragePermissionHelper.hasAllFilesAccess()
        val newlyGranted = nowHasAccess && !hadAllFilesAccess
        hadAllFilesAccess = nowHasAccess

        val svc = engineService
        if (svc != null && pageReady) {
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
        } else if (newlyGranted && pageReady) {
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
            put("tokenHeader", "X-Suiso-Token")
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
            "<head><script>window.__FG_ENGINE__=${cfgObj};window.__FG_VENDOR_BASE__='/shared/vendor/';</script>"
        )
        val base = ep?.baseUrl?.plus("/") ?: "http://127.0.0.1/"
        uiLoaded = true
        webView.loadDataWithBaseURL(base, injected, "text/html", "utf-8", null)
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
