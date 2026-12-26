"""Build self-contained desktop archives. Requires Python 3.8+, Go and curl.

Run from the repository with python3 scripts/package.py. Pass a single target
name to build only that package, e.g. python3 scripts/package.py windows-x64.
The macOS targets use Apple's codesign, plutil and lipo on a Mac.
"""

import argparse
import base64
import hashlib
import os
from pathlib import Path
import plistlib
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
CACHE = ROOT / ".build" / "pack"
DIST = ROOT / "dist"
TITLE = "AI 消费小票"
VERSION = "1.2.0"
TOKSCALE = "4.26.1"
# Pinned npm @tokscale/cli-<platform> dist.integrity values, base64 SHA-512.
# Only read the CLI from each tarball. Never install packages or run npm hooks.
TARGETS = {
    "mac-intel": ("macOS-Intel", "darwin", "amd64", "darwin-x64",
                  "lThsVPfKbhrA/tCEBoxnbwaskh756s40mOfb5XQ+vFzI1X3ghs+G8fh3gDMDPL3UndTNK30JvpQLNh5WY0fPgQ=="),
    "mac-arm64": ("macOS-AppleSilicon", "darwin", "arm64", "darwin-arm64",
                  "zc5HCaAou4tz2sAx3BBv47svLbhEIqwRKf4y0Er0T7nEUdL3yA/JMygWjTC/7nGA26uvClSbwqW+WmX3KTwqDg=="),
    "windows-x64": ("Windows-x64", "windows", "amd64", "win32-x64-msvc",
                    "AfrKdMQqQoW1B0lrmNYOg0ZfpaQ64aKU8MO3iHGCVu9VlBNh8VIPptiyjDvYSFqsyhRzNCTsEzsDhb/NL7qnBw=="),
}


def go_tool():
    local = CACHE / "go" / "bin" / ("go.exe" if os.name == "nt" else "go")
    go = os.environ.get("GO_BIN") or (str(local) if local.exists() else shutil.which("go"))
    if not go:
        raise SystemExit("请安装 Go，或将 GO_BIN 设为 go 可执行文件的绝对路径。")
    return go


def tok_binary(platform, digest, destination):
    archive = CACHE / f"cli-{platform}-{TOKSCALE}.tgz"
    expected = base64.b64decode(digest, validate=True)
    if not archive.is_file():
        url = f"https://registry.npmjs.org/@tokscale/cli-{platform}/-/{archive.name}"
        with tempfile.TemporaryDirectory(dir=CACHE) as folder:
            download = Path(folder) / archive.name
            subprocess.run(["curl", "-fsSL", "--proto", "=https", "--max-time", "300",
                            "--retry", "2", "-o", download, url], check=True)
            if hashlib.sha512(download.read_bytes()).digest() != expected:
                raise ValueError(f"下载校验失败 {archive.name}")
            download.replace(archive)
    if hashlib.sha512(archive.read_bytes()).digest() != expected:
        raise ValueError(f"缓存校验失败，请移走损坏的文件 {archive}")
    with tarfile.open(archive, "r:gz") as package:
        # The optional arm64 Foundation Models dylib is unused by usage reports.
        entry = package.getmember("package/bin/" + destination.name)
        if not entry.isfile():
            raise ValueError(f"未找到可执行文件 {entry.name}")
        with package.extractfile(entry) as src, destination.open("wb") as dst:
            shutil.copyfileobj(src, dst)
    destination.chmod(0o755)


def verify_pe(path, subsystem):
    with path.open("rb") as f:
        if f.read(2) != b"MZ":
            raise ValueError(f"无效的可执行文件 {path}")
        f.seek(60)
        f.seek(struct.unpack("<I", f.read(4))[0])
        header = f.read(24 + 70)
        if (header[:6] != b"PE\x00\x00\x64\x86" or
                struct.unpack_from("<H", header, 24 + 68)[0] != subsystem):
            raise ValueError(f"Windows x64 或子系统类型不符 {path}")


def mac_bundle(bundle, arch):
    info = {
        "CFBundleIdentifier": "local.ai-usage-receipt.desktop",
        "CFBundleName": TITLE,
        "CFBundleDisplayName": TITLE,
        "CFBundleExecutable": "ai-usage-receipt",
        "CFBundlePackageType": "APPL",
        "CFBundleShortVersionString": VERSION,
        "CFBundleVersion": VERSION,
        "CFBundleInfoDictionaryVersion": "6.0",
        "LSMinimumSystemVersion": "13.0",
        "NSHighResolutionCapable": True,
    }
    resources = bundle / "Contents" / "Resources"
    icon = ROOT / "packaging" / "receipt.icns"
    if icon.is_file():
        shutil.copyfile(icon, resources / icon.name)
        info["CFBundleIconFile"] = icon.name
    plist = bundle / "Contents" / "Info.plist"
    plist.write_bytes(plistlib.dumps(info))
    subprocess.run(["plutil", "-lint", plist], check=True)
    executables = bundle / "Contents" / "MacOS"
    linked = subprocess.check_output(["otool", "-L", executables / "ai-usage-receipt"])
    if b"AppKit.framework" not in linked or b"WebKit.framework" not in linked:
        raise ValueError("Mac 包缺少独立窗口支持")
    cpu = "x86_64" if arch == "amd64" else "arm64"
    for name in ("tokscale", "ai-usage-receipt"):
        subprocess.run(["lipo", executables / name, "-verify_arch", cpu], check=True)
    for path in (executables / "tokscale", bundle):
        subprocess.run(["codesign", "--force", "--sign", "-", "--timestamp=none", path], check=True)
    subprocess.run(["codesign", "--verify", "--deep", "--strict", bundle], check=True)


