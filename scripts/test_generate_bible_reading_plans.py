import importlib.util
import io
import json
import shutil
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parent.parent
SCRIPT_PATH = REPO_ROOT / "scripts" / "generate_bible_reading_plans.py"


def load_module():
    spec = importlib.util.spec_from_file_location("generate_bible_reading_plans", SCRIPT_PATH)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


MOD = load_module()


def brute_force_min_sse(weights: list[int], days: int) -> float:
    n = len(weights)
    prefix = [0] * (n + 1)
    for idx, w in enumerate(weights):
        prefix[idx + 1] = prefix[idx] + w
    mean = prefix[n] / days
    inf = float("inf")
    dp = [[inf] * (n + 1) for _ in range(days + 1)]
    dp[0][0] = 0.0
    for d in range(1, days + 1):
        for i in range(d, n - (days - d) + 1):
            best = inf
            for j in range(d - 1, i):
                if dp[d - 1][j] == inf:
                    continue
                diff = (prefix[i] - prefix[j]) - mean
                cost = dp[d - 1][j] + diff * diff
                if cost < best:
                    best = cost
            dp[d][i] = best
    return dp[days][n]


class GenerateBibleReadingPlansTests(unittest.TestCase):
    def test_count_readable_chars_strips_notes_and_punctuation(self):
        verses = [
            "起初，神创造天地。（原文作：诸天）",
            "地是空虚混沌，渊面黑暗(原文：深渊)；123 ABC！ ",
            "（普通括号保留）",
        ]
        # Verse 1: 起初神创造天地 (7)
        # Verse 2: 地是空虚混沌渊面黑暗123ABC (10 + 6 = 16)
        # Verse 3: 普通括号保留 (6)
        self.assertEqual(MOD.count_readable_chars(verses), 29)

    def test_partition_chapters_matches_bruteforce_optimum(self):
        cases = [
            ([100, 20, 30, 500, 15, 25, 40, 300, 10, 10, 10, 200], 4),
            ([5, 5, 5, 1000, 5, 5, 5, 5, 5, 5, 5, 5], 3),
            ([90, 80, 70, 60, 50, 40, 30, 20, 10], 5),
            ([120, 340, 50, 60, 70], 1),
            ([120, 340, 50, 60, 70], 5),
        ]
        for weights, days in cases:
            with self.subTest(days=days, weights=weights):
                splits = MOD.partition_chapters(weights, days)
                self.assertEqual(len(splits), days)
                self.assertEqual(splits[0][0], 0)
                self.assertEqual(splits[-1][1], len(weights))
                for idx, (start, end) in enumerate(splits):
                    self.assertLess(start, end)
                    if idx > 0:
                        self.assertEqual(splits[idx - 1][1], start)

                mean = sum(weights) / days
                actual_sse = sum((sum(weights[s:e]) - mean) ** 2 for s, e in splits)
                expected_sse = brute_force_min_sse(weights, days)
                self.assertAlmostEqual(actual_sse, expected_sse, places=6)

    def test_partition_chapters_rejects_invalid_days(self):
        with self.assertRaises(ValueError):
            MOD.partition_chapters([10, 20, 30], 0)
        with self.assertRaises(ValueError):
            MOD.partition_chapters([10, 20, 30], 4)

    def test_build_ranges_and_format_title(self):
        single = [{"book_id": "19", "book": "诗篇", "chapter": 119}]
        single_ranges = MOD.build_ranges(single)
        self.assertEqual(
            single_ranges,
            [{"book_id": "19", "book": "诗篇", "start_chapter": 119, "end_chapter": 119}],
        )
        self.assertEqual(MOD.format_title(single_ranges), "诗篇 119章")

        same_book = [
            {"book_id": "1", "book": "创世记", "chapter": 1},
            {"book_id": "1", "book": "创世记", "chapter": 2},
            {"book_id": "1", "book": "创世记", "chapter": 3},
        ]
        same_book_ranges = MOD.build_ranges(same_book)
        self.assertEqual(
            same_book_ranges,
            [{"book_id": "1", "book": "创世记", "start_chapter": 1, "end_chapter": 3}],
        )
        self.assertEqual(MOD.format_title(same_book_ranges), "创世记 1-3章")

        cross_book = [
            {"book_id": "18", "book": "约伯记", "chapter": 42},
            {"book_id": "19", "book": "诗篇", "chapter": 1},
            {"book_id": "19", "book": "诗篇", "chapter": 2},
        ]
        cross_ranges = MOD.build_ranges(cross_book)
        self.assertEqual(
            cross_ranges,
            [
                {"book_id": "18", "book": "约伯记", "start_chapter": 42, "end_chapter": 42},
                {"book_id": "19", "book": "诗篇", "start_chapter": 1, "end_chapter": 2},
            ],
        )
        self.assertEqual(MOD.format_title(cross_ranges), "约伯记 42章 至 诗篇 2章")

    def test_cli_check_passes_for_repo_plans(self):
        stdout = io.StringIO()
        stderr = io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            code = MOD.main(["--check"])
        self.assertEqual(code, 0, stderr.getvalue())
        for days in MOD.DEFAULT_DAYS:
            self.assertIn(f"OK cuv-{days}-balanced.json", stdout.getvalue())

    def test_cli_check_detects_missing_and_tampered_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            # Missing file fails --check
            stderr = io.StringIO()
            with redirect_stdout(io.StringIO()), redirect_stderr(stderr):
                code = MOD.main(["--output-dir", str(tmp_dir), "--days", "30", "--check"])
            self.assertEqual(code, 1)
            self.assertIn("MISSING:", stderr.getvalue())

            # Copy valid file -> passes --check
            src = REPO_ROOT / "frontend/public/bible/plans/cuv-30-balanced.json"
            dst = tmp_dir / "cuv-30-balanced.json"
            shutil.copy2(src, dst)
            with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
                code = MOD.main(["--output-dir", str(tmp_dir), "--days", "30", "--check"])
            self.assertEqual(code, 0)

            # Tampered file -> fails --check
            payload = json.loads(dst.read_text(encoding="utf-8"))
            payload["days"][0]["char_count"] += 1
            dst.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
            stderr = io.StringIO()
            with redirect_stdout(io.StringIO()), redirect_stderr(stderr):
                code = MOD.main(["--output-dir", str(tmp_dir), "--days", "30", "--check"])
            self.assertEqual(code, 1)
            self.assertIn("DIFF:", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
