# 接口清单与迁移建议

## 当前接口

以 main.go 和 storage.go 为准。访客 GET /、/gallery.json、/images/{file}，管理 GET /admin、/admin.js、/admin.css 需要 Basic 认证。写请求额外校验 X-Gallery: admin。

| 方法与路径 | 当前行为 |
|---|---|
| POST /api/upload | multipart 的 file 和 thumb 两张 JPEG，请求上限 12 MiB，返回 id、file 和 thumb |
| PUT /api/gallery | 整份旧清单，限制 2 MiB，校验 revision，成功返回递增版本，过期返回 409 |

## 本地管理 API

P1 已实现系列、照片元数据、排序、回收站、站点和导航草稿。P3 已提供本机 JPG 导入与私有读取，P4 已接入本地预览、发布和恢复。统一前缀 /api/v1，继承管理认证及写保护。除上传和图片读取外，数据使用 JSON。ID 均为稳定标识。迁移期须避免新旧写入口并行修改同一正式数据源。

| 方法与相对路径 | 用途 |
|---|---|
| GET、POST /series | 查询状态与封面，按名称创建 |
| GET、PATCH、DELETE /series/{id} | 读取、保存名称/手记/封面、整组软删除 |
| PUT /series/order | 提交本地系列 ID 顺序 |
| POST /series/{id}/photos | 单次一个原始 JPG、PNG 或静态 WebP 文件，前端组织批量队列、进度和逐项重试 |
| PATCH /series/{id}/photos | 限同组 ID，批改地点、年份和隐藏状态，单张可改标题、手记 |
| PUT /series/{id}/photos/order | 完整照片 ID 数组，拒绝重复、缺项及跨组项 |
| DELETE /photos/{id}、GET /photos/{id}/original | 软删除或认证读取私有原图 |
| GET /trash、POST /trash/{id}/restore、DELETE /trash/{id} | 回收站、恢复、确认永久删除，检查有效引用 |
| GET、PUT /navigation 和 /site | 快捷入口和站点草稿 |
| POST /preview、POST /publish | 输入范围、目标 ID、草稿版本与线上版本，先检查差异，再按范围发布 |
| POST /restore/preview、POST /restore/confirm | 校验和统计，确认同一清单版本后重建本地数据 |

发布范围为 series、withdraw、order、navigation、site。示例请求为 `{"scope":"series","seriesId":"s-01","draftVersion":7,"expectedRevision":2}`。成功返回新的 revision。预览不改变任何发布状态，恢复预检不修改数据库。

字段更新区分「缺省不改」与「空字符串清空」。保存返回 draftVersion。旧版本请求返回 409 并提示重新检查，不能静默覆盖。建议统一错误体含 code、message、field（可选），区分未认证 401、写保护 403、未找到 404、超限 413 和语义校验失败 422。日志不得输出凭证和私有签名链接。具体请求体、分页及错误码在对应阶段用测试固定。

## P4 本地发布

- 认证 POST 使用 JSON 和 X-Gallery: admin，直接发送上面的 scope、draftVersion、expectedRevision，系列发布和下架另带 seriesId。两个版本分别来自 GET /api/v1/draft 与 GET /gallery.json。预览和提交必须使用同一对版本，过期返回 409。无效封面、重名、缺少资源或直接删除已发布系列返回 422。
- /preview 返回候选清单，未公开照片临时使用认证衍生图路径，不能直接部署这个响应。/publish 在服务器重建候选并返回确认后的 V2 清单。series 只替换选中系列，withdraw 同时移除导航引用，order 保留已发布内容并重排，navigation 对手选名单取已发布交集，site 仅更新网站信息。
- /restore/preview 与 /restore/confirm 使用 scope=restore 和同一对版本。先读取已发布清单并核对资源，后者覆盖本地编辑记录并递增 draftVersion，公开 revision 不变。成功后重新读取草稿，空站尚未发布返回 404。
- GET /gallery.json 不需认证。启用草稿模式后，未发布时返回 revision=0 的空站，首次成功发布后为 1。GET /images/{file} 在草稿模式只提供当前公开引用的衍生图及内置样例，私有文件仍走认证接口。

