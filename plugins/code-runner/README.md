# Winc Code Runner

面向 **Winc 0.4.0 正式版** 的轻量、原生、多语言文件运行器。直接使用 Winc 的工具栏、右键菜单、原生选择菜单和终端，不嵌入 WebView、Electron，也不要求独立常驻运行环境。Scala 的特殊策略继续使用纯 **sbt runMain**，不依赖 Metals 或 Scala CLI。

## 安装 / Installation

从 Release 下载 `winc-code-runner-0.19.0.zip`，在 Winc 设置 → 插件 → 从 ZIP 安装。支持 Windows x64 与 Linux x64；外部编译器、解释器和 sbt 由用户自行安装并在 PATH 可见。插件不会下载工具，也不会随文件打开自动执行源代码。

原插件 `dot.sbt-file-run` 的内部 ID **刻意保留**，可原位更新 0.2.0，原有 sbt 子项目、参数、终端选择、UTF-8 设置保持原 key；显示名改为 Winc Code Runner，仓库名为 winc-code-runner。关闭旧的额外 Scala 运行插件可避免工具栏重复。安装时 Winc 会要求进程和文件权限，因为实际执行用户选择的语言工具并保存/读取源文件；权限不等于沙箱，**只运行你信任的代码与自定义命令**。

## 快速使用（0.19.0 / 1.0 验收候选）

默认工具栏只有 **Run** 和 **Stop**。右键源文件或标签可运行、带参数运行；选中独立脚本片段后使用选区菜单中的 Run Selected Script。默认 Auto 按文件扩展名选语言，Scala 新默认是纯 sbt，使用所选 sbt/JDK 路径或系统已有工具。不在 sbt 工程时明确提示；独立 Scala 文件可在 Scala 策略选择 Scala CLI 或显式 Auto（只使用已有工具，不自动安装）。

打开设置中的「高级设置和菜单」可恢复原有高级右键菜单和设置（项目任务、命名模板、历史、预览、诊断等）。隐藏不清除既有设置、不禁用用户已有配置，也不改变原命令 ID；既有明确保存的 Scala Auto 和 Scala CLI 保持原行为。切换此开关本身不改变实际运行配置。

以下为完整兼容功能说明，其中模板选择、项目任务、历史、预览、诊断菜单等需开启高级开关。

- **Run**：自动根据后缀选择模板并运行，或按设置固定模板。
- **Run + Args**（右键）：此次运行独立输入主程序参数，不改变默认参数。含空格参数用双引号包裹，如 `--name "My Design" --xlen 64`。
- **Run Template + Args / 模板及本次参数**（右键）：先选择任意内置或命名模板，再输入此次主程序参数，初值为选定模板自己的默认参数。
- **Preview Template + Args / 预览模板及本次参数**（右键）：同样选择模板及临时参数，但只显示实际计划，确认、关闭、取消均不会启动工具。
- **Run with Template / 模板**（高级右键）：弹出 Winc 原生列表，一次选择本次运行模板，无须编辑 JSON。也可在设置中将「默认运行模板」下拉框固定为某个模板。
- **Run Selected Script**：右键选区，运行当前主选区的独立脚本片段（Python、JavaScript、Ruby、PHP、Lua、Bash、PowerShell；最多 8192 UTF-8 字节）。按编辑器内存快照运行，不保存源文件，临时脚本运行完成即清理；片段不会自动补充 import、上下文或缩进，不用于 C/C++、Scala sbt 等整项目编译。PHP 片段需适合独立 PHP 文件。
- **项目 ▾ / Run Project**：从当前源文件/目录向工作区根目录查找构建文件，弹出项目任务选择器。
- **停止 / Stop**：只停止本插件当前拥有的 Winc 原生终端。有多个活动运行时选择要停止的那一个。
- **再运行 / Rerun**：重复本次插件会话最后一次运行记录的模板及参数；普通文件使用最新保存内容，Scala 行级入口仍做摘要校验，选中脚本则是之前选区快照。上一次尚在运行时不会重复启动；切换工作区或改设置后清除历史。
- **历史 ▾ / History**：会话内最多 20 条、总预算 256 KiB 的最近启动尝试记录（含终端退出码及观察到的耗时，**不保存到磁盘**）；选择任意旧记录重跑原模板及参数。切换工作区、修改插件设置或显式「清空运行历史」会清除记录；正在运行的终端仍由插件安全管理。
- **错误定位**（右键菜单）：启用可选「捕获失败运行的文件诊断」后，读取最新失败的受支持运行末尾最多 128 KiB 终端输出，提取文件/行/列与错误摘要。自动写入 Winc 原生 Problems，同时右键可用原生列表明确选择跳转，不会在失败时自动打开文件。
- **探测本机工具**（右键菜单）：检查 PATH 是否能找到解释器、编译器及项目工具，可查看实际路径；不运行版本检测命令或安装工具，发现工具不等于其运行环境完整。0.8.0 还逐项展示语言覆盖、命名模板和自定义扩展中的每个执行步骤、实际路径、配置错误；AVAILABLE 仅指路径探测通过，GENERATED 表示前一步应生成临时输出，DEFERRED 表示需具体源文件，UNSUPPORTED 表示通用 Windows 批处理不支持，MISSING 表示工具未找到。仅读取显式设置、PATH 和工作区内已有构建标记/脚本路径，不启动任何工具或 wrapper。错误项独立报告；有效命名模板和语言覆盖不因另一项的错误而隐藏。
- **Show sbt Main Classes**：Scala 文件的右键菜单，与 `show Compile / discoveredMainClasses` 一样。
- 通过 Winc 的「主进程 action」原生启动程序，支持自行绑定快捷键；默认不占用 Vim 或编辑器快捷键。

