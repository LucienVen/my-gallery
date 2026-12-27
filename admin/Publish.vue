<script setup lang="ts">
import { computed, ref } from 'vue'
import { busy, draft, error, flush, load, type Series } from './draft'
import { cloud, live, published, refresh, changes, type Scope, type Manifest } from './publish'
import Icon from './Icon.vue'

const progress = ref('')
const originals = ref(0)
const labels = {
  series: '发布系列',
  withdraw: '下架系列',
  site: '发布网站信息',
  order: '发布首页顺序',
  navigation: '发布导航',
  restore: '恢复公开版本',
}
const dialog = ref<HTMLDialogElement>(),
  frame = ref<HTMLIFrameElement>()
const candidate = ref<Manifest>(),
  scope = ref<Scope>('series'),
  selected = ref<Series>()
const online = ref(false),
  previewing = ref(false),
  problem = ref(''),
  sending = ref(false)
const group = computed(() => candidate.value?.series.find((s) => s.id === selected.value?.id))
const shown = computed(() => (online.value ? live.value : candidate.value))
const route = computed(() => {
  const s = shown.value?.series.find((g) => g.id === selected.value?.id)
  return s ? '#works/' + encodeURIComponent(s.name) : scope.value === 'site' ? '#about' : '#works'
})
const names = computed(() =>
  candidate.value?.series
    .filter((s) => scope.value !== 'navigation' || candidate.value!.featuredSeriesIds.includes(s.id))
    .map((s) => s.name)
    .join('、'),
)
const emit = defineEmits<{ restored: [] }>()
let request: { scope: Scope; seriesId?: string; expectedRevision: number; draftVersion: number }
async function submit(confirm: boolean): Promise<Manifest> {
  const path =
    scope.value === 'restore'
      ? confirm
        ? 'restore/confirm'
        : 'restore/preview'
      : confirm
        ? 'publish'
        : 'preview'
  const res = await fetch('/api/v1/' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Gallery': 'admin' },
    body: JSON.stringify(request),
  })
  if (res.status === 409) throw Error('版本已变化，请刷新后重新检查。')
  if (res.status === 422) throw Error('请检查系列名称、可见照片、封面及图片资源。')
  if (res.status === 502) throw Error((await res.json()).message)
  if (!res.ok) throw Error('操作未完成，请核对公开版本后重试。')
  originals.value = Number(res.headers.get('X-Gallery-Originals'))
  return res.json()
}

