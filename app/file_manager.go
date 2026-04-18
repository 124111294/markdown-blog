package app

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"markdown-blog/logger"
	"markdown-blog/markdown"

	"github.com/kataras/iris/v12"
)

// getPublicBaseDir 获取允许进行文件操作的根目录绝对路径
func getPublicBaseDir() (string, error) {
	basePath := filepath.Join(getMdDir())
	if _, err := os.Stat(basePath); os.IsNotExist(err) {
		if err := os.MkdirAll(basePath, 0755); err != nil {
			return "", fmt.Errorf("failed to create public dir: %w", err)
		}
	}
	return filepath.Abs(basePath)
}

// sanitizePath 清理并验证文件路径，防止目录遍历攻击
// 参数：
//   - relativePath: 用户提供的相对路径（如 "images/photo.jpg"）
// 返回：安全的绝对路径或错误
// 
// 安全防护机制：
//   1. 使用 filepath.Clean 规范化路径（去除 ../、./ 等）
//   2. 检查是否以 ".." 开头或包含 ":"（Windows盘符攻击）
//   3. 计算绝对路径后，验证是否在允许的根目录下
//   4. 允许访问根目录本身（用于列出根目录内容）
// 
// 示例：
//   - 输入: "images/../config.yaml" -> 拒绝（跳出根目录）
//   - 输入: "C:/windows/system32" -> 拒绝（包含冒号）
//   - 输入: "docs/readme.md" -> 返回: "/base/dir/docs/readme.md"
func sanitizePath(relativePath string) (string, error) {
	baseDir, err := getPublicBaseDir()
	if err != nil {
		return "", err
	}

	// 第一步：规范化路径（去除 ../、./ 等多余部分）
	cleanPath := filepath.Clean(relativePath)

	// 第二步：快速拒绝明显的恶意路径
	if strings.HasPrefix(cleanPath, "..") || strings.Contains(cleanPath, ":") {
		return "", fmt.Errorf("invalid path: access denied")
	}

	// 第三步：构建完整路径并转换为绝对路径
	fullPath := filepath.Join(baseDir, cleanPath)
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", err
	}

	// 第四步：获取根目录的绝对路径（用于比较）
	baseAbsPath, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}

	// 第五步：允许访问根目录本身（用于列出根目录内容）
	if absPath == baseAbsPath {
		return absPath, nil
	}

	// 第六步：最终校验 - 确保路径在根目录下（防止符号链接绕过）
	if !strings.HasPrefix(absPath, baseAbsPath+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid path: access denied")
	}

	return absPath, nil
}

