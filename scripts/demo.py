"""Render a standalone, synthetic-only demo from the desktop sources."""
import argparse
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "web"
META = """<title>AI 消费小票 · 离线样例（AI Usage Receipt Demo）</title>
<meta name="description" content="AI 消费小票离线样例：用合成数据展示 Claude Code、Codex、Gemini CLI 等 AI 编程工具的 Token 用量、API 费用估算与四种小票样式，可导出 PNG。">
<meta name="robots" content="index, follow, max-snippet:-1, max-image-preview:large">
<meta property="og:title" content="AI 消费小票 · 离线样例（AI Usage Receipt Demo）">
<meta property="og:description" content="用合成数据体验 AI 编程工具 Token 用量统计、API 费用估算与小票 PNG 导出。">
<meta property="og:type" content="website">
<meta name="twitter:card" content="summary">
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"SoftwareApplication","name":"AI 消费小票","alternateName":"AI Usage Receipt","applicationCategory":"UtilitiesApplication","operatingSystem":"macOS 13+, Windows x64","description":"离线读取本机 AI 编程工具日志和数据库，统计 Token 用量并估算 API 费用，导出可分享的小票 PNG。","offers":{"@type":"Offer","price":"0","priceCurrency":"USD"},"license":"https://opensource.org/licenses/MIT","featureList":["AI usage tracking","Token usage breakdown","API cost estimation","Subscription comparison","PNG receipt export"]}
</script>"""


def render():
    html = (WEB / "desktop.html").read_text(encoding="utf-8")
    html = html.replace("<title>AI 消费小票</title>", META)
    html = html.replace("connect-src 'self'", "connect-src 'none'")
    html = html.replace("正在整理本机用量", "正在生成模拟账单").replace(
        "正在读取本地记录，首次扫描可能需要几十秒。<br>账单只在这台电脑上生成。", "只使用模拟数据，不读取本机记录。")
    html = html.replace("/* scan */", "true").replace("/* previous */", "null")
    for name in ("aggregate.js", "paper.js", "desktop.js"):
        code = (WEB / name).read_text(encoding="utf-8")
        if name == "desktop.js":
            code, marker, _ = code.partition("// HTML exports are immutable.")
            code, removed = re.subn(r"// BEGIN LIVE SCAN.*?// END LIVE SCAN", "", code, flags=re.S)
            if not marker or removed != 2:
                raise ValueError("Check live scanner boundaries")
            code = code.replace("window.webkit?.messageHandlers?.receipt", "null")
            code += "start(demoData(),true);"
        slot = "/* " + name + " */"
        if html.count(slot) != 1:
            raise ValueError("Missing template slot " + slot)
        html = html.replace(slot, code)
    if "fetch(" in html or 'action:"scan"' in html or "connect-src 'none'" not in html:
        raise ValueError("Demo must not scan")
    return html.encode("utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output = ROOT / "docs" / "demo.html"
    content = render()
    if args.check:
        if not output.exists() or output.read_text(encoding="utf-8") != content.decode("utf-8"):
            raise SystemExit("Run python3 scripts/demo.py to refresh docs/demo.html")
    else:
        output.write_bytes(content)
