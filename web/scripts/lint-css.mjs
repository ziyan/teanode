import { readFile, writeFile } from 'node:fs/promises'
import { relative, resolve } from 'node:path'
import stylelint from 'stylelint'

const baselinePath = resolve('scripts/stylelint-baseline.json')
const baseline = JSON.parse(await readFile(baselinePath, 'utf8'))
const { results, errored } = await stylelint.lint({
  files: ['src/**/*.css', 'extension/src/**/*.css'],
  configFile: resolve('stylelint.config.mjs'),
})
const actual = {}
for (const { source, warnings, parseErrors, invalidOptionWarnings } of results) {
  const file = relative(process.cwd(), source)
  actual[file] = {}
  for (const warning of warnings) {
    actual[file][warning.rule] = (actual[file][warning.rule] ?? 0) + 1
  }
  if (parseErrors.length || invalidOptionWarnings.length) {
    console.error(file, { parseErrors, invalidOptionWarnings })
    process.exitCode = 1
  }
}
for (const [file, rules] of Object.entries(actual)) {
  for (const [rule, count] of Object.entries(rules)) {
    if (count > (baseline[file]?.[rule] ?? 0)) {
      console.error(`${file}: ${rule} has ${count} findings, baseline ${baseline[file]?.[rule] ?? 0}`)
      process.exitCode = 1
    }
  }
}
if (process.argv.includes('--update-baseline') && !process.exitCode) {
  await writeFile(baselinePath, `${JSON.stringify(actual, null, 2)}\n`)
} else if (!process.exitCode && errored) {
  console.log('Stylelint findings match the checked baseline.')
}
