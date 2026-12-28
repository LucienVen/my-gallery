# 部署与恢复边界

## 当前可运行版本

根目录 README 的运行命令适用于旧版。Compose 仅映射 127.0.0.1:8090，使用 gallery-data 命名卷。旧版实际保存和上传都会写入存储。验证优先用 scripts/check.sh 和临时目录，不对已有容器执行重建、清卷、导入或发布。根目录 preview.html 用 scripts/preview.mjs 从样例生成。

## P4 本机验证

仅开启 GALLERY_DRAFTS 时使用 data/published/gallery.json 和 data/published/images/。首次切换不会自动把旧版线上内容导入或发布。恢复前展示公开站名、版本、系列和照片数量，资源缺失则停止。恢复不会读取历史版本。仅测试本机单写者；禁止将包含未引用文件的目录整体对外开放。检查脚本会创建隔离容器，既有审阅实例与数据卷无需重建。

## 目标拓扑与发布

本机 Docker Compose 运行管理端、Go 和预览，SQLite 落在挂载目录内。云端 Nginx 仅提供静态访客资源和线上清单。OSS 私有原图与公开衍生图分开授权。当前未配置或验证真实云环境。

1. 应用部署只允许访客 HTML、CSS、JS 等静态资源。不能整目录同步 public/，不能覆盖、清空线上 gallery.json，也不上传 admin.*、原型、示例库或密钥。切换格式时先上线兼容两版的读端。
2. 日常发布读取远端当前清单，核对 revision。预览本次范围，冻结所选草稿版本。只上传新增或替换的资源，核实可用后把变更合入线上快照，保留其他内容。
3. 先在本地临时目录模拟。远端传输候选 SFTP，确认主机身份、最小权限、同目录临时文件和原子替换能力。发布需串行化，检查再重命名单独使用无法消除多写者竞争。无法保证单写者时需互斥或条件写。版本不符立即停止。
4. 替换后回读确认，再更新本地缓存。若连接中断导致结果未知，先回读比对，再决定是否重试，不盲目重复发布。上传失败不切换清单，不删除旧引用。清单需及时重新验证缓存，内容寻址或版本化图片可长期缓存。

## 从线上恢复

设置中读取线上清单，校验格式、版本、唯一性、顺序、封面、导航、公开路径。展示站名、系列和照片数量、版本、缺失资源及本地将被覆盖的范围。用户确认后重新核对版本，单一事务重建本机 SQLite。按资源 ID 关联仍存在的私有原图，无需下载整套照片。失败保留原库。

只恢复最近一次公开状态。未发布草稿、隐藏照片、下架系列、回收站和丢失的文件不在恢复范围。公开清单损坏时不提供历史回滚。未引用或归属不明的 OSS 文件不自动清理。先在隔离环境验证恢复往返和失败回滚，再考虑真实连接。

## P5 已实现的本机配置与隔离验证

默认 `GALLERY_PUBLISH_TARGET=local`。运行 `./scripts/check-cloud.sh` 不需要 .env、SSH 文件、Docker 卷或网络服务。它使用内存 OSS 请求、模拟清单故障、进程内 SFTP 和临时数据库、静态目录。首次安装 Go 依赖需另有模块缓存或下载权限。

### 后续隔离环境准备（须另行授权）

仅在独立测试项目、独立数据卷和空白测试站内操作，不能复用已有环境的容器或卷。不要在现有项目直接执行 Compose 重建。使用 .env.example 的字段，不在仓库保存密钥。