### Python（Windows / Conda 和虚拟环境）

新启动 Winc 从已激活的环境真正继承的 `VIRTUAL_ENV` 优先于 `CONDA_PREFIX`，随后按其 PATH 目录顺序查找 Python。自动查找不会执行探测命令、扫描安装目录或更改 PATH。Windows App Installer 的 Store 跳转占位与真正安装的 Store Python 都可能是零字节 AppExecLink；仅认可已知安装的 Store Python runtime 元数据，无法明确识别的别名（包含安装管理器）不自动运行。普通已安装可执行文件不受此限制。找不到时提示而不是启动 Store。

如果 Winc 没有继承你当前 shell 的环境（例如打开目录请求被转交给已经运行的 Winc），在你希望使用的 PowerShell/Conda 环境中运行 `python -c "import sys; print(sys.executable)"` 查找实际解释器。完全退出 Winc 后由该环境重新启动；或在插件设置打开「高级设置和菜单」，在「语言级运行设置 / Language overrides JSON」中使用实际路径，例如：

```json
{"python":{"tool":"D:/Miniconda3/python.exe"}}
```

显式配置始终优先并保持原样，不进行自动查找。预览、选区运行及历史重跑使用当次计划中的同一个解释器绝对路径；若终端和插件的环境不同，不会因此换成另一 Python。

## 按文件名 / 路径自动选模板（0.10.0）

在插件设置中的「文件匹配模板」填入有序 JSON 数组（最多 64 条、总计 32 KiB）。在 Auto 模式时，首条有效且匹配的规则确定该文件运行模板；也可指向命名模板，例如：

```json
[
  {"glob": "*.test.js", "template": "named:JS Test"},
  {"glob": "src/**/Special.scala", "template": "scala-cli"},
  {"glob": "./Makefile", "template": "named:Makefile"}
]
```

- 无斜杠的 glob 只匹配文件名（包括任意子目录）；`./` 开头或含斜杠的 glob 匹配工作区相对路径，`**` 作为整段表示零个或多个目录层级，`*` 与 `?` 只在一个路径段内匹配。Windows 的反斜杠会归一为正斜杠；Windows 忽略大小写，Linux 区分大小写。没有打开工作区时，只以当前文件目录为范围。绝对路径、`..`、空段不允许；不枚举文件，也不会自动执行。
- 优先级：**显式本次或默认固定模板 → Auto 首条有效文件规则 → 旧自定义扩展名 → 旧 Scala sbt/Scala CLI 及其他内置扩展名 → 通配自定义执行器**。若 Scala 文件有 build.sbt 且无有效明确规则覆盖，仍保持纯 sbt 的运行和行标记。注意宽泛 `**` 也可能明确覆盖 Scala，不希望改变 Scala 时不要写泛匹配。
- 规则可用内置模板 ID（不能是递归的 Auto）或 `named:名称`。无效规则跳过，避免损坏其他匹配与 sbt 默认行为。右键「探测本机工具」会分别报告每条配置错误、FIRST MATCH (Auto)、SHADOWED 或 READY；「Preview Run / Preview Template [+ Args]」明确显示实际选择原因及 argv。修改设置后 Scala 行标记刷新，旧运行历史按原逻辑清除。

## 内置模板

默认 Auto 识别后缀；优先匹配用户明确配置的扩展名，再使用语言内置模板。若未检测到特定扩展，提示选择模板或配置执行器，不猜测命令。

| 模板 | 后缀 | 默认动作 / 需要工具 |
|---|---|---|
| Scala · sbt | .scala | 新默认纯 sbt；显式 Auto 检测到 build.sbt 时优先，`sbt ... / runMain mainClass args` |
| Scala · Scala CLI | .scala / .sc | 非 sbt Scala 文件的显式 Auto 选项，也可显式选择 `scala-cli run file -- args` |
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

## 语言专属配置与命名模板（0.6.0）

不必为更换解释器或编译器重写整条命令。设置提供 C 的 gcc/clang、C++ 的 g++/clang++ 下拉选择，语言覆盖中的 tool 优先于下拉选择。其他语言可通过「语言级运行设置」JSON（内置模板 ID → tool、toolArgs、args、cwd、directory）独立配置：