async function open(action: Scope, s?: Series, preview = false) {
  if (busy.value || sending.value) return
  scope.value = action
  selected.value = s
  online.value = false
  previewing.value = false
  candidate.value = undefined
  problem.value = ''
  dialog.value?.showModal()
  sending.value = true
  try {
    await flush()
    if (error.value) throw Error(error.value)
    await refresh()
    request = {
      scope: action,
      seriesId: s?.id,
      draftVersion: draft.value!.draftVersion,
      expectedRevision: live.value!.revision,
    }
    candidate.value = await submit(false)
    previewing.value = preview
  } catch (e) {
    problem.value = (e as Error).message
  } finally {
    sending.value = false
  }
}
defineExpose({ open })
function backToCheck() {
  previewing.value = false
  online.value = false
}
function render() {
  frame.value?.contentWindow?.postMessage(
    { type: 'gallery-preview', manifest: JSON.parse(JSON.stringify(shown.value)) },
    location.origin,
  )
  frame.value?.focus()
}
async function commit() {
  if (sending.value) return
  sending.value = true
  let timer: number | undefined
  if (cloud.value && scope.value !== 'restore') {
    progress.value = '正在核对云端资源'
    timer = window.setInterval(async () => {
      try {
        const res = await fetch('/api/v1/publish/progress')
        const step = res.ok && await res.json()
        if (timer && step) progress.value = step
      } catch { /* 发布结果以提交响应和清单回读为准 */ }
    }, 1200)
  }
  try {
    const result = await submit(true)
    live.value = result
    if (scope.value === 'restore') {
      await load()
      emit('restored')
    }
    dialog.value?.close()
    notice.value = labels[scope.value] + '成功 · 公开清单 v' + result.revision
    window.setTimeout(() => (notice.value = ''), 3200)
  } catch (e) {
    problem.value = (e as Error).message
    try {
      await refresh()
      if (live.value!.revision !== request.expectedRevision)
        problem.value += ' 当前公开清单 v' + live.value!.revision + '，请核对结果。'
    } catch {
      problem.value += ' 暂时无法读取清单。'
    }
  } finally {
    window.clearInterval(timer)
    timer = undefined
    progress.value = ''
    sending.value = false
  }
}
const notice = ref('')
</script>
<template>
  <dialog ref="dialog" :class="{ full: previewing }" @cancel="sending && $event.preventDefault()">
    <template v-if="previewing">
      <div class="row bar">
        <button class="icon" title="返回管理" @click="dialog?.close()"><Icon name="back" /></button
        ><b>访客预览</b>
        <div class="grow" />
        <div class="seg">
          <button :class="{ active: !online }" @click="online = false">本地草稿</button
          ><button
            v-if="!selected || published(selected.id)"
            :class="{ active: online }"
            @click="online = true"
          >
            公开版本
          </button>
        </div>
        <button class="btn" @click="backToCheck">返回发布检查</button>
      </div>
      <iframe
        ref="frame"
        title="访客预览"
        :key="String(online)"
        :src="'/?draft-preview' + route"
        @load="render"
      />
    </template>
    <div v-else class="stack">
      <h2>{{ labels[scope] }}{{ selected ? ' · ' + selected.name : '' }}</h2>
      <p v-if="problem" class="danger">{{ problem }}</p>
      <template v-else-if="candidate">
        <template v-if="scope === 'series' && group && selected">
          <p>
            封面 · 第 {{ group.photos.findIndex((p) => p.id === group!.coverId) + 1 }} 张　{{
              group.photos.length
            }}
            张可见 · {{ selected.photos.length - group.photos.length }} 张隐藏
          </p>
          <div class="row sequence">
            <img v-for="p in group.photos" class="thumb" :key="p.id" :src="p.thumb" :alt="p.title" />
          </div>
          <p>待发布：{{ changes(selected).join('、') || '没有变更' }}。仅更新此系列。</p>
        </template>
        <p v-else-if="scope === 'withdraw'">将从首页和快捷导航移除此系列，本地草稿保留。</p>
        <p v-else-if="scope === 'restore'" class="danger">
          将用「{{ candidate.site.name }}」的 {{ candidate.series.length }} 个系列、{{
            candidate.series.reduce((n, s) => n + s.photos.length, 0)
          }}
          张公开照片覆盖本地
          {{ draft?.series.length }}
          个系列、站点和导航。未发布、隐藏、已下架内容和回收站记录将丢失。保留资产文件。可关联 {{ originals }} 张原图。
        </p>
        <p v-else-if="scope === 'site'">
          {{ candidate.site.name }} · {{ candidate.site.latin }}<br />{{ candidate.site.about }}
        </p>
        <p v-else>{{ names || '暂无系列' }}</p>
        <small>{{ cloud ? '云端' : '本机模拟' }} · 资源检查通过 · 公开清单 v{{ live?.revision }} · 草稿 v{{ draft?.draftVersion }}</small>
        <button v-if="scope !== 'restore'" class="btn" @click="previewing = true">
          <Icon name="eye" />预览草稿
        </button>
      </template>
      <p v-else>正在核对公开清单和图片资源…</p>
      <p v-if="progress" role="status">{{ progress }}</p>
      <div class="row foot">
        <button class="btn" :disabled="sending" @click="dialog?.close()">取消</button>
        <button v-if="problem" class="btn" @click="open(scope, selected)">重新检查</button>
        <button
          v-else
          class="primary"
          :class="{ danger: scope === 'restore' || scope === 'withdraw' }"
          :disabled="sending || !candidate"
          @click="commit"
        >
          {{ scope === 'restore' ? '确认覆盖本地草稿' : scope === 'withdraw' ? '确认下架' : '确认发布' }}
        </button>
      </div>
    </div>
  </dialog>
  <div id="toast" role="status">{{ notice }}</div>
</template>
<style scoped>
.sequence {
  overflow: auto;
}
.sequence img {
  flex: none;
}
dialog p.danger {
  color: #b42c27;
}
</style>
