#!/usr/bin/env python3
"""Generate whole-chapter, character-count-balanced Bible reading plans from local CUV JSON."""

from __future__ import annotations

import argparse
import json
import math
import re
import sys
from pathlib import Path

BOOKS: tuple[tuple[str, str, int], ...] = (
    ("创世记", "1", 50), ("出埃及记", "2", 40), ("利未记", "3", 27),
    ("民数记", "4", 36), ("申命记", "5", 34), ("约书亚记", "6", 24),
    ("士师记", "7", 21), ("路得记", "8", 4), ("撒母耳记上", "9", 31),
    ("撒母耳记下", "10", 24), ("列王纪上", "11", 22), ("列王纪下", "12", 25),
    ("历代志上", "13", 29), ("历代志下", "14", 36), ("以斯拉记", "15", 10),
    ("尼希米记", "16", 13), ("以斯帖记", "17", 10), ("约伯记", "18", 42),
    ("诗篇", "19", 150), ("箴言", "20", 31), ("传道书", "21", 12),
    ("雅歌", "22", 8), ("以赛亚书", "23", 66), ("耶利米书", "24", 52),
    ("耶利米哀歌", "25", 5), ("以西结书", "26", 48), ("但以理书", "27", 12),
    ("何西阿书", "28", 14), ("约珥书", "29", 3), ("阿摩司书", "30", 9),
    ("俄巴底亚书", "31", 1), ("约拿书", "32", 4), ("弥迦书", "33", 7),
    ("那鸿书", "34", 3), ("哈巴谷书", "35", 3), ("西番雅书", "36", 3),
    ("哈该书", "37", 2), ("撒迦利亚书", "38", 14), ("玛拉基书", "39", 4),
    ("马太福音", "40", 28), ("马可福音", "41", 16), ("路加福音", "42", 24),
    ("约翰福音", "43", 21), ("使徒行传", "44", 28), ("罗马书", "45", 16),
    ("哥林多前书", "46", 16), ("哥林多后书", "47", 13), ("加拉太书", "48", 6),
    ("以弗所书", "49", 6), ("腓立比书", "50", 4), ("歌罗西书", "51", 4),
    ("帖撒罗尼迦前书", "52", 5), ("帖撒罗尼迦后书", "53", 3),
    ("提摩太前书", "54", 6), ("提摩太后书", "55", 4), ("提多书", "56", 3),
    ("腓利门书", "57", 1), ("希伯来书", "58", 13), ("雅各书", "59", 5),
    ("彼得前书", "60", 5), ("彼得后书", "61", 3), ("约翰一书", "62", 5),
    ("约翰二书", "63", 1), ("约翰三书", "64", 1),
    ("犹大书", "65", 1), ("启示录", "66", 22),
)

DEFAULT_DAYS: tuple[int, ...] = (30, 60, 90, 180, 365)
NOTE_RE = re.compile(r"（[^（）]*原文[^（）]*）|\([^()]*原文[^()]*\)")
CHAR_RE = re.compile(r"[\u4e00-\u9fffA-Za-z0-9]")
CHAR_COUNT_RULE = "移除含“原文”的小括号注释后，统计每章简体汉字及字母数字字符数"
REPO_ROOT = Path(__file__).resolve().parent.parent


def count_readable_chars(verses: list[str]) -> int:
    return sum(len(CHAR_RE.findall(NOTE_RE.sub("", verse))) for verse in verses)


def load_chapters(cuv_dir: Path) -> list[dict]:
    chapters: list[dict] = []
    for book_name, book_id, expected_chapters in BOOKS:
        path = cuv_dir / f"{book_id}.json"
        book_data = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(book_data, list) or len(book_data) != expected_chapters:
            raise ValueError(
                f"{path}: expected {expected_chapters} chapters, got {len(book_data) if isinstance(book_data, list) else type(book_data).__name__}"
            )
        for chapter_num, verses in enumerate(book_data, 1):
            if not isinstance(verses, list) or not all(isinstance(v, str) for v in verses):
                raise ValueError(f"{path} chapter {chapter_num}: invalid verses payload")
            chapters.append({
                "book_id": book_id,
                "book": book_name,
                "chapter": chapter_num,
                "verses": len(verses),
                "chars": count_readable_chars(verses),
            })
    return chapters


