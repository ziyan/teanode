import type { CodingProjectRead, CodingTeam } from './codingTeam'

export interface CachedCodingProject {
  projectRead: CodingProjectRead
  team: CodingTeam
  fetchedAt: number
}

const projectReads = new Map<string, CachedCodingProject>()
let lastTeam: CodingTeam | null = null

export function rememberCodingTeam(team: CodingTeam) {
  lastTeam = team
}

export function rememberedCodingTeam(): CodingTeam | null {
  return lastTeam
}

export function rememberCodingProject(projectId: string, projectRead: CodingProjectRead, team: CodingTeam) {
  projectReads.set(projectId, { projectRead, team, fetchedAt: Date.now() })
}

export function rememberedCodingProject(projectId: string): CachedCodingProject | null {
  return projectReads.get(projectId) ?? null
}

export function isCodingProjectFresh(projectId: string): boolean {
  const read = projectReads.get(projectId)
  return Boolean(read && Date.now() - read.fetchedAt < 60_000)
}
