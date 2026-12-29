# 山外个人画廊 · 正式开发交接

P0～P4 和 P5 本地隔离验证已完成。真实云端联调和生产发布需要单独授权。

> 历史快照。下文的接手步骤、状态与下一步仅供追溯。当前规则见 [项目说明](../../AGENTS.md)。

## 接手检查

1. 阅读 AGENTS.md、README.md、产品约定、决策记录和相关契约。运行 `git status -sb` 与 `git log -3 --oneline` 核对工作区。
2. 使用隔离数据运行 `./scripts/check.sh`，涉及交互时运行 `./scripts/check-browser.sh`。禁止在日常库执行测试发布或覆盖恢复。
3. 手记保留手写正文，不自动追加站名。手机灯箱见 public/gallery.js 的 touchViewer、public/style.css、public/index.html 和 admin/browser.mjs。

## 移动灯箱

Chrome 模拟横屏验证双指缩放、拖动、双击和转屏重置。浏览器拒绝全屏时保留视口灯箱。实体手机横屏、手势及系统全屏待验。

## 本地多格式导入

支持 JPG、JPEG、PNG、静态 WebP，原图类型由资产标记恢复。check.sh、go test -race ./...、check-cloud.sh、check-browser.sh 和 check-docker.sh 通过。临时 Chrome 实测混合拖入及重试、原图响应类型，Go 验证透明图片白底 JPEG、原字节和格式不匹配拒绝。未向日常库添加测试图片，未连接真实云端。当前优先本地体验，云端继续暂停。

## P5 本地验收记录

- cloud.go 选择目标，默认 local。cloud 要求 GALLERY_DRAFTS=empty、独立 data/cloud/ 和已存在的可信 V2 清单。internal/media/oss.go 负责原图与衍生图分桶。internal/publish/cloud.go 和 sftp.go 负责增量上传、匿名检查、替换和回读。后台显示目标、进度和可关联原图数量，远端异常不再将本地保存标作冲突。访客代码保持不变。
- ./scripts/check.sh、go test -race ./...、./scripts/check-cloud.sh 通过。测试使用临时 SQLite、内存 OSS SDK 传输、模拟失败和进程内 SFTP。覆盖错误主机身份、部分上传后补传、上传期间另存草稿、文字变更不重复上传、替换前冲突、替换后断联、失效资源、恢复冲突和空库恢复后认证读取、再次发布。静态脚本执行两次，仅覆盖三个访客文件，清单不变。
- ./scripts/check-browser.sh 和 ./scripts/check-docker.sh 已通过本机模式回归。一次 Chrome 复跑完成断言后驱动未退出，终止该测试子进程后完整重跑通过。无真实密钥、OSS、ECS、正式数据或审阅环境写操作。未验证实际桶策略、真实 SFTP、Nginx、跨域图片、真实云端后台进度、Compose 跨容器恢复、实体手机及 Safari。P6 仍待实拍、成本与生产验收。

## P4 验收记录

- internal/publish 负责单范围合并、资源检查、同目录原子替换和读回，publication.go 负责认证接口。草稿模式首次公开为空站。admin/Publish.vue、publish.ts 提供预览对照、检查、发布及恢复。public/gallery.js 双读新旧格式并沿用定稿目录和 C+D 手记。恢复有覆盖风险，参见 README。
- ./scripts/check.sh、go test -race ./...、./scripts/check-browser.sh、./scripts/check-docker.sh 通过。Go 覆盖独立合并、隐藏、下架、无效资源、版本冲突、原图隔离、空库与已有库恢复、公开往返。Chrome 实测 30 个已发布系列选 10 个、目录返回位置、灯箱、环境光、切图、C+D、旧五布局、发布断联核对、站点发布、下架、恢复。Docker 在 192 MiB 内验证预览不公开、发布及应用重启后公开衍生图一致。
- 手机采用 Chrome 390 像素视口模拟，未验证实体手机、Safari、真实云端、多进程同时发布或 Compose 跨容器恢复。

## P3 验收记录

- 本机导入入口在 admin/Upload.vue、media.go、internal/media 和 internal/store/media.go。限制和存储布局见 [架构](../ARCHITECTURE.md) 与 [图片接口](../API.md)。批次逐张保存，成功项自动选中，失败项在当前弹窗内保留。无原图的旧样例仍可查看展示图。
- ./scripts/check.sh、go test -race ./... 通过。测试覆盖原字节、尺寸、八种 EXIF 方向、颜色采样、ICC 段、GPS 标记、非法 JPG、超限、鉴权、失效引用、版本冲突和失败目录清理。
- ./scripts/check-browser.sh 通过。Chrome 实测多选、进度、提交前断网、响应丢失核对、失败重试、拖入、持续离线恢复、原图查看和 P2 回归。
- ./scripts/check-docker.sh 通过。Linux ARM64、192 MiB 容器处理合成 6000×4000 彩色 JPG，重启应用进程后原图 27363476 字节逐字节一致，展示图 8516427 字节、缩略图 531177 字节。未使用真实成片、已有卷或云资源。未验证实拍色彩、所有边界尺寸、Compose 跨容器恢复、其他浏览器或真实云端。

## P2 验收记录

