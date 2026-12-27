import { chromium } from 'playwright-core'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
const { TEST_URL, TEST_AUTH } = process.env
assert.match(TEST_URL, /^http:\/\/127\.0\.0\.1:\d+$/)
const browser = await chromium.launch({ channel: 'chrome' })
try {
  const ctx = await browser.newContext({
    baseURL: TEST_URL,
    httpCredentials: { username: 'admin', password: TEST_AUTH },
    viewport: { width: 1440, height: 900 },
  })
  const p = await ctx.newPage()
  p.setDefaultTimeout(5000)
  const errors = []
  p.on('pageerror', (e) => errors.push(e.message))
  p.on('response', (res) => {
    if (res.status() >= 400 && res.status() !== 409 && !res.url().endsWith('/favicon.ico'))
      errors.push(res.status() + ' ' + res.url())
  })
  const click = (name) => p.getByRole('button', { name, exact: true }).first().click()
  const saved = () => p.locator('.local').filter({ hasText: '已自动保存' }).waitFor()
  const snapshot = async () => (await ctx.request.get('/api/v1/draft')).json()
  const cards = p.locator('#cards article')
  const photos = p.locator('.board article')
  await p.goto('/admin')
  await cards.first().waitFor()
  assert.equal(await cards.count(), 5)
  await click('列表视图')
  await p.getByPlaceholder('搜索系列').fill('街头')
  assert.equal(await cards.count(), 1)
  await cards.first().click()
  if (process.env.GALLERY_SCREENSHOT) await p.screenshot({ path: 'output/playwright/editor.png' })
  await click('撰写手记')
  const note = '山外。\n\n在路上。\n'.repeat(200)
  await p.locator('.writer textarea').fill(note)
  await click('阅读预览')
  assert.equal(await p.locator('.writer article p').textContent(), note)
  assert.equal(await p.locator(".writer article .by").count(), 0)
  await p.keyboard.press('Escape')
  await saved()
  assert.equal((await snapshot()).series[0].note, note)
  await photos.nth(2).click()
  await click('设为封面')
  await saved()
  let s = (await snapshot()).series[0]
  assert.equal(s.coverId, 'rain')
  assert.equal(s.photos[0].id, 'coast')
  await photos.first().click()
  await photos.nth(1).click({ modifiers: ['Shift'] })
  await p.getByPlaceholder('批量填写').fill('西湖')
  await saved()
  assert.deepEqual(
    (await snapshot()).series[0].photos.slice(0, 2).map((x) => x.place),
    ['西湖', '西湖'],
  )
  await photos.first().dragTo(photos.nth(2))
  await saved()
  assert.deepEqual(
    (await snapshot()).series[0].photos.map((x) => x.id),
    ['rain', 'coast', 'train'],
  )
  await photos.first().click()
  await click('隐藏')
  await p.locator('dialog[open] .primary').click()
  await saved()
  assert.equal((await snapshot()).series[0].coverId, '')
  await click('恢复显示')
  await saved()
  await p.reload()
  await cards.first().click()
  await click('编辑手记')
  assert.equal(await p.locator('.writer textarea').inputValue(), note)
  await p.route('**/api/v1/series/*', (route) => route.abort(), { times: 1 })
  await p.locator('.writer textarea').fill('临时网络故障')
  await p.locator('.writerFoot button').click()
  await saved()
  assert.equal((await snapshot()).series[0].note, '临时网络故障')
  await p.locator('.writer textarea').fill(note)
  await p.keyboard.press('Control+Enter')
  await saved()
  await click('返回摄影系列')
  await p.locator('header .primary').click()
  await p.getByPlaceholder('给这组照片取个名字').fill('湖边')
  await click('创建系列')
  await p.getByRole('heading', { name: '湖边' }).waitFor()
  console.log('列表、长手记、封面、多选、批改、拖动、刷新、新建通过')
  // 一张上传前断网，一张等待提交后丢弃响应。仅重试未提交项。
  let attempts = 0
  await p.route('**/api/v1/series/*/photos?*', async (route) => {
    attempts++
    if (attempts === 1) await new Promise((resolve) => setTimeout(resolve, 400))
    if (attempts === 2) return route.abort()
    if (attempts === 3) {
      const res = await route.fetch({ postData: await readFile('public/images/train.jpg') })
      assert.equal(res.status(), 201)
      return route.abort()
    }
    return route.continue()
  })
  await click('添加照片')
  await p
    .locator('input[type=file]')
    .setInputFiles(['public/images/coast.jpg', 'public/images/rain.jpg', 'public/images/train.jpg'])
  await click('添加到系列')
  await p.locator('progress').waitFor()
  await p
    .getByText('有 1 张上传失败')
    .waitFor()
    .catch(async (e) => {
      console.log(attempts, errors, await p.locator('dialog[open]').allTextContents())
      throw e
    })
  assert.equal((await snapshot()).series.at(-1).photos.length, 2)
  await click('重试上传')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  assert.equal(attempts, 4)
  const imported = (await snapshot()).series.at(-1)
  assert.equal(imported.photos.length, 3)
  assert.equal(imported.coverId, imported.photos[0].id)
  assert.equal(await p.locator('.board .selected').count(), 3)
  await photos.first().dblclick()
  await p.waitForFunction(() => document.querySelector('.viewer img')?.naturalWidth > 0)
  assert.match(await p.locator('.viewer img').getAttribute('src'), /original$/)
  await click('关闭')
  // 模拟从桌面混合拖入 JPG、透明 PNG 和静态 WebP。
  const transfer = await p.evaluateHandle(async () => {
    const blob = await (await fetch('/images/sail.jpg')).blob()
    const dt = new DataTransfer()
    dt.items.add(new File([blob], 'sail.jpg', { type: 'image/jpeg' }))
    const canvas = document.createElement('canvas')
    for (const type of ['image/png', 'image/webp']) {
      const image = await new Promise((resolve) => canvas.toBlob(resolve, type))
      dt.items.add(new File([image], 'test.' + type.slice(6).toUpperCase(), { type }))
    }
    return dt
  })
  await p.locator('.board').dispatchEvent('drop', { dataTransfer: transfer })
  await ctx.setOffline(true)
  await click('添加到系列')
  await p.getByText(/暂时无法核对结果/).waitFor()
  await ctx.setOffline(false)
  await click('重试上传')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  const mixed = (await snapshot()).series.at(-1).photos
  assert.equal(mixed.length, 6)
  for (const [i, type] of ['image/jpeg', 'image/png', 'image/webp'].entries()) {
    const res = await ctx.request.get('/api/v1/photos/' + mixed[i + 3].id + '/original')
    assert.equal(res.headers()['content-type'], type)
  }
  await transfer.dispose()
  console.log('JPG、PNG、WebP 混合导入、上传进度、断联核对、仅失败项重试与原图查看通过')
  await p.getByTitle('系列操作').click()
  await p.locator('.menu').getByText('移至回收站').click()
  await p.locator('dialog[open] .primary').click()
  await cards.first().waitFor()
  await p.locator('.nav').filter({ hasText: '回收站' }).click()
  await click('恢复')
  await p.locator('.album').filter({ hasText: '湖边' }).waitFor()
  await p.locator('.nav').filter({ hasText: '摄影系列' }).click()
  await cards.last().dragTo(cards.first())
  await saved()
  assert.equal((await snapshot()).series[0].name, '湖边')
  await cards.first().dragTo(cards.last())
  await saved()
  let v = (await snapshot()).draftVersion
  async function create(name) {
    const r = await ctx.request.post('/api/v1/series', {
      headers: { 'X-Gallery': 'admin' },
      data: { draftVersion: v, data: { name } },
    })
    assert.equal(r.status(), 201)
    v = (await r.json()).draftVersion
  }
  for (let i = 6; i < 30; i++) await create('样例' + i)
  await p.reload()
  // 通过正式界面预览并发布，验证 iframe 与访客读取的是不同清单。
  await cards.first().click()
  await photos.nth(2).click()
  await click('设为封面')
  await saved()
  await click('预览')
  const frame = p.frameLocator('iframe[title="访客预览"]')
  await frame.locator('.stage img').waitFor()
  const live = async () => (await ctx.request.get('/gallery.json')).json()
  assert.equal((await live()).series.length, 0)
  await click('返回发布检查')
  await click('确认发布')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  assert.equal((await live()).series.length, 1)
  await click('返回摄影系列')
  v = (await snapshot()).draftVersion
  // 补齐到 30 个实际已发布系列，而非模拟前端数据。
  const { randomUUID } = await import('node:crypto')
  const jpg = await readFile('public/images/sail.jpg')
  let revision = 1
  for (const group of (await snapshot()).series.slice(1)) {
    const headers = { 'X-Gallery': 'admin' }
    if (!group.photos.length) {
      const key = randomUUID().replaceAll('-', '')
      const upload = await ctx.request.post(
        '/api/v1/series/' + group.id + '/photos?year=2025&draftVersion=' + v + '&uploadId=' + key,
        { headers: { ...headers, 'Content-Type': 'image/jpeg' }, data: jpg },
      )
      assert.equal(upload.status(), 201)
      v++
    }
    const res = await ctx.request.post('/api/v1/publish', {
      headers,
      data: { scope: 'series', seriesId: group.id, draftVersion: v, expectedRevision: revision },
    })
    assert.equal(res.status(), 200)
    revision++
  }

  await p.reload()
  await p.locator('header .btn').filter({ hasText: '系列导航' }).click()
  await click('清空')
  const boxes = p.locator('#options input')
  assert.equal(await boxes.count(), 30)
  for (let i = 29; i >= 20; i--) await boxes.nth(i).check()
  await saved()
  await p.reload()
  await p.locator('header .btn').filter({ hasText: '系列导航' }).click()
  await boxes.first().waitFor()
  assert.equal(await p.locator('#options input:checked').count(), 10)
  const d = await snapshot()
  assert.deepEqual(
    d.navigation,
    d.series.slice(20).map((s) => s.id),
  )
  await click('发布导航')
  await click('确认发布')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  assert.equal((await live()).featuredSeriesIds.length, 10)
  for (const width of [1440, 390]) {
    const visitor = await browser.newPage({
      baseURL: TEST_URL,
      viewport: { width, height: 850 },
      isMobile: width === 390,
      hasTouch: width === 390,
    })
    visitor.setDefaultTimeout(5000)
    visitor.on('pageerror', (e) => errors.push(e.message))
    await visitor.goto('/')
    await visitor.locator('.archive .card').first().waitFor()
    assert.equal(await visitor.locator('.archive .card').count(), 30)
    assert.equal(await visitor.locator('.shortcuts a').count(), 10)
    await visitor.locator('.allLink').click()
    await visitor.locator('.dirNames button').last().click()
    await visitor.locator('.dirCover').click()
    await visitor.locator('.stage').waitFor()
    await visitor.goBack()
    await visitor.locator('.dirNames button').last().waitFor()
    assert.equal(await visitor.locator('.dirNames button').last().getAttribute('aria-pressed'), 'true')
    assert.ok(await visitor.locator('.dirNames').evaluate((el) => el.scrollTop > 0))
    await visitor.locator('.dirNames button').first().click()
    await visitor.locator('.dirNote .readLink').click()
    assert.equal(await visitor.locator(".reader .sign").count(), 0)
    await visitor.locator('.reader .dismiss').click()
    await visitor.locator('.dirCover').click()
    await visitor.locator('.stage img').waitFor()
    assert.equal(await visitor.locator('.strip button').first().getAttribute('aria-current'), 'true')
    assert.equal(await visitor.locator('.ambient').count(), 1)
    assert.equal(await visitor.locator('.shortcuts a').count(), 10)
    await visitor.locator('.stage').click()
    if (width === 390) {
      await visitor.setViewportSize({ width: 844, height: 330 })
      const photo = visitor.locator('.viewer img')
      await visitor.waitForFunction(() => document.querySelector('.viewer img').naturalWidth > 0)
      const box = await photo.boundingBox()
      assert.equal(box.height, await visitor.evaluate(() => innerHeight))
      const original = await photo.getAttribute('src')
      const cdp = await visitor.context().newCDPSession(visitor)
      const touch = (type, xs) => cdp.send('Input.dispatchTouchEvent', {
        type, touchPoints: xs.map((x, id) => ({ x, y: 165, id })),
      })
      await touch('touchStart', [370, 470])
      await touch('touchMove', [270, 570])
      await touch('touchEnd', [])
      assert.ok((await photo.boundingBox()).width > box.width * 2)
      await touch('touchStart', [450])
      await touch('touchMove', [320])
      await touch('touchEnd', [])
      assert.equal(await photo.getAttribute('src'), original)
      assert.ok((await photo.boundingBox()).x < -box.width)
      const twice = async () => {
        await visitor.touchscreen.tap(422, 165)
        await visitor.touchscreen.tap(422, 165)
      }
      await twice()
      await visitor.waitForFunction(() => document.querySelector('.viewer img').getBoundingClientRect().width === innerWidth)
      await twice()
      await visitor.waitForFunction(() => document.querySelector('.viewer img').getBoundingClientRect().width > innerWidth * 2)
      await visitor.setViewportSize({ width: 390, height: 850 })
      await visitor.waitForFunction(() => document.querySelector('.viewer img').getBoundingClientRect().width === innerWidth)
      await cdp.detach()
      console.log('手机横屏灯箱、双指缩放、平移、双击和转屏重置通过')
    }
    await visitor.locator('#next').click()
    await visitor.locator('#close').click()
    await visitor.locator('.pager .readLink').click()
    await visitor.keyboard.press('Escape')
    assert.equal(await visitor.locator('.strip button').nth(1).getAttribute('aria-current'), 'true')
    assert.ok(await visitor.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    if (process.env.GALLERY_SCREENSHOT)
      await visitor.screenshot({ path: 'output/playwright/visitor-' + width + '.png' })
    if (width === 390) {
      await visitor.locator('.stage').evaluate((el) => {
        const start = new Touch({ identifier: 1, target: el, clientX: 310, clientY: 130 })
        const end = new Touch({ identifier: 1, target: el, clientX: 70, clientY: 135 })
        el.dispatchEvent(new TouchEvent('touchstart', { touches: [start] }))
        el.dispatchEvent(new TouchEvent('touchend', { changedTouches: [end] }))
      })
      assert.equal(await visitor.locator('.strip button').nth(2).getAttribute('aria-current'), 'true')
    }
    await visitor.close()
  }
  const legacy = await browser.newPage({ baseURL: TEST_URL })
  const old = JSON.parse(await readFile('public/gallery.json', 'utf8'))
  for (const layout of ['archive', 'grid', 'single', 'book', 'portfolio']) {
    await legacy.route('**/gallery.json', (route) => route.fulfill({ json: { ...old, layout } }), {
      times: 1,
    })
    await legacy.goto('/')
    await legacy
      .locator('main.' + layout + ' img')
      .first()
      .waitFor({ timeout: 5000 })
    if (layout === 'archive') {
      await legacy.locator('.card').nth(2).click()
      await legacy.locator('.stage').waitFor()
      await legacy.goBack()
      await legacy.locator('.archive').waitFor()
      assert.ok(await legacy.evaluate(() => scrollY > 0))
    }
  }
  await legacy.close()
  console.log('独立预览、发布、30 选 10、桌面及手机目录返回、C+D、灯箱与环境光通过')
  await click('设置')
  await p.getByLabel('站名', { exact: true }).fill('测试山外')
  await saved()
  assert.equal((await snapshot()).site.name, '测试山外')
  // 服务端已替换清单但客户端未收到响应。重新读取版本，不自动重复发布。
  await p.route(
    '**/api/v1/publish',
    async (route) => {
      const response = await route.fetch()
      assert.equal(response.status(), 200)
      await route.abort()
    },
    { times: 1 },
  )
  await click('发布网站信息')
  await click('确认发布')
  await p.getByText(/当前公开清单 v/).waitFor()
  await p.locator('dialog[open]').getByText('取消').click()
  assert.equal((await live()).site.name, '测试山外')
  await click('检查公开清单')
  await click('确认覆盖本地草稿')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  assert.equal((await snapshot()).series.length, 30)
  await cards.last().getByTitle('系列操作').click()
  await p.locator('.menu').getByText('下架系列').click()
  await click('确认下架')
  await p.locator('dialog[open]').waitFor({ state: 'hidden' })
  assert.equal((await live()).series.length, 29)
  assert.equal((await live()).featuredSeriesIds.length, 9)
  assert.equal((await snapshot()).series.length, 30)
  await p.locator('.album').first().click()
  await click('编辑手记')
  v = (await snapshot()).draftVersion
  await create('另一个标签页')
  await p.locator('.writer textarea').fill('不能覆盖')
  await p
    .locator('.writerFoot')
    .getByText(/版本冲突/)
    .waitFor()
  assert.equal((await snapshot()).series[0].note, note)
  assert.equal(await p.locator('.writer textarea').inputValue(), '不能覆盖')
  assert.deepEqual(errors, [])
  await ctx.request.dispose()
  await ctx.close()
  console.log('30 选 10、导航顺序、冲突保留输入通过')
} finally {
  await browser.close()
}
// 模拟响应丢失后，驱动偶尔保留网络定时器。仅在全部断言及浏览器关闭成功后退出。
process.exit(0)
