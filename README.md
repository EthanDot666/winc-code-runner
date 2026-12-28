# Winc Code Runner

面向 **Winc 0.4.0 正式版** 的轻量、原生、多语言文件运行器。直接使用 Winc 的工具栏、右键菜单、原生选择菜单和终端，不嵌入 WebView、Electron，也不要求独立常驻运行环境。Scala 的特殊策略继续使用纯 **sbt runMain**，不依赖 Metals 或 Scala CLI。

## 安装 / Installation

从 Release 下载 `winc-code-runner-0.3.0.zip`，在 Winc 设置 → 插件 → 从 ZIP 安装。支持 Windows x64 与 Linux x64；外部编译器、解释器和 sbt 由用户自行安装并在 PATH 可见。插件不会下载工具，也不会随文件打开自动执行源代码。

原插件 `dot.sbt-file-run` 的内部 ID **刻意保留**，可原位更新 0.2.0，原有 sbt 子项目、参数、终端选择、UTF-8 设置保持原 key；显示名改为 Winc Code Runner，仓库名为 winc-code-runner。关闭旧的额外 Scala 运行插件可避免工具栏重复。安装时 Winc 会要求进程和文件权限，因为实际执行用户选择的语言工具并保存/读取源文件；权限不等于沙箱，**只运行你信任的代码与自定义命令**。

## 使用

- **Run**：自动根据后缀选择模板并运行，或按设置固定模板。
- **Run + Args**：此次运行独立输入参数，不改变默认参数。含空格参数用双引号包裹，如 `--name "My Design" --xlen 64`。
- **Run with Template / 模板**：弹出 Winc 原生列表，一次选择本次运行模板，无须编辑 JSON。也可在设置中将「默认运行模板」下拉框固定为某个模板。
- **Run Selected Script**：右键选区，运行当前主选区的独立脚本片段（Python、JavaScript、Ruby、PHP、Lua、Bash、PowerShell；最多 8192 UTF-8 字节）。按编辑器内存快照运行，不保存源文件，临时脚本运行完成即清理；片段不会自动补充 import、上下文或缩进，不用于 C/C++、Scala sbt 等整项目编译。PHP 片段需适合独立 PHP 文件。
- **Show sbt Main Classes**：Scala 文件的右键菜单，与 `show Compile / discoveredMainClasses` 一样。
- 通过 Winc 的「主进程 action」原生启动程序，支持自行绑定快捷键；默认不占用 Vim 或编辑器快捷键。

## 内置模板

默认 Auto 识别后缀；优先匹配用户明确配置的扩展名，再使用语言内置模板。若未检测到特定扩展，提示选择模板或配置执行器，不猜测命令。

| 模板 | 后缀 | 默认动作 / 需要工具 |
|---|---|---|
| Scala · sbt | .scala | 工作区内有 build.sbt 时 Auto 优先，`sbt ... / runMain mainClass args` |
| Scala · Scala CLI | .scala / .sc | 非 sbt Scala 文件的 Auto 选项，也可显式选择 `scala-cli run file -- args` |
| Python | .py/.pyw | Windows python，Linux python3，兼容可用的 Python 启动器 |
| JavaScript | .js/.mjs/.cjs | node |
| TypeScript | .ts/.mts/.cts | tsx（需已有工具） |
| C | .c | gcc -std=c17 编译临时可执行程序，再运行 |
| C++ | .cpp/.cc/.cxx | g++ -std=c++17 编译临时可执行程序，再运行 |
| Java | .java | JDK 11+ 的 java 源文件模式 |
| Go | .go | go run 单个文件 |
| Rust | .rs | rustc 编译临时程序，再运行 |
| Ruby/PHP/Lua | .rb/.php/.lua | ruby/php/lua |
| Bash | .sh/.bash | bash |
| PowerShell | .ps1 | pwsh 或 Windows powershell.exe（不修改执行策略） |
| Custom | 任何 | 自定义执行器 |

C/C++/Rust 默认只处理单源文件，复杂项目仍使用对应构建系统或多步骤自定义模板。正常退出自动清理临时目录，编译失败不运行旧文件，强制终止可能留下系统临时目录。Java source-file 模式不替代 Maven/Gradle。Windows .cmd/.bat 非 sbt 通用执行器不直接拼 shell，建议使用本机 exe 或显式配置安全的脚本解释器。

