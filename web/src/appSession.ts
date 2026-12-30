import { logout } from './api'
import { forgetCodingProjectCache } from './components/codingProjectCache'
import { lockPasswords } from './pages/passwords/passwordsLock'

export async function signOutDashboard(refreshSession: () => Promise<void>) {
  lockPasswords()
  forgetCodingProjectCache()
  await logout()
  await refreshSession()
}
