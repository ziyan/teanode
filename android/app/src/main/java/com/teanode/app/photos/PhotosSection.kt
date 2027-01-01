package com.teanode.app.photos

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.outlined.AccountCircle
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.FavoriteBorder
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.DeleteForever
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Favorite
import androidx.compose.material.icons.outlined.FilterList
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.PhotoAlbum
import androidx.compose.material.icons.outlined.PhotoLibrary
import androidx.compose.material.icons.outlined.Restore
import androidx.compose.material.icons.outlined.LocationOn
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material.icons.outlined.CloudUpload
import androidx.compose.material.icons.outlined.ArrowDropDown
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.PlaylistAdd
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AssistChip
import androidx.compose.material3.BottomAppBar
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.shell.Routes
import com.teanode.app.ui.components.ConfirmationDialog
import com.teanode.app.ui.components.EmptyState
import com.teanode.app.ui.components.ErrorState
import com.teanode.app.ui.components.LoadingState
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.app.session.LocalAppSession
import com.teanode.kit.AppSection
import com.teanode.kit.photos.Photo
import com.teanode.kit.photos.PhotoCollection
import com.teanode.kit.photos.PhotoFilter
import com.teanode.kit.photos.PhotoOverview
import com.teanode.kit.photos.PhotoLibrary
import com.teanode.kit.photos.PhotoTimeline
import com.teanode.kit.photos.emptyPhotoTrash
import com.teanode.kit.photos.deletePhotos
import com.teanode.kit.photos.photoLibrary
import com.teanode.kit.photos.PhotoListQuery
import com.teanode.kit.photos.restorePhotos
import com.teanode.kit.photos.setPhotoFavorite
import com.teanode.kit.photos.trashPhotos
import kotlinx.coroutines.launch

/** The parts of the person's library, switched from the menu beside the title. */
enum class PhotoSectionChoice(val collection: PhotoCollection?) {
    Library(PhotoCollection.Library),
    Favorites(PhotoCollection.Favorites),
    Albums(null),
    People(null),
    Documents(PhotoCollection.Documents),
    Trash(PhotoCollection.Trash),
}

@Composable
private fun PhotoSectionChoice.title(): String = stringResource(
    when (this) {
        PhotoSectionChoice.Library -> R.string.photos_section_library
        PhotoSectionChoice.Favorites -> R.string.photos_section_favorites
        PhotoSectionChoice.Albums -> R.string.photos_section_albums
        PhotoSectionChoice.People -> R.string.photos_section_people
        PhotoSectionChoice.Documents -> R.string.photos_section_documents
        PhotoSectionChoice.Trash -> R.string.photos_section_trash
    },
)

/**
 * The first screen of Photos (ios/TeaNode/Sources/PhotosView.swift): the library in days, with its years and months
 * views, search, filters, choosing photos to act on, and the other collections (favorites, albums, people, trash).
 */