def partition_chapters(weights: list[int], days: int) -> list[tuple[int, int]]:
    """Partition weights into `days` contiguous non-empty slices minimizing sum((sum_d - mean)^2).

    Because f(j, i) = (prefix[i] - prefix[j] - mean)^2 with strictly non-decreasing prefix
    satisfies the quadrangle inequality, the optimal split index is monotonic in i.
    Divide-and-conquer DP finds the exact global optimum in O(days * N * log N).
    """
    n = len(weights)
    if days < 1 or days > n:
        raise ValueError(f"days must be between 1 and {n}, got {days}")

    prefix = [0] * (n + 1)
    for idx, weight in enumerate(weights):
        prefix[idx + 1] = prefix[idx] + weight
    mean = prefix[n] / days

    if days == 1:
        return [(0, n)]

    inf = float("inf")
    prev_dp = [inf] * (n + 1)
    prev_dp[0] = 0.0
    parent: list[list[int]] = [[-1] * (n + 1) for _ in range(days + 1)]

    # Day 1 has only one valid split point j = 0.
    cur_dp = [inf] * (n + 1)
    for i in range(1, n - (days - 1) + 1):
        diff = prefix[i] - mean
        cur_dp[i] = diff * diff
        parent[1][i] = 0
    prev_dp = cur_dp

    for d in range(2, days + 1):
        cur_dp = [inf] * (n + 1)
        par_row = parent[d]
        i_min = d
        i_max = n - (days - d)

        def solve(lo: int, hi: int, opt_lo: int, opt_hi: int) -> None:
            if lo > hi:
                return
            mid = (lo + hi) // 2
            j_start = max(opt_lo, d - 1)
            j_end = min(opt_hi, mid - 1)
            best_cost = inf
            best_j = j_start
            p_mid = prefix[mid]
            for j in range(j_start, j_end + 1):
                prev_cost = prev_dp[j]
                if prev_cost == inf:
                    continue
                diff = (p_mid - prefix[j]) - mean
                cost = prev_cost + diff * diff
                if cost < best_cost:
                    best_cost = cost
                    best_j = j
            cur_dp[mid] = best_cost
            par_row[mid] = best_j
            solve(lo, mid - 1, opt_lo, best_j)
            solve(mid + 1, hi, best_j, opt_hi)

        solve(i_min, i_max, d - 1, i_max - 1)
        prev_dp = cur_dp

    splits: list[tuple[int, int]] = []
    cursor = n
    for d in range(days, 0, -1):
        start = parent[d][cursor]
        if start < 0 or start >= cursor:
            raise RuntimeError(f"failed to reconstruct split for day {d}")
        splits.append((start, cursor))
        cursor = start
    splits.reverse()
    return splits


def build_ranges(items: list[dict]) -> list[dict]:
    ranges: list[dict] = []
    for item in items:
        if (
            ranges
            and ranges[-1]["book_id"] == item["book_id"]
            and ranges[-1]["end_chapter"] + 1 == item["chapter"]
        ):
            ranges[-1]["end_chapter"] = item["chapter"]
        else:
            ranges.append({
                "book_id": item["book_id"],
                "book": item["book"],
                "start_chapter": item["chapter"],
                "end_chapter": item["chapter"],
            })
    return ranges


def format_title(ranges: list[dict]) -> str:
    if len(ranges) == 1:
        r = ranges[0]
        if r["start_chapter"] == r["end_chapter"]:
            return f"{r['book']} {r['start_chapter']}章"
        return f"{r['book']} {r['start_chapter']}-{r['end_chapter']}章"
    first = ranges[0]
    last = ranges[-1]
    return f"{first['book']} {first['start_chapter']}章 至 {last['book']} {last['end_chapter']}章"


