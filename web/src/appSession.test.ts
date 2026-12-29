import { expect, it, vi } from 'vitest'

import { logout } from './api'
import { signOutDashboard } from './appSession'
import { rememberCodingProject, rememberCodingTeam, rememberedCodingProject, rememberedCodingTeam } from './components/codingProjectCache'
import type { CodingProjectRead, CodingTeam } from './components/codingTeam'
import { lockPasswords } from './pages/passwords/passwordsLock'

vi.mock('./api', () => ({ logout: vi.fn(async () => undefined) }))
vi.mock('./pages/passwords/passwordsLock', () => ({ lockPasswords: vi.fn() }))

it('clears kept project reads when the session signs out', async () => {
  const team = {} as CodingTeam
  rememberCodingTeam(team)
  rememberCodingProject('garden', { sinceAt: '2026-01-01T00:00:00Z' } as CodingProjectRead, team)
  expect(rememberedCodingProject('garden')).not.toBeNull()
  expect(rememberedCodingTeam()).toBe(team)
  const refreshSession = vi.fn(async () => undefined)
  await signOutDashboard(refreshSession)
  expect(lockPasswords).toHaveBeenCalledOnce()
  expect(logout).toHaveBeenCalledOnce()
  expect(refreshSession).toHaveBeenCalledOnce()
  expect(rememberedCodingProject('garden')).toBeNull()
  expect(rememberedCodingTeam()).toBeNull()
})