@Composable
fun PhotosSection(
    initialSection: PhotoSectionChoice = PhotoSectionChoice.Library,
    initialScale: PhotoScale = PhotoScale.All,
    initialOpenedPhotoId: String? = null,
    initialIsSelecting: Boolean = false,
    initialSelectedIds: Set<String> = emptySet(),
) {
    val connection = LocalConnection.current
    val snackbar = LocalSnackbar.current
    val navigator = LocalAppNavigator.current
    val scope = rememberCoroutineScope()
    val context = androidx.compose.ui.platform.LocalContext.current
    var section by rememberSaveable { mutableStateOf(initialSection) }
    var scale by rememberSaveable { mutableStateOf(initialScale) }
    var filter by remember { mutableStateOf(PhotoFilterRequest.take() ?: PhotoFilter()) }
    var isSearching by rememberSaveable { mutableStateOf(false) }
    var searchText by rememberSaveable { mutableStateOf("") }
    var isSelecting by rememberSaveable { mutableStateOf(initialIsSelecting) }
    var selectedIds by remember { mutableStateOf(initialSelectedIds) }
    // The photo to open once its list holds it (a search result, or a demo screen), and the place the viewer is open on.
    var pendingOpenPhotoId by rememberSaveable { mutableStateOf(initialOpenedPhotoId) }
    var openedIndex by rememberSaveable { mutableStateOf<Int?>(null) }
    // Choosing a year or month scrolls All to this place of the list once.
    var scrollTargetIndex by remember { mutableStateOf<Int?>(null) }
    // The photos chosen, kept apart from the pages of the window, which are let go as the person scrolls.
    val chosenPhotos = remember { mutableMapOf<String, Photo>() }
    var isSectionMenuOpen by remember { mutableStateOf(false) }
    var isMoreMenuOpen by remember { mutableStateOf(false) }
    var isFilterOpen by remember { mutableStateOf(false) }
    var isEmptyTrashConfirming by remember { mutableStateOf(false) }
    var isDeleteConfirming by remember { mutableStateOf(false) }
    var isTrashConfirming by remember { mutableStateOf(false) }
    var isAlbumChoosing by remember { mutableStateOf(false) }
    var isLocationChoosing by remember { mutableStateOf(false) }
    var isPreparingShare by remember { mutableStateOf(false) }
    var isHiddenShown by remember { mutableStateOf(false) }
    // The Search screen's photo: the library searched for the words that found it, with the photo opened.
    com.teanode.app.search.TakePartSearch(com.teanode.kit.search.SearchArea.Photos) { search ->
        section = PhotoSectionChoice.Library
        isSearching = true
        searchText = search.words
        pendingOpenPhotoId = search.photoId
    }
    val libraryLoad = com.teanode.app.ui.components.rememberLoad { runCatching { connection.photoLibrary() }.getOrNull() }
    val library = libraryLoad.value

    val searchWords = com.teanode.kit.photos.PhotoSearch.words(searchText).takeIf { section == PhotoSectionChoice.Library && isSearching }
    // The library and Favorites are read a window at a time; the Trash and a search are held whole.
    val heldSource: PhotoListSource? = when {
        searchWords != null -> PhotoListSource.Search(searchWords)
        section == PhotoSectionChoice.Trash -> PhotoListSource.Trash
        else -> null
    }
    val query: PhotoListQuery? = when {
        searchWords != null -> null
        section == PhotoSectionChoice.Library -> PhotoListQuery(PhotoCollection.Library, filter)
        section == PhotoSectionChoice.Favorites -> PhotoListQuery(PhotoCollection.Favorites)
        section == PhotoSectionChoice.Documents -> PhotoListQuery(PhotoCollection.Documents)
        else -> null
    }
    val heldList = heldSource?.let { current -> rememberPhotoList(current) }
    val window = query?.let { current -> rememberPhotoWindow(current) }
    val list: PhotoListHandle? = heldList ?: window
    val moreError = list?.moreError
    LaunchedEffect(moreError) {
        if (moreError != null) {
            list.clearMoreError()
            snackbar.showError(moreError)
        }
    }
    var hasShownSection by remember { mutableStateOf(false) }
    LaunchedEffect(section) {
        // Switching collections ends choosing; the first draw of a screen opened already choosing keeps it.
        if (hasShownSection) { isSelecting = false; selectedIds = emptySet() }
        hasShownSection = true
    }
    // A photo asked for by its id opens once the list holds it.
    LaunchedEffect(list?.isLoaded, list?.heldPhotos?.size, pendingOpenPhotoId) {
        val pendingId = pendingOpenPhotoId ?: return@LaunchedEffect
        val held = list ?: return@LaunchedEffect
        if (!held.isLoaded) return@LaunchedEffect
        val index = window?.window?.index(pendingId) ?: heldList?.photos?.indexOfFirst { photo -> photo.id == pendingId }?.takeIf { place -> place >= 0 }
        if (index != null) { openedIndex = index; pendingOpenPhotoId = null }
    }
    BackHandler(enabled = isSelecting || openedIndex != null || isSearching) {
        when {
            openedIndex != null -> openedIndex = null
            isSelecting -> {
                isSelecting = false
                selectedIds = emptySet()
            }
            else -> {
                isSearching = false
                searchText = ""
            }
        }
    }

    fun toggle(photo: Photo) {
        isSelecting = true
        chosenPhotos[photo.id] = photo
        selectedIds = if (photo.id in selectedIds) selectedIds - photo.id else selectedIds + photo.id
    }

    fun act(isRestoring: Boolean = false, isDeleting: Boolean = false, successMessageId: Int) {
        val ids = selectedIds.toList()
        scope.launch {
            try {
                when {
                    isRestoring -> connection.restorePhotos(ids)
                    isDeleting -> connection.deletePhotos(ids)
                    else -> connection.trashPhotos(ids)
                }
                list?.remove(ids)
                isSelecting = false
                selectedIds = emptySet()
                libraryLoad.refresh()
                snackbar.show(context.resources.getQuantityString(successMessageId, ids.size, ids.size))
            } catch (failure: kotlinx.coroutines.CancellationException) {
                throw failure
            } catch (failure: Throwable) {
                snackbar.showError(failure)
            }
        }
    }

    // The chosen photos: the ones chosen by hand, and the ones held now (a screen opened already choosing).
    fun chosen(): List<Photo> {
        val held = list?.heldPhotos.orEmpty().associateBy { photo -> photo.id }
        return selectedIds.mapNotNull { id -> held[id] ?: chosenPhotos[id] }
    }
    val selectedPhotos = chosen()

    fun favoriteSelected() {
        val chosen = chosen()
        val isFavorite = com.teanode.kit.photos.PhotoFavorites.isFavoriteTarget(chosen)
        scope.launch {
            try {
                for (photo in com.teanode.kit.photos.PhotoFavorites.photosToChange(chosen, isFavorite)) {
                    val updated = connection.setPhotoFavorite(photo.id, isFavorite)
                    // The Favorites collection holds only hearts: a photo that lost its heart leaves it at once.
                    if (section == PhotoSectionChoice.Favorites && !isFavorite) list?.remove(listOf(photo.id)) else list?.replace(updated)
                }
                isSelecting = false
                selectedIds = emptySet()
                libraryLoad.refresh()
            } catch (failure: kotlinx.coroutines.CancellationException) {
                throw failure
            } catch (failure: Throwable) {
                snackbar.showError(failure)
            }
        }
    }

    fun shareSelected() {
        val chosen = chosen()
        scope.launch {
            isPreparingShare = true
            try {
                connection.sharePhotoFiles(context, chosen)
            } catch (failure: kotlinx.coroutines.CancellationException) {
                throw failure
            } catch (failure: Throwable) {
                if (failure is com.teanode.kit.photos.PhotoError) snackbar.showProblem(photoErrorWords(context, failure)) else snackbar.showError(failure)
            } finally {
                isPreparingShare = false
            }
        }
    }

    Box(Modifier.fillMaxSize()) {
    val title = if (isSelecting) stringResource(R.string.photos_selected_count, selectedIds.size) else section.title()
    TeaNodeScreen(
        title = title,
        onBack = if (isSelecting) ({ isSelecting = false; selectedIds = emptySet() }) else null,
        actions = {
            if (isSelecting) {
                TextButton(onClick = { selectedIds = list?.heldPhotos?.map { photo -> photo.id }?.toSet().orEmpty() }) { Text(stringResource(R.string.photos_select_all)) }
            } else {
                if (section == PhotoSectionChoice.Library) {
                    IconButton(onClick = { isSearching = !isSearching; if (!isSearching) searchText = "" }) {
                        Icon(Icons.Outlined.Search, contentDescription = stringResource(R.string.photos_search))
                    }
                    IconButton(onClick = { isFilterOpen = true }) {
                        Icon(Icons.Outlined.FilterList, contentDescription = stringResource(R.string.photos_filter), tint = if (filter.isActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Box {
                    IconButton(onClick = { isSectionMenuOpen = true }) { Icon(Icons.Outlined.ArrowDropDown, contentDescription = stringResource(R.string.photos_collections)) }
                    DropdownMenu(expanded = isSectionMenuOpen, onDismissRequest = { isSectionMenuOpen = false }) {
                        for (choice in PhotoSectionChoice.entries) {
                            if (choice == PhotoSectionChoice.People && library != null && !library.isFaceRecognitionAvailable && !library.isPhotoFaceRecognitionEnabled) continue
                            DropdownMenuItem(
                                text = { Text(choice.title(), color = if (choice == section) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface) },
                                leadingIcon = { Icon(choice.icon(), contentDescription = null) },
                                onClick = { isSectionMenuOpen = false; section = choice },
                            )
                        }
                    }
                }
                Box {
                    IconButton(onClick = { isMoreMenuOpen = true }) { Icon(Icons.Outlined.MoreVert, contentDescription = stringResource(R.string.photos_more)) }
                    DropdownMenu(expanded = isMoreMenuOpen, onDismissRequest = { isMoreMenuOpen = false }) {
                        if (section.collection != null && ((list?.totalCount ?: 0) > 0)) {
                            DropdownMenuItem(
                                text = { Text(stringResource(R.string.photos_select)) }, leadingIcon = { Icon(Icons.Outlined.CheckCircle, null) },
                                onClick = { isMoreMenuOpen = false; isSelecting = true },
                            )
                        }
                        if (section == PhotoSectionChoice.Trash && ((list?.totalCount ?: 0) > 0)) {
                            DropdownMenuItem(
                                text = { Text(stringResource(R.string.photos_empty_trash)) }, leadingIcon = { Icon(Icons.Outlined.Delete, null) },
                                onClick = { isMoreMenuOpen = false; isEmptyTrashConfirming = true },
                            )
                        }
                        if (section == PhotoSectionChoice.People) {
                            DropdownMenuItem(
                                text = { Text(if (isHiddenShown) stringResource(R.string.photos_hide_hidden) else stringResource(R.string.photos_show_hidden)) },
                                leadingIcon = { Icon(if (isHiddenShown) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility, null) },
                                onClick = { isMoreMenuOpen = false; isHiddenShown = !isHiddenShown },
                            )
                        }
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.photos_backup_menu)) },
                            leadingIcon = { Icon(Icons.Outlined.CloudUpload, contentDescription = null) },
                            onClick = { isMoreMenuOpen = false; navigator.navigate(Routes.child(AppSection.Photos, "backup")) },
                        )
                    }
                }
            }
        },
        bottomBar = {
            if (isSelecting) {
                SelectionBar(
                    section = section, count = selectedIds.size,
                    onTrash = { isTrashConfirming = true }, onRestore = { act(isRestoring = true, successMessageId = R.plurals.photos_restored) },
                    onDelete = { isDeleteConfirming = true }, onAddToAlbum = { isAlbumChoosing = true },
                    onChangeLocation = { isLocationChoosing = true }, onShare = ::shareSelected, isEveryFavorite = selectedPhotos.isNotEmpty() && !com.teanode.kit.photos.PhotoFavorites.isFavoriteTarget(selectedPhotos), onFavorite = ::favoriteSelected, isPreparingShare = isPreparingShare,
                )
            } else if (section == PhotoSectionChoice.Library && searchWords == null) {
                ScaleBar(scale) { chosen -> scale = chosen }
            }
        },
    ) { contentPadding ->
        Box(Modifier.fillMaxSize().padding(contentPadding)) {
            Column(Modifier.fillMaxSize()) {
                if (isSearching && section == PhotoSectionChoice.Library) {
                    OutlinedTextField(
                        value = searchText, onValueChange = { searchText = it }, singleLine = true,
                        placeholder = { Text(stringResource(R.string.photos_search_prompt)) },
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
                    )
                }
                FilterChips(filter, section, searchWords) { filter = it }
                Box(Modifier.weight(1f)) {
                    when (section) {
                        PhotoSectionChoice.Albums -> AlbumsContent(onOpenAlbum = { album -> navigator.navigate(Routes.child(AppSection.Photos, "album/${album.id}")) })
                        PhotoSectionChoice.People -> PeopleContent(isHiddenShown, library, onOpenPerson = { group -> navigator.navigate(Routes.child(AppSection.Photos, "person/${group.id}")) })
                        else -> if (list != null) LibraryList(
                            list, query, section, scale, library, searchWords, selectedIds, isSelecting, filter, { index -> openedIndex = index }, ::toggle,
                            scrollTargetIndex, { scrollTargetIndex = null }, { target -> scrollTargetIndex = target; scale = PhotoScale.All },
                        )
                    }
                }
            }
        }
    }
    val openedAt = openedIndex
    if (openedAt != null && list != null) {
        PhotoViewer(
            photoCount = list.totalCount, photoAt = { index -> window?.window?.photo(index) ?: heldList?.photos?.getOrNull(index) },
            initialIndex = openedAt, onShowed = { index -> window?.showed(index) }, onClose = { openedIndex = null }, library = library,
            onPhotoChanged = { photo -> list.replace(photo) },
            onPhotosGone = { ids -> list.remove(ids); libraryLoad.refresh() },
            onShowNear = { photo -> com.teanode.kit.photos.PhotoNearFilter.near(photo)?.let { near -> section = PhotoSectionChoice.Library; filter = PhotoFilter(photoNearFilter = near); openedIndex = null } },
        )
    }
    }
    if (isFilterOpen) PhotoFilterSheet(filter, onApply = { applied -> filter = applied; isFilterOpen = false }, onDismiss = { isFilterOpen = false })
    if (isTrashConfirming) {
        ConfirmationDialog(
            title = stringResource(R.string.photos_trash_selected_title), confirmLabel = stringResource(R.string.photos_move_to_trash), isDestructive = true,
            text = stringResource(R.string.photos_trash_selected_text, library?.trashRetentionDays ?: 30),
            onConfirm = { isTrashConfirming = false; act(successMessageId = R.plurals.photos_trashed) }, onDismiss = { isTrashConfirming = false },
        )
    }
    if (isDeleteConfirming) {
        ConfirmationDialog(
            title = stringResource(R.string.photos_delete_selected_title), confirmLabel = stringResource(R.string.photos_delete_forever), isDestructive = true,
            text = stringResource(R.string.photos_cannot_be_undone),
            onConfirm = { isDeleteConfirming = false; act(isDeleting = true, successMessageId = R.plurals.photos_deleted) }, onDismiss = { isDeleteConfirming = false },
        )
    }
    if (isEmptyTrashConfirming) {
        ConfirmationDialog(
            title = stringResource(R.string.photos_empty_trash_title), confirmLabel = stringResource(R.string.photos_empty_trash), isDestructive = true,
            text = stringResource(R.string.photos_cannot_be_undone),
            onConfirm = {
                isEmptyTrashConfirming = false
                scope.launch {
                    try {
                        connection.emptyPhotoTrash()
                        list?.retry()
                        libraryLoad.refresh()
                    } catch (failure: kotlinx.coroutines.CancellationException) {
                        throw failure
                    } catch (failure: Throwable) {
                        snackbar.showError(failure)
                    }
                }
            },
            onDismiss = { isEmptyTrashConfirming = false },
        )
    }
    if (isLocationChoosing) {
        val chosen = chosen()
        ChangeLocationSheet(
            photoIds = chosen.map { photo -> photo.id }, hasLocation = chosen.any { photo -> photo.latitude != null },
            onDone = { isLocationChoosing = false; isSelecting = false; selectedIds = emptySet(); list?.refresh() },
            onDismiss = { isLocationChoosing = false },
        )
    }
    if (isAlbumChoosing) {
        AddToAlbumSheet(
            photoIds = selectedIds.toList(), onDone = { isAlbumChoosing = false; isSelecting = false; selectedIds = emptySet() }, onDismiss = { isAlbumChoosing = false },
        )
    }
}

