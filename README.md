<h1 align="center"><img src="docs/images/icon.svg" width="48" height="48" align="absmiddle" alt=""> AI 消费小票</h1>

<p align="center">
  <strong>把 Token 用量和 API 估价印成小票</strong><br>
  离线统计 Codex、Claude Code 等 27 种工具<br>
  <sub>macOS · Windows · 简体中文 · MIT</sub>
</p>

<p align="center">
  <a href="#快速开始"><strong>快速开始</strong></a> ·
  <a href="docs/demo.html">离线样例</a> ·
  <a href="#小票样式">小票样式</a> ·
  <a href="#english">English</a>
</p>

<p align="center">
  <a href="docs/images/preview.jpg">
    <picture>
      <source media="(max-width: 600px)" srcset="docs/images/preview.jpg">
      <img src="docs/images/hero.jpg" alt="AI 消费小票界面，模拟账单展示了 30 天的 Token 用量、人民币估价和每日趋势" width="100%">
    </picture>
  </a>
</p>

**先试一张。** 在 [demo.html](docs/demo.html) 文件页点 **Download raw file**，用浏览器打开即可换票面、调汇率、导出 PNG。样例只含模拟数据。

## 快速开始

要统计自己的用量，请完整解压对应的应用包。如果拿到的是源码 ZIP，请先[构建应用](#从源码构建)。

| 电脑 | 直接下载最新版（ZIP） |
| --- | --- |
| Mac M 系列 | [下载 Apple 芯片版](https://github.com/wycoding/ai-usage-receipt/releases/latest/download/AI-Receipt-macOS-AppleSilicon.zip) |
| Intel Mac | [下载 Intel 版](https://github.com/wycoding/ai-usage-receipt/releases/latest/download/AI-Receipt-macOS-Intel.zip) |
| Windows x64 | [下载 Windows x64 版](https://github.com/wycoding/ai-usage-receipt/releases/latest/download/AI-Receipt-Windows-x64.zip) |

1. **打开应用。** Mac 双击 `AI 消费小票.app`，Windows 双击 `AI 消费小票.exe` 并保留同目录的 `tokscale.exe`。两端默认都在独立窗口中打开。首次扫描可能需要几十秒，以后打开先显示上次账单，后台自动更新。
2. **选账期。** 选择「近 30 天」或自然月。点击「核对明细」，查看各工具和模型的用量、每日汇总和未计价项。
3. **保存小票。** 选好票面和尺寸，点击「保存 PNG」或「复制图片」。长图会完整导出，滚动位置不影响结果。

> **小票上的金额是 API 估价。** 如果想和实际开销比较，可在「订阅对比与汇率」填写同一账期的订阅实付。手填金额会出现在图片上，分享前可清空。

<details>
<summary>系统要求与启动问题</summary>

- 应用包自带统计引擎，无需安装 Python、Go 或其他工具，也无需注册或填写 API Key。
- Mac 需要 macOS 13 或更高版本。可在「关于本机」查看芯片。当前 Mac 包仅有本地签名，未经 Apple 公证，Windows 包未签名，系统可能提示或阻止运行。本次在 Intel Mac（macOS 15.8.3）完成真机验证。Apple 芯片和 Windows x64 版本仅完成构建检查。
- Windows 窗口使用 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)，如提示缺失请安装 Evergreen 运行时。如果提示缺少 `VCRUNTIME140.dll`，请安装[微软 Visual C++ x64 运行库](https://learn.microsoft.com/zh-cn/cpp/windows/latest-supported-vc-redist)。
- Mac 可以点「重扫」或按 ⌘R 更新用量，按 ⌘S 选择 PNG 的保存位置。再次双击应用会唤回已有窗口。关闭窗口或按 ⌘Q 即退出，下次打开时重新扫描。
- Windows 再次启动会尝试唤回已有窗口。窗口关闭时本机服务随之结束。手动指定 `--browser` 可使用默认浏览器，这种模式下本机服务在半小时后退出。

</details>

## 小票样式

从左到右依次是热敏纸、便利店、大超市和复古票。下面是同一张模拟账单的 4:5 分享图，点击可放大。

<p align="center">
  <a href="docs/images/paper.jpg"><img src="docs/images/paper.jpg" alt="热敏纸，黑字与暖白纸面" width="23%"></a>
  <a href="docs/images/mart.jpg"><img src="docs/images/mart.jpg" alt="便利店，深绿色店招和橙色细线" width="23%"></a>
  <a href="docs/images/market.jpg"><img src="docs/images/market.jpg" alt="大超市，红色标题和金黄背景" width="23%"></a>
  <a href="docs/images/retro.jpg"><img src="docs/images/retro.jpg" alt="复古票，双线边框和牛皮纸色票面" width="23%"></a>
</p>

| 样例 | 内容 | PNG 尺寸 |
| --- | --- | --- |
| [长图](docs/images/long.jpg) | 各工具和模型的用量与费用明细 | 宽 1120 px，高度自适应 |
| [4:5](docs/images/mart.jpg) | 每日趋势、用量最高日和常用模型 | 1080 × 1350 |
| [9:16](docs/images/story.jpg) | 竖屏展示用量前三的工具 | 1080 × 1920 |
| [1:1](docs/images/square.jpg) | 金额、总量和活跃天数 | 1080 × 1080 |

## 数据与隐私

桌面版通过随包的 [Tokscale CLI](https://github.com/junhoyeo/tokscale) 4.26.1 离线读取各工具保存在本机的日志和数据库。支持 Gemini CLI、WorkBuddy、OpenCode、Kimi Code、CodeBuddy、Qwen Code、ZCode、Cline、Roo Code、Hermes、OpenClaw、Goose 等。完整清单见 [scan.go](scan.go) 中的 `clients`。

**数据会传到哪里？** Mac 应用通过系统 WebKit 显示小票，默认不监听端口。Windows 窗口用 WebView2 加载本机页面，和可选的浏览器模式一样，只监听 `127.0.0.1` 的随机端口。日志在本机处理，程序不上传账单，也不需要登录。

**上次的数据保存在哪里？** 正常扫描成功后，用量汇总保存在当前系统用户的缓存目录。Mac 为 `~/Library/Caches/AI-Usage-Receipt/usage-v1.json`，Windows 为 `%LOCALAPPDATA%\AI-Usage-Receipt\usage-v1.json`。文件包含统计时间、工具、模型、按日用量、估价和统计提示，不含原始对话、项目路径、凭据或手填订阅金额。退出应用后可以删除它，下次打开会重新等待扫描。指定其他 `--home`、自定义引擎、导出 HTML 和离线样例均不读写该缓存。

**更新时可以导出吗？** 可以。后台刷新期间显示上次统计时间，导出的是当前可见的账单。想要最新数据可等「后台更新中」消失。若扫描失败或没有读到记录，应用会提示并保留原账单，可点击「重扫」。

**为什么有些用量没显示？** 只能统计当前电脑保留、可读取且带有用量计数的记录。网页聊天、云端任务和已清理的历史可能缺失。没有记录的日期无法判断是否使用过 AI。

**哪些文件可以发给朋友？** 想晒账单就发检查过的 PNG，想让朋友统计自己的用量就发对应平台的应用 ZIP。个人 HTML 快照包含多个账期的历史数据，请自行保管。上方的 [离线样例](docs/demo.html) 只含演示数据。

### 这笔钱是怎么算的

[近 30 天模拟长票](docs/images/long.jpg)共 **489,583,614 Token**。其中 OpenCode 使用本地模型的 **8,296,404 Token** 没有对应单价，只计入用量。其余 **481,287,210 Token** 按演示费率折算，合计 **¥2,003.36**。

- **用量**包含普通输入、缓存读取、缓存写入和输出。推理只合入输出一次。缓存命中率为缓存读取量占全部输入的比例。
- **估价**只采用引擎返回的、有对应型号的正数美元费用。缺价、型号无法确认或费用为零的记录单列。引擎标记为部分或混合计价的记录单独显示，仅累计已知金额。这些记录中缺价的 Token 无法精确拆分，不计入完全未计价的数量。先汇总美元再折算人民币，逐行取整后相加可能相差几分钱。
- **汇率**默认使用 2026-12-18 的快照，1 美元折合 6.70595023 元。可在页面手动修改，和订阅金额一样仅保留在当前页面。

<details>
<summary>如何划分日期、连续使用天数和深夜记录？</summary>

近 30 天包含今天，当月截至生成日。用量和金额来自 `tokscale graph --offline`，沿用引擎的去重规则和本机时区。跨午夜的调用可能与按响应完成时刻划日的结果不同，可合并相邻两天核对。

有正用量的日期计为活跃日。连续天数从期末向前数，遇到无用量或缺记录的日期停止，最多计至本期第一天。活跃日均等于已计价金额除以活跃天数。峰值和常用模型均按 Token 量排名。

深夜记录来自 `tokscale hourly --json --offline` 在当地时间 00:00 至 04:59 的消息计数，只用于展示，不重复计入总量，也不能据此推算 API 请求次数或错误率。

</details>

## 从源码构建

在项目根目录运行对应的命令。需要 Go 1.23+、Python 3.8+ 和 curl。首次构建会从 npm 下载固定版本的 Tokscale 并校验 SHA-512，Windows 目标还会下载 `go.sum` 锁定的 WebView2 依赖。构建 Mac 包需要 macOS 和命令行开发工具。

```sh
python3 scripts/package.py mac-arm64     # Mac M 系列
python3 scripts/package.py mac-intel     # Intel Mac
python3 scripts/package.py windows-x64   # Windows x64
```

构建产物位于 `dist/`。在 Mac 上省略目标可一次构建全部三个版本。Windows 若只安装了 Python 启动器，可将 `python3` 换成 `py -3`。

<details>
<summary>本地调试、测试和更新价格</summary>

在 Mac 上构建后，可用解压出的引擎调试。以下以 Intel Mac 为例，M 系列请将两处 `Intel` 换成 `AppleSilicon`。

```sh
mkdir -p .build/debug output
ditto -xk dist/AI-Receipt-macOS-Intel.zip .build/debug
engine="$PWD/.build/debug/AI-Receipt-macOS-Intel/AI 消费小票.app/Contents/MacOS/tokscale"
go run . --engine "$engine" --no-open
```

Mac 上省略 `--no-open` 即可调试独立窗口（需启用 cgo）。`--browser` 主动打开默认浏览器，`--no-open` 只打印临时地址，按 Ctrl+C 退出。可用 `--home` 指向隔离的测试目录，或用 `--output output/personal.html` 生成个人快照。

```sh
go test ./...
node --test web/test-aggregate.cjs    # 需要 Node.js
python3 scripts/demo.py               # 由 web/ 重新生成离线样例
python3 scripts/demo.py --check       # 检查样例是否同步
python3 scripts/source.py             # 生成源码包和校验和
python3 scripts/source.py --preview dist/github/ai-usage-receipt
```

个人 HTML 请放在已忽略的 `output/` 目录。修改前端后重新生成样例，票面变化时同步更新样图。

`--preview` 按源码包的文件清单额外生成一份独立目录。目标路径须尚未使用，避免覆盖已有改动。

[离线费率](rates/)取自 2026-12-19 的 LiteLLM、models.dev 和 OpenRouter 公开目录缓存，单位为美元 / Token。运行 `python3 scripts/catalog.py` 可从本机已更新的 Tokscale 缓存提取费率。校对来源日期、界面与说明后重新构建。默认汇率快照取自公开的 [currency-api](https://github.com/fawazahmed0/exchange-api)。

</details>

## English

**AI Usage Receipt** is an offline token usage tracker and API cost estimator for macOS and Windows. It reads local logs from 27 AI coding tools including Claude Code, Codex, OpenCode and Gemini CLI. Compare estimates with subscription payments and export a PNG receipt for the last 30 days or a calendar month. The interface is in Simplified Chinese. No account or API key is required.

Download the [standalone demo](docs/demo.html) and open it in a browser to try synthetic data. See [llms.txt](llms.txt) for a concise project overview.

## 许可

本项目采用 [MIT 许可](LICENSE)。分发包附带 [Tokscale CLI 许可](packaging/Tokscale-LICENSE.txt) 和 Go 许可。Windows 版另附 [WebView2 窗口组件及相关依赖许可](packaging/Windows-LICENSES.txt)。
