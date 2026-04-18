# Markdown-Blog 跨平台编译脚本

## 使用说明

### 基本用法

```powershell
# 编译所有平台（默认版本 1.0.0）
.\build-all.ps1

# 指定版本号
.\build-all.ps1 -Version "2.0.0"

# 仅编译 Linux 平台（快速测试）
.\build-all.ps1 -OnlyLinux

# 跳过清理旧文件（增量编译）
.\build-all.ps1 -SkipClean
```

### 参数说明

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `-Version` | string | "1.0.0" | 版本号，会注入到可执行文件中 |
| `-SkipClean` | switch | false | 跳过清理旧的编译文件 |
| `-OnlyLinux` | switch | false | 仅编译 Linux 平台（amd64 + arm64） |

### 输出结构

编译结果保存在 `release/v{version}/` 目录：

```
release/
└── v1.0.0/
    ├── markdown-blog-windows-amd64.exe  (Windows x64)
    ├── markdown-blog-windows-386.exe    (Windows x86)
    ├── markdown-blog-linux-amd64        (Linux x64)
    ├── markdown-blog-linux-arm64        (Linux ARM64)
    ├── markdown-blog-macos-amd64        (macOS Intel)
    ├── markdown-blog-macos-arm64        (macOS Apple Silicon)
    └── README.txt                       (使用说明)
```

### 编译优化

脚本自动应用以下优化：
- ✅ 去除调试信息 (`-s -w`)
- ✅ 移除构建路径 (`-trimpath`)
- ✅ 静态链接 (`CGO_ENABLED=0`)
- ✅ 版本信息注入 (`-X main.Version`)

### 典型场景

#### 1. 开发测试
```powershell
# 快速编译 Linux 版本进行测试
.\build-all.ps1 -Version "dev" -OnlyLinux
```

#### 2. 正式发布
```powershell
# 编译所有平台
.\build-all.ps1 -Version "1.0.0"
```

#### 3. 小版本更新
```powershell
# 保留其他平台文件，仅重新编译
.\build-all.ps1 -Version "1.0.1" -SkipClean
```

### 验证编译结果

```powershell
# 查看编译文件
Get-ChildItem release\v1.0.0\ | Format-Table Name, @{Name="Size(MB)";Expression={[math]::Round($_.Length/1MB,2)}}

# 验证嵌入资源
strings release\v1.0.0\markdown-blog-linux-amd64 | Select-String "css/main.css"
```

### 故障排除

**问题：编译失败**
```powershell
# 清理缓存后重试
go clean -cache -modcache
.\build-all.ps1 -Version "1.0.0"
```

**问题：PowerShell 执行策略限制**
```powershell
# 临时允许执行脚本
powershell -ExecutionPolicy Bypass -File .\build-all.ps1
```

### 技术支持

- 项目地址: https://gitee.com/ujq/markdown-blog
- 问题反馈: Issues