@Composable
internal fun rememberPhotoWindow(query: PhotoListQuery): PhotoWindowController {
    val connection = LocalConnection.current
    val scope = rememberCoroutineScope()
    val controller = remember(query, connection) { PhotoWindowController(scope, connection, query) }
    LaunchedEffect(controller) { controller.start() }
    return controller
}

@Composable
internal fun rememberPhotoList(source: PhotoListSource): PhotoListController {
    val connection = LocalConnection.current
    val scope = rememberCoroutineScope()
    val controller = remember(source, connection) { PhotoListController(scope, connection, source) }
    LaunchedEffect(controller) { controller.start() }
    return controller
}

private fun PhotoSectionChoice.icon() = when (this) {
    PhotoSectionChoice.Library -> Icons.Outlined.PhotoLibrary
    PhotoSectionChoice.Favorites -> Icons.Outlined.Favorite
    PhotoSectionChoice.Albums -> Icons.Outlined.PhotoAlbum
    PhotoSectionChoice.People -> Icons.Outlined.People
    PhotoSectionChoice.Documents -> Icons.Outlined.Description
    PhotoSectionChoice.Trash -> Icons.Outlined.Delete
}

@Composable
private fun ScaleBar(scale: PhotoScale, onChange: (PhotoScale) -> Unit) {
    Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), contentAlignment = Alignment.Center) {
        SingleChoiceSegmentedButtonRow {
            for ((index, choice) in PhotoScale.entries.withIndex()) {
                SegmentedButton(
                    selected = choice == scale, onClick = { onChange(choice) }, shape = SegmentedButtonDefaults.itemShape(index, PhotoScale.entries.size),
                ) {
                    Text(stringResource(when (choice) { PhotoScale.Years -> R.string.photos_scale_years; PhotoScale.Months -> R.string.photos_scale_months; PhotoScale.All -> R.string.photos_scale_all }))
                }
            }
        }
    }
}