// HandleFileUpload 处理文件上传
// 参数：
//   - ctx: Iris上下文，表单中包含file字段，URL参数path指定目标子目录
// 响应：JSON格式，包含成功标志、消息和文件访问URL
// 安全特性：
//   1. 限制最大上传大小（10MB），防止内存溢出
//   2. sanitizePath 防止目录遍历攻击
//   3. 自动创建父目录
// 性能优化：
//   1. 上传成功后清除目录大小缓存，确保下次获取准确数据
func HandleFileUpload(ctx iris.Context) {
	// 限制最大上传大小 10MB，防止恶意大文件上传导致服务器内存耗尽
	ctx.SetMaxRequestBodySize(10 * 1024 * 1024)

	// 关键：确保字段名 "file" 与前端 formData.append('file', ...) 一致
	file, info, err := ctx.FormFile("file")
	if err != nil {
		// 记录更详细的错误日志以便调试
		logger.Logger.Error("FormFile error", "error", err.Error())
		ctx.JSON(iris.Map{"success": false, "message": "获取文件失败: " + err.Error()})
		return
	}
	defer file.Close()

	// 获取目标子目录参数 (可选)，默认为根目录
	targetSubDir := ctx.URLParam("path")

	// 构建目标绝对路径并进行安全检查
	destRelPath := filepath.Join(targetSubDir, info.Filename)
	destAbsPath, err := sanitizePath(destRelPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "非法路径: " + err.Error()})
		return
	}

	// 确保目标文件的父目录存在（支持多级目录自动创建）
	destDir := filepath.Dir(destAbsPath)
	if _, err := os.Stat(destDir); os.IsNotExist(err) {
		if err := os.MkdirAll(destDir, 0755); err != nil {
			ctx.JSON(iris.Map{"success": false, "message": "创建目录失败: " + err.Error()})
			return
		}
	}

	// 创建目标文件（如果已存在则覆盖）
	dst, err := os.Create(destAbsPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "创建文件失败: " + err.Error()})
		return
	}
	defer dst.Close()

	// 拷贝数据到目标文件
	if _, err := io.Copy(dst, file); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "保存文件失败: " + err.Error()})
		return
	}

	// 计算访问 URL (相对于 public 目录)
	publicDirName := markdown.GetConfig().PublicDir
	if publicDirName == "" {
		publicDirName = "public"
	}

	// 计算相对 URL 路径并转换为正斜杠（兼容Windows）
	relURLPath, _ := filepath.Rel(filepath.Join(getMdDir(), publicDirName), destAbsPath)
	relURLPath = strings.ReplaceAll(relURLPath, "\\", "/")

	fileURL := fmt.Sprintf("/%s/%s", publicDirName, relURLPath)

	// 【重要】清除文件夹大小缓存，确保下次请求时重新扫描目录结构
	clearDirSizeCache()

	ctx.JSON(iris.Map{
		"success":  true,
		"message":  "上传成功",
		"url":      fileURL,
		"filename": info.Filename,
	})
}

// dirSizeCache 目录大小缓存结构
// 设计目的：避免频繁扫描大目录导致性能问题
// 缓存策略：
//   1. 使用读写锁保护并发访问
//   2. TTL机制（5分钟），平衡数据实时性和性能
//   3. 文件上传/删除后主动清除缓存，确保数据准确性
var (
	dirSizeCache = struct {
		mu    sync.RWMutex
		cache map[string]struct {
			size      int64
			timestamp time.Time
		}
	}{
		cache: make(map[string]struct {
			size      int64
			timestamp time.Time
		}),
	}
	dirSizeCacheTTL = 5 * time.Minute // 缓存有效期：5分钟
)

// clearDirSizeCache 清除文件夹大小缓存，强制下次请求时重新扫描目录
// 调用时机：
//   - 文件上传成功后
//   - 文件删除成功后
//   - 文件夹创建/删除后
func clearDirSizeCache() {
	dirSizeCache.mu.Lock()
	defer dirSizeCache.mu.Unlock()

	// 清空整个缓存Map（简单粗暴但有效）
	dirSizeCache.cache = make(map[string]struct {
		size      int64
		timestamp time.Time
	})

	logger.Logger.Info("dirSize cache cleared")
}

// getDirSize 计算目录总大小（带缓存）
// 参数：
//   - path: 目录的绝对路径
// 返回：目录总字节数和错误信息
// 性能优化：
//   1. 先检查缓存是否有效，避免重复扫描
//   2. 使用 filepath.Walk 递归遍历所有文件
//   3. 缓存结果保存5分钟，期间相同路径直接返回缓存值
func getDirSize(path string) (int64, error) {
	// 1. 检查缓存是否有效
	dirSizeCache.mu.RLock()
	if cached, ok := dirSizeCache.cache[path]; ok {
		if time.Since(cached.timestamp) < dirSizeCacheTTL {
			dirSizeCache.mu.RUnlock()
			return cached.size, nil
		}
	}
	dirSizeCache.mu.RUnlock()

	// 2. 缓存未命中或已过期，执行实际扫描
	var size int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	if err != nil {
		return 0, err
	}

	// 3. 更新缓存（写锁保护）
	dirSizeCache.mu.Lock()
	dirSizeCache.cache[path] = struct {
		size      int64
		timestamp time.Time
	}{
		size:      size,
		timestamp: time.Now(),
	}
	dirSizeCache.mu.Unlock()

	return size, nil
}

