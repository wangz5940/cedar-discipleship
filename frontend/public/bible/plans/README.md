# 圣经读经计划数据

本目录存放基于仓库本地和合本简体经文（`../cuv/1.json` 至 `66.json`）生成的静态读经计划 JSON，按创世记至启示录正典顺序完整覆盖全本圣经 66 卷、1,189 章、31,103 节、927,616 字，且所有计划均保持整章不拆分。

## 计划一览

| 文件 | 天数 | 日均字数 | 标准差 | 字数范围（最少–最多） | 每日章数范围 | 均值 ±20% 内天数 |
| --- | ---: | ---: | ---: | --- | --- | ---: |
| `cuv-30-balanced.json` | 30 | 30,920.5 | 237.9 | 30,262–31,288 | 25–81 | 30/30 |
| `cuv-60-balanced.json` | 60 | 15,460.3 | 278.2 | 14,884–16,187 | 12–46 | 60/60 |
| `cuv-90-balanced.json` | 90 | 10,306.8 | 263.6 | 9,744–11,017 | 7–31 | 90/90 |
| `cuv-180-balanced.json` | 180 | 5,153.4 | 265.9 | 4,553–5,992 | 3–18 | 180/180 |
| `cuv-365-balanced.json` | 365 | 2,541.4 | 274.2 | 1,770–3,461 | 1–16 | 338/365 |

在 365 天计划中，长章单独成天（例如第 44 天仅民数记 7 章，第 188 天仅诗篇 119 章），短章自动合并（例如第 189 天合并诗篇 120–135 章共 16 章）。

## 生成规则

- 字数口径：先移除含“原文”的小括号注释（与前端 `cleanVerseSource` 一致），再统计每章实际简体汉字及字母数字字符数，全本共 927,616 字。
- 划分算法：使用分治动态规划求每日字数与日均字数平方差之和的全局最小值，在整章不拆分的前提下使每日篇幅尽可能均衡。

## 重新生成与校验

在仓库根目录执行：

```bash
# 重新生成默认 5 套计划（30 / 60 / 90 / 180 / 365 天）
python3 scripts/generate_bible_reading_plans.py

# 仅校验当前 JSON 与经文数据一致（不写文件）
python3 scripts/generate_bible_reading_plans.py --check

# 按需生成自定义天数计划
python3 scripts/generate_bible_reading_plans.py --days 100 120
```

## JSON 结构

- 顶层包含计划元数据（`id`、`name`、`version`、`translation`、`order`、`whole_chapters_only`、`days_count`、`total_books`、`total_chapters`、`total_verses`、`total_chars`、`char_count_rule`、`stats`）及 `days` 数组。
- `days[]` 每一项包含：
  - `day`：第几天（`1` 到 `days_count`）
  - `title`：中文范围标题（如 `创世记 1-4章`、`诗篇 119章`、`约伯记 42章 至 诗篇 8章`）
  - `chapter_count`、`verse_count`、`char_count`：当日章数、节数与字数
  - `ranges`：按书卷合并的起止章范围（`book_id`、`book`、`start_chapter`、`end_chapter`）
  - `chapters`：当日逐章明细（`book_id`、`book`、`chapter`，`book_id` 对应 `/bible/cuv/{book_id}.json`）
