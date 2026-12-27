<script setup lang="ts">
import { ref } from 'vue'
import Icon from './Icon.vue'
import { busy, conflict, draft, error, flush, readDraft } from './draft'

const props = defineProps<{ seriesId: string }>()
const emit = defineEmits<{ added: [ids: string[]] }>()
interface Entry {
  file: File
  key: string
  message: string
}
const dialog = ref<HTMLDialogElement>(),
  picker = ref<HTMLInputElement>()
const files = ref<Entry[]>([]),
  phase = ref<'choose' | 'sending' | 'failed'>('choose')
const index = ref(0),
  percent = ref(0),
  message = ref('')
const added = new Set<string>()
function choose(list: FileList | null) {
  if (!list?.length) return
  files.value = Array.from(list, (file) => ({
    file,
    key: crypto.randomUUID().replaceAll('-', ''),
    message: '',
  }))
}
function open(list?: FileList) {
  if (busy.value || dialog.value?.open) return
  added.clear()
  files.value = []
  message.value = ''
  phase.value = 'choose'
  if (picker.value) picker.value.value = ''
  if (list) choose(list)
  dialog.value?.showModal()
}
defineExpose({ open })

// 上传字节进度与服务端生成衍生图分开，收到提交响应后才算成功。
function photoType(file: File) {
  const ext = file.name.split('.').pop()?.toLowerCase()
  if (ext === 'jpg' || ext === 'jpeg') return 'image/jpeg'
  if (ext === 'png' || ext === 'webp') return 'image/' + ext
  return ['image/jpeg', 'image/png', 'image/webp'].includes(file.type) ? file.type : ''
}

function send(entry: Entry): Promise<number> {
  const { file, key } = entry
  const year = new Date(file.lastModified).getFullYear()
  const params = new URLSearchParams({
    draftVersion: String(draft.value!.draftVersion),
    year: String(year),
    uploadId: key,
  })
  return new Promise((resolve) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/v1/series/' + props.seriesId + '/photos?' + params)
    xhr.setRequestHeader('X-Gallery', 'admin')
    xhr.setRequestHeader('Content-Type', photoType(file))
    xhr.responseType = 'json'
    xhr.timeout = 180000
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) percent.value = Math.floor((e.loaded / e.total) * 100)
    }
    xhr.onloadend = () => {
      if (xhr.status === 201 && xhr.response?.id === 'p-' + key) {
        draft.value!.draftVersion = xhr.response.draftVersion
        resolve(201)
      } else resolve(xhr.status === 201 ? 0 : xhr.status)
    }
    xhr.send(file)
  })
}
// 响应可能在提交后丢失。回读之前保留文件引用，恢复网络后按操作 ID 对账。
async function reconcile() {
  const latest = await readDraft()
  const group = latest.series.find((s) => s.id === props.seriesId)
  if (!group) {
    conflict.value = true
    error.value = '系列已移除，请刷新'
    return
  }
  draft.value = latest
  const existing = new Set(group.photos.map((p) => p.id))
  for (const entry of files.value) {
    const id = 'p-' + entry.key
    if (existing.has(id)) added.add(id)
  }
}
async function upload() {
  if (!files.value.length || busy.value) return
  busy.value = true
  try {
    await flush()
    if (error.value) {
      message.value = error.value
      return
    }
    if (phase.value === 'failed') await reconcile()
    message.value = ''
    phase.value = 'sending'
    for (const [i, entry] of files.value.entries()) {
      if (conflict.value) break
      index.value = i
      percent.value = 0
      const { file, key } = entry
      const id = 'p-' + key
      if (added.has(id)) continue
      if (!photoType(file)) entry.message = '请选择 JPG、PNG 或 WebP 照片'
      else if (file.size > 48 * 1024 * 1024) entry.message = '超过 48 MiB'
      else {
        const code = await send(entry)
        if (code === 201) {
          added.add(id)
          continue
        }
        if (code === 0) await reconcile()
        if (code === 409) {
          conflict.value = true
          error.value = '草稿版本冲突，请刷新后核对已导入照片'
          break
        }
        entry.message =
          code === 422 ? '图片损坏、格式不符或尺寸过大' : code === 413 ? '超过 48 MiB' : '上传未完成，请重试'
      }
    }
    if (!conflict.value) await reconcile()
    files.value = files.value.filter((e) => !added.has('p-' + e.key))
    if (added.size) emit('added', [...added])
    if (files.value.length || error.value) {
      phase.value = 'failed'
      message.value = error.value
    } else dialog.value?.close()
  } catch {
    phase.value = 'failed'
    message.value = '暂时无法核对结果，请恢复网络后重试。已提交的照片不会重复添加。'
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <dialog
    ref="dialog"
    aria-label="添加照片"
    @cancel="phase === 'sending' && $event.preventDefault()"
    @close="files = []"
  >
    <div class="stack" v-if="phase === 'sending'">
      <h2>正在导入照片</h2>
      <progress :value="index + percent / 100" :max="files.length" />
      <p role="status">
        {{ index + 1 }} / {{ files.length }}　{{ percent === 100 ? '正在生成展示图和缩略图' : percent + '%'
        }}<br />{{ files[index]?.file.name }}
      </p>
    </div>
    <div v-else class="stack">
      <div class="row">
        <h2 class="grow">
          {{
            phase === 'choose'
              ? '添加照片'
              : files.length
                ? '有 ' + files.length + ' 张上传失败'
                : '请核对导入结果'
          }}
        </h2>
        <button class="icon" title="关闭" @click="dialog?.close()"><Icon name="x" /></button>
      </div>
      <template v-if="phase === 'choose'">
        <p>支持 JPG、JPEG、PNG 和静态 WebP，可多选并按顺序添加。每张不超过 48 MiB。</p>
        <input
          ref="picker"
          type="file"
          multiple
          hidden
          accept="image/jpeg,image/png,image/webp,.jpg,.jpeg,.png,.webp"
          @change="choose(picker?.files ?? null)"
        />
        <button class="btn" @click="picker?.click()">
          <Icon name="upload" />{{
            files.length ? '已选 ' + files.length + ' 张本机照片 · 重新选择' : '选择本机照片'
          }}
        </button>
      </template>
      <template v-else>
        <p v-for="entry in files" :key="entry.key">
          {{ entry.file.name }} · {{ entry.message || '尚未完成' }}
        </p>
        <small>已成功的照片保留在草稿中。</small>
      </template>
      <div v-if="message" class="danger">{{ message }}</div>
      <div class="row foot">
        <button class="btn" @click="dialog?.close()">取消</button
        ><button class="primary" :disabled="!files.length || busy || conflict" @click="upload">
          {{ phase === 'choose' ? '添加到系列' : '重试上传' }}
        </button>
      </div>
    </div>
  </dialog>
</template>
