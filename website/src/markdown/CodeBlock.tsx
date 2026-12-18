import { Check, Copy } from 'lucide-react'
import { useRef, useState, type ComponentProps } from 'react'
import { Button } from '@/components/ui/button.tsx'
import { copyText } from '@/lib/clipboard.ts'

type PreProps = Pick<ComponentProps<'pre'>, 'children'>

const COPIED_RESET_MS = 1800

export function CodeBlock({ children }: PreProps) {
  const preRef = useRef<HTMLPreElement>(null)
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    const done = await copyText(preRef.current?.textContent ?? '')
    setCopied(done)
    window.setTimeout(() => setCopied(false), COPIED_RESET_MS)
  }

  return (
    <div className="relative my-6">
      <pre
        ref={preRef}
        className="overflow-x-auto rounded-surface bg-muted py-5 pr-14 pl-5 font-mono text-[0.85rem] leading-relaxed [&_code]:rounded-none [&_code]:bg-transparent [&_code]:p-0"
      >
        {children}
      </pre>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={copied ? 'Copied' : 'Copy code'}
        onClick={copy}
        className="absolute top-3 right-3 text-muted-foreground hover:text-foreground"
      >
        {copied ? <Check /> : <Copy />}
      </Button>
    </div>
  )
}
