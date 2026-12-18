package app.fischglas.android

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import java.io.File
import java.util.UUID

/**
 * Recibe archivos sueltos vía ACTION_VIEW / ACTION_SEND / ACTION_SEND_MULTIPLE (content://)
 * sin requerir MANAGE_EXTERNAL_STORAGE ni exponer el resto del disco (Paso 4B-E y Paso 7.4).
 *
 * Copia el recurso de forma acotada a una subcarpeta aislada en caché de solo lectura.
 */
object StandaloneIntentHandler {

    private const val MAX_STANDALONE_BYTES: Long = 128L * 1024L * 1024L // 128 MiB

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

    fun stageSingleUriReadOnly(context: Context, intent: Intent, uri: Uri): StagedStandalone? {
        // Pedir permiso persistente cuando el proveedor lo ofrezca (solo lectura).
        val flags = intent.flags and Intent.FLAG_GRANT_READ_URI_PERMISSION
        if (flags != 0 && "content" == uri.scheme) {
            try {
                context.contentResolver.takePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            } catch (_: SecurityException) {
                // El proveedor solo otorgó permiso temporal: seguimos leyendo el stream una vez.
            }
        }

        val safeName = sanitizeFileName(resolveDisplayName(context, uri))
        val isolatedDir = File(File(context.cacheDir, "standalone"), UUID.randomUUID().toString()).apply {
            mkdirs()
        }
        val destFile = File(isolatedDir, safeName)

        var total = 0L
        context.contentResolver.openInputStream(uri)?.use { input ->
            destFile.outputStream().use { out ->
                val buf = ByteArray(16 * 1024)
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

        // Marcar el archivo staged como solo lectura; la raíz entregada al motor es solo isolatedDir.
        destFile.setReadOnly()
        return StagedStandalone(isolatedDir, safeName, total)
    }

    private fun resolveDisplayName(context: Context, uri: Uri): String {
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                val idx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (idx >= 0) {
                    val v = c.getString(idx)
                    if (!v.isNullOrBlank()) return v
                }
            }
        }
        return uri.lastPathSegment ?: "archivo-recibido"
    }

    private fun sanitizeFileName(raw: String): String {
        val base = raw.substringAfterLast('/').substringAfterLast('\\').trim()
        val cleaned = base.replace(Regex("[\\x00-\\x1F:*?\"<>|]"), "_")
        if (cleaned.isEmpty() || cleaned == "." || cleaned == "..") return "archivo"
        return cleaned
    }
}
