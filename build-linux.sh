#!/bin/bash

# Linux 交叉编译脚本
# 在 Windows 上使用 Git Bash 或 WSL 运行此脚本

echo "=== 开始交叉编译到 Linux ==="

# 设置环境变量
export GOOS=linux
export GOARCH=amd64
export CGO_ENABLED=0

# 输出文件名
OUTPUT="markdown-blog-linux"

echo "目标平台: $GOOS/$GOARCH"
echo "输出文件: $OUTPUT"

# 清理旧的构建文件
if [ -f "$OUTPUT" ]; then
    echo "删除旧版本..."
    rm "$OUTPUT"
fi

# 编译
echo "编译中..."
go build -o "$OUTPUT" -ldflags="-s -w" .

if [ $? -eq 0 ]; then
    echo "✅ 编译成功！"
    echo "文件大小:"
    ls -lh "$OUTPUT" | awk '{print $5}'
    echo ""
    echo "部署说明:"
    echo "1. 将 '$OUTPUT' 上传到 Linux 服务器"
    echo "2. 确保 config.yaml 和 md/、public/ 目录也在服务器上"
    echo "3. 赋予执行权限: chmod +x $OUTPUT"
    echo "4. 运行: ./$OUTPUT"
else
    echo "❌ 编译失败！"
    exit 1
fi
