import type { RouteRecordNormalized } from 'vue-router'

// Registered static pages are suggestions only. Existing and custom paths
// remain editable, including paths managed outside the current frontend.
export function suggestMenuPages(routes: RouteRecordNormalized[], query: string) {
  const keyword = query.trim().toLowerCase()
  return routes.flatMap(({ path, redirect, aliasOf, meta }) => {
    if (redirect || aliasOf || meta.noAuth || meta.noTab || path.includes(':') || typeof meta.title !== 'string') return []
    if (!path.toLowerCase().includes(keyword) && !meta.title.toLowerCase().includes(keyword)) return []
    return [{ value: path, title: meta.title }]
  })
}

// Omitting api_ids leaves associations untouched. Only an explicit removal
// of the last selected API should send an empty array.
export function menuAPIChanges(original: number[] | null, selected: number[]) {
  if (!original || (original.length === selected.length && selected.every(id => original.includes(id)))) return {}
  return { api_ids: [...selected] }
}
