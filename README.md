# 山外 · 个人摄影画廊

原生 HTML/CSS/JS + Go 1.25，单管理员，默认沿用文件存储，可选 SQLite 草稿模式。示例照片为 AI 生成，地点与年份为演示信息。

## 从这里开始

**当前阶段：P5 云端接入已完成本地隔离验证，真实隔离联调待单独授权。** 新会话先读 [实现交接](docs/IMPLEMENTATION_HANDOFF.md) 和 [协作说明](AGENTS.md)。以下「运行完整应用」等章节描述已有 Go 版本。生产目标为本机管理、静态站公开浏览，勿把旧版管理服务部署到公网。

| 需要了解 | 入口 |
|---|---|
| 产品与交互 | [产品约定](docs/PRODUCT.md) · [决策记录](docs/DECISIONS.md) |
| 实现计划 | [架构](docs/ARCHITECTURE.md) · [开发与验收](docs/ROADMAP.md) |
| 数据边界 | [SQLite 数据库](docs/DATABASE.md) · [管理 API](docs/API.md) · [公开清单](docs/GALLERY_JSON.md) |
| 运维 | [部署与恢复](docs/DEPLOYMENT.md) |
| 原型 | [管理后台](admin-prototype.html) · [系列手记 C、D、C+D](series-notes.html) |
| 历史记录 | [前台基线](docs/HANDOFF.md) · [后台规划](docs/ADMIN_HANDOFF.md) |

两个独立 HTML 直接用桌面浏览器打开。模拟数据保存在浏览器，不接入正式服务。正式实现和原型分开维护。

## 本地 Git

默认分支为 main。使用 `git status -sb` 检查工作区。不要提交凭证、运行数据、个人交接记录或原始作品。

## 项目脚本

本机需要 Go 1.25、Node.js 20.10 或 22 和 pnpm 10.7。首次运行或依赖变化后执行 `pnpm --dir admin install --frozen-lockfile`。Docker 构建会自行安装锁定依赖。

