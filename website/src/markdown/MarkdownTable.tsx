import type { ComponentProps } from 'react'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table.tsx'

type CellProps = Pick<ComponentProps<'td'>, 'children'>

const FIT_FIRST_COLUMN = '[&_td:first-child]:w-px [&_td:first-child]:whitespace-nowrap'

export function MarkdownTable({ children }: CellProps) {
  return (
    <div className="my-6 overflow-hidden rounded-surface border">
      <Table className={FIT_FIRST_COLUMN}>{children}</Table>
    </div>
  )
}

export const MarkdownTableHeader = ({ children }: CellProps) => (
  <TableHeader className="bg-muted/60">{children}</TableHeader>
)

export const MarkdownTableBody = ({ children }: CellProps) => <TableBody>{children}</TableBody>

export const MarkdownTableRow = ({ children }: CellProps) => <TableRow>{children}</TableRow>

export const MarkdownTableHead = ({ children }: CellProps) => (
  <TableHead className="h-10 px-4 text-xs font-medium tracking-wide text-muted-foreground uppercase">
    {children}
  </TableHead>
)

export const MarkdownTableCell = ({ children }: CellProps) => (
  <TableCell className="px-4 py-3 align-top whitespace-normal">{children}</TableCell>
)
