import React from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'

import './style.css'
import { initializeTheme } from './components/theme'
import { ToastProvider } from './components/toast'
import { TranslationProvider, detectLanguage, loadCatalog } from './i18n/i18n'
import { startRipples } from './ripple'

initializeTheme()
startRipples()

export async function renderPage(page: React.ReactNode) {
  const container = document.getElementById('teanode')
  if (!container) throw new Error('the page is missing its root element')
  await loadCatalog(detectLanguage())
  createRoot(container).render(
    <React.StrictMode>
      <BrowserRouter>
        <TranslationProvider>
          <ToastProvider>{page}</ToastProvider>
        </TranslationProvider>
      </BrowserRouter>
    </React.StrictMode>,
  )
}
