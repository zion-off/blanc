import bash from 'highlight.js/lib/languages/bash'
import go from 'highlight.js/lib/languages/go'
import ini from 'highlight.js/lib/languages/ini'
import json from 'highlight.js/lib/languages/json'
import python from 'highlight.js/lib/languages/python'
import type { Options } from 'rehype-highlight'

export const HIGHLIGHT_OPTIONS: Options = {
  languages: { bash, go, ini, json, python },
  aliases: { bash: ['sh', 'shell'], ini: ['toml'] },
  plainText: ['mermaid', 'text'],
}
