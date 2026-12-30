"""Format published stable releases. Only --apply can modify GitHub."""
import argparse
import hashlib
import json
import re
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CONFIG = ROOT / ".github/releases"
REPO = "uslulu/uwdt"
URL = "https://github.com/" + REPO
TAG = r"v[0-9]+\.[0-9]+\.[0-9]+"
APK = r"UWDT-([0-9]+\.[0-9]+\.[0-9]+)(?:-beta([0-9]+))?-android\.apk"


def check_readme(text):
    if text.count(URL + "/releases/latest") != 1 or re.search(
        r"/releases/(?:tag|download|latest/)|\.(?:apk|exe|zip|tar\.gz)\b|\bv?\d+\.\d+\.\d+\b",
        text, re.I
    ):
        raise ValueError("README должен вести на releases/latest без версий и ссылок на файлы")


def notes(tag, body):
    path = CONFIG / (tag + ".md")
    if path.exists():
        lines = path.read_text().strip().splitlines()
        if not 1 <= len(lines) <= 5 or any(not valid(line) for line in lines):
            raise ValueError(f"{path}: нужны 1–5 коротких пунктов без ссылок")
    else:
        section = re.split(r"(?m)^## Что (?:нового|изменилось)\s*$", body)[-1]
        lines = [line.strip() for line in re.split(r"(?m)^## ", section)[0].splitlines()
                 if valid(line.strip())][:5]
    return "\n".join(lines) or f"[История изменений]({URL}/commits/{tag}/)"


def valid(line):
    return line.startswith("- ") and 2 < len(line) <= 240 and not re.search(
        r"https?://|/releases/|\.apk\b|скачать|[<>]", line, re.I)


def render(tag, body, files, android):
    rows = []
    windows = []
    if "UWDT-setup-windows-amd64.exe" in files:
        windows.append("Установщик `.exe`")
    if "UWDT-windows-amd64.zip" in files:
        windows.append("архив `windows-amd64.zip`")
    if windows:
        rows.append(("Windows x64", " или ".join(windows)))
    mac = [f"`macos-{arch}.zip` для {cpu}" for arch, cpu in
           (("arm64", "Apple Silicon"), ("amd64", "Intel"))
           if f"UWDT-macos-{arch}.zip" in files]
    if mac:
        rows.append(("macOS 13+", " или ".join(mac)))
    if "UWDT-linux-amd64.tar.gz" in files:
        rows.append(("Linux x64", f"`linux-amd64.tar.gz` · [Зависимости]({URL}/blob/main/docs/guide.md#запуск-на-linux)"))
    if not rows:
        raise ValueError("Нет готовых настольных сборок")
    version, beta = re.fullmatch(APK, android["file"]).groups()
    label = version + (f" Beta {beta}" if beta else "")
    source = android["source"]
    download = f"{URL}/releases/download/{tag}/{android['file']}"
    rows.append(("Android 8+", f"[{label} (.apk)]({download}) · [исходный код]({URL}/tree/{source}/android) для arm64-v8a и x86_64"))
    table = "\n".join(f"| {os} | {file} |" for os, file in rows)
    result = (f"## Что изменилось\n\n{notes(tag, body)}\n\n## Установка\n\n"
              "Выберите файл в разделе **Assets**.\n\n| Система | Файл |\n| --- | --- |\n" + table)
    if tag == "v1.11.1":
        result += "\n\nСборки macOS подписаны локально (ad hoc). Встроенное обновление проверяет SHA-256 без проверки подписи издателя."
    return result + "\n"


def gh(*args, data=None):
    return subprocess.check_output(["gh", *args], input=data)


def plan(release, android):
    tag = release["tag_name"]
    if (release["draft"] or release["prerelease"] or not re.fullmatch(TAG, tag)
            or tuple(map(int, tag[1:].split("."))) < (1, 11, 1)):
        return
    files = {a["name"]: a["digest"] for a in release["assets"] if a["state"] == "uploaded"}
    name = android["file"]
    if not (re.fullmatch(APK, name) and re.fullmatch(TAG, android["tag"])
            and re.fullmatch("[a-f0-9]{40}", android["source"])
            and re.fullmatch("[a-f0-9]{64}", android["sha256"])):
        raise ValueError("Проверьте android.json")
    archived = android.get("archived", {})
    if any(f.endswith(".apk") and f != name and
           (f not in archived or files[f] != "sha256:" + archived[f]) for f in files):
        raise ValueError("В релизе другой APK. Проверьте android.json и Assets")
    if name in files and files[name] != "sha256:" + android["sha256"]:
        raise ValueError("Контрольная сумма APK не совпала")
    body = release["body"] or ""
    page = {"name": "UWDT " + tag[1:], "body": render(tag, body, files, android)}
    edit = release["name"] != page["name"] or body.strip() != page["body"].strip()
    if name not in files or edit:
        if release.get("immutable"):
            raise ValueError("Релиз защищён от изменений")
        return name not in files, page if edit else None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--tag", default="")
    args = parser.parse_args()
    if args.tag and not re.fullmatch(TAG, args.tag):
        return
    path = f"repos/{REPO}/releases/"
    target = "tags/" + args.tag if args.tag else "latest"
    release = json.loads(gh("api", path + target))
    android = json.loads((CONFIG / "android.json").read_text())
    changes = plan(release, android)
    if not changes:
        print("Изменения не нужны")
        return
    upload, page = changes
    print("Upload APK:", upload, "Page:", page)
    if not args.apply:
        return
    if upload:
        with tempfile.TemporaryDirectory() as folder:
            apk = Path(folder) / android["file"]
            gh("release", "download", android["tag"], "-R", REPO, "-p", apk.name, "-D", folder)
            if hashlib.sha256(apk.read_bytes()).hexdigest() != android["sha256"]:
                raise ValueError("Загруженный APK не прошёл проверку")
            gh("release", "upload", release["tag_name"], "-R", REPO, str(apk))
    endpoint = path + str(release["id"])
    current = json.loads(gh("api", endpoint))
    if (current["body"], current["name"]) != (release["body"], release["name"]):
        raise RuntimeError("Описание изменилось во время запуска")
    remaining = plan(current, android)
    if remaining and remaining[0]:
        raise RuntimeError("APK ещё не доступен")
    if remaining and remaining[1]:
        gh("api", endpoint, "-X", "PATCH", "--input", "-", data=json.dumps(remaining[1]).encode())
    if plan(json.loads(gh("api", endpoint)), android):
        raise RuntimeError("Проверка публикации не прошла")


if __name__ == "__main__":
    main()
