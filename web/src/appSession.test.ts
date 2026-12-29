import { expect, it, vi } from 'vitest'

import { logout } from './api'
import { logoutAndForgetCodingProjects } from './appSession'
import { rememberCodingProject, rememberCodingTeam, rememberedCodingProject, rememberedCodingTeam } from './components/codingProjectCache'
import type { CodingProjectRead, CodingTeam } from './components/codingTeam'

vi.mock('./api', () => ({ logout: vi.fn(async () => undefined) }))

it('clears kept project reads when the session signs out', async () => {
  const team = {} as CodingTeam
  rememberCodingTeam(team)
  rememberCodingProject('garden', { sinceAt: '2026-01-01T00:00:00Z' } as CodingProjectRead, team)
  expect(rememberedCodingProject('garden')).not.toBeNull()
  expect(rememberedCodingTeam()).toBe(team)
  await logoutAndForgetCodingProjects()
  expect(logout).toHaveBeenCalledOnce()
  expect(rememberedCodingProject('garden')).toBeNull()
  expect(rememberedCodingTeam()).toBeNull()
})