```json
{
  "python": {"tool": "D:/Tools/Python/python.exe", "toolArgs": ["-X", "dev"], "args": "--verbose", "cwd": "project"},
  "cpp": {"tool": "clang++", "toolArgs": ["-std=c++23", "-O2", "-I${workspace}/include path"], "args": "64", "cwd": "file"},
  "java": {"toolArgs": ["-Xmx1024m", "-Dname=runtime value"], "args": "\"main value\"", "cwd": "project"}
}
```

tool 是一个可执行文件名或路径，不是 shell 命令。0.9.0 的 toolArgs 是一个独立原生 argv 数组（最多 64 个、总长度 4 KiB），加在源文件之前：C/C++/Rust 编译器参数、Python/Node/Java 的运行时参数、Go 或 Scala CLI 的 run 子命令参数；PowerShell 保持 -File 与文件名相邻。C/C++ 默认标准在前，指定的标准在后，因此 G++ 可用 -std=c++20 覆盖默认 C++17。toolArgs 支持文档中的路径占位符，但不能混入 `${args}`；只执行你信任的编译器/运行时 flags，不应填入令牌或密码（主程序及工具参数对系统进程和 Winc 可见）。编译器仍使用原临时输出路径，复杂多步骤或特殊输出请用命名模板。args 将覆盖全局默认程序参数（空字符串代表明确无参数），Run + Args 可覆盖本次参数；cwd 可设 file/project/custom（custom 时需提供绝对、存在的 directory）。缺项继承全局设置。仅内置普通语言模板适用；纯 sbt 保留原独立配置，不受影响，toolArgs 不是 sbt/JVM 参数设置。命名模板本身定义完整步骤，仍使用 steps 与 args，不接受 toolArgs。

「命名模板 JSON」增加最多 32 个用户自定义的可见模板，在 Run with Template 末尾按名称选择。例如：

```json
{
  "C++23 · optimized": {
    "steps": [["clang++", "-std=c++23", "-O2", "${file}", "-o", "${output}"], ["${output}", "${args}"]],
    "args": "",
    "cwd": "project"
  }
}
```

命名模板仅整文件运行；不改变默认自动扩展名映射，也不自动执行项目配置文件。Winc 负责读取当前工作区插件设置；本插件不自行创建或查找项目级配置文件。预览当前默认模板不运行解释器、编译器、sbt 或临时程序，不修改文件；对于多入口 Scala 列出各自完整任务。从 0.8.0 起，右键「Preview Template / 选择模板预览」先选择任意内置或命名模板，再查看完整参数列表；它与 Run with Template 是两个不同的 action，不会因点击预览条目而运行。取消时不启动任何命令。

## 项目级模板（0.4.0）

打开项目或其中的源码，启用高级菜单后，右键选择「运行项目任务」：匹配当前目录到工作区根目录之间的最近构建文件（不递归扫描全盘、不越出工作区）。

| 检测 | 项目命令 |
|---|---|
| Cargo.toml | cargo run / build / test |
| go.mod | go run .（当前 Go 包），go test ./...、go build ./...（模块根） |
| package.json | 读取已有 scripts 并列出相应 npm run script；不自动安装依赖、不执行未选择脚本 |
| pom.xml | mvn test/package/compile；存在 mvnw / mvnw.cmd 时可显式选择 wrapper |
| build.gradle(.kts)、settings.gradle(.kts) | gradle build/test/run；存在 gradlew / gradlew.bat 时可显式选择 wrapper |
| GNUmakefile、Makefile、makefile | 默认 make 目标或输入指定目标 |
| build.sbt | 固定 sbt compile/test（Scala 文件逐入口 runMain 仍走 Run） |

项目任务使用对应构建文件目录或 Go 包目录。0.11.0 新增右键 **Run Project + Args / 项目及本次参数**、**Preview Project / 预览项目任务**、**Preview Project + Args / 预览项目及本次参数**。选择任务（Make 可返回输入指定目标），临时参数流程按需依次输入项目工具 flags 和尾部 argv；Go build 只有前置 flags，sbt 固定任务只允许留空。取消任意阶段不会启动，预览条目只能查看具体 argv 和 cwd，不会执行。临时输入不覆盖默认设置；历史重运行保留该次配置。

「项目工具前置参数」和「项目任务尾部参数」是两个独立默认值，与文件主程序参数、语言 toolArgs、纯 sbt runMain 参数完全独立。每个工具真实规则如下：

| 工具 | 前置 flags 位置 | 尾部 args |
|---|---|---|
| Cargo | cargo run/test/build **flags** | `-- "main arg"`（按任务语义自行提供 --） |
| Go run | go run **flags** . | 主程序 argv，直接追加 |
| Go test | go test **flags** ./... | 可给测试程序 `-args ...`，勿放到前置区 |
| Go build | go build **flags** ./... | 不存在主程序；历史 projectArgs 并入 flags，放到包模式之前 |
| npm | npm **flags** run script | 脚本参数须显式 `-- "arg"` |
| Maven/Gradle | mvn/gradle **flags** task | 任务/属性参数，例如 Gradle `--args="main arg"` |
| Make | make **flags** target | `NAME=value` 等原生目标/变量参数 |
| sbt | 固定 compile/test | 不继承其他项目的全局 flags/args，不接受额外参数；runMain 继续用原文件入口 |

