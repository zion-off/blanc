export interface SearchHit {
  readonly path: string
  readonly title: string
  readonly excerptHtml: string
}

export interface PageHits {
  readonly path: string
  readonly title: string
  readonly items: readonly SearchHit[]
}

export interface SearchEngine {
  prepare(): Promise<void>
  search(query: string): Promise<readonly PageHits[] | null>
}