| 命令 | 用途 |
|---|---|
| `python3 scripts/check-visitor.py` | 离线验证访客包和模拟触发，使用临时目录 |
| `./scripts/package-visitor.sh /全新绝对路径` | 生成三个访客文件及 SHA256SUMS |
| `./scripts/publish-visitor.sh` | 主分支访客页面变更推送后自动预发布。此脚本仅供手动补发，默认预演。见[前端预发布](docs/DEPLOYMENT.md#访客前端预发布) |
| `./scripts/check-deploy.sh` | 本机 Docker Desktop 缓存 nginx:1.25.3-alpine，断网测试 Linux 版本交换、来源校验及静态路由。无需服务器或密钥。 |
| `./scripts/check.sh` | Vue 类型检查、生产构建、Go 测试（含旧服务及 internal/catalog 双版本校验）、vet、前端及原型脚本语法检查和样例资源检查，不启动服务。需要 Go 1.25 和 Node.js，Go 依赖应已缓存或能下载 |
| `./scripts/check-cloud.sh` | 临时库、模拟 OSS、内存 SFTP、断联及恢复和静态部署白名单检查，不读取 .env |
| `./scripts/deploy-static.sh "$STAGING_DIR"` | 仅向指定的已有独立暂存目录写入三个访客文件，会替换同名文件，保留 gallery.json |
| `./scripts/check-browser.sh` | 构建后台并用本机 Google Chrome 无头模式验证管理交互、导入重试、预览和发布、恢复、桌面与手机视口及旧布局。临时库与随机回环端口，可设 GALLERY_SCREENSHOT=1 保存样例截图到 output/playwright/ |
| `./scripts/check-sqlite.sh --docker` | 临时 Go 模块验证 SQLite 本机查询、Linux 同架构编译及 Alpine 容器查询。省略 --docker 可跳过容器，首次需下载依赖 |
| `./scripts/check-docker.sh` | 构建应用，使用 scripts/large-jpeg.go 生成 6000×4000 测试 JPG，在 192 MiB 无网络只读容器中导入并重启进程，核对原图字节、衍生图、预览隔离与发布结果，退出后丢弃测试库 |
| `go test -race ./...` | 本机运行 Go 竞态检查，需要支持 CGO 的工具链 |
| `docker build -q .` | 仅构建本地应用镜像，不启动服务或挂载数据卷 |
| `node scripts/preview.mjs` | 重新生成未跟踪的 preview.html，会覆盖旧预览 |
| `node scripts/mobile.mjs` | 使用已生成的静态预览文件，启动局域网预览 |

若 Go 默认缓存不可写，可使用 `GOCACHE=/tmp/gallery-gocache ./scripts/check.sh`。语法检查不能代替真实浏览器验收。

## P4 正式后台与本地发布

先执行 `pnpm --dir admin build` 或项目检查。服务启动后访问 [管理后台](http://127.0.0.1:8090/admin)，以 admin 登录。Compose 通过本地 .env 的 GALLERY_DRAFTS 选择模式。

默认启动方式保持旧版行为。仅在独立开发目录中使用已配置的 ADMIN_PASSWORD，执行 `GALLERY_DRAFTS=sample go run .` 从 public/gallery.json 初始化样例，或 `GALLERY_DRAFTS=empty go run .` 创建空库。首次写入 data/drafts.sqlite，已有库不会因切换模式重新初始化。只想验证时运行上面的隔离脚本即可。

启用后可用 [管理 API](docs/API.md)，旧版上传、整单保存和 OSS 初始化关闭。正式后台支持系列管理、照片编排、手记写作、快捷导航、站点信息和回收站。编辑后请等待「已自动保存」再刷新。遇到冲突先复制未保存内容，再刷新核对。草稿模式下访客读取 data/published/gallery.json。首次为空站，样例只初始化草稿，不会自动公开。Compose 默认未启用草稿模式。勿将测试服务暴露到公网。

### 预览和发布

1. 打开系列，设置可见封面。点「预览」检查本地草稿，已发布系列可切换「公开版本」。点击「返回发布检查」核对变更、可见照片顺序、资源与版本，再确认发布。只有当前系列会更新。
2. 首页顺序、系列导航和网站信息分别发布。新系列首次发布追加到末尾。快捷入口仅列出已发布系列，不影响首页长卷或全部系列目录。隐藏照片或移至回收站后，要重新发布该系列才会改变访客页。
3. 通过系列操作菜单下架，公开清单和快捷入口同时移除该系列，草稿保留。重新打开访客页确认结果。若发布响应中断，先核对公开版本，避免重复操作。
4. **覆盖风险**：设置中的「检查公开清单」只预检。确认恢复会覆盖本机站点、导航、系列和照片编辑记录，丢弃未公开内容与回收站记录。仅在确实需要重建时使用。资产文件不会因此删除。

默认发布目标是本机独立目录。旧模式仍使用原来的 public/gallery.json 或 data/gallery.json。请勿把整个 data/、published/ 或项目目录作为网站根目录。

### 已有本地实例

使用 `docker start <容器名>` 和 `docker stop <容器名>` 启停已有实例。通过环境文件创建的容器不会在重启时重新加载文件。变更配置前先备份数据并核对卷映射，勿用默认 Compose 重建独立实例或让多个服务同时打开同一数据卷。

### 导入 JPG、PNG 和 WebP

进入系列，点「添加照片」多选 JPG、JPEG、PNG 或静态 WebP，或将文件拖入照片网格，确认「添加到系列」。文件逐张处理，进度区显示当前文件、上传百分比与衍生图处理状态。成功项立即落库；失败后保持弹窗打开，恢复网络再点「重试上传」。关闭弹窗或刷新会丢弃尚未完成的文件队列。重试成功项追加到末尾，可拖动重排。

- 每张最多 48 MiB，最长边最多 16000 像素，还需通过解码内存预算。PNG 和 WebP 按每像素 8 字节预算，最多 12,582,912 像素。透明区域在 JPEG 展示图和缩略图中铺白，原图透明度不变。建议使用标准 RGB JPG，超大或渐进式图片可能需要减小尺寸后再导入。
- 原始字节、展示图和缩略图保存在私有 data/media/ 下，双击已导入照片可查看原图。旧样例无原图时显示展示图。SQLite 和 media 目录需要一起保留，回收站永久删除不会物理清除文件。
- 当前导入只改变本地草稿。确认发布前不会上传 OSS 或改变公开清单。下方旧版管理流程和 12 MiB 限制仅适用于未启用 GALLERY_DRAFTS 的服务。

## P5 云端接入

现有审阅环境保持本地模式。默认 `GALLERY_PUBLISH_TARGET=local`。本地验证只需运行 `./scripts/check-cloud.sh`。云端启用条件、只读密钥挂载、独立测试卷、初始化和故障检查见 [部署与恢复](docs/DEPLOYMENT.md)。不要把已有测试库或审阅容器直接切换到云端。

云端以 SFTP 读取的 V2 清单为准。确认系列发布后才上传可见照片的私有原图及公开衍生图。断联先核对结果，隐藏和下架不会删除历史对象，知道旧地址的人可能仍能访问图片。设置中恢复只重建最新公开内容，覆盖未发布记录。生产发布仍待单独确认。

## 看示例

双击 preview.html 打开系列首页，点击封面进入单幅浏览。可通过缩略图、左右方向键或滑动切换照片，点击主图放大。修改 public 下的示例后运行以下命令重新生成并在可信 Wi-Fi 内临时预览。

```sh
node scripts/preview.mjs
node scripts/mobile.mjs
```

手机与电脑连接同一 Wi-Fi，用浏览器打开终端打印的地址。按 Ctrl+C 停止。脚本只提供单页静态示例，任何同网设备均可访问，未开放管理功能。单幅模式和灯箱支持左右滑动。静态预览与后台数据独立。

## 运行完整应用

在项目根目录复制 .env.example 为 .env，设置 ADMIN_PASSWORD（至少 12 位，推荐随机长密码），不要提交 .env。

```sh
docker compose up -d --build
```

打开 http://127.0.0.1:8090/ ，后台为 http://127.0.0.1:8090/admin ，用户名 admin，密码为上述配置。采用 HTTP Basic，公网只通过 HTTPS 访问。关闭浏览器私密窗口可结束该窗口的登录。若不使用 Docker，可在当前 shell 设置 ADMIN_PASSWORD 环境变量后 go run . ，Go 本地运行不会自动读取 .env。运行 go test ./... 和 go vet ./... 检查。

## 日常管理

- 后台添加系列，然后选择系列，上传 JPEG、PNG 或 WebP。浏览器逐张转成最长边 2800px 的展示 JPEG、1100px 缩略图，透明背景转白。原片请另行保存。每对图片合计不超过 12 MiB。
- 修改作品名、摄影手记（可选，保留换行）、年份、地点和系列。默认以系列首张为封面，可用「设为封面」固定主图，用上下箭头调整顺序。系列改名自动同步作品。删除系列前先移走其中的作品。首页默认采用摄影目录，左侧为固定导航，右侧按系列顺序排列封面，图下注明系列名称和拍摄年份范围。其他展示布局可选择错落双栏、封面翻页、整齐网格、单列长卷。网格会裁切缩略图，其他布局保留比例。
- 在站名与个人介绍中替换示例信息。点击「保存并发布」后刷新网站。图片上传会立即写入存储，未发布的编辑只在页面中保留。移除作品不会删除图片，放弃修改或上传失败可能留下未引用的文件。若需彻底撤下图片请同时清理存储及 CDN。
- 初始读取 public/gallery.json，首次发布后以 data/gallery.json 为准。清单上限 2 MiB。Docker 使用命名卷 gallery-data 挂载 /app/data，本地模式图片在 data/images。可用 docker compose cp gallery:/app/data ./backup 备份到新目录。不要执行 docker compose down -v。OSS 对象须另行备份。

## 旧版 OSS（仅未开启草稿模式）

OSS 配置全部留空时上传到本地。切换到 OSS 时设置 OSS_REGION（如 cn-hangzhou）、OSS_BUCKET、OSS_ACCESS_KEY_ID 和 OSS_ACCESS_KEY_SECRET。可选 OSS_PUBLIC_URL 为绑定在该桶上的 HTTPS 域名根地址，不带 gallery 路径。重建容器应用变更。使用仅可写目标桶 gallery/* 的 RAM 凭证；只让展示图可公开读取。禁止在前端写入凭证。

浏览器将两张 JPEG 上传到 Go，Go 用 OSS SDK V4 写入 gallery/，清单记录完整 HTTPS URL。访客浏览直接读取 OSS。切换存储只影响新上传，旧文件不会迁移。正式发布前检查图片能否匿名读取、域名防盗链与流量预算。后台发布不会自动清理示例，请先移除示例作品。

## 旧版 Nginx 反代参考（不用于目标生产架构）

若外层 Nginx 已连接 tech-net，在项目根目录添加 compose.override.yaml

```yaml
services:
  gallery:
    networks:
      tech-net:
        aliases: [my-gallery-web]
networks:
  tech-net:
    external: true
```

运行 docker compose up -d --build，在现有 HTTPS server 块中加入

```nginx
location = /gallery { return 301 /gallery/; }
location ^~ /gallery/ {
    client_max_body_size 12m;
    proxy_read_timeout 180s;
    proxy_pass http://my-gallery-web:8090/;
}
```

在外层容器执行 nginx -t 通过后 nginx -s reload。访问 /gallery/ 和 /gallery/admin 。若反向代理直接运行在宿主机，省略额外网络配置并改为 http://127.0.0.1:8090/ 。请在外层限制后台登录尝试频率。