「项目工具与任务独立配置」可覆盖上述任意默认值（空字符串明确清空，缺项继承，不自动运行）：

```json
{
  "go": {"tasks": {"run": {"flags": "-race", "args": "\"main arg\""}, "build": {"flags": "-tags optimized", "args": ""}}},
  "cargo": {"flags": "--release", "tasks": {"run": {"args": "-- \"main arg\""}}},
  "npm": {"flags": "--silent", "tasks": {"dev": {"args": "-- --port 8080"}}},
  "gradle": {"flags": "--offline", "tasks": {"run": {"args": "--args=\"main arg\""}}},
  "maven-wrapper": {"flags": "-B"},
  "make": {"tasks": {"<default>": {"flags": "-s"}, "show": {"args": "NAME=value"}}}
}
```

优先级为全局项目参数 → 工具 → 具体任务，Maven/Gradle wrapper 继承对应基础工具后再应用自身配置。未知字段或无效任务可在「探测本机工具」分项诊断，其他工具不受影响。Windows 原生 BAT/CMD 项目命令在终端启动前及 helper 内均严格检查参数，不在预览中执行 wrapper。检测到 wrapper 时明确标注执行项目自带脚本；仅选择你信任的项目和脚本。Windows npm/Gradle/Maven 批处理仅在明确定义的项目模板中使用受限引号规则，不接受 cmd 展开、控制或歧义元字符；从 0.10.1 起，Windows x64 CI 已原生验证真实 npm.cmd、受控 sbt.bat/Maven wrapper 和参数安全拒绝；后续还验证 Gradle/Cargo 受控 wrapper。并不代表实际 Maven/Gradle/Cargo 工程的完整构建。

停止及重运行使用 Winc 0.4.0 的 process-owned terminal handle，通过 `winc/killTerminal` 请求停止，不遍历或杀死其他应用进程。完成后释放句柄、保留 Winc 已完成输出；会话结束后不持久化命令历史。

## 低内存与资源保护（0.18.0）

常驻 native helper 只保留用于 sbt 行标记的本地 Scala 快照；Verilog/SystemVerilog、其他非 Scala 文件打开/编辑时只识别必要的 RPC 元数据，不缓存源码或解析其语法。文件运行/选区仍可独立使用，明确执行时从实际保存文件或编辑器选区获取内容。

- Scala 会话源缓存仍限制为 64 份、总计 16 MiB、单份 4 MiB。入口结果可在未变内容的设置/工作区刷新中重用；不再按 Run/Run + Args 分别缓存重复选择对象。会话还限制为 8,000 个入口及约 2 MiB 入口元数据；关闭文档释放对源和入口的持有。
- 词法扫描直接使用源字符串切片（不复制整份 Rune 数组，也不为每行创建缩进表）；无需 Scala3 虚拟块时不再复制 token 列表。上限为 300,000 个原始 token、360,000 个规范化 token、128 层结构/插值/注释深度、2,000 个单文件入口。超过限制时拒绝整次入口识别，**不会显示部分可能错误的 Run 标记或执行不完整入口**。超限文件仍可通过明确的命名项目任务或直接 sbt 工具运行。
- 连续编辑的单个增量批次限制 256 次变化、累计 64 MiB 处理量；遇到超限或丢失编辑器基线时先清除标记，取得完整新快照或关闭重开后再恢复。不强制 JVM/Go GC，不改系统设置；释放缓存引用不等于操作系统立即回收 working set/RSS。
- 同机同负载资源测试使用可核验的正式 v0.17.0 作为基线，比较真实 Windows x64/Linux helper 的 OS working set/RSS、峰值、连续编辑和原生协议往返延迟。包含 1/4 MiB Scala/非 Scala 多文件、关闭重开及密集超限。仅测 native helper 进程，不是整个 Winc、OS DWM、sbt/JVM 的内存或性能保证。

## sbt 多子工程路径映射（0.17.0）

对于一个 `build.sbt` 管理多个子工程的工作区，可以在插件设置 **sbt 子工程路径映射 / sbt subproject path rules** 中明确设置归属，避免多个模块都定义同名 `demo.Main` 时误运行另一模块。例：

```json
[
  {"glob": "modules/core/src/test/**", "projectId": "core", "scope": "Test"},
  {"glob": "modules/core/**", "projectId": "core"},
  {"glob": "modules/sim/**", "projectId": "sim"},
  {"glob": "custom-test/**", "projectId": "sim", "scope": "Test"}
]
```