def zip_folder(folder, path):
    # Include files only from this fresh staging directory, with stable timestamps.
    with zipfile.ZipFile(path, mode="w") as archive:
        for item in sorted(folder.rglob("*")):
            if not item.is_file():
                continue
            info = zipfile.ZipInfo(item.relative_to(folder.parent).as_posix())
            info.create_system = 3
            mode = 0o100755 if item.stat().st_mode & 0o111 else 0o100644
            info.external_attr = mode << 16
            archive.writestr(info, item.read_bytes(), zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(path) as archive:
        bad = archive.testzip()
        if bad:
            raise ValueError(f"压缩包损坏 {bad}")


def package(target):
    label, system, arch, npm, digest = TARGETS[target]
    mac = system == "darwin"
    if mac and sys.platform != "darwin":
        raise SystemExit("Mac 版本需要在 macOS 上构建。仅构建 Windows 版本时使用 windows-x64 参数。")
    name = f"AI-Receipt-{label}"
    CACHE.mkdir(parents=True, exist_ok=True)
    DIST.mkdir(exist_ok=True)
    go = go_tool()
    env = dict(os.environ, CGO_ENABLED="1" if mac else "0", GOOS=system, GOARCH=arch,
               GOWORK="off", GOTOOLCHAIN="local", GOCACHE=str(CACHE / "gocache"))
    if mac:
        env.update(CC="clang", MACOSX_DEPLOYMENT_TARGET="13.0")
    go_root = Path(subprocess.check_output([go, "env", "GOROOT"], cwd=ROOT, env=env, text=True).strip())
    with tempfile.TemporaryDirectory(dir=CACHE) as tmp:
        stage = Path(tmp) / name
        bundle = stage / (TITLE + ".app")
        binaries = bundle / "Contents" / "MacOS" if mac else stage
        resources = bundle / "Contents" / "Resources" if mac else stage
        binaries.mkdir(parents=True)
        resources.mkdir(parents=True, exist_ok=True)
        launcher = binaries / ("ai-usage-receipt" if mac else TITLE + ".exe")
        engine = binaries / ("tokscale" if mac else "tokscale.exe")
        tok_binary(npm, digest, engine)
        flags = "-s -w" + ("" if mac else " -H=windowsgui")
        subprocess.run([go, "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags", flags,
                        "-o", launcher, "."], cwd=ROOT, env=env, check=True)

        shutil.copyfile(go_root / "LICENSE", resources / "Go-LICENSE.txt")
        shutil.copyfile(ROOT / "packaging" / "Tokscale-LICENSE.txt", resources / "Tokscale-LICENSE.txt")
        if (ROOT / "LICENSE").is_file():
            shutil.copyfile(ROOT / "LICENSE", resources / "LICENSE.txt")
        if mac:
            mac_bundle(bundle, arch)
            launch = "双击「AI 消费小票.app」。此版本采用本地临时签名，未经 Apple 公证。"
        else:
            verify_pe(launcher, 2)  # Windows GUI
            verify_pe(engine, 3)    # Windows console
            shutil.copyfile(ROOT / "packaging" / "Windows-LICENSES.txt", resources / "Windows-LICENSES.txt")
            launch = (
                "双击「AI 消费小票.exe」。请保留同目录的 tokscale.exe，勿单独运行它。此版本未签名。\n"
                "若系统提示缺少 VCRUNTIME140.dll，请从微软官网下载 Visual C++ v14 运行库的 X64 版，"
                "安装后重新启动小票。\nhttps://learn.microsoft.com/zh-cn/cpp/windows/latest-supported-vc-redist\n"
            )
        usage = (
            "小票会在独立应用窗口中打开。再次双击可唤回窗口。关闭窗口会退出应用。\n"
            "按 ⌘R 重新扫描，按 ⌘S 选择 PNG 保存位置。\n"
            if mac else
            "小票在独立窗口中打开。若系统缺少 WebView2 Runtime，请从微软安装。\n"
            "https://developer.microsoft.com/microsoft-edge/webview2/\n"
            "Windows 窗口组件许可见 Windows-LICENSES.txt。\n"
        )
        guide = (
            f"{TITLE}  {VERSION}  ·  {label}\n\n"
            f"请先完整解压，再{launch}\n"
            f"{usage}"
            "第一次扫描需要一些时间。后续打开会先展示上次成功的本机用量汇总，后台更新期间可以导出。\n"
            "打开期间每 30 秒检查变化。私有解析缓存可能含路径和会话标题，可在「核对明细」底部清除缓存。\n"
            "统计范围取决于电脑上保留的用量记录。API 折算金额仅供参考，实际扣款以账单为准。\n"
            "分享前请确认图片中显示的金额与用量。无需安装 Python、Go 或其他工具。\n\n"
            f"内含 Tokscale CLI {TOKSCALE}  https://github.com/junhoyeo/tokscale\n"
            "第三方许可见 Tokscale-LICENSE.txt 与 Go-LICENSE.txt。\n"
        )
        (stage / "使用说明.txt").write_text(guide, encoding="utf-8-sig")
        archive = Path(tmp) / f"{name}.zip"
        zip_folder(stage, archive)
        checksum = hashlib.sha256(archive.read_bytes()).hexdigest()
        archive.replace(DIST / archive.name)
        print(f"{checksum}  {archive.name}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("targets", nargs="*", metavar="TARGET", help=", ".join(TARGETS))
    args = parser.parse_args()
    if any(target not in TARGETS for target in args.targets):
        parser.error("可选目标 " + ", ".join(TARGETS))
    for key in args.targets or TARGETS:
        package(key)