@Composable
private fun SelectionBar(
    section: PhotoSectionChoice,
    count: Int,
    onTrash: () -> Unit,
    onRestore: () -> Unit,
    onDelete: () -> Unit,
    onAddToAlbum: () -> Unit,
    onChangeLocation: () -> Unit,
    onShare: () -> Unit,
    isEveryFavorite: Boolean,
    onFavorite: () -> Unit,
    isPreparingShare: Boolean,
) {
    BottomAppBar {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly, verticalAlignment = Alignment.CenterVertically) {
            if (section == PhotoSectionChoice.Trash) {
                TextButton(onClick = onRestore, enabled = count > 0) {
                    Icon(Icons.Outlined.Restore, contentDescription = null); Text("  " + stringResource(R.string.photos_restore))
                }
                TextButton(onClick = onDelete, enabled = count > 0) {
                    Icon(Icons.Outlined.DeleteForever, contentDescription = null, tint = MaterialTheme.colorScheme.error)
                    Text("  " + stringResource(R.string.photos_delete_forever), color = MaterialTheme.colorScheme.error)
                }
            } else {
                // Icons alone: five words would not fit a phone's width.
                IconButton(onClick = onAddToAlbum, enabled = count > 0) { Icon(Icons.Outlined.PlaylistAdd, contentDescription = stringResource(R.string.photos_add_to_album)) }
                IconButton(onClick = onFavorite, enabled = count > 0) {
                    Icon(
                        if (isEveryFavorite) Icons.Filled.Favorite else Icons.Outlined.FavoriteBorder,
                        contentDescription = stringResource(if (isEveryFavorite) R.string.photos_remove_favorite else R.string.photos_add_favorite),
                    )
                }
                IconButton(onClick = onChangeLocation, enabled = count > 0) { Icon(Icons.Outlined.LocationOn, contentDescription = stringResource(R.string.photos_change_location)) }
                if (isPreparingShare) {
                    androidx.compose.material3.CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 2.dp)
                } else {
                    IconButton(onClick = onShare, enabled = count > 0) { Icon(Icons.Outlined.Share, contentDescription = stringResource(R.string.photos_share)) }
                }
                IconButton(onClick = onTrash, enabled = count > 0) {
                    Icon(Icons.Outlined.Delete, contentDescription = stringResource(R.string.photos_move_to_trash), tint = MaterialTheme.colorScheme.error)
                }
            }
        }
    }
}

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun FilterChips(filter: PhotoFilter, section: PhotoSectionChoice, searchWords: String?, onChange: (PhotoFilter) -> Unit) {
    if (section != PhotoSectionChoice.Library || searchWords != null || !filter.isActive) return
    // The chips wrap onto a second line, and one with a long text is cut with an ellipsis inside the screen.
    val chipMaxWidth = (androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp - 32).dp
    FlowRow(Modifier.padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        run {
            AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth),
                onClick = { onChange(PhotoFilter()) }, label = { Text(stringResource(R.string.photos_clear_filters), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                leadingIcon = { Icon(Icons.Filled.Close, contentDescription = null) },
            )
        }
        filter.photoNearFilter?.let { near ->
            run {
                AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth),
                    onClick = { onChange(filter.copy(photoNearFilter = null)) },
                    label = { Text(near.placeName.ifEmpty { stringResource(R.string.photos_near_here) }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    leadingIcon = { Icon(Icons.Filled.Close, contentDescription = null) },
                )
            }
        }
        if (filter.photoKindFilter != com.teanode.kit.photos.PhotoKindFilter.All) {
            run { AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth), onClick = { onChange(filter.copy(photoKindFilter = com.teanode.kit.photos.PhotoKindFilter.All)) }, label = { Text(kindFilterName(filter.photoKindFilter), maxLines = 1, overflow = TextOverflow.Ellipsis) }, leadingIcon = { Icon(Icons.Filled.Close, contentDescription = null) }) }
        }
        if (filter.firstDay != null || filter.lastDay != null) {
            run { AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth), onClick = { onChange(filter.copy(firstDay = null, lastDay = null)) }, label = { Text(listOfNotNull(filter.firstDay, filter.lastDay).joinToString(" - "), maxLines = 1, overflow = TextOverflow.Ellipsis) }, leadingIcon = { Icon(Icons.Filled.Close, contentDescription = null) }) }
        }
        if (!filter.accountUserId.isNullOrEmpty()) {
            run {
                AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth),
                    onClick = { onChange(filter.copy(accountUserId = null, accountName = "")) },
                    label = { Text(if (filter.accountName.isEmpty()) stringResource(R.string.photos_of_a_person) else stringResource(R.string.photos_of_person, filter.accountName), maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    leadingIcon = { Icon(Icons.Outlined.AccountCircle, contentDescription = null) },
                    trailingIcon = { Icon(Icons.Filled.Close, contentDescription = null) },
                )
            }
        }
        com.teanode.kit.photos.PhotoPositionText.windowText(filter.takenAfter, filter.takenBefore)?.let { windowText ->
            run {
                AssistChip(modifier = Modifier.widthIn(max = chipMaxWidth),
                    onClick = { onChange(filter.copy(takenAfter = null, takenBefore = null)) }, label = { Text(windowText, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                    leadingIcon = { Icon(Icons.Outlined.Schedule, contentDescription = null) },
                    trailingIcon = { Icon(Icons.Filled.Close, contentDescription = null) },
                )
            }
        }
    }
}