- glob 始终相对于当前打开的**工作区根目录**，按顺序选第一条匹配；支持整段 `**`、普通通配和 Windows 路径分隔符。匹配目录或文件，不扫描工程目录，不解析或执行 `build.sbt` 来猜测 ID。用户填写实际的 sbt project ID。
- 没有规则命中时沿用原有全局 **sbt 子工程 ID**；全局留空使用最近 build.sbt 的根项目。规则可显式填写 `"projectId": ""` 覆盖全局 ID、选择该 build 根。规则仍在最近有效 build.sbt 所在目录运行；独立嵌套 build 不会被强制合并。根项目可能按自身 sbt 聚合设置执行子工程，插件不猜测其语义。
- `scope` 可省略（auto：路径包含 `src/test` 选 Test，否则 Compile），也可显式指定 Compile/Test；用于文件 Run、行 Run/Run + Args、Discover；项目 compile 编译相应 scope，项目 test 始终为该子工程 Test 测试。如 `sim / Test / runMain demo.Main`。
- 标记悬浮、Preview Run/Project、项目菜单和只读工具检查显示所选子工程、scope、命中原因；改变映射或最近 build root 会使旧行标记失效。历史仍复用原有执行快照，设置变更清理旧历史。
- 规则 JSON 错误、非法 glob/ID/scope 阻止映射式 sbt 运行，而不是悄悄回退到可能含同名入口的项目；不安全的最近 build.sbt（例如逃逸符号链接）不会转向祖先或隐式 Scala CLI。命名自定义任务中用户已经明确写出的 sbt 输入任务不自动改写。
- 本机使用实际 sbt1.12.0、Scala2.12.21 的两模块工程（含空格目录）、相同全名 Main/TestEntry，分别真实运行四个入口，验证 Discover 隔离及 Test compile。Windows/Linux CI 验证原生 helper 路由、协议及受控 sbt launcher，不宣称 Windows sbt 实际编译、GUI/ConPTY 验证。

## Scala 3 入口（0.16.0）

纯 sbt 模式保留 Scala 2 的 object/extends App 入口，并支持 Scala 3 常见缩进作用域、缩进 package/object 及顶层 `@main`。Run 和 Run + Args 位于 object 定义行或 @main 对应的 def 定义行（注解跨行时依然定位 def）。主类采用 package.方法名，而不是文件名或编译生成的 `File$package` 对象。

```scala
package demo:
  object Generate:
    def main(args: Array[String]): Unit =
      println(args.mkString(" "))

  @main
  def simulate(name: String, cycles: Int): Unit =
    println(s"$name $cycles")

  @main def report(items: String*): Unit =
    println(items.mkString(","))
```

三个入口分别对应 `demo.Generate`、`demo.simulate`、`demo.report`。支持 `@main`、`@scala.main`、`@_root_.scala.main` 的直接顶层定义，空参/无括号形式及单参数列表的 String、Boolean、Byte、Short、Int、Long、Float、Double 与末尾重复参数（参数原生解析由 Scala 3 完成）。采用安全普通 JVM 类名；暂不识别自定义 FromString 类型、默认参数、复杂签名、嵌套 @main、别名注解或无法确认的语法。过滤私有/嵌套、注释与含插值的字符串、明显非法签名、重复主类和过期源版本。识别仍是本地轻量词法扫描，不做语义类型检查，实际有效性由编译器最终决定。无需 Metals 或 Scala CLI。

已在 Linux 实际使用 Scala 3.3.8 编译并运行十个 object/@main 生成主类；实际独立 sbt 1.12.0 Scala3 项目 discover 与 Winc 行级 Run/runMain 也核验 object、带类型的 @main、varargs 和空格参数。Windows x64 CI 核验真实原生 helper / 行标记和 argv、BOM/CRLF、受控 sbt launcher；不将其声称为 Windows 实际 Scala3 sbt 构建或 GUI 验证。

## 项目工具启动器与 sbt 专用 JDK（0.15.0）

对于 Windows 手动安装 sbt 和 JDK 的用户，插件设置新增：

- **sbt 启动程序路径 / sbt executable**：留空则自动查找 PATH；手动选择完整的 `sbt.exe` 或 `sbt.bat`（例如 `D:\tools\sbt\bin\sbt.bat`）。Linux 支持现有可执行脚本。绝对路径不需要外层引号，路径中的空格、Unicode 按原生路径处理。显式路径不存在或不可用会报错，不会偷偷切换到 PATH。
- **sbt 专用 JDK / sbt JAVA_HOME**：留空保持原来继承环境的行为，或选择包含 `bin/java(.exe)` 和 `bin/javac(.exe)` 的完整 JDK 目录，例如 `D:\tools\jdk-21`。仅把 JAVA_HOME 传给该次 sbt 启动器的子进程，既不修改系统环境、全局 PATH，也不影响同一自定义多步骤任务内的其他工具。具体 JVM 选择遵循所用 sbt 启动器。
- **项目构建工具路径 / Project executable paths JSON**：可为 `cargo`、`go`、`npm`、`maven`、`gradle`、`make` 单独指定绝对启动器路径。未配置项照旧自动探测 PATH，已有 Maven/Gradle 项目 wrapper 不受覆盖。

