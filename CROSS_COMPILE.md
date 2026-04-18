# 跨平台编译快速参考

## PowerShell 命令 (Windows)

### 基本语法
```powershell
$env:GOOS="目标系统"; $env:GOARCH="目标架构"; go build -o 输出文件名
```

### 常用平台

```powershell
# Windows 64位
$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o gine.exe

# Windows 32位
$env:GOOS="windows"; $env:GOARCH="386"; go build -o gine-32.exe

# Linux 64位
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o gine-linux

# Linux ARM64 (树莓派等)
$env:GOOS="linux"; $env:GOARCH="arm64"; go build -o gine-arm64

# Linux ARM v7 (旧版树莓派)
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="7"; go build -o gine-armv7

# macOS Intel
$env:GOOS="darwin"; $env:GOARCH="amd64"; go build -o gine-macos-intel

# macOS Apple Silicon (M1/M2)
$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -o gine-macos-apple

# FreeBSD
$env:GOOS="freebsd"; $env:GOARCH="amd64"; go build -o gine-freebsd
```

## CMD 命令 (Windows)

### 基本语法
```cmd
set GOOS=目标系统 && set GOARCH=目标架构 && go build -o 输出文件名
```

### 示例
```cmd
# Linux
set GOOS=linux && set GOARCH=amd64 && go build -o gine

# macOS
set GOOS=darwin && set GOARCH=amd64 && go build -o gine-macos
```

## Bash 命令 (Linux/macOS)

### 基本语法
```bash
GOOS=目标系统 GOARCH=目标架构 go build -o 输出文件名
```

### 示例
```bash
# Windows
GOOS=windows GOARCH=amd64 go build -o gine.exe

# Linux
GOOS=linux GOARCH=amd64 go build -o gine

# macOS
GOOS=darwin GOARCH=amd64 go build -o gine
```

## 常见 GOOS 值

| 值 | 说明 |
|---|---|
| `windows` | Windows |
| `linux` | Linux |
| `darwin` | macOS |
| `freebsd` | FreeBSD |
| `android` | Android |
| `ios` | iOS |

## 常见 GOARCH 值

| 值 | 说明 |
|---|---|
| `amd64` | 64位 x86 (最常用) |
| `386` | 32位 x86 |
| `arm64` | 64位 ARM |
| `arm` | 32位 ARM (需配合 GOARM) |
| `mips` | MIPS |
| `mips64` | 64位 MIPS |

## ARM 架构特殊变量

对于 32位 ARM,需要设置 `GOARM`:

```powershell
# ARM v6 (树莓派 Zero)
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="6"; go build -o gine

# ARM v7 (树莓派 2/3)
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="7"; go build -o gine
```

GOARM 可选值: `5`, `6`, `7`

## 使用自动化脚本

### PowerShell 脚本
```powershell
.\build-all.ps1
```
自动编译所有主流平台到 `build` 目录。

### CMD 批处理
```cmd
build-all.bat
```
同样自动编译所有平台。

## 查看支持的平台

```bash
go tool dist list
```

显示所有支持的操作系统和架构组合。

## 优化编译选项

### 减小文件大小
```powershell
# 去除调试信息
$env:GOOS="linux"; $env:GOARCH="amd64"
go build -ldflags="-s -w" -o gine-linux

# -s: 去除符号表
# -w: 去除 DWARF 调试信息
```

### 使用 UPX 压缩
```bash
# 先编译
go build -o gine

# 然后压缩 (需要先安装 UPX)
upx --best gine
```

通常可以减小 50-70% 的文件大小。

## 验证编译结果

```powershell
# 查看文件信息
Get-ChildItem gine-* | Select-Object Name, Length, LastWriteTime

# 查看文件大小(MB)
Get-ChildItem gine-* | Select-Object Name, @{Name="Size(MB)";Expression={[math]::Round($_.Length/1MB,2)}}
```

## 注意事项

1. ⚠️ **环境变量作用域**: PowerShell 中使用 `$env:` 设置的环境变量只影响当前会话
2. ⚠️ **清除变量**: 编译完成后建议清除: `Remove-Item env:GOOS,env:GOARCH`
3. ⚠️ **交叉编译限制**: 某些平台特性可能无法在交叉编译时使用(如 CGO)
4. ⚠️ **CGO**: 如果使用了 CGO,交叉编译需要对应的交叉编译工具链

## 禁用 CGO (推荐用于跨平台编译)

```powershell
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"; go build -o gine-linux
```

禁用 CGO 可以:
- ✅ 更好的跨平台兼容性
- ✅ 生成静态链接的二进制文件
- ✅ 无需外部依赖库
