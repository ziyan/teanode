import { useState } from 'react'
import { Link } from 'react-router-dom'

import { useTranslation } from '../i18n/i18n'
import { feedClockTextOf } from './feedClock'
import { formatBytes } from './common'
import {
  fileAddressOf,
  fileTypeLabelOf,
  mediaArrangementOf,
  mediaAspectOf,
  openableAddressOf,
  webAddressOf,
  type FeedMedia,
} from './feedMediaLayout'
import { DocumentIcon, GlobeIcon, PlayIcon } from './icons'
import { fileKindOf, isFilePreviewable, useFilePreview } from './filePreview'
import { ZoomablePicture } from './lightbox'

// Pictures and videos of a feed card. The server sends paths that work for the
// signed-in person's session, so they are used as the address of an image or
// video as they are, the way a link preview's picture is.

function MediaTile({ media, isSingle }: { media: FeedMedia; isSingle: boolean }) {
  const { t } = useTranslation()
  const [isPlaying, setIsPlaying] = useState(false)
  // A picture that cannot be had is left out, and the card keeps its words.
  const [isBroken, setIsBroken] = useState(false)
  if (isBroken) return null
  const aspect = isSingle ? mediaAspectOf(media) : 'wide'
  const description = media.mediaCaption || media.siteName || media.cameraName || media.fileName || ''
  const isCameraStill = media.feedMediaKind === 'camera_still'
  const playbackAddress = isCameraStill ? openableAddressOf(media.playbackUrl ?? '') : ''
  const liveAddress = isCameraStill ? openableAddressOf(media.liveUrl ?? '') : ''
  const pageAddress = media.feedMediaKind === 'picture' ? webAddressOf(media.linkUrl) : ''
  const fileAddress = media.feedMediaKind === 'file' ? fileAddressOf(media.fileUrl) : ''
  const hasSize = media.widthPixels !== null && media.heightPixels !== null
  const image = (
    <img
      className="feed-media-image"
      src={media.imageUrl}
      alt={description}
      loading="lazy"
      width={hasSize ? (media.widthPixels ?? undefined) : undefined}
      height={hasSize ? (media.heightPixels ?? undefined) : undefined}
      onError={() => setIsBroken(true)}
    />
  )
  let frame
  if (media.feedMediaKind === 'video' && media.videoUrl) {
    frame = isPlaying ? (
      <video
        className="feed-media-video"
        src={media.videoUrl}
        poster={media.imageUrl}
        controls
        autoPlay
        playsInline
        preload="metadata"
        onError={() => setIsPlaying(false)}
      />
    ) : (
      <button
        type="button"
        className="feed-media-play-button"
        aria-label={t('feed.playVideo')}
        onClick={() => setIsPlaying(true)}
      >
        {image}
        <span className="feed-media-play" aria-hidden="true">
          <PlayIcon size={22} />
        </span>
      </button>
    )
  } else if (fileAddress) {
    // A picture sent as a file opens in the lightbox, as one attached to a
    // message of the main chat does.
    frame = (
      <ZoomablePicture
        source={fileAddress}
        name={description}
        imageClassName="feed-media-image"
        openTitle={media.fileName || description}
        onUnreadable={() => setIsBroken(true)}
      />
    )
  } else if (playbackAddress) {
    frame = (
      <a
        className="feed-media-link"
        href={playbackAddress}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={t('feed.openPlayback', { camera: media.cameraName || description })}
      >
        {image}
      </a>
    )
  } else if (media.feedMediaKind === 'photo' && media.photoId) {
    // A photo of the person's library opens there, with all it says about
    // the picture: its description, and the text of a document it keeps.
    frame = (
      <Link
        className="feed-media-link"
        to={`/photos/${encodeURIComponent(media.photoId)}`}
        aria-label={t('feed.openPhoto')}
      >
        {image}
      </Link>
    )
  } else if (pageAddress) {
    frame = (
      <a
        className="feed-media-link"
        href={pageAddress}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={t('feed.openPage', { title: description || pageAddress })}
      >
        {image}
      </a>
    )
  } else {
    frame = image
  }
  return (
    <figure className={`feed-media-tile is-${aspect}`}>
      <div className="feed-media-frame">{frame}</div>
      {isCameraStill ? (
        <figcaption className="feed-still-caption">
          {media.mediaCaption && <span className="feed-still-words">{media.mediaCaption}</span>}
          <CameraStillLine media={media} />
          {media.stillReason && <span className="muted feed-still-reason">{media.stillReason}</span>}
          {liveAddress && (
            <a className="button feed-still-live" href={liveAddress} target="_blank" rel="noopener noreferrer">
              {t('feed.watchLive')}
            </a>
          )}
        </figcaption>
      ) : (
        media.mediaCaption && <figcaption className="muted feed-media-caption">{media.mediaCaption}</figcaption>
      )}
    </figure>
  )
}

