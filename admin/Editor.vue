<script setup lang="ts">
import { computed, ref } from 'vue'
import { ask } from './confirm'
import { state } from './publish'
import Upload from './Upload.vue'
import Icon from './Icon.vue'
import Thumb from './Thumb.vue'
import Zoom from './Zoom.vue'
import { edit, status, change, flush, error, retry, conflict, type Series, type Photo } from './draft'
import { cover, years, reorder } from './series'
const props = defineProps<{ series: Series }>()
defineEmits<{ back: []; menu: [event: MouseEvent]; publish: [preview: boolean] }>()
const s = computed(() => props.series)
const path = 'series/' + s.value.id
const selected = ref<string[]>([]),
  panel = ref(true),
  info = ref(true),
  cols = ref(3)
const picked = computed(() => s.value.photos.filter((p) => selected.value.includes(p.id)))
const first = computed(() => picked.value[0])
const uploader = ref<InstanceType<typeof Upload>>()
function dropFiles(e: DragEvent) {
  if (e.dataTransfer?.files.length) uploader.value?.open(e.dataTransfer.files)
}
const writer = ref<HTMLDialogElement>(),
  reading = ref(false),
  viewer = ref<HTMLDialogElement>(),
  large = ref<Photo>(),
  zoom = ref(false)
const count = computed(() => Array.from(s.value.note.replace(/\s/g, '')).length)
const photoMenu = ref<{ left: string; top: string }>()
function options(e: MouseEvent, id: string) {
  select([id])
  photoMenu.value = {
    left: Math.min(e.clientX, innerWidth - 200) + 'px',
    top: Math.min(e.clientY, innerHeight - 175) + 'px',
  }
}
let anchor = '',
  moving: string[] = []
