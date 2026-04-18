package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"markdown-blog/logger"
	"time"

	"github.com/kataras/iris/v12"
	"github.com/xuri/excelize/v2"
	"go.etcd.io/bbolt"
)

// allowedBuckets 定义允许导出/导入的Bucket白名单
// 用途：防止未授权访问敏感数据（如sessions）
var allowedBuckets = map[string]bool{
	BucketSystems:     true,
	BucketUsers:       true,
	BucketRoles:       true,
	BucketPermissions: true,
}

// isValidBucket 检查Bucket名称是否在白名单中
// 参数：
//   - bucket: Bucket名称
// 返回：是否合法
func isValidBucket(bucket string) bool {
	return allowedBuckets[bucket]
}

// HandleExportToExcel 导出 Excel 文件
// 参数：
//   - ctx: Iris上下文，URL参数中包含bucket名称
// 响应：Excel文件下载
// 安全特性：
//   1. 白名单校验，防止访问未授权的Bucket
//   2. 文件名包含时间戳，便于版本管理
func HandleExportToExcel(ctx iris.Context) {
	bucket := ctx.Params().Get("bucket")

	// 安全校验：检查Bucket是否在白名单中
	if !isValidBucket(bucket) {
		ctx.StatusCode(iris.StatusBadRequest)
		ctx.JSON(iris.Map{"error": "Invalid bucket name"})
		return
	}

	data, err := ExportToExcel(bucket)
	if err != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		ctx.JSON(iris.Map{"error": err.Error()})
		return
	}

	filename := fmt.Sprintf("%s_backup_%s.xlsx", bucket, time.Now().Format("20060102_150405"))
	ctx.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	ctx.Write(data)
}

// ExportToExcel 将指定 bucket 的数据导出为 Excel 字节流
func ExportToExcel(bucketName string) ([]byte, error) {
	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	// 创建 sheet，命名为 Data
	sheetName := "Data"
	index, err := f.NewSheet(sheetName)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(index)

	// 设置表头
	headers := []string{"Key (ID)", "Value (JSON Data)"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheetName, cell, h)
	}

	// 读取 Bucket 数据
	err = db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketName))
		if b == nil {
			return fmt.Errorf("bucket %s not found", bucketName)
		}

		row := 2 // 从第二行开始写数据
		return b.ForEach(func(k, v []byte) error {
			// 写入 Key
			keyCell, _ := excelize.CoordinatesToCellName(1, row)
			f.SetCellValue(sheetName, keyCell, string(k))

			// 写入 Value
			valCell, _ := excelize.CoordinatesToCellName(2, row)
			// 尝试格式化 JSON 以便在 Excel 中更易读（可选，如果数据量大可能影响性能，这里保持原始字符串以确保准确性）
			f.SetCellValue(sheetName, valCell, string(v))

			row++
			return nil
		})
	})

	if err != nil {
		return nil, err
	}

	// 删除默认生成的 Sheet1
	f.DeleteSheet("Sheet1")

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// HandleImportFromExcel 从 Excel 文件导入数据到指定 bucket
// 参数：
//   - ctx: Iris上下文，URL参数中包含bucket名称，表单中包含file字段
// 响应：JSON格式的成功/失败消息和导入数量
// 安全特性：
//   1. 白名单校验，防止写入未授权的Bucket
//   2. 文件大小限制（10MB），防止内存溢出
//   3. 原子性操作：在单个事务中完成所有导入，失败则回滚
func HandleImportFromExcel(ctx iris.Context) {
	bucket := ctx.Params().Get("bucket")

	// 安全校验：检查Bucket是否在白名单中
	if !isValidBucket(bucket) {
		ctx.StatusCode(iris.StatusBadRequest)
		ctx.JSON(iris.Map{"error": "Invalid bucket name"})
		return
	}

	// 获取上传的文件
	file, info, err := ctx.FormFile("file")
	if err != nil {
		ctx.StatusCode(iris.StatusBadRequest)
		ctx.JSON(iris.Map{"error": "No file uploaded or invalid form data"})
		return
	}
	defer file.Close()

	// 限制文件大小 (10MB)，防止内存溢出攻击
	if info.Size > 10*1024*1024 {
		ctx.StatusCode(iris.StatusBadRequest)
		ctx.JSON(iris.Map{"error": "File too large (max 10MB)"})
		return
	}

	// 读取文件内容到内存
	buf := bytes.NewBuffer(nil)
	if _, err := io.Copy(buf, file); err != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		ctx.JSON(iris.Map{"error": err.Error()})
		return
	}

	count, err := ImportFromExcel(bucket, buf.Bytes())
	if err != nil {
		ctx.StatusCode(iris.StatusInternalServerError)
		ctx.JSON(iris.Map{"error": err.Error()})
		return
	}

	ctx.JSON(iris.Map{
		"message": fmt.Sprintf("Import successful. Updated/Inserted %d records.", count),
		"count":   count,
	})
}

