"""Create the desktop source ZIP and optionally a clean GitHub preview."""
import argparse
import subprocess
import sys
from hashlib import sha256
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
FILES = """
.github/ISSUE_TEMPLATE/bug_report.yml
.github/workflows/ci.yml .gitignore LICENSE README.md llms.txt go.mod main.go scan.go scan_test.go quiet_unix.go quiet_windows.go
window_darwin.go window_darwin.m window_windows.go go.sum cache.go sources.go refresh.go refresh_test.go
docs/demo.html docs/images/icon.svg docs/images/hero.jpg docs/images/preview.jpg docs/images/long.jpg
docs/images/paper.jpg docs/images/mart.jpg docs/images/market.jpg docs/images/retro.jpg
docs/images/story.jpg docs/images/square.jpg
packaging/receipt.icns packaging/Tokscale-LICENSE.txt packaging/Windows-LICENSES.txt
rates/pricing-litellm.json rates/pricing-models-dev.json rates/pricing-openrouter.json
scripts/verify_refresh.py scripts/catalog.py scripts/demo.py scripts/package.py scripts/source.py
web/desktop.html web/desktop.js web/aggregate.js web/paper.js web/test-aggregate.cjs
""".split()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--preview", type=Path, metavar="DIR",
                        help="同时将待提交文件复制到一个新目录，保留已有目录")
    args = parser.parse_args()
    if args.preview is not None and args.preview.exists():
        parser.error("目标目录已存在，请另选新目录。")
    subprocess.run([sys.executable, str(ROOT / "scripts/demo.py"), "--check"], check=True)
    for name in FILES:
        path = ROOT / name
        if path.resolve() != path or not path.is_file():
            raise ValueError(f"源码文件不存在或为链接 {name}")
    DIST.mkdir(exist_ok=True)
    archive = DIST / "AI-Receipt-Source.zip"
    with ZipFile(archive, "w", compression=ZIP_DEFLATED) as z:
        for name in FILES:
            z.write(ROOT / name, "ai-usage-receipt/" + name)
    with ZipFile(archive) as z:
        if z.testzip() or len(z.namelist()) != len(FILES):
            raise ValueError("源码包校验失败")
        if args.preview is not None:
            args.preview.mkdir(parents=True, exist_ok=False)
            for name in FILES:
                target = args.preview / name
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(z.read("ai-usage-receipt/" + name))
            print(f"{len(FILES)} files in {args.preview}")
    sums = [f"{sha256(p.read_bytes()).hexdigest()}  {p.name}" for p in sorted(DIST.glob("AI-Receipt-*.zip"))]
    (DIST / "SHA256SUMS.txt").write_text("\n".join(sums) + "\n", encoding="utf-8")
    print("\n".join(sums))


if __name__ == "__main__":
    main()
