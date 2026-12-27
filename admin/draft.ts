import { ref, computed } from 'vue'
export interface Photo {
  id: string
  title: string
  place: string
  year: number
  note?: string
  assetId:string
  hasOriginal: boolean
  hidden: boolean
  display: string
  thumb: string
}
export interface Series {
  id: string
  name: string
  note: string
  coverId: string
  photos: Photo[]
}
export interface Trash {
  kind: 'series' | 'photo'
  id: string
  name: string
  daysLeft: number
  seriesId?: string
}
interface Draft {
  draftVersion: number
  series: Series[]
  site: { name: string; latin: string; about: string; layout: string }
  navigation: string[]
  trash: Trash[]
}
export const draft = ref<Draft>()
export const error = ref(''),
  busy = ref(false),
  conflict = ref(false)
const dirty = ref(false)
export const status = computed(() => error.value || (dirty.value || busy.value ? '正在保存…' : '已自动保存'))

export async function readDraft(): Promise<Draft> {
  const res = await fetch('/api/v1/draft', { cache: 'no-store' })
  if (!res.ok) throw Error()
  return res.json()
}

export async function load() {
  try {
    draft.value = await readDraft()
    error.value = ''
  } catch {
    conflict.value = true
    error.value = '读取失败，请刷新重试'
  }
}

// 全库共用一个版本。冻结每次提交的内容，输入期间只合并同一字段的连续编辑。
interface Change {
  method: string
  path: string
  data: string
  key: string
}
const queue: Change[] = []
let timer: number, running: Promise<void> | undefined
export function edit(path: string, data: object, key: string, method = 'PATCH') {
  const change = { method, path, key: path + ':' + key, data: JSON.stringify(data) }
  if (error.value && !conflict.value && queue[0]?.key === change.key) {
    queue[0] = change
    error.value = ''
    void flush()
    return
  }
  if (queue.at(-1)?.key === change.key) queue.pop()
  queue.push(change)
  dirty.value = true
  clearTimeout(timer)
  timer = window.setTimeout(flush, 350)
}
async function send(c: Change) {
  const db = draft.value!
  try {
    const res = await fetch('/api/v1/' + c.path, {
      method: c.method,
      headers: { 'Content-Type': 'application/json', 'X-Gallery': 'admin' },
      body: JSON.stringify({ draftVersion: db.draftVersion, data: JSON.parse(c.data) }),
    })
    if (res.status === 409) {
      conflict.value = true
      error.value = '版本冲突，已停止保存。请复制未保存内容后刷新'
      return
    }
    if (!res.ok) {
      error.value = res.status === 422 ? '保存失败，请检查重名或输入内容' : '保存失败，请检查后重试'
      return
    }
    const body = await res.json()
    db.draftVersion = body.draftVersion
    return body as { id?: string }
  } catch {
    error.value = '网络异常，输入已保留，请重试'
  }
}
async function drain() {
  while (queue.length && !error.value) {
    const c = queue.shift()!
    if (!(await send(c))) {
      if (queue[0]?.key !== c.key) queue.unshift(c)
      break
    }
  }
  dirty.value = queue.length > 0
}
export function flush() {
  clearTimeout(timer)
  if (!running)
    running = drain().finally(() => {
      running = undefined
    })
  return running
}
export function retry() {
  if (conflict.value) return
  error.value = ''
  if (!dirty.value) return load()
  return flush()
}

// 结构性修改等待文本落库，再重读一致快照。界面在这段时间阻止再次操作。
export async function change(method: string, path: string, data: object = {}) {
  if (busy.value || conflict.value) return
  busy.value = true
  if (!dirty.value) error.value = ''
  try {
    await flush()
    if (error.value) return
    const result = await send({ method, path, data: JSON.stringify(data), key: '' })
    if (result) await load()
    return result
  } finally {
    busy.value = false
  }
}
window.addEventListener('beforeunload', (e) => {
  if (dirty.value || busy.value) {
    e.preventDefault()
    e.returnValue = true
  }
})
