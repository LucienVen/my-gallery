import { ref } from 'vue'
import type { Series, Photo } from './draft'

type PublicPhoto = Omit<Photo, 'hidden' | 'hasOriginal'> & { assetId: string }
export type PublicSeries = Omit<Series, 'photos'> & { photos: PublicPhoto[] }
export interface Manifest {
  revision: number
  site: { name: string; latin: string; about: string; layout: string }
  series: PublicSeries[]
  featuredSeriesIds: string[]
}
export type Scope = 'series' | 'withdraw' | 'site' | 'order' | 'navigation' | 'restore'
export const cloud = ref(false)
export const unavailable = ref(false)
export const live = ref<Manifest>()
export function published(id: string) {
  return live.value?.series.find((s) => s.id === id)
}
export async function refresh() {
  try {
    const res = await fetch('/gallery.json', { cache: 'no-store' })
    cloud.value = res.headers.get('X-Gallery-Target') === 'cloud'
    if (!res.ok) throw Error('公开清单读取失败')
    live.value = await res.json()
    unavailable.value = false
  } catch {
    unavailable.value = true
    throw Error('无法核对公开版本，本地草稿仍可编辑。')
  }
}

// 比较公开字段。隐藏照片、私有路径与本地保存版本不改变发布状态。
export function changes(s: Series) {
  const old = published(s.id)
  if (!old) return ['新系列']
  const fields = []
  if (old.name !== s.name) fields.push('系列名称')
  if ((old.note || '') !== s.note) fields.push('系列手记')
  if (old.coverId !== s.coverId) fields.push('封面')
  const photos = s.photos.filter((p) => !p.hidden)
  if (photos.length !== old.photos.length || photos.some((p, i) => p.id !== old.photos[i].id))
    fields.push('可见照片或顺序')
  const byId = new Map(old.photos.map((p) => [p.id, p]))
  if (
    photos.some((p) => {
      const prior = byId.get(p.id)
      return (
        prior &&
        (prior.title !== p.title ||
          prior.place !== p.place ||
          prior.year !== p.year ||
          prior.assetId !== p.assetId ||
          prior.note !== p.note)
      )
    })
  )
    fields.push('作品信息')
  return fields
}
export function state(s: Series) {
  if (unavailable.value) return '待核对'
  return !published(s.id) ? '草稿' : changes(s).length ? '待发布' : '已发布'
}
