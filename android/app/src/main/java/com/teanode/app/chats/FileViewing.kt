package com.teanode.app.chats

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color as AndroidColor
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import android.widget.Toast
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.core.content.FileProvider
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.kit.Connection
import com.teanode.kit.chats.download
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.File

/** What the app does with a file the server keeps. */
enum class FileViewKind {
    /** Pages drawn in the app's own viewer. */
    Pdf,

    /** Words drawn in the app's own viewer. */
    Text,

    /** A picture, which has its own full screen view. */
    Picture,

    /** A video or a sound, which has its own player. */
    Media,

    /** Anything else (office documents): handed to the browser or to another app. */
    Other,
}

/** Decides what shows a file, from the type the server gave and the name it has. */
object FileViewing {
    /** The most bytes of a text file the viewer reads; the rest is not shown. */
    const val MOST_TEXT_BYTES = 200_000

    private val textTypes = setOf(
        "application/json", "application/x-ndjson", "application/yaml", "application/x-yaml", "application/xml",
        "application/toml", "application/csv", "application/x-sh", "application/sql", "application/javascript",
    )
    private val textExtensions = setOf(
        "txt", "text", "md", "markdown", "json", "jsonl", "ndjson", "yaml", "yml", "toml", "csv", "tsv", "log", "html", "htm",
        "xml", "ini", "conf", "cfg", "sql", "sh", "py", "go", "js", "ts", "kt", "swift", "rs", "java", "c", "h", "cpp",
    )
    private val pictureExtensions = setOf("png", "jpg", "jpeg", "gif", "webp", "heic", "bmp", "svg")
    private val mediaExtensions = setOf("mp4", "mov", "m4v", "webm", "mp3", "m4a", "wav", "aac", "ogg", "flac")

    fun kindOf(contentType: String, name: String): FileViewKind {
        val type = contentType.substringBefore(';').trim().lowercase()
        val extension = if (name.contains('.')) name.substringAfterLast('.').trim().lowercase() else ""
        val isTypeUnknown = type.isEmpty() || type == "application/octet-stream"
        return when {
            type == "application/pdf" -> FileViewKind.Pdf
            type.startsWith("image/") -> FileViewKind.Picture
            type.startsWith("video/") || type.startsWith("audio/") -> FileViewKind.Media
            type.startsWith("text/") || type in textTypes || type.endsWith("+json") || type.endsWith("+xml") -> FileViewKind.Text
            isTypeUnknown && extension == "pdf" -> FileViewKind.Pdf
            isTypeUnknown && extension in textExtensions -> FileViewKind.Text
            isTypeUnknown && extension in pictureExtensions -> FileViewKind.Picture
            isTypeUnknown && extension in mediaExtensions -> FileViewKind.Media
            else -> FileViewKind.Other
        }
    }

    /** Whether the bytes begin the way a PDF does, for a file that has neither a type nor a name. */
    fun isPdfBytes(bytes: ByteArray): Boolean =
        bytes.size >= 5 && bytes[0] == '%'.code.toByte() && bytes[1] == 'P'.code.toByte() && bytes[2] == 'D'.code.toByte() && bytes[3] == 'F'.code.toByte() && bytes[4] == '-'.code.toByte()
}

/** A file the viewer is asked to show; [preloadedBytes] is set when the app already read them to find out what the file is. */
class ServerFileRequest(
    val path: String,
    val name: String,
    val contentType: String,
    val kind: FileViewKind,
    val preloadedBytes: ByteArray? = null,
)

/** The file the in-app viewer shows, drawn by [ServerFileViewerHost] at the top of the app; none when it is closed. */
object ServerFileViewer {
    private val shown = MutableStateFlow<ServerFileRequest?>(null)
    val request: StateFlow<ServerFileRequest?> = shown.asStateFlow()

    fun show(request: ServerFileRequest) {
        shown.value = request
    }

    fun close() {
        shown.value = null
    }

    /** Opens a PDF or a text file in the viewer and says so; any other file is left to the caller. */
    fun showIfViewable(path: String, name: String, contentType: String): Boolean {
        val kind = FileViewing.kindOf(contentType, name)
        if (kind != FileViewKind.Pdf && kind != FileViewKind.Text) return false
        show(ServerFileRequest(path, name.ifEmpty { "file" }, contentType, kind))
        return true
    }
}

