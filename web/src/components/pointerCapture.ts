// capturePointer keeps a pointer's moves coming to element after it leaves
// it. A browser refuses, by throwing, when the pointer is no longer pressed:
// released or cancelled before the handler ran, or a pointer it never saw
// (a synthetic event). The gesture then goes on without the capture rather
// than ending the handler that asked for it.
export function capturePointer(element: Element | null | undefined, pointerId: number) {
  try {
    element?.setPointerCapture?.(pointerId)
  } catch {
    // Not pressed any more: nothing to keep.
  }
}

// releasePointer lets go of a captured pointer; one already let go is fine.
export function releasePointer(element: Element | null | undefined, pointerId: number) {
  try {
    element?.releasePointerCapture?.(pointerId)
  } catch {
    // Not captured any more.
  }
}
