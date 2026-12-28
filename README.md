# Dot Scala 文件运行器 0.2.0

适用于 Winc **正式版 0.4.0 或更新兼容版本**。纯 sbt，不需要安装 Metals、Scala CLI、Python 或 Go。Windows x64 / Linux x64。0.3.1030 用户请保留 0.1.1。

## 安装与使用

1. 更新至 Winc 0.4.0 正式版。设置 → 插件 → 从 ZIP 添加/安装本包。若旧版同 ID 插件无法直接覆盖，先卸载旧的 Dot Scala 文件运行器，再安装 0.2.0；不要卸载 Winc Scala 语言插件。原设置请先记下。
2. Winc 会请求代码插件自动启动、工作区文件和启动进程权限。这是 0.4.0 的代码插件机制：工作区权限用于监听并保存当前工程文档，进程权限用于在 Winc 终端启动本插件的原生辅助程序（它再启动 sbt）。本插件只使用所选本地 sbt 工程，不访问网络或账号，不启动语言服务器。若不信任可拒绝；工具栏可在权限允许时继续使用。
3. 打开包含 build.sbt 的本地工程根目录，打开 .scala 文件。
4. 支持的每个 main object 声明行会在 Winc 行号栏绘制运行图标，并在该行末尾显示 Run 和 Run + Args。点击 Run 或图标直接运行这个入口；点击 Run + Args 可输入仅本次参数。Winc 0.4.0 官方 API 支持的是行尾/行号栏，不是 VS Code 的行上方 CodeLens。
5. 仍保留工具栏 Run ▾（单入口直接运行、多入口选择）与 Run + Args，以及查看 sbt discoveredMainClasses 的命令。Windows 多入口选择尝试系统菜单，无法显示时使用终端编号选择；Linux 使用终端编号。取消不执行。

## 参数与工程设置

- 默认程序参数：例如 --xlen 64 --with-mul --target-directory hw/gen。普通 Run 使用默认值。
- Run + Args 预填默认值，可改为本次参数或清空，取消时不运行。仅输入主程序参数，不填 sbt、runMain 或 JVM 参数。
- 含空格的参数值用双引号，例如 --target-directory "D:/work files/gen"。拒绝控制字符、分号以及不支持的 shell 特殊字符。
- sbt 子工程 ID：可配置，前缀为对应的 sbt 子工程作用域。常规 src/test 路径使用 Test / runMain，其他使用 Compile / runMain。
- Windows UTF-8 输出（默认开启）：仅在本次辅助程序运行期间设置控制台代码页并为子 JVM 添加 UTF-8 属性，结束恢复代码页，不修改系统环境变量。可关闭。
- Windows 需要 PATH 上的 sbt.exe 或 sbt.bat；Linux 需要 sbt。JDK 由原有 sbt 环境提供。
- 本插件在选择入口后请求 Winc 保存全部可见工程文件，原生运行器再次检查磁盘源码摘要、准确类名和行号。若文档在菜单/输入期间有变化、保存取消、磁盘文本与标记版本不符，不会执行 sbt；请重新点击当前标记。

## 范围与开销

识别常见 Scala 2 顶层 object extends App / extends scala.App，以及标准 object 中的 def main(args: Array[String]): Unit；跳过注释、字符串、非公开、嵌套对象。轻量候选扫描，不是 Scala 语义编译器；最终由 sbt 编译验证。Scala 3 @main、复杂继承、非标准入口、多模块自动归属、远程工程暂不支持。行标记需要一个随 Winc 启动、仅跟踪匹配文档的轻量 Go 原生子进程；不需要额外常驻 JVM。实际运行才启动独立的辅助程序和 sbt，运行后退出。

本插件未签名；可审查源码 ZIP。0.1.1 不被覆盖，若需回退请卸载 0.2.0 并重新安装旧包。

## 验证

使用 Winc 0.4.0 官方 Linux x64 发行包的 plugin check/pack；Windows x64 原生 EXE 交叉编译。Go 单元测试含实际 Content-Length JSON-RPC 帧、零/单/多入口、Unicode 增量编辑、旧标记/取消拒绝、精确入口、参数与 UTF-8 回归。云端无法直接验证 Windows 图形界面，行标记的绘制、实际点击手感与 Windows 输出编码仍需实机验证。

本次实际执行了公开 SpinalTemplateSbt（sbt 1.10.2、Scala 2.13.14、SpinalHDL 1.12.3）：以 Winc 0.4.0 的协议帧模拟两个不同 Run 点击，真实 sbt 分别生成 MyTopLevel.v 和 MyTopLevel.vhd；Run + Args 测试主程序收到 --name|two words|--xlen|32（含空格的参数未被拆开）。Linux 中打开示例文档后的原生标记进程 RSS 实测约 4.3 MiB，没有新增常驻 JVM。Windows UI 和内存需实机确认。