@Composable
internal fun kindFilterName(kind: com.teanode.kit.photos.PhotoKindFilter): String = stringResource(
    when (kind) {
        com.teanode.kit.photos.PhotoKindFilter.All -> R.string.photos_kind_all
        com.teanode.kit.photos.PhotoKindFilter.Picture -> R.string.photos_kind_photo
        com.teanode.kit.photos.PhotoKindFilter.LivePhoto -> R.string.photos_kind_live_photo
        com.teanode.kit.photos.PhotoKindFilter.Video -> R.string.photos_kind_video
    },
)

@Composable
private fun LibraryList(
    list: PhotoListHandle,
    query: PhotoListQuery?,
    section: PhotoSectionChoice,
    scale: PhotoScale,
    library: PhotoLibrary?,
    searchWords: String?,
    selectedIds: Set<String>,
    isSelecting: Boolean,
    filter: PhotoFilter,
    onOpen: (Int) -> Unit,
    onToggle: (Photo) -> Unit,
    scrollTargetIndex: Int?,
    onScrolledToTarget: () -> Unit,
    onChoosePeriod: (Int) -> Unit,
) {
    val gridState = rememberLazyGridState()
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val isOverview = section == PhotoSectionChoice.Library && searchWords == null && scale != PhotoScale.All
    val overview = if (query != null && isOverview) rememberPhotoOverview(query) else null
    val readError = overview?.readError
    LaunchedEffect(readError) {
        if (readError != null) {
            overview.clearReadError()
            snackbar.showError(readError)
        }
    }
    // Choosing a year or month shows All at the place of its newest photo.
    LaunchedEffect(scrollTargetIndex, scale) {
        val target = scrollTargetIndex ?: return@LaunchedEffect
        if (scale != PhotoScale.All) return@LaunchedEffect
        gridState.scrollToItem(target.coerceIn(0, maxOf(0, list.totalCount - 1)))
        onScrolledToTarget()
    }
    when {
        list.error != null && !list.isLoaded -> ErrorState(stringResource(R.string.photos_cannot_load), onRetry = { list.retry() })
        !list.isLoaded -> LoadingState()
        list.totalCount == 0 -> PhotosEmpty(section, filter.isActive, searchWords != null, library)
        overview != null && overview.error != null && !overview.isLoaded -> ErrorState(stringResource(R.string.photos_cannot_load), onRetry = { overview.start() })
        overview != null && !overview.isLoaded -> LoadingState()
        else -> androidx.compose.material3.pulltorefresh.PullToRefreshBox(isRefreshing = list.isRefreshing, onRefresh = { list.refresh() }, modifier = Modifier.fillMaxSize()) {
            val window = list as? PhotoWindowController
            when {
                overview != null -> PhotoOverviewGrid(
                    overview, isMonths = scale == PhotoScale.Months,
                    onChoose = { period ->
                        scope.launch {
                            try {
                                onChoosePeriod(overview.countNewer(period))
                            } catch (failure: kotlinx.coroutines.CancellationException) {
                                throw failure
                            } catch (failure: Throwable) {
                                snackbar.showError(failure)
                            }
                        }
                    },
                )
                window != null -> PhotoWindowGrid(window, selectedIds, isSelecting, { index, _ -> onOpen(index) }, onToggle, state = gridState)
                section == PhotoSectionChoice.Trash -> PhotoGrid(
                    PhotoGridContent.TrashDays(PhotoTimeline.trashDays(list.heldPhotos, library?.trashRetentionDays ?: 30), library?.trashRetentionDays ?: 30),
                    selectedIds, isSelecting, { photo -> onOpen(list.heldPhotos.indexOf(photo)) }, onToggle, { photo -> (list as? PhotoListController)?.showed(photo.id) }, state = gridState,
                    footer = { HeldListFooter(list as? PhotoListController) },
                )
                else -> PhotoGrid(
                    PhotoGridContent.Days(PhotoTimeline.rankedDay(list.heldPhotos)),
                    selectedIds, isSelecting, { photo -> onOpen(list.heldPhotos.indexOf(photo)) }, onToggle, { photo -> (list as? PhotoListController)?.showed(photo.id) }, state = gridState,
                    footer = { HeldListFooter(list as? PhotoListController) },
                )
            }
        }
    }
}

