import type { Series } from './draft'
export const cover = (s: Series) => s.photos.find((p) => p.id === s.coverId && !p.hidden)
export function years(s: Series) {
  const values = s.photos.map((p) => p.year)
  return values.length ? [...new Set([Math.min(...values), Math.max(...values)])].join(' – ') : ''
}
// 拖动多选照片时保留原来的相对顺序。
export function reorder<T extends { id: string }>(list: T[], ids: string[], target: string) {
  if (!ids.length || ids.includes(target)) return false
  const moving = list.filter((p) => ids.includes(p.id))
  if (!moving.length) return false
  const rest = list.filter((p) => !ids.includes(p.id))
  const after = list.indexOf(moving[0]) < list.findIndex((p) => p.id === target)
  rest.splice(rest.findIndex((p) => p.id === target) + Number(after), 0, ...moving)
  list.splice(0, list.length, ...rest)
  return true
}
