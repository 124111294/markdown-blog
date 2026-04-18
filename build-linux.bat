@echo off
REM Windows批处理脚本 - 交叉编译到Linux
REM 在CMD或PowerShell中运行

echo === 开始交叉编译到 Linux ===

REM 设置环境变量
set GOOS=linux
set GOARCH=amd64
set CGO_ENABLED=0

REM 输出文件名
set OUTPUT=markdown-blog-linux

echo 目标平台: %GOOS%/%GOARCH%
echo 输出文件: %OUTPUT%

REM 清理旧的构建文件
if exist %OUTPUT% (
    echo 删除旧版本...
    del %OUTPUT%
)

REM 编译
echo 编译中...
go build -o %OUTPUT% -ldflags="-s -w" .

if %ERRORLEVEL% EQU 0 (
    echo ✅ 编译成功！
    echo.
    echo 部署说明:
    echo 1. 将 '%OUTPUT%' 上传到 Linux 服务器
    echo 2. 确保 config.yaml 和 md/、public/ 目录也在服务器上
    echo 3. 赋予执行权限: chmod +x %OUTPUT%
    echo 4. 运行: ./%OUTPUT%
) else (
    echo ❌ 编译失败！
    exit /b 1
)
