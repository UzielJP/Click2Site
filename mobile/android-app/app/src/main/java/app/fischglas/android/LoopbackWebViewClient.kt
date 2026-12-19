package app.fischglas.android

import android.content.res.AssetManager
import android.os.Build
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import java.io.FilterInputStream
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

/**
 * WebViewClient compartido por MainActivity y ViewerActivity:
 * - Sirve assets web locales (mobile/www y librerías vendor JS/WASM) sin red.
 * - Reescribe peticiones GET multimedia/miniaturas/CBZ/EPUB/QR hacia el puerto vivo
 *   actual del motor Go en 127.0.0.1 con X-Suiso-Token, reenvía Range y cierra sockets.
 * - Notifica onPageFinished y recuperación de renderizador WebView ante OOM.
 */
class LoopbackWebViewClient(
    private val assets: AssetManager,
    private val engineProvider: () -> FischglasEngineService?,
    private val onReady: (() -> Unit)? = null,
    private val onRendererCrash: (() -> Unit)? = null
) : WebViewClient() {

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

    override fun onPageFinished(view: WebView?, url: String?) {
        super.onPageFinished(view, url)
        onReady?.invoke()
    }

    override fun shouldInterceptRequest(
        view: WebView?,
        request: WebResourceRequest?
    ): WebResourceResponse? {
        val req = request ?: return null
        val uri = req.url ?: return null
        if (uri.host != "127.0.0.1" && uri.host != "localhost") return null
        val path = uri.path ?: return null

        // Servir assets estáticos empaquetados (mobile/www y librerías offline en /shared/vendor/).
        if (path == "/mobile.css" || path == "/icon-256.png" || path == "/viewer.html" || path.startsWith("/shared/")) {
            val assetRel = path.trimStart('/')
            return try {
                val lower = assetRel.lowercase()
                val mime = when {
                    lower.endsWith(".css") -> "text/css"
                    lower.endsWith(".js") || lower.endsWith(".mjs") -> "application/javascript"
                    lower.endsWith(".wasm") -> "application/wasm"
                    lower.endsWith(".json") -> "application/json"
                    lower.endsWith(".html") -> "text/html"
                    lower.endsWith(".png") -> "image/png"
                    lower.endsWith(".svg") -> "image/svg+xml"
                    lower.endsWith(".ico") -> "image/x-icon"
                    else -> "application/octet-stream"
                }
                val enc = when {
                    mime == "application/wasm" || mime == "application/octet-stream" -> null
                    mime.startsWith("image/") && mime != "image/svg+xml" -> null
                    else -> "utf-8"
                }
                val headers = mutableMapOf(
                    "Access-Control-Allow-Origin" to "*",
                    "Cache-Control" to "no-store"
                )
                WebResourceResponse(mime, enc, 200, "OK", headers, assets.open(assetRel))
            } catch (_: Exception) {
                null
            }
        }

        // Packs opcionales de fábrica (/packs/serve/...):
        // Si la petición ya apunta al puerto vivo y trae ?t=, cookie suiso_pack_tok o X-Suiso-Token,
        // dejar pasar al stack HTTP nativo de Chromium para preservar Brotli (Content-Encoding: br)
        // y COOP/COEP reales. Si falta token o cambió de puerto, reenviar autenticado al puerto vivo.
        if (req.method == "GET" && path.startsWith("/packs/serve/")) {
            val svc = engineProvider() ?: return null
            val ep = svc.getEndpoint() ?: svc.ensureHealthyEndpoint(4000L) ?: return null
            val hdrs = req.requestHeaders
            val hasDirectAuth = !uri.getQueryParameter("t").isNullOrEmpty() ||
                (hdrs?.get("Cookie")?.contains("suiso_pack_tok=") == true) ||
                !hdrs?.get("X-Suiso-Token").isNullOrEmpty()
            if (hasDirectAuth && uri.port == ep.port) {
                return null
            }
            val query = uri.encodedQuery
            val liveUrl = ep.baseUrl + path + (if (!query.isNullOrEmpty()) "?$query" else "")
            return proxyLoopbackGet(liveUrl, ep.token, hdrs)
                ?: run {
                    val fresh = svc.ensureHealthyEndpoint(4000L) ?: return@run null
                    val retryUrl = fresh.baseUrl + path + (if (!query.isNullOrEmpty()) "?$query" else "")
                    proxyLoopbackGet(retryUrl, fresh.token, hdrs)
                }
        }

        // Reenviar lecturas GET directas (medios, miniaturas, páginas CBZ/CBR, recursos EPUB, QR)
        // al puerto vivo actual del motor Go con autenticación en cabecera.
        if (req.method == "GET" && (
                path == "/explorer/file" ||
                path == "/explorer/ebook/cbz/page" ||
                path == "/explorer/ebook/epub/resource" ||
                path == "/qr"
            )) {
            val svc = engineProvider() ?: return null
            val ep = svc.getEndpoint() ?: svc.ensureHealthyEndpoint(4000L) ?: return null
            val query = uri.encodedQuery
            val liveUrl = ep.baseUrl + path + (if (!query.isNullOrEmpty()) "?$query" else "")
            return proxyLoopbackGet(liveUrl, ep.token, req.requestHeaders)
                ?: run {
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
                setRequestProperty("X-Suiso-Token", token)
                setRequestProperty("X-Fischglas-Token", token)
                reqHeaders?.get("Range")?.let { setRequestProperty("Range", it) }
                connectTimeout = 3000
                readTimeout = 30000
                useCaches = false
            }
            val code = conn.responseCode
            val reason = conn.responseMessage?.takeIf { it.isNotBlank() } ?: "OK"
            val ct = conn.contentType ?: "application/octet-stream"
            val mime = ct.substringBefore(';').trim()
            val enc = when {
                ct.contains("charset=") -> ct.substringAfter("charset=").substringBefore(';').trim()
                mime.startsWith("text/") || mime == "image/svg+xml" || mime == "application/json" || mime == "application/javascript" -> "utf-8"
                else -> null
            }
            val rawStream = if (code >= 400) conn.errorStream else conn.inputStream
            val wrapped = if (rawStream != null) ClosingHttpStream(rawStream, conn) else {
                conn.disconnect()
                null
            }
            val respHeaders = mutableMapOf<String, String>()
            listOf(
                "Accept-Ranges", "Content-Range", "Content-Length", "Cache-Control",
                "Content-Security-Policy", "Content-Encoding", "Vary",
                "X-Content-Type-Options", "Referrer-Policy",
                "Cross-Origin-Opener-Policy", "Cross-Origin-Embedder-Policy",
                "Cross-Origin-Resource-Policy"
            )
                .forEach { h -> conn.getHeaderField(h)?.let { respHeaders[h] = it } }
            WebResourceResponse(mime, enc, code, reason, respHeaders, wrapped)
        } catch (_: Exception) {
            try { conn?.disconnect() } catch (_: Exception) {}
            null
        }
    }

    override fun onRenderProcessGone(view: WebView?, detail: RenderProcessGoneDetail?): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            try { view?.destroy() } catch (_: Exception) {}
            onRendererCrash?.invoke()
            return true
        }
        return false
    }
}