- [README](../../README.md) 记录构建、启用和测试命令。admin/App.vue 管理系列、站点、导航、回收站，Editor.vue 管理三栏编辑、选择、拖动和手记，draft.ts 管理保存。新增 GET /api/v1/draft。没有使用原型的模拟发布或浏览器存储。
- ./scripts/check.sh、./scripts/check-browser.sh、./scripts/check-docker.sh 通过。Chrome 1440×900 隔离库验证列表搜索、新建、系列和照片拖动、Shift 多选、地点批改、第三张封面、隐藏确认、手记阅读与快捷键、刷新、网络失败重试、冲突保留、回收站恢复、站点和导航 30 选 10。
- Docker 验证构建、认证资源与临时库进程重启。未验证 Compose 跨容器恢复、其他浏览器、真实图片与云端。当前系列都是本地草稿，快捷入口按本地系列编排。P3 开放上传与原图，P4 开放访客预览和发布并限制公开导航。

## P1 验收记录

- 见 [API](../API.md) 和 [数据库](../DATABASE.md)。GALLERY_DRAFTS=sample 或 empty 显式启用 /api/v1，数据库 data/drafts.sqlite，旧写入口关闭。未设置时旧服务不变。P1 只提供自动保存所需的持久化接口，界面触发和保存反馈在 P2。
- ./scripts/check.sh、go test -race ./... 和 Git 差异检查通过。覆盖首次导入、空组、外键、重启、并发冲突、批量回滚、排序、回收站、封面、认证与公开清单隔离。
- ./scripts/check-docker.sh 通过。Linux ARM64 镜像、无网络容器、临时 SQLite 文件，HTTP 写入后重启应用进程，读回新系列与版本 2。未挂载现有卷，未验证 Compose 重建、真实图片、浏览器或云端。未执行 Git 写操作。

## 现在有什么

- 可运行旧版为 main.go、storage.go、main_test.go 和 public/。Go 1.25、ServeMux、Basic、整份 JSON 乐观版本更新、本地或 OSS 上传。库中仅 public/gallery.json 和 public/images/ 是种子样例，5 个系列、11 张 AI 示例图。data/ 和 Docker 卷不属于 Git，不能假定为空。
- [后台原型](../../admin-prototype.html) 和 [手记对比](../../series-notes.html) 已入库。可直接打开，勿沿用原型中浏览器存储替代正式数据库。preview.html 由脚本生成，不入库。旧版功能和目标架构差异见 [架构](../ARCHITECTURE.md)。
- internal/catalog 已实现离线双读。internal/store 已实现 SQLite 草稿。admin/ 已接入草稿 API。internal/media 已实现本机原图和衍生图，分范围发布和恢复支持本机与云端目标，真实环境尚未联调。仓库没有真实线上配置。本轮未运行生产服务、未上传作品、未改变前台布局。
- 已做旧版 Go 测试和 vet、脚本语法与示例资源检查。此前对原型做过 DOM 模拟，包括上传与发布失败重试、30 选 10、长手记保存、C+D 预览和恢复。真实桌面浏览器、手机、真实 JPG 色彩及大文件、正式 Compose 持久化和云端链路仍需验收。

## 原型后新增的决定

- 两处访客快捷导航共享手选名单，列表过长时保留「全部系列」。目录左选名称、右看封面、点击进入第一张可见作品，返回保留位置。首页长卷不被快捷名单筛掉。
- 长手记在独立写作窗口自动保存。保留 C、D 和 C+D，后台预览暂用 C+D。首页不加系列手记。隐藏在重新发布后生效，导航、排序、站点信息单独发布。
- 本地 SQLite 管理草稿，线上 gallery.json 只代表最新公开内容。恢复无法找回未发布或隐藏内容，不自动删除未引用原图。原图私有，衍生图公开。Git 管代码及设计基线。
- [最初后台交接](ADMIN_HANDOFF.md) 与 [最初前台交接](HANDOFF.md) 仅供追溯，旧文档里「下一步做原型」「进入系列先看封面」「标题必填」不再是开发目标。

## P0 验收记录

- [清单](../GALLERY_JSON.md) 已实现离线转换、公开校验和往返。未改变 main.go、访客页、原型或种子数据。目录、路由和驱动见 [决策](../DECISIONS.md)。
- ./scripts/check.sh 通过，含 TestWorkflow、5 组 11 张、旧布局和名称、第三张封面、空标题、多段手记、导航去重、空站、错误版本与非法引用、vet、脚本语法和样例资源。Linux ARM64 交叉编译通过。
- 本机 Docker Desktop 服务端 20.10.22，Compose v2.15.1。首次构建获取镜像元数据返回 403，分别执行 docker pull golang:1.25-alpine 和 docker pull alpine:3.23 后 docker build -q . 通过。临时只读无网络容器内 TestWorkflow 通过。未更改 Docker 设置或启动 Compose 服务。
- ./scripts/check-sqlite.sh --docker 通过，Mac ARM64 和 Alpine 3.23 ARM64 均完成内存查询。默认 Go 代理超时后使用 GOPROXY=https://goproxy.cn 下载公开依赖，缓存后离线复验通过。未验证其他架构、文件库迁移、真实浏览器或云端。

## 访客预发布准备

首次手动预发布和四附件已验收。安装预检与部署共用 GitHub Contents API 指定提交校验，支持有限重试和脱敏诊断，见 DEPLOYMENT。Mac 真实首发校验、Linux 断网容器、重试和静态路由测试通过。目标主机的新版预检、受限 SSH 通知和 Nginx 入口切换尚未验收。首发期间保留已核实的远端 main，待管理员联调完成再由用户自行推送后续修改。
