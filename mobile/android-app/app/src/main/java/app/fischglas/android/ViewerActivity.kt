package app.fischglas.android

import android.annotation.SuppressLint
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Bundle
import android.os.IBinder
import android.webkit.JavascriptInterface
import android.webkit.WebView
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import org.json.JSONArray
import org.json.JSONObject
import java.io.File

/**
 * Opción B — Activity visor dedicada en pantalla completa para "Abrir con Suiso"
 * y "Compartir hacia Suiso" (ACTION_VIEW / ACTION_SEND / ACTION_SEND_MULTIPLE).
 *
 * - Corre separada de MainActivity (no carga ni muestra el explorador ni pide
 *   MANAGE_EXTERNAL_STORAGE).
 * - Usa el motor Go local (FischglasEngineService en 127.0.0.1) por detrás.
 * - Inyecta los metadatos del archivo antes de cargar viewer.html (cero race condition).
 * - Al tocar Atrás hace finish() y vuelve directo a la app de origen (WhatsApp/Descargas).
 */
class ViewerActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private lateinit var mediaController: FischglasMediaController
    private var engineService: FischglasEngineService? = null
    private var bound = false
    private var uiLoaded = false
    private var pageReady = false
    private var stagedFiles: List<StandaloneIntentHandler.StagedStandalone> = emptyList()
    private var stagingDone = false
    private var isSendIntent = false
    private var pendingPayloadAfterLoad: JSONObject? = null
    private val ownedTempDirs = mutableListOf<File>()

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as FischglasEngineService.LocalBinder).service()
            engineService = svc
            bound = true
            svc.setEndpointListener { ep ->
                runOnUiThread {
                    if (pageReady) pushEngineConfigToWebView(ep)
                }
            }
            Thread {
                val ep = svc.waitForEndpoint(12000L)
                runOnUiThread {
                    if (!uiLoaded) {
                        loadViewerUI(ep)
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
        createAndAttachWebView()

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (!pageReady) {
                    finish()
                    return
                }
                webView.evaluateJavascript("window.__FG_VIEWER_BACK__ ? window.__FG_VIEWER_BACK__() : false;") { result ->
                    if (result != "true") {
                        finish()
                    }
                }
            }
        })

        // Preparar los archivos recibidos en segundo plano y arrancar/enlazar el motor en paralelo.
        stageIntentAsync(intent, initial = true)
        startAndBindEngineService()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        stageIntentAsync(intent, initial = false)
    }

    override fun onDestroy() {
        mediaController.release()
        engineService?.setEndpointListener(null)
        if (bound) {
            unbindService(connection)
            bound = false
        }
        val dirsCopy = synchronized(ownedTempDirs) { ownedTempDirs.toList() }
        Thread {
            dirsCopy.forEach { dir ->
                try { dir.deleteRecursively() } catch (_: Exception) {}
            }
        }.start()
        super.onDestroy()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun createAndAttachWebView() {
        pageReady = false
        webView = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            settings.builtInZoomControls = true
            settings.displayZoomControls = false
            addJavascriptInterface(ViewerNativeBridge(), "FischglasViewerNative")
            addJavascriptInterface(ViewerNativeBridge(), "FischglasNative")
            webViewClient = LoopbackWebViewClient(
                assets = assets,
                engineProvider = { engineService },
                onReady = {
                    pageReady = true
                    pendingPayloadAfterLoad?.let { payload ->
                        pendingPayloadAfterLoad = null
                        dispatchFilesToWebView(payload)
                    }
                },
                onRendererCrash = {
                    uiLoaded = false
                    pageReady = false
                    createAndAttachWebView()
                    Thread {
                        val ep = engineService?.ensureHealthyEndpoint(6000L)
                        runOnUiThread { loadViewerUI(ep) }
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

    private fun stageIntentAsync(incoming: Intent, initial: Boolean) {
        val uris = StandaloneIntentHandler.extractUris(incoming)
        val sendFlag = StandaloneIntentHandler.isSendAction(incoming)
        Thread {
            val staged = StandaloneIntentHandler.stageMultipleUrisReadOnly(this, incoming, uris)
            synchronized(ownedTempDirs) {
                staged.forEach { ownedTempDirs.add(it.isolatedDir) }
            }
            val payload = buildStandalonePayload(staged, sendFlag, true)
            runOnUiThread {
                stagedFiles = staged
                stagingDone = true
                isSendIntent = sendFlag
                if (pageReady) {
                    dispatchFilesToWebView(payload)
                } else if (!initial || uiLoaded) {
                    pendingPayloadAfterLoad = payload
                }
            }
        }.start()
    }

    private fun buildStandalonePayload(
        list: List<StandaloneIntentHandler.StagedStandalone>,
        sendFlag: Boolean,
        ready: Boolean
    ): JSONObject {
        val arr = JSONArray()
        for (item in list) {
            arr.put(JSONObject().apply {
                put("cacheDir", item.isolatedDir.absolutePath)
                put("fileName", item.fileName)
                put("sizeBytes", item.sizeBytes)
            })
        }
        return JSONObject().apply {
            put("files", arr)
            put("isSend", sendFlag)
            put("ready", ready)
        }
    }

    private fun buildEngineConfigJson(ep: FischglasEngineService.EngineEndpoint?): JSONObject {
        return JSONObject().apply {
            put("baseURL", ep?.baseUrl ?: "")
            put("token", ep?.token ?: "")
            put("tokenHeader", "X-Suiso-Token")
            put("platform", "android")
        }
    }

    private fun pushEngineConfigToWebView(ep: FischglasEngineService.EngineEndpoint) {
        val cfgObj = buildEngineConfigJson(ep)
        webView.evaluateJavascript("window.__FG_UPDATE_ENGINE__ && window.__FG_UPDATE_ENGINE__($cfgObj);", null)
    }

    private fun dispatchFilesToWebView(payload: JSONObject) {
        webView.evaluateJavascript("window.__FG_OPEN_VIEWER_FILES__ && window.__FG_OPEN_VIEWER_FILES__($payload);", null)
    }

    private fun loadViewerUI(ep: FischglasEngineService.EngineEndpoint?) {
        val rawHtml = assets.open("viewer.html").bufferedReader().use { it.readText() }
        val cfgObj = buildEngineConfigJson(ep)
        val standaloneObj = buildStandalonePayload(stagedFiles, isSendIntent, stagingDone)
        val injected = rawHtml.replace(
            "<head>",
            "<head><script>window.__FG_ENGINE__=${cfgObj};window.__FG_STANDALONE__=${standaloneObj};window.__FG_VENDOR_BASE__='/shared/vendor/';</script>"
        )
        val base = ep?.baseUrl?.plus("/") ?: "http://127.0.0.1/"
        uiLoaded = true
        webView.loadDataWithBaseURL(base, injected, "text/html", "utf-8", null)
    }

    private inner class ViewerNativeBridge {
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
        fun closeViewer() {
            runOnUiThread { finish() }
        }

        @JavascriptInterface
        fun openMainExplorer() {
            runOnUiThread {
                val i = Intent(this@ViewerActivity, MainActivity::class.java).apply {
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                startActivity(i)
            }
        }

        @JavascriptInterface
        fun saveCurrentToDownloads(cacheDir: String, fileName: String): String {
            return StandaloneIntentHandler.copyStagedToDownloads(this@ViewerActivity, cacheDir, fileName) ?: ""
        }

        @JavascriptInterface
        fun updateMediaState(title: String, artist: String, playing: Boolean) {
            runOnUiThread {
                mediaController.updateNowPlaying(title, artist, playing)
            }
        }
    }
}
