import { logout } from './api'
import { forgetCodingProjectCache } from './components/codingProjectCache'

export async function logoutAndForgetCodingProjects() {
  forgetCodingProjectCache()
  await logout()
}
