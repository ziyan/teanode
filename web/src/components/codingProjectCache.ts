import { forgetQuestionDrafts } from './codingQuestionDrafts'
import type { CodingProjectRead, CodingTeam } from './codingTeam'

export interface CachedCodingProject {
  projectRead: CodingProjectRead
  team: CodingTeam
  fetchedAt: number
  sinceAt: string
  openedAt: number | null
}

const projectReads = new Map<string, CachedCodingProject>()
const VISIT_IDLE_MS = 10 * 60_000
let lastTeam: CodingTeam | null = null

export function forgetCodingProjectCache() {
  forgetQuestionDrafts()
  projectReads.clear()
  lastTeam = null
}

export function rememberCodingTeam(team: CodingTeam) {
  lastTeam = team
}

export function rememberedCodingTeam(): CodingTeam | null {
  return lastTeam
}

export function isCodingProjectVisitActive(projectId: string): boolean {
  const openedAt = projectReads.get(projectId)?.openedAt
  return openedAt != null && Date.now() - openedAt < VISIT_IDLE_MS
}

export function codingProjectVisitSinceAt(projectId: string): string | null {
  return isCodingProjectVisitActive(projectId) ? projectReads.get(projectId)?.sinceAt ?? null : null
}

export function rememberCodingProject(projectId: string, projectRead: CodingProjectRead, team: CodingTeam,
  isOpen = false, openSinceAt?: string | null) {
  const previous = projectReads.get(projectId)
  const isVisitActive = isCodingProjectVisitActive(projectId)
  const sinceAt = isOpen
    ? openSinceAt || (isVisitActive ? previous?.sinceAt : null) || projectRead.sinceAt
    : isVisitActive ? previous?.sinceAt ?? projectRead.sinceAt : projectRead.sinceAt
  projectReads.set(projectId, {
    projectRead, team, fetchedAt: Date.now(), sinceAt,
    openedAt: isOpen ? Date.now() : isVisitActive ? previous?.openedAt ?? null : null,
  })
}

export function rememberedCodingProject(projectId: string): CachedCodingProject | null {
  const read = projectReads.get(projectId)
  return read && (read.openedAt === null ? Date.now() - read.fetchedAt < VISIT_IDLE_MS : isCodingProjectVisitActive(projectId))
    ? read : null
}

export function isCodingProjectFresh(projectId: string): boolean {
  const read = rememberedCodingProject(projectId)
  return Boolean(read && Date.now() - read.fetchedAt < 60_000)
}