```json
{
  "go": "D:\\tools\\go\\bin\\go.exe",
  "npm": "D:\\tools\\nodejs\\npm.cmd"
}
```

sbt 行级 Run、文件多入口、Discover、内置 sbt compile/test 及命名项目任务中的精确 `sbt` 别名都使用同一配置。命名项目任务中的精确 `go`、`cargo`、`make`、`npm`、`mvn`、`gradle` 同样复用对应的项目启动器覆盖；普通文件语言模板仍使用原有语言级 executable 设置。只读预览和工具检查显示实际选中的可执行路径及 JDK 情况（继承、可用或配置错误），不启动程序。Windows 仅受支持的项目工具允许显式安全 BAT/CMD 包装，仍拒绝危险批处理路径/参数元字符和不安全的 JDK 路径；不为任意脚本自动启用 shell。不需要也不会自动安装 JDK、sbt 或 Metals。

## 命名自定义项目任务（0.14.0）

打开本地工作区即可使用 **Project ▾**、**Run Project + Args**、**Preview Project [+ Args]**，无需打开 Scala 或其他源文件。将下面内容填入插件设置 **命名自定义项目任务 / Named project tasks JSON** 后，菜单会出现 `Custom · Generate and check`，与既有 Cargo/npm/sbt 等项目工具并列。任务由用户设置提供，不自动从仓库文件导入或启动。

```json
{
  "Generate and check": {
    "directory": ".",
    "steps": [
      ["sbt", "Compile / runMain demo.Main"],
      ["python", "scripts/report.py", "--workspace", "${workspace}", "${args}"]
    ],
    "args": "--format json"
  },
  "Check project": {
    "directory": "scripts",
    "steps": [["python", "check.py", "${args}"]],
    "args": ""
  }
}
```

- 每项最多 8 个步骤，数组中的每个元素都是独立 argv token；不拼接为 shell 命令。步骤按顺序执行，首个失败即停止后续步骤，并保留直接启动器的退出码。原生 Stop/历史重跑/可选结果摘要均可用。
- `directory` 默认为工作区根目录，指定时必须为工作区内已经存在的相对目录，禁止绝对路径、`..`、逃逸的符号链接；支持空格和 Unicode。
- 项目任务只识别 `${workspace}`（工作区根目录）、`${cwd}`（任务目录）、独立 token `${args}`（参数列表），不依赖源文件或编译临时文件。默认 args 由该任务自己的配置提供，不继承文件参数或内置项目工具 flags。使用 + Args 可临时替换；非空参数没有 `${args}` 位置会报错，避免悄悄丢失。
- 预览显示实际目录和每一步 argv，不执行、不创建文件；任意取消都不会启动任务。探测本机工具仅检查配置与工具路径，生成于先前步骤的可执行程序可能在检查时尚不存在。
- 精确工具名 `sbt`、`npm`、`mvn`、`gradle`、`go`、`cargo`、`make` 使用已支持的项目工具启动器（包括 Windows 安全批处理包装）；sbt 必须是一个完整的输入任务字符串，Windows 批处理参数仍拒绝可能引起 shell 扩展的字符。任意其他 Windows BAT/CMD 不自动解释，选用原生工具或明确配置受信任的解释器。
- 自定义任务是用户明确允许执行的本机程序，并非进程沙箱；仅配置自己信任的脚本及工具。多步骤可以读写其他位置或联网，由所调用程序决定。可选诊断不会猜测任意自定义任务的输出格式。

## 运行结果与耗时（0.13.0）

设置 **显示运行结果与耗时 / Execution summary**（默认关闭）可以在运行结束时显示直接启动器的退出码与耗时。例如 `[Code Runner] Done: launcher exit code 7 (failed); elapsed 125ms`。直接子进程非零退出码原样返回；Linux 信号退出按 shell 惯例映射至 128+信号编号。多步骤执行首个失败即停止后续步骤；找不到工具、配置或启动错误返回 1，并按具体错误及摘要说明。sbt/npm/构建包装器或 shell 自己的退出码不一定等于深层 Java/编译器或程序退出码，插件不会猜测。用户取消原生选择不会建立终端；旧 sbt 终端内选择取消时明确显示 Cancelled，不启动 sbt，终端退出 0 仍是正常的取消返回。已启动的任务被 Winc 强制停止可能来不及打印摘要。

历史显示 Winc 实际报告的终端退出码、运行/已停止/失败/正常退出状态和从请求打开终端至退出通知的观察耗时；宿主拒绝打开终端时记录 launch failed。稳定 Winc 接口仅提供终端退出状态，无法无捕获地区分 helper 内部失败和子进程同为 1、旧 sbt 选择的取消和成功（后者仅标记 exited），因此不推断其内部结果。计时不读取终端输出，历史仍只在内存中。诊断选项独立，默认关闭。

## 运行历史与错误定位（0.5.0）

