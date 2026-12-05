package com.wifibox

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import android.system.ErrnoException
import android.system.Os
import android.system.OsConstants
import java.io.File
import java.io.IOException
import java.util.concurrent.Executors

internal object FileStore {
    val worker = Executors.newSingleThreadExecutor()

    fun folder(context: Context) = File(context.filesDir, "shared").apply { mkdirs() }

    fun list(context: Context): List<File> {
        return folder(context).listFiles { file -> !file.name.startsWith(".") && file.isFile }
            .orEmpty().sortedByDescending { it.lastModified() }
    }

    fun import(context: Context, uri: Uri) {
        val resolver = context.contentResolver
        val displayName = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)
            ?.use { if (it.moveToFirst()) it.getString(0) else null } ?: "Tep"
        val name = displayName.map {
            if (it.isISOControl() || it in "\\/:*?\"<>|") '_' else it
        }.joinToString("").trim(' ', '.').ifEmpty { "Tep" }
        val sanitized = if (name.toByteArray().size <= 220) name else "Tep-" + name.takeLast(48)
        val directory = folder(context)
        val staging = File.createTempFile(".incoming-", ".tmp", directory)
        try {
            val stream = resolver.openInputStream(uri) ?: throw IOException("Cannot open file")
            stream.use { input -> staging.outputStream().use { input.copyTo(it) } }
            publish(staging, directory, sanitized)
        } finally {
            staging.delete()
        }
    }

    private fun publish(staging: File, directory: File, name: String) {
        val dot = name.lastIndexOf('.')
        val extension = if (dot > 0 && name.substring(dot).toByteArray().size <= 32) name.substring(dot) else ""
        val stem = name.removeSuffix(extension)
        repeat(1000) { index ->
            val target = if (index == 0) name else "$stem (${index + 1})$extension"
            val destination = File(directory, target)
            // Use the same exclusive reservation as uploads from a browser.
            val claim = File(directory, ".reserve-$target")
            if (!claim.createNewFile()) return@repeat
            try {
                try {
                    Os.lstat(destination.absolutePath)
                    return@repeat
                } catch (error: ErrnoException) {
                    if (error.errno != OsConstants.ENOENT) throw error
                }
                Os.rename(staging.absolutePath, destination.absolutePath)
                return
            } finally {
                claim.delete()
            }
        }
        throw IOException("Too many files with the same name")
    }
}
