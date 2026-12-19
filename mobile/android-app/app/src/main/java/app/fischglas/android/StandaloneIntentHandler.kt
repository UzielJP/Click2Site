package app.fischglas.android

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Environment
import android.provider.OpenableColumns
import android.webkit.MimeTypeMap
import java.io.File
import java.util.UUID

/**
 * Recibe uno o varios archivos sueltos vía ACTION_VIEW / ACTION_SEND / ACTION_SEND_MULTIPLE (content://)
 * sin requerir MANAGE_EXTERNAL_STORAGE ni exponer el resto del disco (Paso 4B-E y Paso 7.4).
 *
 * Copia cada recurso a una subcarpeta aislada en caché de solo lectura (hasta 512 MiB)
 * y purga automáticamente carpetas temporales viejas (> 2 h).
 */
object StandaloneIntentHandler {

    private const val MAX_STANDALONE_BYTES: Long = 512L * 1024L * 1024L // 512 MiB
    private const val STALE_CACHE_MS: Long = 2L * 60L * 60L * 1000L

    data class StagedStandalone(
        val isolatedDir: File,
        val fileName: String,
        val sizeBytes: Long
    )

    fun extractUris(intent: Intent?): List<Uri> {
        if (intent == null) return emptyList()
        return when (intent.action) {
            Intent.ACTION_VIEW -> listOfNotNull(intent.data)
            Intent.ACTION_SEND -> {
                @Suppress("DEPRECATION")
                listOfNotNull(intent.getParcelableExtra(Intent.EXTRA_STREAM))
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                @Suppress("DEPRECATION")
                intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM) ?: emptyList()
            }
            else -> emptyList()
        }
    }

    fun isSendAction(intent: Intent?): Boolean {
        val a = intent?.action ?: return false
        return a == Intent.ACTION_SEND || a == Intent.ACTION_SEND_MULTIPLE
    }

    fun pruneOldCache(context: Context) {
        val base = File(context.cacheDir, "standalone")
        if (!base.isDirectory) return
        val cutoff = System.currentTimeMillis() - STALE_CACHE_MS
        base.listFiles()?.forEach { child ->
            if (child.lastModified() < cutoff) {
                try { child.deleteRecursively() } catch (_: Exception) {}
            }
        }
    }

    fun stageMultipleUrisReadOnly(context: Context, intent: Intent, uris: List<Uri>): List<StagedStandalone> {
        pruneOldCache(context)
        val out = mutableListOf<StagedStandalone>()
        for (u in uris.take(20)) {
            stageSingleUriReadOnly(context, intent, u)?.let { out.add(it) }
        }
        return out
    }

    fun stageSingleUriReadOnly(context: Context, intent: Intent, uri: Uri): StagedStandalone? {
        val flags = intent.flags and Intent.FLAG_GRANT_READ_URI_PERMISSION
        if (flags != 0 && "content" == uri.scheme) {
            try {
                context.contentResolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            } catch (_: SecurityException) {
            }
        }

        val safeName = sanitizeFileName(resolveDisplayName(context, intent, uri))
        val isolatedDir = File(File(context.cacheDir, "standalone"), UUID.randomUUID().toString()).apply {
            mkdirs()
        }
        val destFile = File(isolatedDir, safeName)

        var total = 0L
        try {
            context.contentResolver.openInputStream(uri)?.use { input ->
                destFile.outputStream().use { out ->
                    val buf = ByteArray(32 * 1024)
                    while (true) {
                        val n = input.read(buf)
                        if (n <= 0) break
                        total += n
                        if (total > MAX_STANDALONE_BYTES) {
                            destFile.delete()
                            isolatedDir.deleteRecursively()
                            return null
                        }
                        out.write(buf, 0, n)
                    }
                }
            } ?: return null
        } catch (_: Exception) {
            try { isolatedDir.deleteRecursively() } catch (_: Exception) {}
            return null
        }

        destFile.setReadOnly()
        return StagedStandalone(isolatedDir, safeName, total)
    }

    fun copyStagedToDownloads(context: Context, cacheDirPath: String, fileName: String): String? {
        val src = File(cacheDirPath, sanitizeFileName(fileName))
        if (!src.isFile) return null
        val targetBase = if (StoragePermissionHelper.hasAllFilesAccess()) {
            File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), "Suiso")
        } else {
            File(context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS) ?: context.filesDir, "Suiso")
        }
        targetBase.mkdirs()
        var dst = File(targetBase, src.name)
        var n = 1
        while (dst.exists() && n < 100) {
            val dot = src.name.lastIndexOf('.')
            val cand = if (dot > 0) "${src.name.substring(0, dot)}-$n${src.name.substring(dot)}" else "${src.name}-$n"
            dst = File(targetBase, cand)
            n++
        }
        return try {
            src.copyTo(dst, overwrite = false)
            dst.absolutePath
        } catch (_: Exception) {
            null
        }
    }

    private fun resolveDisplayName(context: Context, intent: Intent, uri: Uri): String {
        var name: String? = null
        try {
            context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                if (c.moveToFirst()) {
                    val idx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    if (idx >= 0) {
                        val v = c.getString(idx)
                        if (!v.isNullOrBlank()) name = v
                    }
                }
            }
        } catch (_: Exception) {}
        if (name.isNullOrBlank()) {
            name = uri.lastPathSegment?.substringAfterLast('/') ?: "archivo-recibido"
        }
        val clean = name!!
        if (!clean.contains('.')) {
            val mime = context.contentResolver.getType(uri) ?: intent.type
            val ext = if (!mime.isNullOrBlank()) MimeTypeMap.getSingleton().getExtensionFromMimeType(mime) else null
            if (!ext.isNullOrBlank()) {
                return "$clean.$ext"
            }
        }
        return clean
    }

    private fun sanitizeFileName(raw: String): String {
        val base = raw.substringAfterLast('/').substringAfterLast('\\').trim()
        val cleaned = base.replace(Regex("[\\x00-\\x1F:*?\"<>|]"), "_")
        if (cleaned.isEmpty() || cleaned == "." || cleaned == "..") return "archivo"
        return cleaned
    }
}
