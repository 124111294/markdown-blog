# Linux部署静态资源访问失败问题解决方案

## 问题描述
在Windows环境下开发正常，但打包到Linux后，嵌入的前端静态资源（CSS/JS）访问失败，返回404错误。

## 根本原因分析

### 1. Go embed.FS跨平台特性
- **Windows/macOS**: 文件系统通常不区分大小写
- **Linux**: 文件系统严格区分大小写
- **embed.FS**: 编译时嵌入文件，路径匹配严格区分大小写

### 2. 常见问题场景
```go
// main.go中使用embed指令
//go:embed web/assets/*
var assetsFS embed.FS

//go:embed web/views/*
var viewsFS embed.FS
```

如果HTML模板中引用的路径与实际文件名大小写不一致：
- HTML: `<link href="/static/css/Main.css">`
- 实际文件: `web/assets/css/main.css` (小写m)
- Windows: ✅ 可以访问
- Linux: ❌ 404错误

## 解决方案

### 方案1: 使用提供的构建脚本（推荐）

#### Windows环境
```bash
# 在项目根目录运行
build-linux.bat
```

#### Linux/Mac/Git Bash环境
```bash
chmod +x build-linux.sh
./build-linux.sh
```

### 方案2: 手动交叉编译

```bash
# 设置目标平台为Linux
export GOOS=linux
export GOARCH=amd64
export CGO_ENABLED=0

# 编译
go build -o markdown-blog-linux -ldflags="-s -w" .
```

### 方案3: 验证嵌入资源

程序启动时会自动验证嵌入的资源是否可用。如果验证失败，会显示详细错误信息：

```go
// main.go中的验证逻辑
if err := app.ValidateEmbeddedResources(); err != nil {
    log.Fatalf("Failed to validate embedded resources: %v", err)
}
```

## 预防措施

### 1. 统一文件命名规范
- 所有文件名和目录名使用**小写字母**
- 使用连字符 `-` 而非下划线 `_`
- 示例:
  ```
  ✅ web/assets/css/main.css
  ✅ web/assets/js/chapter-fold.js
  ❌ web/assets/css/Main.css
  ❌ web/assets/js/chapterFold.js
  ```

### 2. 开发阶段检查
在提交代码前，运行以下命令检查路径一致性：

```bash
# Linux/Mac
find web/assets -type f | sort > actual_files.txt
grep -roh '/static/[^"]*' web/views | sed 's|/static/||' | sort > referenced_files.txt
diff actual_files.txt referenced_files.txt
```

### 3. CI/CD集成
在持续集成流程中添加验证步骤：

```yaml
# .github/workflows/build.yml 示例
- name: Validate static resources
  run: |
    go run tools/check_static_paths.go
    
- name: Build for Linux
  run: |
    GOOS=linux GOARCH=amd64 go build -o markdown-blog-linux
```

## 常见问题FAQ

### Q1: 为什么Windows上正常，Linux上报错？
A: Windows文件系统默认不区分大小写，而Linux严格区分。embed.FS在编译时记录文件路径，运行时进行精确匹配。

### Q2: 如何检查哪些文件路径有问题？
A: 查看程序启动日志，`ValidateEmbeddedResources()` 函数会输出警告信息。或者使用诊断脚本检查。

### Q3: 可以不使用embed吗？
A: 可以，但不推荐。不使用embed需要确保部署时包含完整的web目录，增加了部署复杂度。

### Q4: 交叉编译后文件很大怎么办？
A: 使用 `-ldflags="-s -w"` 参数去除调试信息，可以显著减小文件大小（通常减少30-50%）。

## 部署检查清单

- [ ] 使用交叉编译脚本构建Linux版本
- [ ] 验证程序启动时无"Embedded resource not found"警告
- [ ] 上传二进制文件、config.yaml、md/目录、public/目录
- [ ] 赋予执行权限: `chmod +x markdown-blog-linux`
- [ ] 测试访问首页，确认CSS/JS加载正常
- [ ] 检查浏览器开发者工具Network标签，无404错误

## 技术支持

如果问题仍然存在，请提供以下信息：
1. 程序启动日志
2. 浏览器控制台错误信息
3. `ls -la web/assets/` 的输出
4. 编译时使用的命令和环境变量