历史只保存当前 Winc 插件会话的命令及状态（最多 20 条/256 KiB），不记录完整终端输出、不在磁盘存历史。普通文件重跑用新保存内容；纯 sbt 行入口仍执行保存后摘要校验；选区重跑沿用明确选择的原始片段快照。记录不会展示原始参数或选区正文；活动重复运行保护依然生效。

诊断是**默认关闭**的可选配置，可在插件设置中打开「捕获失败运行的文件诊断」。仅对最近一次失败的 C/C++、Python、Go、Rust（Cargo）及 Make 中常见 C 编译格式、Java/javac、Scala 2/3、纯 sbt compile/test/runMain、Scala CLI 与 Maven/Gradle 中已知 JVM 编译格式读取原生终端输出（上限固定 128 KiB）；成功/停止的运行和不支持的模板不读取输出，也不尝试解析临时选区。仅保留最多 100 条结构化诊断、24 个文件、300 字符的单项摘要；不保留完整日志，并限制真实路径必须是工作区内的普通源文件（拒绝跨目录符号链接）。Rust 目前只验证解析样例，Rust 工具不在本环境。JVM 诊断严格匹配编译位置与严重性，识别 Scala 3 dotc 零基列并转为 Winc 一基，Scala2/Zinc/Maven 一基列或 javac caret；只保存有限 found/required/symbol/location 等多行摘要，不保存源代码回显、栈或完整解释。未识别格式不猜测诊断。

诊断位置由保存后的源文件校验；运行后修改过的磁盘文件会被跳过，含多字节字符或制表符的行保守跳到行首。运行期间的未保存编辑可能使位置偏移，请保存并重新运行。新运行覆盖插件旧诊断，晚到的旧运行输出不会覆盖新记录；可手动清除。底层使用 Winc 0.4.0 稳定版 `terminalOutput`、`setDiagnostics` 与用户选择后 `openFile`。实际 GCC/G++、Python、Go 的故意失败程序及原生协议消息测试通过，真实 Windows Winc GUI 中的 Problems 点击效果仍待验证。

## Scala：纯 sbt 特殊模板

在「Scala 执行策略」中选 Auto、Pure sbt runMain（新默认）或 Scala CLI。显式 Auto 在当前工作区中寻找文件所属的最近 build.sbt；原有 Scala/sbt 项目继续自动获得行级 **Run** 与 **Run + Args** 标记。点击某个入口运行该入口；当前文件只有一个入口时顶部 Run 直接运行，有多个入口时出现原生 Windows 选择菜单（或可配置终端编号）。支持 Scala 2/3 顶层 object extends App、object 中标准 main(args: Array[String])，以及 0.16.0 支持的 Scala 3 缩进语法和顶层 @main；不是完整 Scala 编译器，不承诺所有宏、复杂语法或语义解析；实际编译仍由 sbt 完成。切换为 Scala CLI 或其他模板会关闭 sbt 标记。可用配置包括 sbt 子工程 ID、默认主程序参数、临时 Windows UTF-8、终端选择。测试源目录自动切换 Test / runMain。行级标记带源版本摘要，实际保存后若内容已改变，明确拒绝旧入口。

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
- Go 标准库原生 helper；仅订阅 *.scala 文档，其他语言通过按需触发的原生 action；无 WebView，没有后台语言服务器。代表性 Linux 原生 helper v0.5.0 实测 RSS：一个 Scala marker 文件 4,920 kB；真实失败 C 编译诊断后 5,028 kB，不含 Winc 或子进程/JVM。正常退出会释放原生终端资源。
- Go 单元测试、旧版 sbt 行标记协议回归（模拟 sbt）和实跑 Python、Node、GCC/G++、Go、Java、自定义 argv、选区、编译失败停止已通过 Linux 测试；Windows x64 交叉编译与 Winc 0.4.0 CLI 检查/打包通过。当前 Windows 原生 CI 能验证 helper、工具子进程与官方 CLI，但仍不能代替真实 Windows Winc GUI、交互式多选菜单或 ConPTY 验证。第二轮另外实跑 Go 包/模块、npm scripts、Make 默认和指定目标；Cargo、Maven、Gradle、sbt 项目任务及 wrapper 使用受控假工具核对命令参数，不代表真实构建验证；停止/重运行以真实 helper + Winc 协议模拟宿主核验，不能代替 Windows Winc GUI。第三轮 24 项 Go 单元测试通过；该轮新增 Go 单元覆盖错误位置解析、越界路径、过期输出、历史上限/重跑及早退出；实跑 GCC/G++/Python/Go 失败代码后真实 helper 发送 Winc 诊断和原生跳转消息。Rust 样例仅验证解析。0.12.0 新增实际 JDK Java source launcher 与 javac 编译失败；在 Linux 隔离目录从已有官方缓存实际执行 Scala 2.13.18 与 Scala 3.3.8 编译失败，并通过 sbt 1.12.0 + Scala 2.12.21 离线 project compile 和纯 sbt 行 Run/runMain 真实失败验证定位。Windows x64 CI 实际 Java/Javac 编译及 Windows Unicode/空格路径的受控 Scala2/3 样例、CRLF/ANSI 与多行诊断，非真实 Windows sbt 编译；真实 Winc GUI/ConPTY 仍未验证。该功能不是 LSP，不依赖 Metals。
- 之前 0.2.0 已真正运行公开 SpinalTemplateSbt 的 Verilog/VHDL 入口，当前复用原 sbt 扫描与执行代码并重新跑协议回归；本轮没重新运行真正的 sbt（当前测试环境没有 sbt）。

