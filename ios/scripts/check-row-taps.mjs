// Fails on a list row that does more than one thing on one press
// (ios/DESIGN.md, "One press, one thing").
//
// In a List or a Form a press anywhere on a row fires every NavigationLink in
// it and every Button and Link without a button style: a card with three links
// in one row opens three screens on top of each other. A `.plain` button keeps
// the presses on itself, but beside a link it also takes the link's. So a row
// has one link or one button without a style at most, and only `.borderless`,
// `.bordered` or the like beside it. (Measured on the iOS 27.2 simulator.)
//
// It follows each row from its List into the views it is made of, across
// files. Of the branches of an `if` or a `switch` it takes the one with the
// most to press. A row that is right as it is says so on the line before it
// with a `// check-row-taps: allow, <why>` comment.
//
//   node ios/scripts/check-row-taps.mjs [directory]

import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join, relative } from 'node:path'
import { codeOnly, skipBalanced, swiftFiles } from './swift-text.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const iosDirectory = join(here, '..')
const repositoryDirectory = join(iosDirectory, '..')
const directory = process.argv[2] ?? iosDirectory

const listNames = new Set(['List', 'Form'])
// What stands between a list and its rows without being a row.
const transparentNames = new Set(['Section', 'ForEach', 'Group', 'if', 'switch', 'case'])
const pressedNames = new Set(['Button', 'Link', 'ShareLink'])
// What opens on its own and hands no press on.
const ignoredNames = new Set(['Menu', 'Picker', 'Task', 'DisclosureGroup'])
// The styles that keep a press inside the button.
const ownPressStyle = /^\.(borderless|bordered|borderedProminent|glass|glassProminent)\b/
const allowComment = /\/\/\s*check-row-taps:\s*allow\b/

const skipSpace = (code, index) => {
  while (index < code.length && /\s/.test(code[index])) index++
  return index
}

// blockEnd is the index of the `{` that opens the block of an `if` or a
// `switch`, past the brackets of its condition.
function conditionEnd(code, index, end) {
  while (index < end && code[index] !== '{') index = code[index] === '(' || code[index] === '[' ? skipBalanced(code, index) : index + 1
  return index
}

