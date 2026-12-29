import { resolve } from 'node:path'
import stylelint from 'stylelint'

const fixture = resolve('scripts/testdata/stylelint/invalid.css')
const { results } = await stylelint.lint({ files: fixture, configFile: resolve('stylelint.config.mjs') })
const actual = results.flatMap(({ warnings }) => warnings.map(({ line, rule }) => `${line}:${rule}`)).sort()
const expected = [
  '2:color-no-hex',
  '3:color-named',
  '4:function-disallowed-list',
  '5:declaration-no-important',
  '6:declaration-property-value-disallowed-list',
  '7:declaration-property-value-disallowed-list',
  '8:declaration-property-value-disallowed-list',
  '9:declaration-property-value-disallowed-list',
  '10:declaration-property-value-disallowed-list',
  '11:declaration-property-value-disallowed-list',
  '14:selector-max-id',
].sort()
if (JSON.stringify(actual) !== JSON.stringify(expected)) {
  console.error('Stylelint fixture findings differ:', { expected, actual })
  process.exitCode = 1
}