参考： [Winc v0.4.0](https://github.com/DEEIX-AI/Winc/tree/v0.4.0) · [Code Runner](https://github.com/formulahendry/vscode-code-runner)（仅参考使用方式和配置概念，独立实现，非原扩展移植）。

**第三方 notices**：本插件没有外部 Go modules；Go 标准库和运行时保留其 BSD 风格 [LICENSE](licenses/go-LICENSE.txt) 与 [PATENTS](licenses/go-PATENTS.txt)，自 0.5.0 安装包同时附带。[第三方声明](licenses/GO-THIRD-PARTY-NOTICE.txt) 另外作为 v0.3.0/v0.4.0 的补充 Release 资产，历史 ZIP 不变。这些第三方授权也适用于此前编译版本，不被项目许可替代。

**许可证**：本项目新版本使用 MITNC-1.0（MIT + NO CLAUDE，`LicenseRef-MITNC-1.0`），详细条款见 [LICENSE](LICENSE)。这是源码可用许可证，不是 OSI 认可的开源许可证；v0.2.0 历史 MIT 许可及此前获得的权利保持不变。Author: Ethan Dot。

## 数据处理及权限（Registry 准备）

本插件读取当前已打开的本地 Scala 文档及工作区内明确选定的保存文件、构建标记和有限项目元数据；只在用户执行操作时启动本机命令。可选诊断默认关闭，只读取失败运行有限输出。历史仅在内存保留。选区和编译临时文件在本机临时目录创建，通常在退出时清除；强制终止可能残留。插件本身不向任何服务发送源代码、日志或遥测，也不会自动下载构建工具；用户主动运行的编译器、构建系统、脚本和程序可能按照它们自己的功能联网。Winc 自身的安装行为可能从 GitHub 下载 ZIP，使用 SHA-256 与字节数检验。进程和文件权限是执行、源文件读取和临时输出所需，不应被视为沙箱。社区市场仅支持 Winc 0.4.0 之后的版本；当前使用正式版 0.4.0 的用户请安装合并 x64 ZIP。尚未申请市场上架。

## Windows x64 原生验收（0.10.1）

GitHub 标准 Windows 2025 x64 runner 会直接运行同一 CI 发布 ZIP 中的 EXE，验证 Go 单测、JSON-RPC stdio、预装运行工具（Python/Node/Java/Go/GCC/G++/PowerShell/npm）和受控 sbt.bat/Maven wrapper。使用固定 SHA256 的官方 Winc 0.4.0 Windows x64 portable 执行 Native CLI 检查；不等价于真实 Winc GUI、交互式 ConPTY 或 ARM64 运行验证。

Windows 重定向 stdout/stderr 时，Python 3.12 的默认 ANSI 编码可能无法打印中文：启用默认「Windows UTF-8 终端输出」后只给 Python 子进程设置 PYTHONUTF8=1 和 PYTHONIOENCODING=utf-8，不修改系统或其他语言的环境变量；关闭时保留原环境。Java 的 UTF-8 输出与 launcher 命令行参数编码是两个问题：某些 Windows JDK 会在 JVM 启动前将当前 ANSI 代码页无法表示的路径/参数替换为问号（例如英语系统 CP1252 中的中文）。插件检测到这种可能的丢失时给出提示，不改变系统区域设置、不替换用户参数；建议用 ASCII 路径/参数，或自行选择已实际验证支持所需 Unicode 的 JDK。真实 Java 失败用直接 java.exe 进行对照而不是假定是插件造成的。

## 1.0 验收与维护边界

核心功能有限：文件 Run/Stop、右键临时参数、独立脚本选区、自定义扩展命令及工作目录、纯 sbt 单/多入口运行。高级功能仅保留兼容，不再扩展项目任务系统、后台构建或语言服务器。此版本是 1.0 收敛验收候选，并非已完成 Windows Winc GUI 验收的最终 1.0。

Windows 三分钟验收：原位 ZIP 更新后确认顶部只有 Run/Stop；选中一行 Python 代码用选区运行，右键带参数测试含空格值；打开 SpinalHDL 工程点击已有 Scala 行 Run 或顶部 Run，确认多个入口选择、参数及 Stop；在插件设置开启高级菜单，确认旧项目/历史/配置出现，关闭后恢复简洁且配置值保持。没有实际下载或安装运行时，未配置工具应提示缺失。验收完成后冻结功能，进入缺陷修复和必要的正式 Winc API 兼容维护。