@Composable
private fun HeldListFooter(list: PhotoListController?) {
    if (list == null) return
    if (list.isLoadingMore) Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) { androidx.compose.material3.CircularProgressIndicator() }
    else if (list.moreError != null) TextButton(onClick = { list.loadMore() }) { Text(stringResource(R.string.photos_try_again)) }
}

@Composable
internal fun rememberPhotoOverview(query: PhotoListQuery): PhotoOverviewController {
    val connection = LocalConnection.current
    val scope = rememberCoroutineScope()
    val controller = remember(query, connection) { PhotoOverviewController(scope, connection, query) }
    LaunchedEffect(controller) { controller.start() }
    return controller
}

@Composable
private fun PhotosEmpty(section: PhotoSectionChoice, isFiltered: Boolean, isSearch: Boolean, library: PhotoLibrary?) {
    val navigator = LocalAppNavigator.current
    when {
        isSearch -> EmptyState(Icons.Outlined.Search, stringResource(R.string.photos_empty_search))
        isFiltered -> EmptyState(Icons.Outlined.FilterList, stringResource(R.string.photos_empty_filtered))
        section == PhotoSectionChoice.Favorites -> EmptyState(Icons.Outlined.Favorite, stringResource(R.string.photos_empty_favorites), description = stringResource(R.string.photos_empty_favorites_text))
        section == PhotoSectionChoice.Documents -> EmptyState(
            Icons.Outlined.Description, stringResource(R.string.photos_empty_documents), description = stringResource(R.string.photos_empty_documents_text),
        )
        section == PhotoSectionChoice.Trash -> EmptyState(
            Icons.Outlined.Delete, stringResource(R.string.photos_empty_trash_title),
            description = stringResource(R.string.photos_empty_trash_text, library?.trashRetentionDays ?: 30),
        )
        else -> EmptyState(
            Icons.Outlined.PhotoLibrary, stringResource(R.string.photos_empty_library), description = stringResource(R.string.photos_empty_library_text),
            actionLabel = stringResource(R.string.photos_backup_menu), onAction = { navigator.navigate(Routes.child(AppSection.Photos, "backup")) },
        )
    }
}
