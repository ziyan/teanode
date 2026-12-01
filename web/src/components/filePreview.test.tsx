import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { TranslationProvider } from '../i18n/i18n'
import { FilePreviewLink, fileKindOf, isFilePreviewable } from './filePreview'

afterEach(cleanup)

function renderLink(name: string, contentType: string, isDownloadedOtherwise = true) {
  render(
    <TranslationProvider>
      <FilePreviewLink
        address={`/api/v1/files/example/${name}`}
        name={name}
        contentType={contentType}
        isDownloadedOtherwise={isDownloadedOtherwise}
      >
        {name}
      </FilePreviewLink>
    </TranslationProvider>,
  )
  return screen.getByRole('link', { name })
}

it('says what kind a file is from its type, and from its name when the type says nothing', () => {
  expect(fileKindOf('application/pdf', 'a.bin')).toBe('pdf')
  expect(fileKindOf('Video/MP4; codecs=avc1', 'clip')).toBe('video')
  expect(fileKindOf('audio/mpeg', 'song')).toBe('audio')
  expect(fileKindOf('text/html', 'page.html')).toBe('text')
  expect(fileKindOf('application/json', 'data')).toBe('text')
  expect(fileKindOf('application/octet-stream', 'server.LOG')).toBe('text')
  expect(fileKindOf('image/png', 'picture.png')).toBe('picture')
  expect(fileKindOf('image/svg+xml', 'drawing.svg')).toBe('none')
  expect(fileKindOf('application/zip', 'bundle.zip')).toBe('none')
  expect(fileKindOf('application/vnd.ms-excel', 'sheet.xls')).toBe('none')
  expect(isFilePreviewable('pdf')).toBe(true)
  expect(isFilePreviewable('none')).toBe(false)
})

it('opens a PDF in a frame on a plain click', () => {
  fireEvent.click(renderLink('report.pdf', 'application/pdf'))
  const dialog = screen.getByRole('dialog', { name: 'report.pdf' })
  expect(dialog.querySelector('iframe')?.getAttribute('src')).toBe('/api/v1/files/example/report.pdf')
  expect(screen.getByRole('link', { name: 'Open in a new tab' }).getAttribute('target')).toBe('_blank')
  expect(screen.getByRole('link', { name: 'Download' }).hasAttribute('download')).toBe(true)
})

it('plays a video and a sound', () => {
  fireEvent.click(renderLink('clip.mp4', 'video/mp4'))
  expect(screen.getByRole('dialog').querySelector('video')?.hasAttribute('controls')).toBe(true)
  cleanup()
  fireEvent.click(renderLink('song.mp3', 'audio/mpeg'))
  expect(screen.getByRole('dialog').querySelector('audio')?.hasAttribute('controls')).toBe(true)
})

it('shows text in a frame and closes on Escape, returning focus to the link', () => {
  const link = renderLink('notes.txt', 'text/plain')
  fireEvent.click(link)
  expect(screen.getByRole('dialog').querySelector('iframe')).not.toBeNull()
  fireEvent.keyDown(document, { key: 'Escape' })
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(document.activeElement).toBe(link)
})

it('closes with the Close button', () => {
  fireEvent.click(renderLink('notes.txt', 'text/plain'))
  fireEvent.click(screen.getByRole('button', { name: 'Close the preview' }))
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('leaves a modified click to the browser', () => {
  const link = renderLink('report.pdf', 'application/pdf')
  expect(fireEvent.click(link, { ctrlKey: true })).toBe(true)
  expect(fireEvent.click(link, { metaKey: true })).toBe(true)
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('keeps a file that cannot be shown as a download, or a new tab', () => {
  const download = renderLink('bundle.zip', 'application/zip')
  expect(download.hasAttribute('download')).toBe(true)
  expect(fireEvent.click(download)).toBe(true)
  expect(screen.queryByRole('dialog')).toBeNull()
  cleanup()
  const tab = renderLink('bundle.zip', 'application/zip', false)
  expect(tab.getAttribute('target')).toBe('_blank')
})