## P3 图片接口

- `POST /api/v1/series/{id}/photos?draftVersion=1&year=2026&uploadId=00112233445566778899aabbccddeeff`，Basic 认证，X-Gallery 为 admin，Content-Type 为 image/jpeg、image/png 或 image/webp，直接发送与声明格式相符的原始字节。前端从文件修改时间取初始年份（1800–9999），不传本地文件名。每个文件生成 32 位小写十六进制 uploadId，重试沿用。
- 成功 201 返回 id（p- 加 uploadId）及 draftVersion。版本冲突 409 停止批次，过大 413，格式、尺寸或重复 ID 无效 422。每张单独提交。断联后 GET /api/v1/draft 按照片 ID 核实结果，仅重试缺失项，不重复写入已提交照片。
- 照片新增 hasOriginal。已导入的 display 和 thumb 为管理端私有路径。认证 GET /api/v1/photos/{id}/original、/display、/thumb 按原图实际类型或衍生 JPEG 返回，private, no-store。原图下载不提供存储键。旧数据继续使用已有展示图引用，无原图返回 404。回收站内照片和已删除系列的照片不提供访问。未经认证返回 401。
- P4 生成公开清单时只使用可公开的衍生图引用，不输出 hasOriginal、/api/v1 路径或原图位置。

## P2 管理端读取

`GET /api/v1/draft` 使用与单项接口相同的认证和 no-store。一次读事务返回 draftVersion、site、series（含 photos）、navigation（系列 ID 数组）、trash。仅供本机编辑，禁止作为公开清单使用。原有单项请求保持兼容。

## P1 请求与响应

启用 GALLERY_DRAFTS 后，使用 Basic 认证，写请求加 X-Gallery: admin。GET 返回全库 draftVersion 和对应的 series（列表为数组，详情为对象）、site、ids 或 trash。系列包含 photos。导航和系列只代表草稿，暂无线上状态。

写入 JSON 上限 2 MiB。例子为 PATCH /api/v1/series/{id}，省略字段保留原值，空字符串清空手记或封面。

```json
{"draftVersion":1,"data":{"note":"第一段\n\n第二段","coverId":"rain"}}
```

| 操作 | data 字段 |
|---|---|
| 新建系列 | name，成功 201 返回 id |
| 编辑系列 | name、note、coverId，可部分更新 |
| 编辑照片 | ids 非空，同组批改 place、year、hidden，单张可改 title、note |
| 排序、导航 | ids 数组，排序传全部活跃 ID，导航可为空并按系列顺序读取 |
| 站点 | 完整 name、latin、about、layout |
| 软删除 | 可省略 data |
| 恢复、永久删除 | kind 为 series 或 photo，永久删除另传 confirm 为 true |

成功返回递增后的 draftVersion。P2 自动保存串行发送，409 停止并提示重新读取，避免覆盖本地输入。删除或隐藏封面前提示用户，隐藏时本地同步清空封面，删除后重读草稿。401、403 沿用旧认证文本，业务错误返回数字 code 和 message，记录缺失 404、超限 413、无效参数或重名 422。单次 PATCH 是一次持久化事务，不触发发布。

## P5 发布目标

- local 继续使用 P4 接口。cloud 下 GET /gallery.json 从 SFTP 读取 V2，并返回 X-Gallery-Target: cloud。读取失败返回 500，不回退到空站或缓存。后台显示待核对，仍可保存本地草稿。
- 原有发布、预览、恢复请求体不变。云端 POST /api/v1/preview 只检查选定系列，不上传，选定系列的图片使用认证路径。发布只返回经回读确认的公开清单。409 需重新预览，422 检查草稿及资源，502 表示云端操作失败或结果待确认，先核对公开内容。
- 云端认证 GET /api/v1/publish/progress 返回当前步骤的 JSON 字符串，空串表示无进度。恢复预检与确认返回 X-Gallery-Originals 表示可关联的原图数。进度和原图统计均不进入公开清单。
- 认证媒体接口优先读取本机文件，云端恢复后按需代理对应 OSS 对象。仅管理端可用，响应为 private, no-store。站点公开图片由 OSS 直接提供。
