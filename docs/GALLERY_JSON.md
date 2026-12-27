# 公开清单契约

线上 gallery.json 同时用于静态浏览和恢复最近一次公开状态。P4 本机 data/published/gallery.json 使用 V2，public/gallery.json 仍是旧格式。访客兼容两版，不修改旧样例。

## 旧格式

缺少 schemaVersion 时先按旧版严格校验。根字段 revision、name、latin、about、layout、base、categories、works 见 [现有样例](../public/gallery.json)。categories 是有序名称列表，作品通过 category 归类。保留作品 ID、手记、地点、年份、相对路径或已有 HTTPS 公开引用。沿用分类顺序，在每组内按原 works 出现顺序排列。显式 cover 优先，缺失时取首张。空组只能作为本地草稿。稳定系列 ID 在迁移时分配并持久化，后续改名不变。旧版没有精选名单，首次取前五个非空系列，之后允许手选任意数量。保留旧布局和旧名称链接的兼容测试。

## 新格式示例

仅为契约示例，路径使用项目内示例文件。第二张是封面，进入系列从第一张开始。

```json
{
  "schemaVersion": 2,
  "revision": 2,
  "site": {
    "name": "山外",
    "latin": "SHANWAI",
    "about": "山海与日常",
    "layout": "archive"
  },
  "featuredSeriesIds": ["s-01"],
  "series": [
    {
      "id": "s-01",
      "name": "静物",
      "note": "偶然停下来的时刻。\n\n花与光都有自己的节奏。",
      "coverId": "flowers",
      "photos": [
        {"id": "cosmos", "assetId": "a-01", "title": "", "place": "日本 · 藤泽", "year": 2026, "display": "./images/cosmos.jpg", "thumb": "./images/cosmos.jpg"},
        {"id": "flowers", "assetId": "a-02", "title": "午后三点", "note": "光移到桌角。", "place": "中国 · 杭州", "year": 2024, "display": "./images/flowers.jpg", "thumb": "./images/flowers.jpg"}
      ]
    }
  ]
}
```

## 校验与发布

- schemaVersion 表示结构，revision 表示整站发布序号，二者不能混用。不支持的格式停止导入，勿自动降级。站名与系列名非空，名称按约定去重，年份为 1800–9999 整数，标题及手记允许为空或省略。内容均为纯文本。
- series 和 photos 的数组顺序即公开顺序。允许零个系列，单个公开系列至少一张。系列 ID 唯一，照片 ID 全站唯一，封面必须是同组照片。精选 ID 去重且必须存在，按系列顺序展示。撤下系列同步移除精选引用。
- 仅允许受控相对路径或认可的 HTTPS 公开资源。assetId 为非敏感资源标识，便于在本机按约定重建原图关联。不得包含私有链接、原图对象路径、凭证、草稿、隐藏、回收站或内部字段。
- 替换照片时更换资源引用，原有线上资源在成功切换前保持可用。单系列更新保留原公开位置，新发布系列暂追加末尾。首页排序、站点和导航各自只改自己的字段。公开清单不能由全库草稿直接序列化生成。
- 验收时对比导出 → 临时空库恢复 → 再导出的公开数据，除明确重新分配的发布序号外保持一致。覆盖空站、无标题、多段手记、失效封面、重复 ID、错误版本与非法引用。

## P0 离线入口

- `catalog.Reader.Decode` 只读传入的 JSON 字节，拒绝未知字段和未知版本。旧版沿用标题必填规则，缺 revision 视为 0。新版标题可空。`Reader.Validate` 成功时按系列顺序整理精选名单。
- 迁移时使用 crypto/rand.Text 分配 s- 系列 ID、a- 资源 ID，作品 ID 原样保留。每次重新转换旧输入都会生成新 ID。P1 首次导入在同一事务存入 ID、关联与 user_version，重启、改名和读取新版直接复用。空组仅保留在旧输入，P1 已按旧分类顺序补入草稿。
- 本地只接受 ./images/ 下单层 .jpg 文件，旧文件名自动补目录。外部图片只接受调用方指定的可信 HTTPS 公开目录（PublicBase，以 / 结束）下单层 .jpg，不允许签名参数、片段或编码路径。缺缩略图时复用展示图，原图关联留空。
- 保留原系列名供旧 #works/ 名称链接使用。P0 测试覆盖名称和五种布局的数据保留，P4 使用当前名称链接，系列改名重新发布后不保留历史名称别名。

## P5 云端写端约束

远端只接受显式 V2，最大 8 MiB，revision=0 只允许空站。云端 assetId 为唯一的 a- 前缀字母数字、下划线或短横线标识。display 和 thumb 必须分别严格匹配配置的 HTTPS 根地址加 /gallery/{assetId}-display.jpg 和 /gallery/{assetId}-thumb.jpg。禁止相对路径、其他域名或私有对象。访客双读和本地旧样例兼容不变。图片替换分配新的资产 ID。