// FeedFileRow is a file sent to the feed that is not a picture. A video or a
// sound is its own player on the card. Any other file is a document icon, its
// name on one line, and under it its type and size in words: a link to the file
// that opens in the preview where the dashboard can show it (a PDF, text) and
// otherwise downloads, as a file of the main chat does.
export function FeedFileRow({ media }: { media: FeedMedia }) {
  const { t } = useTranslation()
  const { openPreview, previewElement } = useFilePreview()
  const fileName = media.fileName ?? ''
  const address = fileAddressOf(media.fileUrl)
  const kind = fileKindOf(media.fileContentType ?? '', fileName)
  const typeLabel = fileTypeLabelOf(fileName, media.fileContentType) || t('feed.fileTypeUnknown')
  const sizeText = media.fileSize ? formatBytes(media.fileSize) : ''
  if (address && kind === 'video') {
    return (
      <figure className="feed-file-player">
        <video
          className="feed-file-video"
          src={address}
          controls
          preload="metadata"
          playsInline
          aria-label={fileName}
        />
        <figcaption className="muted feed-file-detail">{fileName}</figcaption>
      </figure>
    )
  }
  if (address && kind === 'audio') {
    return (
      <figure className="feed-file-player">
        <audio className="feed-file-audio" src={address} controls preload="metadata" aria-label={fileName} />
        <figcaption className="muted feed-file-detail">{fileName}</figcaption>
      </figure>
    )
  }
  const content = (
    <>
      <span className="feed-file-icon" aria-hidden="true">
        <DocumentIcon size={22} />
      </span>
      <span className="feed-file-words">
        <span className="feed-file-name">{fileName}</span>
        <span className="muted feed-file-detail">{[typeLabel, sizeText].filter(Boolean).join(', ')}</span>
      </span>
    </>
  )
  if (!address) return <div className="feed-file-row">{content}</div>
  const isShown = isFilePreviewable(kind)
  return (
    <>
      <a
        className="feed-file-row"
        href={address}
        target={isShown ? undefined : '_blank'}
        rel={isShown ? undefined : 'noopener noreferrer'}
        aria-label={t('feed.openFile', { name: fileName })}
        onClick={(event) => openPreview(event, { address, name: fileName, kind })}
      >
        {content}
      </a>
      {previewElement}
    </>
  )
}

// CameraStillLine is "<camera> · 14:02:11": the camera's name and the time on
// the camera's own clock, naming its zone when that is not the viewer's.
function CameraStillLine({ media }: { media: FeedMedia }) {
  const time = media.capturedAt ? feedClockTextOf(media.capturedAt, { isSecondShown: true, isHourPadded: true }) : ''
  const line = [media.cameraName, time].filter(Boolean).join(' · ')
  if (!line) return null
  return <span className="muted feed-still-line">{line}</span>
}

// FeedMediaGallery draws the media of a whole card: one item full width, two to
// four in a grid, more in a row that scrolls sideways.
export function FeedMediaGallery({ cardMedia }: { cardMedia: FeedMedia[] }) {
  const { t } = useTranslation()
  const arrangement = mediaArrangementOf(cardMedia.length)
  if (arrangement === 'none') return null
  return (
    <div className={`feed-media is-${arrangement}`} role="group" aria-label={t('feed.mediaGroup')}>
      {cardMedia.map((media) => (
        <MediaTile key={media.mediaKey} media={media} isSingle={arrangement === 'single'} />
      ))}
    </div>
  )
}

// FeedRowThumbnail is the small square picture at the leading edge of a list row.
// A picture that fails to load leaves the empty tile, so the row's words stay
// in line with the other rows'.
export function FeedRowThumbnail({ media }: { media: FeedMedia }) {
  const [isBroken, setIsBroken] = useState(false)
  if (isBroken) return <FeedRowEmptyThumbnail />
  return (
    <img
      className="feed-row-thumbnail"
      src={media.imageUrl}
      alt=""
      loading="lazy"
      width={56}
      height={56}
      onError={() => setIsBroken(true)}
    />
  )
}

// FeedRowEmptyThumbnail stands in a list row without a picture when other rows
// of the list have one, so every row's words start at the same edge.
export function FeedRowEmptyThumbnail() {
  return (
    <span className="feed-row-thumbnail feed-row-thumbnail-empty" aria-hidden="true">
      <GlobeIcon size={22} />
    </span>
  )
}
