import { readdir, readFile } from 'node:fs/promises'
import { join, relative } from 'node:path'
import postcss from 'postcss'

async function listFiles(directory) {
  const filePaths = []
  for (const directoryEntry of await readdir(directory, { withFileTypes: true })) {
    const entryPath = join(directory, directoryEntry.name)
    if (directoryEntry.isDirectory()) filePaths.push(...await listFiles(entryPath))
    else filePaths.push(entryPath)
  }
  return filePaths
}

const sourceRoots = ['src', 'extension/src', 'public']
const sourcePaths = (await Promise.all(sourceRoots.map(listFiles))).flat()
const cssPaths = sourcePaths.filter((filePath) => filePath.endsWith('.css'))
const runtimePaths = sourcePaths.filter((filePath) => /\.(?:tsx?|jsx?|html)$/.test(filePath) && !/\.test\.[jt]sx?$/.test(filePath))
const runtimeSource = (await Promise.all(runtimePaths.map((filePath) => readFile(filePath, 'utf8')))).join('\n')

// These names are built at runtime or belong to styles another branch is changing.
const generatedClasses = [
  [/^avatar-color-(?:[0-9]|1[01])$/, 'avatar.tsx chooses a color by index'],
  [/^calendar-tone-[0-7]$/, 'calendar.tsx chooses a calendar color by index'],
  [/^goal-activity-(?:met|waiting)$/, 'agentGoals.tsx appends the activity kind'],
  [/^graph-explore-kind-(?:self|person|organization|project|topic|place|thing|period|folder)$/, 'knowledgeExplore.tsx appends the node kind'],
  [/^journal-chart-(?:sleep|spent|work)$/, 'journalPeriods.tsx appends the chart id'],
  [/^tok-(?:attribute|comment|doctype|name|tag|value)$/, 'highlightHtml.tsx appends the token kind'],
  [/^tone-[0-7]$/, 'seriesChart.tsx and spendingRing.tsx choose colors by index'],
  [/^is-(?:small|medium|large)$/, 'personControls.tsx appends the face size'],
  [/^is-failed$/, 'uploadTray.tsx appends the upload state'],
  [/^is-(?:meeting|break|focus|task)$/, 'feedLayouts.tsx appends the agenda kind'],
  [/^is-(?:wide|portrait|grid|scroll)$/, 'feedMedia.tsx appends aspect and arrangement'],
  [/^is-(?:clearDay|clearNight|cloudy|rain|snow|storm)$/, 'feed.tsx appends the weather condition'],
  [/^is-(?:reference|projection|measured)$/, 'feedChart.tsx appends the series role'],
  [/^formula-left$/, 'math.tsx builds the cell alignment class'],
  [/^shortcut-section-(?:go|page)$/, 'navigationShortcuts.tsx appends the section'],
  [/^finance-receipt-(?:item|discount|tax|fee|tip)$/, 'financeReceipts.tsx appends the receipt line kind'],
  [/^maplibregl-canvas$/, 'the map library creates this element'],
  // Remove this exception after the project view branch merges.
  [/^herdr-question-done$/, 'the parallel project view branch owns this selector'],
]

const classLocations = new Map()
for (const filePath of cssPaths) {
  const css = postcss.parse(await readFile(filePath, 'utf8'), { from: filePath })
  css.walkRules((rule) => {
    for (const classMatch of rule.selector.matchAll(/\.([A-Za-z_][\w-]*)/g)) {
      const className = classMatch[1]
      if (!classLocations.has(className)) classLocations.set(className, new Set())
      classLocations.get(className).add(`${relative('.', filePath)}:${rule.source.start.line}`)
    }
  })
}

for (const [className, selectorLocations] of classLocations) {
  const isUsed = new RegExp(`(?<![\\w-])${className}(?![\\w-])`).test(runtimeSource)
  if (isUsed || generatedClasses.some(([pattern]) => pattern.test(className))) continue
  console.error(`Unused CSS class .${className}: ${[...selectorLocations].join(', ')}`)
  process.exitCode = 1
}
