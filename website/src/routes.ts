interface RoutePatterns {
  readonly page: string
  readonly notFound: string
}

export const ROUTE_PATTERNS: RoutePatterns = {
  page: '/:slug',
  notFound: '*',
}

export const HOME_PATH = '/'

export function pagePath(page: { readonly slug: string }): string {
  return `/${page.slug}`
}