def build_plan(chapters: list[dict], days: int) -> dict:
    weights = [ch["chars"] for ch in chapters]
    splits = partition_chapters(weights, days)
    total_chars = sum(weights)
    total_verses = sum(ch["verses"] for ch in chapters)
    mean = total_chars / days

    day_entries: list[dict] = []
    day_chars: list[int] = []
    day_chapter_counts: list[int] = []
    sse = 0.0

    for day_idx, (start, end) in enumerate(splits, 1):
        slice_items = chapters[start:end]
        ranges = build_ranges(slice_items)
        ch_count = len(slice_items)
        v_count = sum(item["verses"] for item in slice_items)
        c_count = sum(item["chars"] for item in slice_items)
        day_chars.append(c_count)
        day_chapter_counts.append(ch_count)
        sse += (c_count - mean) ** 2
        day_entries.append({
            "day": day_idx,
            "title": format_title(ranges),
            "chapter_count": ch_count,
            "verse_count": v_count,
            "char_count": c_count,
            "ranges": ranges,
            "chapters": [
                {"book_id": item["book_id"], "book": item["book"], "chapter": item["chapter"]}
                for item in slice_items
            ],
        })

    sorted_chars = sorted(day_chars)
    return {
        "id": f"cuv-{days}-balanced",
        "name": f"{days}天全本圣经字数均衡读经计划（和合本简体）",
        "version": "1.0",
        "translation": "cuv",
        "order": "canonical",
        "whole_chapters_only": True,
        "days_count": days,
        "total_books": len({ch["book_id"] for ch in chapters}),
        "total_chapters": len(chapters),
        "total_verses": total_verses,
        "total_chars": total_chars,
        "char_count_rule": CHAR_COUNT_RULE,
        "stats": {
            "mean_chars_per_day": round(mean, 1),
            "std_chars_per_day": round(math.sqrt(sse / days), 1),
            "min_chars_per_day": min(day_chars),
            "p5_chars_per_day": sorted_chars[int(days * 0.05)],
            "median_chars_per_day": sorted_chars[days // 2],
            "p95_chars_per_day": sorted_chars[min(days - 1, int(days * 0.95))],
            "max_chars_per_day": max(day_chars),
            "min_chapters_per_day": min(day_chapter_counts),
            "max_chapters_per_day": max(day_chapter_counts),
            "days_within_10pct": sum(abs(x - mean) <= 0.10 * mean for x in day_chars),
            "days_within_20pct": sum(abs(x - mean) <= 0.20 * mean for x in day_chars),
            "days_within_30pct": sum(abs(x - mean) <= 0.30 * mean for x in day_chars),
        },
        "days": day_entries,
    }


def validate_plan(plan: dict, chapters: list[dict]) -> None:
    days = plan["days"]
    if len(days) != plan["days_count"]:
        raise ValueError(f"days length {len(days)} != days_count {plan['days_count']}")

    gt_map = {(ch["book_id"], ch["chapter"]): (ch["book"], ch["verses"], ch["chars"]) for ch in chapters}
    expected_seq = [(ch["book_id"], ch["chapter"]) for ch in chapters]
    actual_seq: list[tuple[str, int]] = []
    total_verses = 0
    total_chars = 0

    for idx, day in enumerate(days, 1):
        if day["day"] != idx:
            raise ValueError(f"day index mismatch: expected {idx}, got {day['day']}")
        if day["chapter_count"] != len(day["chapters"]) or day["chapter_count"] < 1:
            raise ValueError(f"day {idx}: invalid chapter_count")
        expanded: list[tuple[str, str, int]] = []
        for r in day["ranges"]:
            if r["start_chapter"] > r["end_chapter"]:
                raise ValueError(f"day {idx}: invalid range {r}")
            for ch_num in range(r["start_chapter"], r["end_chapter"] + 1):
                expanded.append((r["book_id"], r["book"], ch_num))
        day_actual = [(c["book_id"], c["book"], c["chapter"]) for c in day["chapters"]]
        if expanded != day_actual:
            raise ValueError(f"day {idx}: ranges do not match chapters")

        dv = 0
        dc = 0
        for bid, bname, ch_num in day_actual:
            gt_book, gt_v, gt_c = gt_map[(bid, ch_num)]
            if bname != gt_book:
                raise ValueError(f"day {idx}: book name mismatch for {bid}:{ch_num}")
            dv += gt_v
            dc += gt_c
            actual_seq.append((bid, ch_num))
        if day["verse_count"] != dv or day["char_count"] != dc:
            raise ValueError(f"day {idx}: verse/char totals mismatch")
        total_verses += dv
        total_chars += dc

    if actual_seq != expected_seq:
        raise ValueError("chapter sequence does not match full canonical CUV chapters")
    if total_verses != plan["total_verses"] or total_chars != plan["total_chars"]:
        raise ValueError("plan verse/char totals mismatch")


def format_json(plan: dict) -> str:
    return json.dumps(plan, ensure_ascii=False, indent=2) + "\n"


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Generate character-count-balanced whole-chapter CUV Bible reading plans."
    )
    parser.add_argument(
        "--cuv-dir",
        type=Path,
        default=REPO_ROOT / "frontend/public/bible/cuv",
        help="Directory containing CUV 1.json..66.json files.",
    )
    parser.add_argument(
        "--output-dir",
        type=Path,
        default=REPO_ROOT / "frontend/public/bible/plans",
        help="Output directory for generated plan JSON files.",
    )
    parser.add_argument(
        "--days",
        nargs="+",
        type=int,
        default=list(DEFAULT_DAYS),
        help="Plan durations in days (default: 30 60 90 180 365).",
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="Verify existing output JSON files match freshly generated plans without writing.",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    chapters = load_chapters(args.cuv_dir)
    if not args.check:
        args.output_dir.mkdir(parents=True, exist_ok=True)

    for days in args.days:
        plan = build_plan(chapters, days)
        validate_plan(plan, chapters)
        rendered = format_json(plan)
        out_path = args.output_dir / f"cuv-{days}-balanced.json"
        if args.check:
            if not out_path.is_file():
                print(f"MISSING: {out_path}", file=sys.stderr)
                return 1
            existing = out_path.read_text(encoding="utf-8")
            if existing != rendered:
                print(f"DIFF: {out_path} is out of date", file=sys.stderr)
                return 1
            stats = plan["stats"]
            print(
                f"OK {out_path.name}: {days}d, mean={stats['mean_chars_per_day']}, "
                f"std={stats['std_chars_per_day']}, chapters={stats['min_chapters_per_day']}..{stats['max_chapters_per_day']}"
            )
        else:
            out_path.write_text(rendered, encoding="utf-8")
            stats = plan["stats"]
            print(
                f"WROTE {out_path.name}: {days}d, mean={stats['mean_chars_per_day']}, "
                f"std={stats['std_chars_per_day']}, chars={stats['min_chars_per_day']}..{stats['max_chars_per_day']}, "
                f"chapters={stats['min_chapters_per_day']}..{stats['max_chapters_per_day']}, "
                f"within20%={stats['days_within_20pct']}/{days}"
            )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
