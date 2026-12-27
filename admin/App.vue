<script setup lang="ts">
import { ask, prompt } from './confirm'
import { computed, ref } from 'vue'
import {
  draft as db,
  busy,
  change,
  edit,
  error,
  conflict,
  flush,
  load,
  retry,
  status,
  type Series,
  type Trash,
} from './draft'
import { cover, years, reorder } from './series'
import Brand from './Brand.vue'
import Icon from './Icon.vue'
import Thumb from './Thumb.vue'
import Zoom from './Zoom.vue'
import Editor from './Editor.vue'
import Publish from './Publish.vue'
import { live, published, refresh, state, unavailable } from './publish'
const publisher = ref<InstanceType<typeof Publish>>()

const page = ref('摄影系列'),
  current = ref(''),
  query = ref(''),
  list = ref(false),
  cols = ref(3),
  order = ref('自定义排序')
const createDialog = ref<HTMLDialogElement>(),
  name = ref(''),
  menu = ref<Series>(),
  sortOpen = ref(false),
  position = ref({ left: '', top: '' })
const group = computed(() => db.value?.series.find((s) => s.id === current.value))
const nav = computed(() => live.value?.series.filter((s) => db.value?.navigation.includes(s.id)) ?? [])
const matching = computed(() => {
  const rows =
    db.value?.series.filter((s) => s.name.toLowerCase().includes(query.value.trim().toLowerCase())) ?? []
  if (page.value === '已发布' || page.value === '系列导航') return rows.filter((s) => published(s.id))
  if (page.value === '待发布') return rows.filter((s) => state(s) !== '已发布')
  if (order.value === '系列名称') rows.sort((a, b) => a.name.localeCompare(b.name, 'zh'))
  if (order.value === '拍摄年份') rows.sort((a, b) => years(b).slice(-4).localeCompare(years(a).slice(-4)))
  return rows
})
const sortable = computed(() => page.value === '摄影系列' && !query.value && order.value === '自定义排序')
const main = ref<HTMLElement>()
function go(to: string, id = '') {
  flush()
  current.value = id
  page.value = to
  query.value = ''
  order.value = '自定义排序'
  main.value?.scrollTo(0, 0)
}
function showMenu(e: MouseEvent, s?: Series) {
  position.value = {
    left: Math.min(e.clientX, innerWidth - 200) + 'px',
    top: Math.min(e.clientY, innerHeight - 170) + 'px',
  }
  menu.value = s
  sortOpen.value = !s
}
function closeMenu() {
  menu.value = undefined
  sortOpen.value = false
}
function create() {
  name.value = ''
  createDialog.value?.showModal()
}
async function add() {
  if (!name.value.trim() || busy.value) return
  const result = await change('POST', 'series', { name: name.value.trim() })
  if (result?.id) {
    createDialog.value?.close()
    go('摄影系列', result.id)
  }
}
async function remove(s: Series) {
  if (
    (await ask('移至回收站', '将「' + s.name + '」移至回收站？30 天内可恢复。')) &&
    (await change('DELETE', 'series/' + s.id))
  )
    go('摄影系列')
}
async function trash(item: Trash, erase: boolean) {
  if (erase && !(await ask('永久删除', '永久删除「' + (item.name || '无标题') + '」？此操作无法撤销。')))
    return
  await change(erase ? 'DELETE' : 'POST', 'trash/' + item.id + (erase ? '' : '/restore'), {
    kind: item.kind,
    confirm: erase,
  })
}
let dragged = ''
function drop(id: string) {
  const rows = db.value!.series
  if (sortable.value && reorder(rows, [dragged], id))
    edit('series/order', { ids: rows.map((s) => s.id) }, 'order', 'PUT')
  dragged = ''
}
function clearNav() {
  db.value!.navigation = []
  saveNav()
}
function saveNav() {
  edit('navigation', { ids: db.value!.navigation }, 'ids', 'PUT')
}
function saveSite() {
  edit('site', db.value!.site, 'site', 'PUT')
}
function gallery() {
  window.open('/', '_blank', 'noopener')
}
function reload() {
  location.reload()
}
load()
function checkLive() {
  refresh().catch(() => { /* unavailable 由公开版本提示栏处理 */ })
}
checkLive()
</script>
<template>
  <template v-if="db">
    <aside class="side" :inert="busy" @click="closeMenu">
      <Brand />
      <div class="group">资料库</div>
      <button
        v-for="(icon, title) in {
          摄影系列: 'grid',
          已发布: 'live',
          待发布: 'draft',
          回收站: 'trash',
          系列导航: 'list',
        }"
        :key="title"
        class="nav"
        :class="{ active: !group && page === title }"
        @click="go(title)"
      >
        <Icon :name="icon" /><span class="grow">{{ title }}</span
        ><small>{{
          title === '回收站'
            ? db.trash.length || ''
            : title === '已发布'
              ? live?.series.length || 0
              : title === '待发布'
                ? db.series.filter((s) => state(s) !== '已发布').length
                : title === '系列导航'
                  ? ''
                  : db.series.length
        }}</small>
      </button>
      <hr />
      <div class="group row">
        我的系列
        <div class="grow" />
        <button class="icon" title="新建系列" @click="create"><Icon name="plus" /></button>
      </div>
      <button
        v-for="s in db.series"
        :key="s.id"
        class="nav album"
        :class="{ active: current === s.id }"
        @click="go('摄影系列', s.id)"
      >
        <Thumb :photo="cover(s)" class="thumb" /><span class="clip grow">{{ s.name }}</span
        ><small>{{ s.photos.length }}</small>
      </button>
      <div class="bottom">
        <button class="nav" @click="gallery"><Icon name="eye" />查看画廊</button
        ><button class="nav" :class="{ active: page === '设置' }" @click="go('设置')">
          <Icon name="settings" />设置
        </button>
        <div class="row local"><Icon name="mac" />本地草稿 · {{ status }}</div>
      </div>
    </aside>
    <main ref="main" :inert="busy" @click="closeMenu" @keydown.esc="closeMenu">
      <Editor
        v-if="group"
        :key="group.id"
        :series="group"
        @back="go('摄影系列')"
        @menu="showMenu($event, group)"
        @publish="publisher?.open('series', group, $event)"
      />
      <template v-else-if="page === '系列导航'">
        <header>
          <div class="row">
            <button class="icon" title="返回摄影系列" @click="go('摄影系列')"><Icon name="back" /></button>
            <h1>系列导航</h1>
            <div class="grow" />
            <button class="btn" @click="publisher?.open('navigation', undefined, true)">
              <Icon name="eye" />预览导航
            </button>
            <button class="primary" @click="publisher?.open('navigation')">
              <Icon name="upload" />发布导航
            </button>
          </div>
          <div class="row tools">
            {{ status }}
            <div class="grow" />
            <small>勾选后显示在首页侧栏和作品页顶栏，按首页顺序排列。</small>
          </div>
        </header>
        <div class="navEditor">
          <section>
            <div class="row">
              <h3>已发布系列 · {{ live?.series.length || 0 }}</h3>
              <div class="grow" />
              <label class="row search"
                ><Icon name="search" /><input type="search" placeholder="查找系列" v-model="query"
              /></label>
            </div>
            <div id="options">
              <label class="row choice" v-for="s in matching" :key="s.id"
                ><input type="checkbox" :value="s.id" v-model="db.navigation" @change="saveNav" /><Thumb
                  :photo="cover(s)"
                  class="thumb"
                /><span class="grow clip">{{ s.name }}</span
                ><small>{{ years(s) }}</small></label
              >
            </div>
            <p v-if="!matching.length">没有匹配的系列</p>
          </section>
          <section class="navSample">
            <div class="row">
              <h3>快捷入口 · {{ nav.length }}</h3>
              <div class="grow" />
              <button class="ghost blue" @click="clearNav">清空</button>
            </div>
            <div class="paper">
              <b>{{ db.site.name }}</b
              >　<small>{{ db.site.latin }}</small>
              <div class="row">
                <span>Works<br />About</span>
                <div id="sampleNav">
                  <div v-for="s in nav" :key="s.id">{{ s.name }}</div>
                  <button @click="go('摄影系列')">全部系列 ↗</button>
                </div>
              </div>
            </div>
            <p>取消勾选仅移除快捷入口，首页封面和「全部系列」仍保留该系列。勾选后需单独发布导航。</p>
          </section>
        </div>
      </template>
      <template v-else-if="page === '设置'">
        <header><h1>设置</h1></header>
        <div class="settings">
          <div class="stack">
            <h3>网站信息</h3>
            <div class="row">
              <label class="field">站名<input v-model="db.site.name" @input="saveSite" /></label
              ><label class="field">英文名<input v-model="db.site.latin" @input="saveSite" /></label>
            </div>
            <label class="field">关于<textarea rows="4" v-model="db.site.about" @input="saveSite" /></label>
            <div class="row">
              <button class="primary" @click="publisher?.open('site')">发布网站信息</button
              ><button class="btn" @click="gallery"><Icon name="eye" />查看画廊</button
              ><small>{{ status }}</small>
            </div>
            <hr />
            <h3>从公开版本恢复</h3>
            <p>仅恢复当前公开清单中的内容，覆盖前将再次确认。</p>
            <button class="btn" :disabled="!live?.revision" @click="publisher?.open('restore')">
              检查公开清单
            </button>
          </div>
        </div>
      </template>
      <template v-else-if="page === '回收站'">
        <header><h1>回收站</h1></header>
        <div class="settings">
          <p>保留 30 天。</p>
          <div v-for="item in db.trash" :key="item.kind + item.id" class="row bin">
            <div class="grow clip">
              {{ item.kind === 'series' ? '系列' : '照片' }} · {{ item.name || '无标题' }}<br /><small
                >剩余 {{ item.daysLeft }} 天</small
              >
            </div>
            <button class="btn" @click="trash(item, false)">恢复</button
            ><button class="ghost danger" @click="trash(item, true)">永久删除</button>
          </div>
          <div v-if="!db.trash.length" class="empty">回收站为空</div>
        </div>
      </template>
      <template v-else>
        <header>
          <div class="row">
            <h1>{{ page }}</h1>
            <div class="grow" />
            <label class="row search"
              ><Icon name="search" /><input type="search" placeholder="搜索系列" v-model="query" /></label
            ><button class="btn" @click="go('系列导航')"><Icon name="list" />系列导航</button
            ><button class="primary" @click="create"><Icon name="plus" />新建系列</button>
          </div>
          <div class="row tools">
            {{ matching.length }} 个系列 · {{ matching.reduce((n, s) => n + s.photos.length, 0) }} 张照片
            <div class="grow" />
            <button
              v-if="page === '摄影系列' && live && live.series.length > 1"
              class="btn"
              @click="publisher?.open('order')"
            >
              发布首页顺序
            </button>
            <button class="ghost" @click.stop="showMenu($event)">
              <Icon name="sort" />{{ order }}<Icon name="down" /></button
            ><Zoom v-if="!list" v-model="cols" />
            <div class="seg">
              <button title="网格视图" :class="{ active: !list }" @click="list = false">
                <Icon name="grid" /></button
              ><button title="列表视图" :class="{ active: list }" @click="list = true">
                <Icon name="list" />
              </button>
            </div>
          </div>
        </header>
        <div id="cards" class="grid" :class="{ list }" :style="{ '--cols': cols }">
          <article
            class="card"
            v-for="s in matching"
            :key="s.id"
            tabindex="0"
            @click="go('摄影系列', s.id)"
            @keydown.enter.self="go('摄影系列', s.id)"
            :draggable="sortable"
            @dragstart="dragged = s.id"
            @dragend="dragged = ''"
            @dragover.prevent
            @drop.prevent="drop(s.id)"
          >
            <div class="photo"><Thumb :photo="cover(s)" /></div>
            <div class="stack desc">
              <div class="row">
                <b class="grow clip">{{ s.name }}</b
                ><button class="icon" title="系列操作" @click.stop="showMenu($event, s)">
                  <Icon name="more" />
                </button>
              </div>
              <div class="row meta">
                <span class="clip grow"
                  >{{ years(s) ? years(s) + ' · ' : '' }}{{ s.photos.length }} 张照片</span
                ><span class="state" :data-state="state(s)">{{ state(s) }}</span>
              </div>
            </div>
          </article>
          <button v-if="page === '摄影系列' && !query && matching.length" class="photo add" @click="create">
            <Icon name="plus" />新建系列
          </button>
          <div v-if="!matching.length" class="stack empty">
            <Icon name="photo" /><b>{{ query ? '没有匹配的系列' : '暂无系列' }}</b>
          </div>
        </div>
      </template>
      <div class="menu" v-if="menu || sortOpen" :style="position">
        <template v-if="menu"
          ><button @click="go('摄影系列', menu.id)"><Icon name="draft" />编辑系列</button
          ><button @click="publisher?.open('series', menu, true)"><Icon name="eye" />预览草稿</button
          ><button v-if="published(menu.id)" class="danger" @click="publisher?.open('withdraw', menu)">
            <Icon name="hide" />下架系列
          </button>
          <button v-else class="danger" @click="remove(menu)">
            <Icon name="trash" />移至回收站
          </button></template
        >
        <template v-else
          ><button v-for="o in ['自定义排序', '拍摄年份', '系列名称']" :key="o" @click="order = o">
            {{ o }}
          </button></template
        >
      </div>
    </main>
    <dialog
      v-if="prompt"
      @vue:mounted="($event.el as HTMLDialogElement).showModal()"
      @cancel.prevent="prompt.finish(false)"
    >
      <div class="stack">
        <h2>{{ prompt.title }}</h2>
        <p>{{ prompt.message }}</p>
        <div class="row foot">
          <button class="btn" autofocus @click="prompt.finish(false)">取消</button
          ><button class="primary danger" @click="prompt.finish(true)">{{ prompt.title }}</button>
        </div>
      </div>
    </dialog>
    <Publish ref="publisher" @restored="go('摄影系列')" />
    <dialog ref="createDialog">
      <form class="stack" @submit.prevent="add">
        <h2>新建系列</h2>
        <label class="field"
          >系列名称<input autofocus v-model="name" placeholder="给这组照片取个名字" /></label
        ><small>创建后可在「系列信息」中撰写长篇手记。</small>
        <div class="danger" v-if="error">{{ error }}</div>
        <div class="row foot">
          <button type="button" class="btn" @click="createDialog?.close()">取消</button
          ><button class="primary" :disabled="busy || !name.trim() || conflict">创建系列</button>
        </div>
      </form>
    </dialog>
  </template>
  <div v-if="unavailable && !error" role="alert" class="row errorBar danger">
    无法核对公开版本，本地草稿仍可编辑。<button class="btn" @click="checkLive">重新检查</button>
  </div>
  <div v-if="error" role="alert" class="row errorBar danger">
    {{ error
    }}<button class="btn" @click="conflict || !db ? reload() : retry()">
      {{ conflict || !db ? '刷新' : '重试' }}
    </button>
  </div>
</template>
