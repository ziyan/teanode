import { useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'

import { authorization } from '../api'
import { useTranslation } from '../i18n/i18n'
import { CloseIcon, DownloadIcon, ExternalIcon } from './icons'
import { IconButton } from './iconButton'
import { Lightbox } from './lightbox'
import { Tooltip } from './tooltip'

// A file is looked at where it is, not downloaded and opened in another
// program. The server hands a file over by one rule (ViewOfFile): pictures,
// video and sound as themselves, a PDF for the browser's own viewer, text as
// its words, and anything else as a download. This is the same rule on the
// dashboard's side: which kind a file is, and the dialog that shows it.

export type FileKind = 'picture' | 'video' | 'audio' | 'pdf' | 'text' | 'none'

const TEXT_MEDIA_TYPES = new Set([
  'application/json',
  'application/xml',
  'application/yaml',
  'application/x-yaml',
  'application/javascript',
  'application/x-sh',
])

const TEXT_EXTENSIONS = new Set([
  'txt',
  'md',
  'markdown',
  'csv',
  'tsv',
  'json',
  'yaml',
  'yml',
  'xml',
  'log',
  'ini',
  'toml',
  'sh',
  'py',
  'go',
  'js',
  'ts',
  'eml',
])

// fileKindOf says how a file can be shown from its content type and its
// name, the way the server's ViewOfFile does: the type decides, and the name
// only where the type says nothing useful (a log sent as octet-stream).
export function fileKindOf(contentType: string, fileName: string): FileKind {
  const mediaType = contentType.split(';')[0].trim().toLowerCase()
  if (mediaType.startsWith('image/')) return mediaType === 'image/svg+xml' ? 'none' : 'picture'
  if (mediaType.startsWith('video/')) return 'video'
  if (mediaType.startsWith('audio/')) return 'audio'
  if (mediaType === 'application/pdf') return 'pdf'
  if (mediaType.startsWith('text/') || TEXT_MEDIA_TYPES.has(mediaType)) return 'text'
  const dot = fileName.lastIndexOf('.')
  if (dot >= 0 && TEXT_EXTENSIONS.has(fileName.slice(dot + 1).toLowerCase())) return 'text'
  return 'none'
}

// isFilePreviewable is true for every kind the dashboard can show.
export function isFilePreviewable(kind: FileKind): boolean {
  return kind !== 'none'
}

// contentTypeOfFile asks the server what a file is, for a page that holds only
// the file's address (a receipt, a tax document). It asks for one byte, so a
// large file is not fetched to find out, and answers an empty string when the
// server does not say.
export async function contentTypeOfFile(address: string): Promise<string> {
  try {
    const response = await fetch(address, {
      credentials: 'same-origin',
      headers: { ...authorization(), Range: 'bytes=0-0' },
    })
    void response.body?.cancel()
    return response.ok ? (response.headers.get('Content-Type') ?? '') : ''
  } catch {
    return ''
  }
}

// A file to be previewed: where its bytes are, what it is called, and the
// kind that decides how it is drawn.
export interface PreviewedFile {
  address: string
  name: string
  kind: FileKind
}

// FilePreview is the dialog over the page. It is the lightbox's neighbor:
// the same scrim, dismissed by Escape, the scrim or the Close button, with a
// heading naming the file and two plain buttons, one to open the file in a
// tab of its own and one to download it.
export function FilePreview({ file, onClose }: { file: PreviewedFile; onClose: () => void }) {
  const { t } = useTranslation()
  const closeButton = useRef<HTMLButtonElement>(null)

  // Escape is heard while the key goes down to the page and marked taken,
  // as the lightbox does, so a dialog the preview was opened from does not
  // close with it.
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.defaultPrevented || event.key !== 'Escape') return
      event.preventDefault()
      onClose()
    }
    document.addEventListener('keydown', onKeyDown, true)
    return () => document.removeEventListener('keydown', onKeyDown, true)
  }, [onClose])

  useEffect(() => {
    closeButton.current?.focus()
  }, [])

  let body
  if (file.kind === 'video') {
    body = <video className="file-preview-media" src={file.address} controls autoPlay playsInline />
  } else if (file.kind === 'audio') {
    body = <audio className="file-preview-audio" src={file.address} controls autoPlay />
  } else {
    // A PDF is the browser's own viewer, and text is served as plain text.
    body = <iframe className="file-preview-frame" title={file.name} src={file.address} />
  }

  return createPortal(
    <div
      className="dialog-scrim lightbox-scrim"
      onMouseDown={(event) => event.target === event.currentTarget && onClose()}
    >
      <div className="lightbox file-preview" role="dialog" aria-modal="true" aria-label={file.name}>
        <div className="lightbox-head">
          <div className="lightbox-name">
            <strong>{file.name}</strong>
          </div>
          <Tooltip label={t('filePreview.openInNewTab')}>
            <a
              className="icon-button"
              href={file.address}
              target="_blank"
              rel="noreferrer"
              aria-label={t('filePreview.openInNewTab')}
            >
              <ExternalIcon />
            </a>
          </Tooltip>
          <Tooltip label={t('filePreview.download')}>
            <a className="icon-button" href={file.address} download={file.name} aria-label={t('filePreview.download')}>
              <DownloadIcon />
            </a>
          </Tooltip>
          <IconButton ref={closeButton} label={t('filePreview.close')} icon={<CloseIcon />} onClick={onClose} />
        </div>
        <div className="file-preview-stage">{body}</div>
      </div>
    </div>,
    document.body,
  )
}