// parse reads the views between `start` and `end`: each with its name, the
// blocks it is given and its modifiers.
function parse(source, start, end) {
  const { code } = source
  const nodes = []
  let index = start
  while (index < end) {
    const word = /^[A-Za-z_]\w*/.exec(code.slice(index, index + 80))
    if (!word) {
      index = code[index] === '(' || code[index] === '[' || code[index] === '{' ? skipBalanced(code, index) : index + 1
      continue
    }
    const name = word[0]
    const node = { name, source, offset: index, blocks: [], modifiers: [] }
    index += name.length
    if (/[.\w]/.test(code[node.offset - 1] ?? '')) continue
    if (name === 'if' || name === 'switch') {
      const branches = []
      for (;;) {
        const open = conditionEnd(code, index, end)
        if (open >= end) return nodes
        const close = skipBalanced(code, open)
        if (name === 'switch') {
          const labels = [...code.slice(open + 1, close - 1).matchAll(/\b(?:case\b|default\s*:)/g)].map((match) => open + 1 + match.index)
          labels.forEach((label, position) => branches.push([label, labels[position + 1] ?? close - 1]))
        } else branches.push([open + 1, close - 1])
        index = close
        const next = skipSpace(code, index)
        if (name === 'if' && /^else\b/.test(code.slice(next, next + 5))) {
          index = next + 4
          continue
        }
        break
      }
      node.branches = branches
      nodes.push(node)
      continue
    }
    if (name === 'let' || name === 'var') {
      const line = code.indexOf('\n', index)
      index = line === -1 ? end : line
      continue
    }
    if (code[index] === '(') index = skipBalanced(code, index)
    // The blocks it is given: `{ ... } header: { ... }`.
    for (let label = ''; ; ) {
      const next = skipSpace(code, index)
      if (code[next] === '{') {
        const close = skipBalanced(code, next)
        node.blocks.push({ label, start: next + 1, end: close - 1 })
        index = close
        label = ''
        continue
      }
      const labelled = /^([a-z]\w*)\s*:\s*(?=\{)/.exec(code.slice(next, next + 60))
      if (!labelled || node.blocks.length === 0) break
      label = labelled[1]
      index = next + labelled[0].length
    }
    for (;;) {
      const next = skipSpace(code, index)
      const modifier = /^\.([A-Za-z_]\w*)/.exec(code.slice(next, next + 80))
      if (!modifier) break
      index = next + modifier[0].length
      let argument = ''
      if (code[index] === '(') {
        const close = skipBalanced(code, index)
        argument = code.slice(index + 1, close - 1).trim()
        index = close
      }
      const block = skipSpace(code, index)
      if (code[block] === '{') index = skipBalanced(code, block)
      node.modifiers.push({ name: modifier[1], argument })
    }
    nodes.push(node)
  }
  return nodes
}

// The views of the app: by type, its body and every part it is built from.
const types = new Map()
for (const path of swiftFiles(directory)) {
  const text = readFileSync(path, 'utf8')
  const source = { path, code: codeOnly(text), lines: text.split('\n') }
  for (const match of source.code.matchAll(/\b(?:struct|extension)\s+(\w+)[^{\n]*\{/g)) {
    const open = match.index + match[0].length - 1
    const close = skipBalanced(source.code, open)
    const parts = types.get(match[1]) ?? new Map()
    types.set(match[1], parts)
    const inside = source.code.slice(open, close)
    for (const part of inside.matchAll(/\b(?:var\s+(\w+)\s*:\s*some\s+View|func\s+(\w+)[^{]*?->\s*some\s+View)\s*\{/g)) {
      const start = open + part.index + part[0].length
      if (!parts.has(part[1] ?? part[2])) parts.set(part[1] ?? part[2], { source, start, end: skipBalanced(source.code, start - 1) - 1 })
    }
  }
}

// styleOf is the button style a view gets, from `.buttonStyle(...)` or from a
// helper of the app that sets one.
const styleOf = (node, inherited) => {
  const style = node.modifiers.flatMap((modifier) => {
    if (modifier.name === 'buttonStyle') return [modifier]
    const helper = types.get('View')?.get(modifier.name)
    const set = helper && /\bbuttonStyle\(([^)]*)/.exec(helper.source.code.slice(helper.start, helper.end))
    return set ? [{ argument: set[1].trim() }] : []
  })[0]
  if (!style) return inherited
  if (ownPressStyle.test(style.argument)) return 'own'
  return style.argument === '.automatic' ? 'none' : 'plain'
}

// problemOf says what is wrong with the things to press in one row.
const problemOf = (pressed) => {
  const wholeRow = pressed.filter((each) => each.style === 'none').length
  if (wholeRow > 1) return 'one press fires all of these'
  if (wholeRow === 1 && pressed.some((each) => each.style === 'plain')) return 'a plain button takes the presses of the rest'
  return ''
}
const most = (choices) =>
  choices.reduce((best, each) => (Number(!!problemOf(each)) - Number(!!problemOf(best)) || each.length - best.length) > 0 ? each : best, [])

// partOf finds what a name stands for: another view, or a part of this one.
function partOf(node, typeName, visited) {
  const own = types.get(typeName)?.get(node.name)
  const key = own ? `${typeName}.${node.name}` : `${node.name}.body`
  const part = own ?? types.get(node.name)?.get('body')
  return part && !visited.includes(key) ? { part, key, typeName: own ? typeName : node.name } : null
}

// pressedIn is everything to press that the views draw into one row.
function pressedIn(nodes, typeName, isStyled, visited) {
  return nodes.flatMap((node) => {
    if (ignoredNames.has(node.name)) return []
    if (node.branches) return most(node.branches.map(([start, end]) => pressedIn(parse(node.source, start, end), typeName, isStyled, visited)))
    const styled = styleOf(node, isStyled)
    if (node.name === 'NavigationLink') return [{ style: 'none', node }]
    if (pressedNames.has(node.name)) return [{ style: styled, node }]
    const found = partOf(node, typeName, visited)
    const drawn = found
      ? pressedIn(parse(found.part.source, found.part.start, found.part.end), found.typeName, styled, [...visited, found.key]) : []
    const given = node.blocks.map((block) => pressedIn(parse(node.source, block.start, block.end), typeName, styled, visited))
    const all = [...drawn, ...(node.name === 'ViewThatFits' ? most(given[0] ? parse(node.source, node.blocks[0].start, node.blocks[0].end).map((each) => pressedIn([each], typeName, styled, visited)) : []) : given.flat())]
    return node.name === 'ForEach' ? [...all, ...all] : all
  })
}

const findings = new Map()
const place = (node) => {
  const lineNumber = node.source.code.slice(0, node.offset).split('\n').length
  return { lineNumber, text: `${relative(repositoryDirectory, node.source.path)}:${lineNumber}` }
}

function readRows(nodes, typeName, isStyled, visited) {
  for (const node of nodes) {
    const styled = styleOf(node, isStyled)
    if (node.branches) {
      for (const [start, end] of node.branches) readRows(parse(node.source, start, end), typeName, styled, visited)
      continue
    }
    if (transparentNames.has(node.name)) {
      for (const block of node.blocks) if (block.label === '' || block.label === 'content') readRows(parse(node.source, block.start, block.end), typeName, styled, visited)
      continue
    }
    const found = partOf(node, typeName, visited)
    if (found) {
      readRows(parse(found.part.source, found.part.start, found.part.end), found.typeName, styled, [...visited, found.key])
      continue
    }
    const pressed = pressedIn([node], typeName, isStyled, visited)
    const problem = problemOf(pressed)
    if (!problem) continue
    const row = place(node)
    if (allowComment.test(node.source.lines[row.lineNumber - 2] ?? '')) continue
    const pressedPlaces = [...new Set(pressed.filter((each) => each.style !== 'own').map((each) => `${each.node.name} ${place(each.node).text}`))]
    findings.set(row.text, `${row.text}: ${problem}: ${pressedPlaces.join(', ')}`)
  }
}

function findLists(nodes, typeName) {
  for (const node of nodes) {
    if (node.branches) {
      for (const [start, end] of node.branches) findLists(parse(node.source, start, end), typeName)
      continue
    }
    for (const block of node.blocks) {
      const inside = parse(node.source, block.start, block.end)
      if (listNames.has(node.name)) readRows(inside, typeName, styleOf(node, 'none'), [])
      else findLists(inside, typeName)
    }
  }
}

for (const [typeName, parts] of types) for (const part of parts.values()) findLists(parse(part.source, part.start, part.end), typeName)

if (findings.size > 0) {
  console.error('A press on one of these list rows does several things at once. Give the row one NavigationLink, or')
  console.error('make each of them a row, and give a Button beside something else a button style')
  console.error('(ios/DESIGN.md, "One press, one thing"):')
  for (const finding of findings.values()) console.error(`  ${finding}`)
  process.exit(1)
}