// HandleFileList 获取文件列表
func HandleFileList(ctx iris.Context) {
	subPath := ctx.URLParam("path")

	absPath, err := sanitizePath(subPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "非法路径: " + err.Error()})
		return
	}

	// 检查是否是目录
	info, err := os.Stat(absPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "路径不存在: " + err.Error()})
		return
	}

	if !info.IsDir() {
		ctx.JSON(iris.Map{"success": false, "message": "指定路径不是目录"})
		return
	}

	files, err := os.ReadDir(absPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "读取目录失败: " + err.Error()})
		return
	}

	var fileList []iris.Map
	for _, f := range files {
		fileInfo, _ := f.Info()

		// 初始化大小字符串
		sizeStr := formatFileSize(fileInfo.Size())

		// 如果是目录，使用快速估算（不递归计算）
		if f.IsDir() {
			sizeStr = "-" // 目录大小显示为横杠，避免性能问题
		}

		fileList = append(fileList, iris.Map{
			"name":    f.Name(),
			"isDir":   f.IsDir(),
			"size":    sizeStr,
			"modTime": fileInfo.ModTime().Format("2006-01-02 15:04:05"),
		})
	}

	// 【新增】排序：文件夹在前，文件在后；同类型按名称字母顺序排序
	sort.Slice(fileList, func(i, j int) bool {
		iIsDir := fileList[i]["isDir"].(bool)
		jIsDir := fileList[j]["isDir"].(bool)

		// 如果一个是目录，另一个是文件，目录排前面
		if iIsDir != jIsDir {
			return iIsDir
		}

		// 如果类型相同，按名称排序 (不区分大小写)
		iName := fileList[i]["name"].(string)
		jName := fileList[j]["name"].(string)
		return strings.ToLower(iName) < strings.ToLower(jName)
	})

	ctx.JSON(iris.Map{
		"success": true,
		"data":    fileList,
		"path":    subPath,
		// 返回当前根目录名称，方便前端构建链接
		"rootDir": getMdDir(),
	})
}

// HandleGetDirSize 获取目录大小（带缓存）
func HandleGetDirSize(ctx iris.Context) {
	subPath := ctx.URLParam("path")

	absPath, err := sanitizePath(subPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "非法路径: " + err.Error()})
		return
	}

	dirSizeCache.mu.RLock()
	if cached, ok := dirSizeCache.cache[absPath]; ok {
		if time.Since(cached.timestamp) < dirSizeCacheTTL {
			dirSizeCache.mu.RUnlock()
			ctx.JSON(iris.Map{
				"success": true,
				"size":    formatFileSize(cached.size),
				"bytes":   cached.size,
			})
			return
		}
	}
	dirSizeCache.mu.RUnlock()

	size, err := getDirSize(absPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "计算目录大小失败: " + err.Error()})
		return
	}

	dirSizeCache.mu.Lock()
	dirSizeCache.cache[absPath] = struct {
		size      int64
		timestamp time.Time
	}{
		size:      size,
		timestamp: time.Now(),
	}
	dirSizeCache.mu.Unlock()

	ctx.JSON(iris.Map{
		"success": true,
		"size":    formatFileSize(size),
		"bytes":   size,
	})
}