## Scala：纯 sbt 特殊模板

在「Scala 执行策略」中选 Auto、Pure sbt runMain 或 Scala CLI。Auto 在当前工作区中寻找文件所属的最近 build.sbt；原有 Scala/sbt 项目继续自动获得行级 **Run** 与 **Run + Args** 标记。点击某个入口运行该入口；当前文件只有一个入口时顶部 Run 直接运行，有多个入口时出现原生 Windows 选择菜单（或可配置终端编号）。支持 Scala 顶层 object extends App、object 中标准 main(args: Array[String])；不是完整 Scala 编译器，不承诺所有宏/复杂语法、Scala 3 @main；实际编译仍由 sbt 完成。切换为 Scala CLI 或其他模板会关闭 sbt 标记。可用配置包括 sbt 子工程 ID、默认主程序参数、临时 Windows UTF-8、终端选择。测试源目录自动切换 Test / runMain。行级标记带源版本摘要，实际保存后若内容已改变，明确拒绝旧入口。

## 自定义执行器

插件设置 → 「自定义执行器 JSON」是扩展名（小写且无点）到一组**参数数组**的映射。例如：

```json
{
  "py": [["python", "-u", "${file}", "${args}"]],
  "cpp": [
    ["clang++", "-std=c++23", "-O2", "${file}", "-o", "${output}"],
    ["${output}", "${args}"]
  ],
  "v": [["iverilog", "-o", "${output}", "${file}"], ["vvp", "${output}", "${args}"]]
}
```

`${file}` 当前执行文件，`${original}` 原源文件，`${dir}` 源文件目录，`${name}` 文件名，`${stem}` 无后缀文件名，`${workspace}` 工作区根目录，`${cwd}` 运行目录，`${output}` 本次安全临时输出路径，`${args}` 追加默认/临时主程序参数（必须作为单独数组元素）。所有值均作为原生 argv，不自动拼接 shell 命令；只做一次占位符替换。可定义 `"*"` 作为未知后缀回退。若手动选固定语言模板，则该次运行覆盖自定义映射。设置支持通用命令工作目录：源文件目录（默认）、工作区根目录、手工选择现有目录。sbt 始终在 build.sbt 所在目录运行。

## 实现与测试

- Winc 0.4.0 官方稳定版 schema / JSON-RPC；`winc/action`、`winc/showPick`、`winc/showInput`、`winc/getEditor`、`winc/openTerminal`；Scala 继续用 documentSnapshots、setDecorations 和 decorationClicked。
- Go 标准库原生 helper；仅订阅 *.scala 文档，其他语言通过按需触发的原生 action；无 WebView，没有后台语言服务器。正常退出会释放原生终端资源。
- Go 单元测试、旧版 sbt 行标记协议回归（模拟 sbt）和实跑 Python、Node、GCC/G++、Go、Java、自定义 argv、选区、编译失败停止已通过 Linux 测试；Windows x64 交叉编译与 Winc 0.4.0 CLI 检查/打包通过。当前云端不能验证真实 Windows Winc GUI、Windows 弹出多选菜单及子进程实际运行；其他已列模板需要用户安装相应工具后验证，不把未测试模板描述为已验证。
- 之前 0.2.0 已真正运行公开 SpinalTemplateSbt 的 Verilog/VHDL 入口，当前复用原 sbt 扫描与执行代码并重新跑协议回归；本轮没重新运行真正的 sbt（当前测试环境没有 sbt）。

参考： [Winc v0.4.0](https://github.com/DEEIX-AI/Winc/tree/v0.4.0) · [Code Runner](https://github.com/formulahendry/vscode-code-runner)（仅参考使用方式和配置概念，独立实现，非原扩展移植）。

**许可证**：本项目新版本使用 MITNC-1.0（MIT + NO CLAUDE，`LicenseRef-MITNC-1.0`），详细条款见 [LICENSE](LICENSE)。这是源码可用许可证，不是 OSI 认可的开源许可证；v0.2.0 历史 MIT 许可及此前获得的权利保持不变。Author: Ethan Dot。
