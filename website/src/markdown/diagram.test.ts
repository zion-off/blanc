import { createElement } from 'react'
import { describe, expect, it } from 'vitest'
import { mermaidSource } from './diagram.ts'

describe('mermaidSource', () => {
  it('returns the source of a mermaid fence', () => {
    const fence = createElement('code', { className: 'language-mermaid' }, 'flowchart TD\n  A --> B')
    expect(mermaidSource(fence)).toBe('flowchart TD\n  A --> B')
  })

  it('ignores other languages', () => {
    const fence = createElement('code', { className: 'language-go' }, 'package main')
    expect(mermaidSource(fence)).toBeUndefined()
  })

  it('ignores a fence without a language', () => {
    expect(mermaidSource(createElement('code', {}, 'plain'))).toBeUndefined()
  })

  it('ignores content that is not an element', () => {
    expect(mermaidSource('text')).toBeUndefined()
  })
})