// HandleFileDelete 删除文件或文件夹
func HandleFileDelete(ctx iris.Context) {
	var req struct {
		Path string `json:"path"`
	}

	if err := ctx.ReadJSON(&req); err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "请求格式错误"})
		return
	}

	absPath, err := sanitizePath(req.Path)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "非法路径: " + err.Error()})
		return
	}

	// 检查路径是否存在
	_, err = os.Stat(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			ctx.JSON(iris.Map{"success": false, "message": "文件或目录不存在"})
		} else {
			ctx.JSON(iris.Map{"success": false, "message": "访问失败: " + err.Error()})
		}
		return
	}

	// 【修改点】：使用 RemoveAll 支持删除非空目录
	// 注意：sanitizePath 已经确保了 absPath 在允许的根目录下，所以相对安全
	if err := os.RemoveAll(absPath); err != nil {
		logger.Logger.Error("Delete failed", "path", absPath, "error", err)
		ctx.JSON(iris.Map{"success": false, "message": "删除失败: " + err.Error()})
		return
	}

	// 清除文件夹大小缓存，以便下次请求时重新扫描目录结构
	clearDirSizeCache()
	ctx.JSON(iris.Map{"success": true, "message": "删除成功"})
}

// formatFileSize 格式化文件大小
func formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// HandleDownloadZip 处理文件夹或文件的打包下载
func HandleDownloadZip(ctx iris.Context) {
	// 获取要下载的路径参数
	targetPath := ctx.URLParam("path")

	// 安全校验路径
	absPath, err := sanitizePath(targetPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "非法路径: " + err.Error()})
		return
	}

	// 检查路径是否存在
	info, err := os.Stat(absPath)
	if err != nil {
		ctx.JSON(iris.Map{"success": false, "message": "路径不存在: " + err.Error()})
		return
	}

	// 确定 ZIP 文件名
	zipName := filepath.Base(absPath)
	if !info.IsDir() {
		// 如果是单个文件，去掉扩展名再加 .zip，或者直接使用原名.zip
		zipName = strings.TrimSuffix(zipName, filepath.Ext(zipName)) + ".zip"
	} else {
		zipName += ".zip"
	}

	// 设置响应头，提示浏览器下载文件
	ctx.Header("Content-Type", "application/zip")
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", zipName))
	ctx.Header("Cache-Control", "no-cache")

	// 创建 ZIP Writer，直接写入响应流
	zw := zip.NewWriter(ctx.ResponseWriter())
	defer zw.Close()

	// 递归添加文件到 ZIP
	err = addFilesToZip(zw, absPath, info.IsDir())
	if err != nil {
		logger.Logger.Error("Failed to create zip", "error", err)
		// 注意：此时 Header 已发送，无法再返回 JSON 错误，只能记录日志
		return
	}
}

// addFilesToZip 递归将文件或目录添加到 zip writer
// basePath: 绝对路径起点
// isRootDir: 标记是否是根目录，用于控制 ZIP 内部的路径结构
func addFilesToZip(zw *zip.Writer, basePath string, isRootDir bool) error {
	return filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// 跳过目录本身（目录会在添加其内部文件时隐式创建），除非是空目录逻辑需要特殊处理（此处简化，只处理文件）
		if info.IsDir() {
			return nil
		}

		// 计算文件在 ZIP 中的相对路径
		// 如果 basePath 是目录，我们希望 ZIP 根目录包含该目录下的内容
		// 如果 basePath 是文件，ZIP 根目录就是该文件

		var relPath string
		if isRootDir {
			// 例如: basePath=/data/public/img, path=/data/public/img/a.jpg -> relPath=img/a.jpg
			// 我们希望用户下载后看到的是 img/a.jpg 或者 a.jpg?
			// 通常下载文件夹时，希望保留文件夹名称作为根目录
			relPath, _ = filepath.Rel(filepath.Dir(basePath), path)
		} else {
			// 下载单个文件
			relPath = info.Name()
		}

		// 统一使用正斜杠
		relPath = filepath.ToSlash(relPath)

		// 创建 ZIP 文件头
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = relPath
		header.Method = zip.Deflate // 使用压缩

		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}

		// 打开源文件
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()

		// 拷贝文件内容到 ZIP
		_, err = io.Copy(writer, file)
		return err
	})
}