// ImportFromExcel 从 Excel 字节流导入数据到指定 bucket
// 参数：
//   - bucketName: 目标Bucket名称（需通过白名单校验）
//   - data: Excel文件的二进制内容
// 返回：成功导入的记录数和错误信息
// 
// 安全特性：
//   1. JSON格式校验：对于Users/Roles/Permissions Bucket，验证Value是否为合法JSON
//   2. 原子性操作：所有写入在一个事务中完成，任何一行失败都会回滚整个导入
//   3. 空Key跳过：忽略没有Key的行，避免无效数据
// 
// 性能优化：
//   1. 预解析所有行，提前发现格式错误，避免部分导入后失败
//   2. 批量写入：在单个事务中完成所有Put操作，减少磁盘I/O
func ImportFromExcel(bucketName string, data []byte) (int, error) {
	// 1. 打开Excel文件
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("failed to open excel: %v", err)
	}
	defer f.Close()

	// 2. 确定工作表名称（优先使用"Data"，否则使用第一个工作表）
	sheetName := "Data"
	if _, err := f.GetSheetIndex(sheetName); err != nil {
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return 0, fmt.Errorf("no sheets found in excel")
		}
		sheetName = sheets[0] // 降级策略：使用第一个工作表
	}

	// 3. 读取所有行数据
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return 0, fmt.Errorf("failed to read rows: %v", err)
	}

	// 4. 校验是否有数据行（至少需要表头+1行数据）
	if len(rows) < 2 {
		return 0, fmt.Errorf("empty excel or no data rows (header only)")
	}

	// 5. 预解析所有待写入的数据（提前发现格式错误）
	type pendingWrite struct {
		key   string
		value string
		row   int // 行号，用于错误提示
	}

	var pendingWrites []pendingWrite

	for i, row := range rows {
		// 跳过表头
		if i == 0 {
			continue
		}

		// 跳过列数不足的行
		if len(row) < 2 {
			logger.Logger.Warn("Skipping row with insufficient columns", "row", i+1)
			continue
		}

		key := row[0]
		value := row[1]

		// 跳过空Key的行
		if key == "" {
			continue
		}

		// 【重要】对特定Bucket进行JSON格式校验，防止导入损坏数据
		if bucketName == BucketUsers || bucketName == BucketRoles || bucketName == BucketPermissions {
			var js json.RawMessage
			if err := json.Unmarshal([]byte(value), &js); err != nil {
				return 0, fmt.Errorf("row %d (Key: '%s') contains invalid JSON: %v. Please ensure the value is a valid JSON string.", i+1, key, err)
			}
		}

		pendingWrites = append(pendingWrites, pendingWrite{key: key, value: value, row: i + 1})
	}

	// 6. 在单个事务中批量写入数据库（原子性保证）
	successCount := 0
	importErr := db.Update(func(tx *bbolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists([]byte(bucketName))
		if err != nil {
			return err
		}

		for _, pw := range pendingWrites {
			if err := b.Put([]byte(pw.key), []byte(pw.value)); err != nil {
				// 发生错误时，bbolt会自动回滚整个事务
				return fmt.Errorf("failed to put key %s at row %d: %v", pw.key, pw.row, err)
			}
			successCount++
		}
		return nil
	})

	if importErr != nil {
		return 0, fmt.Errorf("import failed (transaction rolled back): %v", importErr)
	}

	// 7. 如果导入的是角色或权限数据，刷新内存缓存
	if bucketName == BucketRoles || bucketName == BucketPermissions {
		if err := RefreshPermissionCache(); err != nil {
			logger.Logger.Error("Failed to refresh permission cache after import", "error", err)
			// 注意：这里不返回错误，因为数据已经成功导入，只是缓存未更新
		}
	}

	return successCount, nil
}
