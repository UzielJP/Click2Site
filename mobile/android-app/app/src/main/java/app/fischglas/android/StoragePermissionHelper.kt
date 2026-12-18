package app.fischglas.android

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.Settings

/**
 * Gestiona el permiso de almacenamiento del explorador (Paso 7.3):
 * - Comprueba si MANAGE_EXTERNAL_STORAGE está concedido (Android 11+).
 * - Nunca pide el permiso sin pasar antes por la pantalla explicativa de la UI.
 * - Si el usuario lo niega, ofrece modo reducido (carpetas elegidas o almacenamiento privado).
 */
object StoragePermissionHelper {

    fun hasAllFilesAccess(): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            Environment.isExternalStorageManager()
        } else {
            true
        }
    }

    fun defaultExplorerRoot(context: Context): String {
        if (hasAllFilesAccess()) {
            return Environment.getExternalStorageDirectory().absolutePath
        }
        return (context.getExternalFilesDir(null) ?: context.filesDir).absolutePath
    }

    fun buildAllFilesSettingsIntent(context: Context): Intent {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            Intent(
                Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                Uri.parse("package:${context.packageName}")
            )
        } else {
            Intent(
                Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                Uri.parse("package:${context.packageName}")
            )
        }
    }
}
