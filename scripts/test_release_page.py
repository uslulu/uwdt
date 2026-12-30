import json
import unittest

import release_page as p


class Page(unittest.TestCase):
    def setUp(self):
        self.android = json.loads((p.CONFIG / "android.json").read_text())
        self.release = dict(tag_name="v2.0.0", draft=False, prerelease=False,
                            name="test", body="## Что нового\n- Исправлен запуск.\n- Скачать https://example.org/a.apk",
                            assets=[dict(name="UWDT-macos-arm64.zip", digest=None, state="uploaded")])

    def test_readme(self):
        text = (p.ROOT / "README.md").read_text()
        p.check_readme(text)
        for extra in [" /releases/download/v2", " v2.0.0", " test.apk"]:
            self.assertRaises(ValueError, p.check_readme, text + extra)

    def test_notes(self):
        for path in p.CONFIG.glob("*.md"):
            self.assertRegex(path.stem, "^" + p.TAG + "$")
            p.notes(path.stem, "")

    def test_partial_and_repeat(self):
        upload, page = p.plan(self.release, self.android)
        self.assertTrue(upload)
        self.assertEqual(page["name"], "UWDT 2.0.0")
        for text in ["Apple Silicon", "Android", "Исправлен запуск."]:
            self.assertIn(text, page["body"])
        for text in ["Intel", "Windows", "Linux", "example.org", "Скачать"]:
            self.assertNotIn(text, page["body"])
        self.release.update(page)
        self.release["assets"].append(dict(name=self.android["file"], state="uploaded",
                                           digest="sha256:" + self.android["sha256"]))
        self.assertIsNone(p.plan(self.release, self.android))

    def test_conflicts(self):
        for name in ["other.apk", self.android["file"]]:
            self.release["assets"][1:] = [dict(name=name, digest="bad", state="uploaded")]
            self.assertRaises(ValueError, p.plan, self.release, self.android)
        self.release["assets"] = []
        self.assertRaises(ValueError, p.plan, self.release, self.android)

    def test_archived(self):
        self.android["archived"] = {"old.apk": "a" * 64}
        asset = dict(name="old.apk", digest="sha256:" + "a" * 64, state="uploaded")
        self.release["assets"].append(asset)
        upload, page = p.plan(self.release, self.android)
        self.assertTrue(upload)
        self.assertIn(self.android["file"], page["body"])
        asset["digest"] = "bad"
        self.assertRaises(ValueError, p.plan, self.release, self.android)

    def test_skip(self):
        for change in [dict(draft=True), dict(prerelease=True), dict(tag_name="v1.11.0")]:
            self.assertIsNone(p.plan(dict(self.release, **change), self.android))


if __name__ == "__main__":
    unittest.main()