/** Writes a file the server keeps into the cache and asks the phone for an app to view it, which is what Open in another app does. */
suspend fun openServerFileInAnotherApp(context: Context, connection: Connection, path: String, name: String, contentType: String) {
    val bytes = connection.download(path)
    val file = File(ChatFilesCache.directory(context), ChatFilesCache.safeName(name.ifEmpty { "file" }))
    file.writeBytes(bytes)
    val address = FileProvider.getUriForFile(context, "${context.packageName}.chatfiles", file)
    val intent = Intent(Intent.ACTION_VIEW).apply {
        setDataAndType(address, contentType.ifEmpty { "application/octet-stream" })
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    context.startActivity(intent)
}

/** The state of what the viewer shows. */
private sealed interface ViewedFile {
    object Loading : ViewedFile
    class Pages(val document: PdfPages) : ViewedFile
    class Words(val wordsText: String, val isCut: Boolean) : ViewedFile
    class Failed(val failure: Throwable) : ViewedFile
}

/** A PDF in the cache, open for drawing; the renderer draws one page at a time, so every use takes [lock]. */
private class PdfPages(val file: File, val descriptor: ParcelFileDescriptor, val renderer: PdfRenderer, val pageRatios: List<Float>) {
    val lock = Mutex()
    var isClosed = false

    /** Closes the renderer and the file once a page being drawn is done. */
    fun close() {
        CoroutineScope(Dispatchers.IO).launch {
            lock.withLock {
                if (!isClosed) {
                    isClosed = true
                    runCatching { renderer.close() }
                    runCatching { descriptor.close() }
                }
            }
        }
    }

    /** One page drawn [widthPixels] wide on white, or nothing when the viewer has been left. */
    suspend fun drawPage(index: Int, widthPixels: Int): Bitmap? = withContext(Dispatchers.IO + NonCancellable) {
        lock.withLock {
            if (isClosed) return@withLock null
            renderer.openPage(index).use { page ->
                val height = (widthPixels * page.height.toFloat() / page.width.toFloat()).toInt().coerceAtLeast(1)
                val bitmap = Bitmap.createBitmap(widthPixels, height, Bitmap.Config.ARGB_8888)
                bitmap.eraseColor(AndroidColor.WHITE)
                page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                bitmap
            }
        }
    }
}

private suspend fun openPdfPages(context: Context, bytes: ByteArray): PdfPages = withContext(Dispatchers.IO) {
    val file = File(ChatFilesCache.directory(context), "viewer-${System.nanoTime()}.pdf")
    file.writeBytes(bytes)
    val descriptor = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
    try {
        val renderer = PdfRenderer(descriptor)
        val ratios = (0 until renderer.pageCount).map { index ->
            renderer.openPage(index).use { page -> page.width.toFloat() / page.height.toFloat() }
        }
        PdfPages(file, descriptor, renderer, ratios)
    } catch (failure: Throwable) {
        runCatching { descriptor.close() }
        throw failure
    }
}

/** Draws the file the app was asked to show over everything, and nothing when there is none. */
@Composable
fun ServerFileViewerHost() {
    val request by ServerFileViewer.request.collectAsState()
    request?.let { shown -> ServerFileViewerDialog(shown, onClose = { ServerFileViewer.close() }) }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ServerFileViewerDialog(request: ServerFileRequest, onClose: () -> Unit) {
    val context = LocalContext.current
    val connection = LocalConnection.current
    val session = LocalAppSession.current
    val scope = rememberCoroutineScope()
    var viewed by remember(request) { mutableStateOf<ViewedFile>(ViewedFile.Loading) }
    var openedPages by remember(request) { mutableStateOf<PdfPages?>(null) }
    LaunchedEffect(request) {
        try {
            val bytes = request.preloadedBytes ?: connection.download(request.path)
            viewed = if (request.kind == FileViewKind.Pdf) {
                val pages = openPdfPages(context, bytes)
                openedPages = pages
                ViewedFile.Pages(pages)
            } else {
                val length = minOf(bytes.size, FileViewing.MOST_TEXT_BYTES)
                ViewedFile.Words(String(bytes, 0, length, Charsets.UTF_8), isCut = bytes.size > length)
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (failure: Throwable) {
            viewed = ViewedFile.Failed(failure)
        }
    }
    DisposableEffect(request) {
        onDispose {
            openedPages?.let { pages ->
                pages.close()
                pages.file.delete()
            }
        }
    }
    val tellFailure = { failure: Throwable -> Toast.makeText(context, session.describeLoadProblem(failure), Toast.LENGTH_LONG).show() }
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.surface) {
            Scaffold(
                topBar = {
                    TopAppBar(
                        title = { Text(request.name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                        navigationIcon = {
                            IconButton(onClick = onClose) { Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = stringResource(R.string.chats_close)) }
                        },
                        actions = {
                            IconButton(onClick = {
                                scope.launch { runCatching { shareServerFile(context, connection, request.path, request.name, request.contentType) }.onFailure(tellFailure) }
                            }) { Icon(Icons.Outlined.Share, contentDescription = stringResource(R.string.chats_share)) }
                            IconButton(onClick = {
                                scope.launch { runCatching { openServerFileInAnotherApp(context, connection, request.path, request.name, request.contentType) }.onFailure(tellFailure) }
                            }) { Icon(Icons.Outlined.OpenInNew, contentDescription = stringResource(R.string.chats_open_in_another_app)) }
                        },
                    )
                },
            ) { contentPadding ->
                Box(Modifier.fillMaxSize().padding(contentPadding)) {
                    when (val state = viewed) {
                        is ViewedFile.Loading -> CircularProgressIndicator(Modifier.align(Alignment.Center))
                        is ViewedFile.Failed -> Column(
                            Modifier.align(Alignment.Center).padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                            Text(stringResource(R.string.chats_cannot_show_file), style = MaterialTheme.typography.titleMedium)
                            Text(session.describeLoadProblem(state.failure), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        is ViewedFile.Words -> Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            SelectionContainer {
                                Text(state.wordsText, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
                            }
                            if (state.isCut) Text(stringResource(R.string.chats_file_rest_not_shown), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        is ViewedFile.Pages -> PdfPageList(state.document)
                    }
                }
            }
        }
    }
}

/** The pages of a PDF, each as wide as the screen and drawn when it scrolls near; two fingers widen them, and a swipe sideways reads the part that is off screen. */
@Composable
private fun PdfPageList(document: PdfPages) {
    var zoom by remember { mutableFloatStateOf(1f) }
    val density = LocalDensity.current
    BoxWithConstraints(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.surfaceContainerHighest)) {
        val screenWidth = maxWidth
        Box(
            Modifier.fillMaxSize()
                .pointerInput(Unit) {
                    awaitEachGesture {
                        awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
                        do {
                            val event = awaitPointerEvent(PointerEventPass.Initial)
                            if (event.changes.size > 1) {
                                zoom = (zoom * event.calculateZoom()).coerceIn(1f, 4f)
                                event.changes.forEach { change -> change.consume() }
                            }
                        } while (event.changes.any { change -> change.pressed })
                    }
                }
                .horizontalScroll(rememberScrollState()),
        ) {
            LazyColumn(Modifier.width(screenWidth * zoom), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                itemsIndexed(document.pageRatios) { index, ratio ->
                    // Drawn twice as wide as the screen, so a page zoomed to the limit is still sharp enough to read.
                    val widthPixels = with(density) { (screenWidth * 2).roundToPx() }.coerceIn(200, 2400)
                    var page by remember(document, index) { mutableStateOf<Bitmap?>(null) }
                    LaunchedEffect(document, index) { page = document.drawPage(index, widthPixels) }
                    val drawn = page
                    Box(Modifier.fillMaxWidth().aspectRatio(ratio).background(Color.White)) {
                        if (drawn != null) {
                            Image(drawn.asImageBitmap(), contentDescription = stringResource(R.string.chats_file_page, index + 1), contentScale = ContentScale.FillWidth, modifier = Modifier.fillMaxSize())
                        }
                    }
                }
            }
        }
    }
}