| 配置 | 约定 |
|---|---|
| GALLERY_DRAFTS、GALLERY_PUBLISH_TARGET | 分别为 empty、cloud。SQLite、媒体位于 /app/data/cloud/，每套云配置使用独立卷 |
| OSS_REGION | 两桶共用同一地域，例如 cn-hangzhou |
| OSS_PRIVATE_BUCKET | 仅允许管理凭证读写 originals/（original.jpg、original.png、original.webp），禁止匿名访问和列举 |
| OSS_PUBLIC_BUCKET | 与私有桶分开，允许匿名 GET、HEAD 读取 gallery/ 下的衍生图 |
| OSS_PUBLIC_URL | 公开桶 HTTPS 根地址，不带路径、查询参数或签名。应支持匿名 HEAD 返回 JPEG 类型及正长度 |
| OSS_ACCESS_KEY_ID、OSS_ACCESS_KEY_SECRET | 专用 RAM 凭证，仅对各自前缀授予读对象、读元数据及写对象权限，不需删除权限 |
| GALLERY_SFTP_HOST、GALLERY_SFTP_PORT、GALLERY_SFTP_USER | 独立受限账号，端口默认 22，禁止其他写者和 Shell |
| GALLERY_SFTP_DIR | SFTP 视角下已存在的规范绝对目录，例如 /manifest。禁止根目录，末尾不加斜杠 |
| GALLERY_SFTP_KEY_FILE、GALLERY_SFTP_KNOWN_HOSTS | 容器内只读路径，使用专用非交互私钥与经独立核实的主机公钥，非默认端口按 [host]:port 登记 |

使用独立测试环境的 Compose 覆盖文件只读挂载专用密钥与 known_hosts，确认 UID 10001 可读取，私钥不可对其他用户开放。不得挂载整个个人 SSH 目录。云端模式不会创建桶、修改 ACL、初始化远端、迁移样例或自动发布。启动只解析本地配置，连接错误在实际读取时返回。

### 静态文件和清单分离

在已有的**独立临时目录**执行 `./scripts/deploy-static.sh "$STAGING_DIR"` 生成访客包。脚本仅逐个原子替换 gallery.js、style.css、index.html，重复执行保留其他文件，不清理旧文件。正式传输仍需单独授权。不可将包含后台或其他文件的旧目录整体公开。

推荐 Nginx 只暴露上述三个文件和 /gallery.json，清单通过精确路径 alias 指向 SFTP 专属目录中的 gallery.json。避免 SFTP 账号能修改前端脚本，拒绝访问暂存文件、目录索引和其他路径。HTML、JS、CSS 与清单使用重新验证缓存，版本化 JPG 可长期缓存。先部署双读访客端，再启用 V2 写端。

仅对确认从未发布过的空白测试站，由运维在独立授权后一次性创建下列清单。**禁止用它覆盖已有清单**。文件丢失、旧格式、错误路径及权限失败均停止操作。已有旧站需另行核对迁移，不能反复对旧清单重新分配 ID。

```json
{"schemaVersion":2,"revision":0,"site":{"name":"山外","latin":"SHANWAI","about":"","layout":"archive"},"featuredSeriesIds":[],"series":[]}
```

### 失败处理与联调顺序

1. 先用无敏感内容的测试图验证两个桶的权限。必须实测私有对象匿名访问失败，公开对象可读，禁止仅凭桶名推断权限。检查目标账号无权修改站点脚本。验证 SFTP 服务器支持 posix-rename@openssh.com，临时文件与目标同目录，Nginx 可读取替换后的文件。
2. 导入、保存、预览不上传。发布逐张上传所选可见资产，上传前后核对大小和 SHA-256 元数据。仅修改文字时不重复写入。新衍生图在清单替换前已可能通过 URL 访问，失败、隐藏和下架均不会撤销原对象的访问权。需要彻底撤回时须另行确认对象和缓存清理范围。
3. 发布中断先重新读取远端。若目标内容已生效，不要再次发布。若仍是旧版本，重新预览后重试。未知结果、读取失败、权限错误都不得初始化空站。单写者是运行前提，替换前复查不能防止多个独立进程同时覆盖。
4. 在全新临时库先预检再确认恢复，核对 ID、排序、文字、导航、原图和重新发布。缺失资源或版本变化必须保留原库。恢复会覆盖未公开编辑，不能代替本地 SQLite 和媒体备份。
5. 关闭测试管理端后从独立浏览器检查静态站，核实缓存、路径、手机浏览及日志脱敏。真实隔离联调和 P6 生产发布分别授权。

## 访客前端预发布

仅更新前端。照片和 gallery.json 独立准备，保留现有 SFTP 清单发布方案。预览阶段可使用同目录相对图片地址，无需 OSS。切勿将公开仓库示例清单用于替换实际内容。

