import { App } from './app'
import { renderPage } from './bootstrap'

const isDemo = (window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1')
  && new URLSearchParams(window.location.search).has('codingDemo')

void (async () => {
  const Page = isDemo ? (await import('./demo/projectStatus')).ProjectStatusDemo : App
  await renderPage(<Page />)
})()