// isPlainClick is a click that means "show it here". A middle click never
// reaches an onClick, and a modified one is a deliberate ask for a tab of its
// own: both are left to the browser and the address on the anchor.
export function isPlainClick(event: React.MouseEvent): boolean {
  return event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
}

// useFilePreview gives a link the preview. `openPreview` is called from the
// link's onClick with the file the link points at: for a file that can be
// shown and a plain click it stops the navigation and opens the preview (the
// lightbox for a picture), and returns true; otherwise it does nothing and
// the link does what it always did. `previewElement` is drawn once, anywhere
// beside the links. When it closes, focus goes back to the link.
export function useFilePreview(): {
  openPreview: (event: React.MouseEvent<HTMLElement>, file: PreviewedFile) => boolean
  openPreviewFor: (opener: HTMLElement, file: PreviewedFile) => void
  previewElement: React.ReactNode
} {
  const [file, setFile] = useState<PreviewedFile | null>(null)
  const opener = useRef<HTMLElement | null>(null)

  // openPreviewFor is for a click that was already taken, such as one that
  // waited for the file's type.
  const openPreviewFor = useCallback((element: HTMLElement, next: PreviewedFile) => {
    opener.current = element
    setFile(next)
  }, [])

  const openPreview = useCallback(
    (event: React.MouseEvent<HTMLElement>, next: PreviewedFile) => {
      if (!isFilePreviewable(next.kind) || next.address === '' || !isPlainClick(event)) return false
      event.preventDefault()
      openPreviewFor(event.currentTarget, next)
      return true
    },
    [openPreviewFor],
  )

  const close = useCallback(() => {
    setFile(null)
    opener.current?.focus()
  }, [])

  let previewElement: React.ReactNode = null
  if (file?.kind === 'picture') {
    previewElement = <Lightbox source={file.address} name={file.name} onClose={close} />
  } else if (file) {
    previewElement = <FilePreview file={file} onClose={close} />
  }
  return { openPreview, openPreviewFor, previewElement }
}

// FilePreviewLink is a link to a file that shows it in place on a plain click.
// It stays an anchor to the file, so a middle or modified click opens the
// address in a tab of its own. A file known not to be one it can show keeps
// the old behavior: a download where `isDownloadedOtherwise` is set, otherwise
// a new tab; one whose type had to be asked for is saved as the download the
// server serves it as.
export function FilePreviewLink({
  address,
  name,
  contentType,
  className,
  ariaLabel,
  isDownloadedOtherwise = false,
  onBeforeOpen,
  children,
}: {
  address: string
  name: string
  // Left out where the page knows only the file's address: the type is then
  // asked of the server when the link is clicked.
  contentType?: string
  className?: string
  ariaLabel?: string
  isDownloadedOtherwise?: boolean
  // Called with the click first; returning true says the caller handled it.
  onBeforeOpen?: (event: React.MouseEvent<HTMLAnchorElement>) => boolean
  children: React.ReactNode
}) {
  const { openPreview, openPreviewFor, previewElement } = useFilePreview()
  const kind = fileKindOf(contentType ?? '', name)
  const isShown = contentType === undefined || isFilePreviewable(kind)
  return (
    <>
      <a
        className={className}
        href={address}
        aria-label={ariaLabel}
        download={!isShown && isDownloadedOtherwise ? name : undefined}
        target={!isShown && !isDownloadedOtherwise ? '_blank' : undefined}
        rel={!isShown && !isDownloadedOtherwise ? 'noreferrer' : undefined}
        onClick={(event) => {
          if (onBeforeOpen?.(event)) return
          if (contentType !== undefined) {
            openPreview(event, { address, name, kind })
            return
          }
          if (!isPlainClick(event) || address === '') return
          // The type is not known here, so it is asked for before choosing
          // between the preview and the tab the link would have opened.
          event.preventDefault()
          const target = event.currentTarget
          void contentTypeOfFile(address).then((asked) => {
            const askedKind = fileKindOf(asked, name)
            if (isFilePreviewable(askedKind)) openPreviewFor(target, { address, name, kind: askedKind })
            // Anything the preview cannot show is served as a download, which
            // saves without leaving the page; a new tab opened after the
            // question is one a browser may block.
            else window.location.assign(address)
          })
        }}
      >
        {children}
      </a>
      {previewElement}
    </>
  )
}

// DocumentInPlace shows a PDF where a photo would be shown, for a file the
// page knows only by its address and that did not load as a picture. Anything
// else the server says it is leaves nothing here, and the page's own link to
// the file remains.
export function DocumentInPlace({ address, name, className }: { address: string; name: string; className?: string }) {
  const [kind, setKind] = useState<FileKind>('none')
  useEffect(() => {
    let isCancelled = false
    void contentTypeOfFile(address).then((asked) => {
      if (!isCancelled) setKind(fileKindOf(asked, name))
    })
    return () => {
      isCancelled = true
    }
  }, [address, name])
  if (kind !== 'pdf') return null
  return <iframe className={className ?? 'file-document-in-place'} title={name} src={address} />
}