1. 本地运行 `./scripts/check.sh` 和 `python3 scripts/check-visitor.py`。工作流须先经确认推送到默认分支。仓库需允许 Actions 创建预发布版本。
2. 向 main 推送涉及 `public/index.html`、`public/style.css` 或 `public/gallery.js` 的变更时自动预发布，本地只需 Git。仅改照片、清单、脚本、文档或工作流不触发。首次仅推送工作流时可在网页手动运行。

   手动补发可在已登录 GitHub CLI 的 Mac 上运行 `./scripts/publish-visitor.sh` 查看目标。确认公开发布后执行 `./scripts/publish-visitor.sh --publish`。要求 main 工作区干净且提交与远端相同。也可在 Actions 的 Publish visitor preview 选择 main 并输入完整提交号。
3. 工作流检查主分支，手动触发时额外复核提交，随后创建独立预发布版本。标签为 `visitor-运行序号-尝试序号-提交号`。自定义附件仅 index.html、style.css、gallery.js 和 SHA256SUMS。GitHub 自动附带的源码归档不可用作部署包。
4. 成功仅表示 GitHub 制品已发布。受限通知默认关闭，启用后由独立工作流报告服务器结果。管理员接入及公网验收另行进行。
5. 独立验收页面三个文件摘要、清单版本与照片、旧站响应。不要把工作流成功或 HTTP 200 单独视为上线成功。

### 受限通知与启用

管理员预检可将无换行的版本号经标准输入交给 `deploy --check`。它与正式发布复用同一套只读验证，成功输出三个 SHA-256 摘要，不加部署锁、不创建目录、不启用版本。SSH 强制命令和 sudo 规则仍仅允许无参数发布。

源码通过 GitHub Contents API 按完整提交号读取，使用 `Accept: application/vnd.github.raw+json`。API 请求拒绝重定向，Release 附件只允许既定 HTTPS 主机。每个 GET 最多尝试 3 次，间隔 1、2 秒，单次 15 秒，整次校验上限 90 秒。仅对临时网络故障及未指定 Retry-After 的 HTTP 408、500、502、503、504 重试。限流 403/429、证书失败、重定向拒绝和校验不符立即停止。网络错误只报告请求阶段、原始主机、尝试次数和错误类别，避免记录签名地址或响应正文。

- `notify.yml` 仅在仓库变量 `GALLERY_NOTIFY_ENABLED=true` 且本仓库 main 的 visitor.yml 推送或手动运行成功时通知。环境 gallery-preview 仅允许 main，配置 GALLERY_HOST、GALLERY_PORT、GALLERY_HOST_KEY（Ed25519 公钥类型与正文）和 GALLERY_NOTIFY_KEY（独立私钥）。固定主机身份，不签出代码、不执行制品、不轮询。保护 main 与环境权限。
- `scripts/gallery-notify.sh` 只作为管理员持有的 SSH 强制命令，通知账号仅允许无参数运行固定发布程序，目标身份是无登录权限的 gallery-deploy。编译时以 `-ldflags '-X main.root=绝对前端目录'` 指定唯一目录，必须无链接，父目录及照片清单不可写。程序只从标准输入接受无换行的版本号。
- `cmd/gallery-deploy` 仅支持 Linux。公开 GitHub API 查询同提交最近十次工作流，复核来源、标签、预发布、四附件、每项 1 MiB 上限、摘要及原始提交字节。拒绝非当前 main，使用目录锁和运行序号、尝试序号防乱序。API 限流、网络异常、并发冲突或 main 前进时停止。先核对 live/.version，再决定是否手动补发最新 main。
- `scripts/gallery.conf` 只在既有 server 内引入。gallery/frontend/live 下三个文件仍映射原 URL，gallery/gallery.json 与 gallery/images 独立只读。首次启用用 RENAME_NOREPLACE，之后 RENAME_EXCHANGE 原子交换目录。before-新标签-随机串 在成功交换后保存前版，未完成的暂存可能残留，按 .version 核实。无自动清理，关注空间。一次 HTTP 请求只读一个版本，跨请求更新需保持资源兼容。
- 关闭变量仅阻止后续通知。先确认在途任务结束，必要时管理员撤销专用身份。前端恢复采用新提交重新发布已核对的旧内容。共用入口首次切换与恢复单独由管理员操作。
