import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { catalog } from './index.ts'

const SEE_ALSO = '.SH SEE ALSO'
const FULL_MAN_PAGE = readFileSync(new URL('../../../man/blanc.1', import.meta.url), 'utf8')
const MAN_PAGE = FULL_MAN_PAGE.slice(0, FULL_MAN_PAGE.indexOf(SEE_ALSO))
const COMMAND_SECTIONS = /^\.SS (?:Lists|Items|Statuses|Watching|Settings)$/
const MACRO = /^\.(?:BI|BR|RI|B|I)\s+/
const LOWERCASE_WORD = /^[a-z][a-z-]*$/
const LONG_FLAG = /\\-\\-([a-z][a-z-]*)/g

function cleaned(line: string): string {
  return line.replace(MACRO, '').replaceAll('"', '').replaceAll('\\-', '-')
}

function leadingWords(text: string): string[] {
  const words = text.split(/\s+/)
  const end = words.findIndex((word) => !LOWERCASE_WORD.test(word))
  return end < 0 ? words : words.slice(0, end)
}

function commandNames(man: string): string[] {
  const lines = man.split('\n')
  const names: string[] = []
  let inCommands = false
  lines.forEach((line, index) => {
    if (line.startsWith('.SS ')) {
      inCommands = COMMAND_SECTIONS.test(line)
    }
    const heading = lines[index + 1]
    if (!inCommands || line !== '.TP' || heading === undefined) {
      return
    }
    const text = cleaned(heading)
    const words = text.startsWith('-') ? [] : leadingWords(text)
    if (words.length > 0) {
      names.push(words.join(' '))
    }
  })
  return names
}

function longFlags(man: string): string[] {
  return [...new Set([...man.matchAll(LONG_FLAG)].map((match) => `--${match[1]}`))]
}

const userPages = catalog
  .pages()
  .filter((page) => page.section !== 'developing' && page.section !== 'stores')
  .map((page) => page.body)
  .join('\n')

describe('user documentation against the man page', () => {
  const names = commandNames(MAN_PAGE)

  it('finds the commands of the man page', () => {
    expect(names).toContain('item set-status')
    expect(names.length).toBeGreaterThan(15)
  })

  for (const name of names) {
    it(`documents the command "${name}"`, () => {
      const mentioned = userPages.includes(`\`${name}`) || userPages.includes(`blanc ${name}`)
      expect(mentioned, `"${name}" is missing from the user pages`).toBe(true)
    })
  }

  for (const flag of longFlags(MAN_PAGE)) {
    it(`documents the option ${flag}`, () => {
      expect(userPages.includes(flag), `${flag} is missing from the user pages`).toBe(true)
    })
  }
})