function select(ids: string[]) {
  selected.value = ids
  panel.value = true
  info.value = !ids.length
}
function pick(e: MouseEvent, id: string, toggle = false) {
  const ids = s.value.photos.map((p) => p.id)
  if (e.shiftKey && ids.includes(anchor)) {
    const a = ids.indexOf(anchor),
      b = ids.indexOf(id)
    select(ids.slice(Math.min(a, b), Math.max(a, b) + 1))
    return
  }
  anchor = id
  const group = selected.value
  select(
    toggle || e.metaKey || e.ctrlKey
      ? group.includes(id)
        ? group.filter((x) => x !== id)
        : [...group, id]
      : [id],
  )
}
function drop(id: string) {
  if (reorder(s.value.photos, moving, id))
    edit(path + '/photos/order', { ids: s.value.photos.map((p) => p.id) }, 'order', 'PUT')
  moving = []
}
function save(key: 'name' | 'note' | 'coverId') {
  edit(path, { [key]: s.value[key] }, key)
}
function common(key: 'place' | 'year') {
  return picked.value.every((p) => p[key] === first.value[key]) ? first.value[key] : ''
}
function field(e: Event, key: 'title' | 'note' | 'place' | 'year') {
  const input = e.target as HTMLInputElement
  const value = key === 'year' ? Number(input.value) : input.value
  if (key === 'year' && (!Number.isInteger(value) || +value < 1800 || +value > 9999)) {
    input.value = String(common('year'))
    return
  }
  for (const p of picked.value) Object.assign(p, { [key]: value })
  edit(path + '/photos', { ids: selected.value, [key]: value }, JSON.stringify([selected.value, key]))
}
async function hide(hidden: boolean) {
  if (hidden && selected.value.includes(s.value.coverId)) {
    if (!(await ask('隐藏照片', '隐藏封面后需重新选择封面，继续吗？'))) return
    s.value.coverId = ''
  }
  for (const p of picked.value) p.hidden = hidden
  edit(path + '/photos', { ids: selected.value, hidden }, JSON.stringify([selected.value, 'hidden']))
}
async function remove() {
  const warn = selected.value.includes(s.value.coverId) ? '包含封面，移除后需重新选择。' : ''
  if (!(await ask('移至回收站', warn + '将所选 ' + selected.value.length + ' 张照片移至回收站？'))) return
  for (const id of [...selected.value]) {
    if (!(await change('DELETE', 'photos/' + id))) return
    selected.value = selected.value.filter((x) => x !== id)
  }
  select([])
}
function view(p: Photo) {
  large.value = p
  zoom.value = false
  viewer.value?.showModal()
}
function setCover() {
  s.value.coverId = first.value.id
  save('coverId')
}
function writeNote() {
  reading.value = false
  writer.value?.showModal()
}
function done() {
  flush()
  writer.value?.close()
}
</script>
<template>
  <div class="row bar">
    <button class="icon" title="返回摄影系列" @click="$emit('back')"><Icon name="back" /></button>
    <h2 class="clip">{{ s.name }}</h2>
    <span class="state" :data-state="state(s)">{{ state(s) }}</span>
    <div class="grow" />
    <small id="saved">{{ status }}</small
    ><button class="btn" @click="$emit('publish', true)"><Icon name="eye" />预览</button
    ><button class="primary" @click="$emit('publish', false)"><Icon name="upload" />发布</button
    ><button class="icon" title="系列操作" @click.stop="$emit('menu', $event)"><Icon name="more" /></button>
  </div>
  <div class="body">
    <div class="board" @dragover.prevent @drop.prevent="dropFiles">
      <div class="row tools">
        <b>照片 ({{ s.photos.length }})</b
        ><button
          class="ghost blue"
          :disabled="!s.photos.length"
          @click="select(selected.length === s.photos.length ? [] : s.photos.map((p) => p.id))"
        >
          {{ selected.length && selected.length === s.photos.length ? '取消全选' : '全选' }}
        </button>
        <div class="grow" />
        <Zoom v-model="cols" /><button class="btn" @click="uploader?.open()">
          <Icon name="plus" />添加照片</button
        ><button class="icon" :title="panel ? '收起属性' : '展开属性'" @click="panel = !panel">
          <Icon name="panel" />
        </button>
      </div>
      <div class="hint" v-if="s.photos.length && !cover(s)">请选中一张可见照片设为封面，再发布系列。</div>
      <div class="grid" :style="{ '--cols': cols }">
        <article
          class="card"
          v-for="(p, i) in s.photos"
          :key="p.id"
          tabindex="0"
          :class="{ selected: selected.includes(p.id), hiddenPhoto: p.hidden }"
          @click="pick($event, p.id)"
          @keydown.enter.self="select([p.id])"
          @dblclick="view(p)"
          draggable="true"
          @dragstart="moving = selected.includes(p.id) ? selected : [p.id]"
          @dragend="moving = []"
          @dragover.prevent
          @drop.prevent="drop(p.id)"
        >
          <div class="photo">
            <Thumb :photo="p" /><span v-if="s.coverId === p.id" class="tag"><Icon name="photo" />封面</span
            ><span v-else-if="p.hidden" class="tag"><Icon name="hide" />已隐藏</span
            ><button class="check" :aria-label="'选择照片 ' + (i + 1)" @click.stop="pick($event, p.id, true)">
              <Icon v-if="selected.includes(p.id)" name="check" />
            </button>
          </div>
          <div class="row desc meta">
            {{ String(i + 1).padStart(2, '0') }} <span class="clip grow">{{ p.title }}</span
            ><button class="icon" title="照片操作" @click.stop="options($event, p.id)">
              <Icon name="more" />
            </button>
          </div>
        </article>
        <div class="stack empty" v-if="!s.photos.length">
          <Icon name="photo" /><b>添加第一组照片</b><small>拖入 JPG、PNG、WebP 或选择本机照片，按导入顺序排列</small
          ><button class="primary" @click="uploader?.open()"><Icon name="plus" />添加照片</button>
        </div>
      </div>
      <small v-if="s.photos.length" class="help">拖动编排顺序　·　⌘ / Shift 多选　·　双击查看照片</small>
    </div>
    <aside class="panel" v-if="panel">
      <div class="seg">
        <button :class="{ active: info }" @click="info = true">系列信息</button
        ><button :class="{ active: !info }" @click="info = false">照片属性</button>
      </div>
      <div class="stack" v-if="info">
        <label class="field"
          >系列名称<input v-model="s.name" @input="save('name')" @change="s.name = s.name.trim()"
        /></label>
        <section class="noteCard">
          <div class="row">
            <h3>系列摄影手记</h3>
            <div class="grow" />
            <small>{{ count }} 字</small>
          </div>
          <p>{{ s.note.trim().slice(0, 250) || '记录这组照片背后的故事。' }}</p>
          <button class="btn" @click="writeNote">
            <Icon name="draft" />{{ s.note.trim() ? '编辑手记' : '撰写手记' }}
          </button>
        </section>
        <small>手记随系列发布，在系列详情和全部系列中展示。</small>
        <hr />
        <h3>系列封面</h3>
        <div v-if="cover(s)" class="inspect"><Thumb :photo="cover(s)" /></div>
        <span v-else>尚未选择封面</span><small>选中照片即可更换封面。访客从第一张可见照片开始浏览。</small
        ><button class="btn" @click="$emit('publish', true)"><Icon name="eye" />访客预览</button>
      </div>
      <div class="stack" v-else-if="first" :key="JSON.stringify(selected)">
        <div class="row">
          <b>{{
            picked.length > 1
              ? '已选 ' + picked.length + ' 张照片'
              : '第 ' + (s.photos.indexOf(first) + 1) + ' 张'
          }}</b>
          <div class="grow" />
          <button class="ghost blue" @click="select([])">取消选择</button>
        </div>
        <template v-if="picked.length === 1"
          ><button class="inspect" @click="view(first)">
            <Thumb :photo="first" /><span
              >{{ first.hasOriginal ? '查看原图' : '查看展示图' }} ↗</span
            ></button
          ><label class="field"
            >作品标题<input placeholder="选填" :value="first.title" @input="field($event, 'title')" /></label
        ></template>
        <div class="row">
          <label class="field"
            >拍摄地点<input
              :value="common('place')"
              :placeholder="picked.length > 1 ? '批量填写' : '地点'"
              @input="field($event, 'place')" /></label
          ><label class="field year"
            >年份<input
              type="number"
              min="1800"
              max="9999"
              :value="common('year')"
              @change="field($event, 'year')"
          /></label>
        </div>
        <label v-if="picked.length === 1" class="field"
          >摄影手记<textarea rows="4" :value="first.note" @input="field($event, 'note')" /></label
        ><small v-else>修改的字段会同步应用到所选照片。</small>
        <hr />
        <button
          class="btn"
          v-if="picked.length === 1"
          :disabled="first.hidden || s.coverId === first.id"
          @click="setCover"
        >
          <Icon name="photo" />{{ s.coverId === first.id ? '已是系列封面' : '设为封面' }}
        </button>
        <div class="row">
          <button v-if="picked.some((p) => !p.hidden)" class="btn" @click="hide(true)">
            <Icon name="hide" />隐藏</button
          ><button v-if="picked.some((p) => p.hidden)" class="btn" @click="hide(false)">恢复显示</button
          ><button class="btn danger" @click="remove"><Icon name="trash" />移至回收站</button>
        </div>
        <small>隐藏和移除将在发布后对访客生效。</small>
      </div>
      <div class="empty" v-else>请选择照片</div>
    </aside>
  </div>
  <div
    v-if="photoMenu && first"
    class="dismiss"
    @click="photoMenu = undefined"
    @keydown.esc="photoMenu = undefined"
  >
    <div class="menu" :style="photoMenu">
      <button @click="view(first)">
        <Icon name="search" />{{ first.hasOriginal ? '查看原图' : '查看展示图' }}</button
      ><button v-if="!first.hidden && first.id !== s.coverId" @click="setCover">
        <Icon name="photo" />设为封面</button
      ><button @click="hide(!first.hidden)">
        <Icon :name="first.hidden ? 'eye' : 'hide'" />{{ first.hidden ? '恢复显示' : '隐藏照片' }}</button
      ><button class="danger" @click="remove"><Icon name="trash" />移至回收站</button>
    </div>
  </div>
  <dialog
    ref="writer"
    class="writer"
    aria-label="系列摄影手记"
    @cancel.prevent="done"
    @keydown.ctrl.enter.prevent="done"
    @keydown.meta.enter.prevent="done"
  >
    <div class="bar">
      <div class="row">
        <Thumb :photo="cover(s)" class="thumb" />
        <div class="clip">
          <b class="clip">{{ s.name }}</b
          ><small>系列摄影手记</small>
        </div>
      </div>
      <div class="seg">
        <button :class="{ active: !reading }" @click="reading = false">写作</button
        ><button :class="{ active: reading }" @click="reading = true">阅读预览</button>
      </div>
      <button class="primary" @click="done">完成</button>
    </div>
    <textarea
      autofocus
      v-model="s.note"
      :hidden="reading"
      aria-label="系列摄影手记正文"
      placeholder="写下这组照片背后的故事…"
      @input="save('note')"
    />
    <article :hidden="!reading">
      <small>系列手记　 /　 FIELD NOTES</small>
      <h2>{{ s.name }}</h2>
      <small>{{ years(s) }}　·　{{ s.photos.filter((p) => !p.hidden).length }} 张作品</small>
      <p>{{ s.note }}</p>
    </article>
    <div class="row writerFoot">
      {{ count }} 字
      <div class="grow" />
      <span role="status">{{ status }}</span
      ><button class="btn" v-if="error && !conflict" @click="retry">重试</button>
    </div>
  </dialog>
  <Upload ref="uploader" :series-id="s.id" @added="select" />
  <dialog class="full" ref="viewer" @close="large = undefined">
    <div class="row bar">
      {{ large?.hasOriginal ? '原图' : '展示图' }}
      <div class="grow" />
      <button class="btn" @click="viewer?.close()">关闭</button>
    </div>
    <div class="viewer" :class="{ zoom }" @click="zoom = !zoom">
      <img
        :src="large?.hasOriginal ? '/api/v1/photos/' + large.id + '/original' : large?.display"
        :alt="large?.title"
      />
    </div>
  </dialog>
</template>
<style scoped>
.dismiss {
  position: fixed;
  inset: 0;
  z-index: 4;
}
.year {
  flex: 0 0 85px;
}
.help {
  display: block;
  padding: 0 var(--pad) 22px;
}
.tools b {
  color: #24272b;
}
</style>
