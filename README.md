# Markdown Blog - 轻量级Markdown博客系统
### 项目介绍
markdown-blog

1. 创建项目
go mod init markdown-blog

go mod tidy

2. 运行项目
go run main.go
go run .

3. 打包项目
go build -o server.exe

3. 打包成可执行文件 linux
//尝试新的跨平台 PowerShell https://aka.ms/pscore6
$env:CGO_ENABLED=0
$env:GOOS="linux"
$env:GOARCH="amd64"
go build -o server

sudo lsof -i :5006
sudo kill -9 2444




[![Go Version](https://img.shields.io/badge/Go-1.26+-blue.svg)](https://golang.org/)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Build Status](https://img.shields.io/badge/Build-Passing-brightgreen.svg)]()

一个基于 **Go + Iris + BoltDB** 的轻量级、高性能 Markdown 博客系统，支持用户管理、角色权限控制、文件管理和数据导入导出功能。
 ![alt text](image.png)
 ![alt text](image-1.png)
 ![alt text](image-2.png)
 ![alt text](image-3.png)
 ![alt text](image-4.png)
 ![alt text](image-5.png)
 ![alt text](image-6.png)
 ![alt text](image-7.png)
---

## 🌟 特性

### ✨ 核心功能
- 📝 **Markdown 渲染**：基于 Blackfriday 引擎，支持标准 Markdown 语法
- 🔐 **用户认证系统**：注册、登录、Session 管理、密码修改
- 👥 **角色权限管理**：细粒度的 RBAC 权限控制（超级管理员、管理员、普通用户、游客）
- 📁 **文件管理**：上传、下载、删除文件，支持 ZIP 打包下载
- 💾 **数据导入导出**：支持 Excel 格式的数据备份和恢复
- ⚙️ **系统配置**：动态配置禁止注册、禁用角色、默认角色等
- 📊 **日志系统**：JSON 格式日志，支持日志轮转和自动清理

### 🚀 性能优化
- 🗄️ **嵌入式数据库**：使用 BoltDB，无需外部数据库依赖
- 💿 **内存缓存**：权限缓存、系统配置缓存、目录大小缓存
- 🔄 **定时清理**：自动清理过期 Session 和登录尝试记录
- 📦 **静态资源嵌入**：使用 `go:embed` 打包前端资源

### 🔒 安全特性
- 🛡️ **防暴力破解**：登录限流机制（5次失败锁定15分钟）
- 🔑 **密码加密**：bcrypt 哈希算法，防止彩虹表攻击
- 🍪 **HttpOnly Cookie**：防止 XSS 攻击窃取 Cookie
- 🚫 **速率限制**：全局 IP 限流（60请求/分钟），防止 DDoS
- ✅ **输入校验**：用户名白名单、路径安全检查、请求体大小限制

---

## 📋 系统要求

- **Go**: 1.26+ 
- **操作系统**: Windows / Linux / macOS
- **浏览器**: 现代浏览器（Chrome、Firefox、Safari、Edge）

---

## 🚀 快速开始

### 1. 克隆项目

```bash
git clone https://gitee.com/ujq/markdown-blog.git
cd markdown-blog
```

### 2. 安装依赖

```bash
go mod download
```

### 3. 配置文件

编辑 `config.yaml` 文件：

```yaml
server:
    port: 5006                          # Web 服务端口
    super_admin_username: admin         # 超级管理员用户名
    super_admin_password: "123456"      # 超级管理员初始密码
    dbPath: ./data/blog.db              # 数据库文件路径

markdown:
    dir: ./md                           # Markdown 文章目录
    publicdir: public                   # 公共资源目录
    cacheminutes: 3                     # 文章缓存时间（分钟）
    ignorepaths:                        # 忽略的目录
        - demo
    ignorefiles:                        # 忽略的文件
        - demo.md

site:
    title: My Markdown Blog             # 网站标题
    icp: ICP 备 00000000 号            # ICP 备案号
    copyright: 2023                     # 版权年份
    contact:                            # 联系方式
        email: your@email.com
        github: https://github.com/yourname
        wechat: "your_wechat"
        qq: "your_qq"

log:
    dir: cache/logs/                    # 日志目录
    level: DEBUG                        # 日志级别: DEBUG/INFO/WARN/ERROR
    maxsize: 10                         # 单文件最大大小 (MB)
    maxbackups: 3                       # 保留文件数量
    maxage: 7                           # 保留天数
    compress: false                     # 是否压缩旧日志
```

### 4. 创建文章目录结构

在 `md` 目录下创建你的 Markdown 文章：

```
md/
├── 01@主页 .md
├── 技术分享/
│   ├── 01@Go语言最佳实践.md
│   └── 02@Web开发指南.md
├── 生活随笔/
│   └── 01@旅行日记.md
└── 打赏作者/
    ├── alipay.png
    └── wechat.png
```

**命名规范：**
- 文件名格式：`序号@标题.md`
- 序号用于排序（如 `01@`, `02@`）
- 支持子目录分类

### 5. 运行程序

```bash
go run main.go
```

或编译后运行：

```bash
go build -o markdown-blog.exe  # Windows
go build -o markdown-blog      # Linux/macOS
./markdown-blog
```

### 6. 访问博客

打开浏览器访问：`http://localhost:5006`

**默认超级管理员账户：**
- 用户名：`admin`
- 密码：`123456`

⚠️ **首次登录后请立即修改密码！**

---

## 📖 使用说明

### 前台功能

#### 浏览文章
- 访问首页查看文章列表
- 点击文章标题阅读详细内容
- 支持目录导航和代码高亮

#### 用户注册与登录
1. 访问 `/auth/register` 注册新账户
2. 访问 `/auth/login` 登录
3. 登录后可以修改密码、查看个人信息

#### 评论系统
- 集成 Gitalk 评论插件
- 需要 GitHub 账号
- 在 `config.yaml` 中配置 Gitalk 参数

### 后台管理

访问后台需要先登录，并拥有相应权限。

#### 1. 系统配置 (`/admin/systems`)
**所需权限：** `system:config`

- 禁止新用户注册
- 禁用特定角色登录
- 设置注册默认角色
- 设置管理员添加用户的默认角色

#### 2. 数据管理 (`/admin/datas`)
**所需权限：** `data:export` / `data:import`

- **导出数据**：将用户、角色、权限、系统配置导出为 Excel
- **导入数据**：从 Excel 文件恢复数据（支持批量导入）

#### 3. 用户管理 (`/admin/users`)
**所需权限：** `user:read` / `user:create` / `user:update` / `user:delete`

- 查看所有用户列表
- 创建新用户
- 修改用户角色
- 删除用户（不能删除自己和最后一个超级管理员）
- 重置用户密码

#### 4. 角色管理 (`/admin/roles`)
**所需权限：** `role:read` / `role:create` / `role:update` / `role:delete`

- 查看角色列表和权限详情
- 创建新角色
- 修改角色权限关联
- 删除角色（需确保无用户使用该角色）

#### 5. 文件管理 (`/admin/files`)
**所需权限：** `file:read` / `file:create` / `file:download` / `file:delete`

- 浏览服务器文件
- 上传文件（支持拖拽）
- 下载单个文件或 ZIP 打包下载
- 删除文件
- 查看目录大小统计

---

## 🔐 权限系统

### 内置角色

| 角色 ID | 名称 | 说明 |
|---------|------|------|
| `super_admin` | 超级管理员 | 拥有所有权限，不可删除 |
| `admin` | 管理员 | 拥有大部分管理权限 |
| `user` | 普通用户 | 只能浏览文章 |
| `guest` | 游客 | 未登录用户，权限受限 |

### 权限模块

| 模块 | 权限 ID | 说明 |
|------|---------|------|
| **系统管理** | `system:config` | 修改系统配置 |
| **数据管理** | `data:export` | 导出数据 |
| | `data:import` | 导入数据 |
| **用户管理** | `user:read` | 查看用户列表 |
| | `user:create` | 创建用户 |
| | `user:update` | 更新用户 |
| | `user:delete` | 删除用户 |
| **角色管理** | `role:read` | 查看角色 |
| | `role:create` | 创建角色 |
| | `role:update` | 更新角色 |
| | `role:delete` | 删除角色 |
| **文件管理** | `file:read` | 查看文件 |
| | `file:create` | 上传文件 |
| | `file:download` | 下载文件 |
| | `file:delete` | 删除文件 |
| **文章阅读** | `article:read` | 阅读文章 |

### 权限检查流程

```
用户请求 → AuthMiddleware (验证Session) → RequirePermission (检查权限) → 业务逻辑
```

---

## 🛠️ 技术架构

### 技术栈

| 组件 | 技术 | 版本 | 用途 |
|------|------|------|------|
| **Web框架** | Iris | v12.2.11 | HTTP 服务器和路由 |
| **数据库** | BoltDB | v1.3.9 | 嵌入式 KV 数据库 |
| **Markdown** | Blackfriday | v2.1.0 | Markdown 解析 |
| **HTML净化** | Bluemonday | v1.0.27 | 防止 XSS 攻击 |
| **Excel处理** | Excelize | v2.10.1 | 数据导入导出 |
| **配置管理** | Viper | v1.21.0 | YAML 配置解析 |
| **密码加密** | bcrypt | - | 密码哈希 |
| **日志系统** | slog + lumberjack | - | JSON 日志和轮转 |

### 项目结构

```
markdown-blog/
├── app/                    # 应用核心逻辑
│   ├── app.go             # Web 服务器启动和路由注册
│   ├── auth.go            # 认证中间件和登录/注册逻辑
│   ├── user.go            # 用户管理（CRUD、密码修改）
│   ├── user_manager.go    # 用户管理 API 处理器
│   ├── role.go            # 角色查询
│   ├── role_manager.go    # 角色管理 API
│   ├── permission.go      # 权限定义和注入
│   ├── permission_cache.go # 权限缓存
│   ├── sessions.go        # Session 管理
│   ├── system_manager.go  # 系统配置管理
│   ├── data_manager.go    # 数据导入导出
│   ├── file_manager.go    # 文件管理
│   ├── nav.go             # 导航菜单生成
│   └── db.go              # 数据库初始化
├── api/                   # API 响应处理
├── config/                # 配置加载
├── logger/                # 日志系统
├── markdown/              # Markdown 渲染
├── server/                # 服务器配置
├── site/                  # 站点信息
├── types/                 # 类型定义
├── utils/                 # 工具函数
├── web/                   # 前端资源
│   ├── assets/            # CSS、JS、图片
│   └── views/             # HTML 模板
├── md/                    # Markdown 文章目录
├── data/                  # 数据库文件
├── cache/                 # 缓存和日志
├── public/                # 公共资源
├── config.yaml            # 配置文件
├── go.mod                 # Go 模块依赖
└── main.go                # 程序入口
```

### 数据模型

#### BoltDB Buckets

| Bucket 名称 | 用途 | Key | Value |
|------------|------|-----|-------|
| `users` | 用户信息 | 用户名 | JSON 序列化的 User 对象 |
| `roles` | 角色定义 | 角色ID | JSON 序列化的 Role 对象 |
| `permissions` | 权限定义 | 权限ID | JSON 序列化的 Permission 对象 |
| `systems` | 系统配置 | `config` | JSON 序列化的 SystemConfig |
| `sessions` | Session 存储 | Token | JSON 序列化的 Session 对象 |

---

## 🔧 高级配置

### Gitalk 评论系统集成

1. 在 GitHub 创建一个新的公开仓库（如 `mdblog`）
2. 创建 OAuth App 获取 Client ID 和 Secret
3. 在 `config.yaml` 中配置：

```yaml
gitalk:
    clientid: your_client_id
    clientsecret: your_client_secret
    repo: mdblog              # GitHub 仓库名
    owner: your_github_username
    admin:
        - your_github_username
    labels:
        - gitalk
```

### 自定义主题

前端资源位于 `web/assets/` 目录：

```
web/assets/
├── css/
│   └── style.css            # 主样式文件
├── js/
│   └── main.js              # JavaScript 逻辑
└── images/                  # 图片资源
```

修改后重新编译：

```bash
go build
```

### Nginx 反向代理配置

```nginx
server {
    listen 80;
    server_name your-domain.com;

    location / {
        proxy_pass http://127.0.0.1:5006;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # 启用 HTTPS（推荐）
    # listen 443 ssl;
    # ssl_certificate /path/to/cert.pem;
    # ssl_certificate_key /path/to/key.pem;
}


### 注意删除

    location ~ .*\.(gif|jpg|jpeg|png|bmp|swf)$
    {
        expires      30d;
        error_log /dev/null;
        access_log /dev/null;
    }

    location ~ .*\.(js|css)?$
    {
        expires      12h;
        error_log /dev/null;
        access_log /dev/null;
    }
```
![alt text](image-9.png)
![alt text](image-10.png)
![alt text](image-8.png)
---

## 📊 性能调优

### 缓存策略

| 缓存类型 | 刷新时机 | TTL | 说明 |
|---------|---------|-----|------|
| **权限缓存** | 角色/权限变更时 | 永久 | 内存中存储角色-权限映射 |
| **系统配置** | 配置更新时 | 永久 | 避免频繁读取数据库 |
| **目录大小** | 文件上传/删除后 | 5分钟 | 减少文件系统扫描 |
| **文章内容** | 文件修改后 | 可配置 | `markdown.cacheminutes` |

### 日志优化

生产环境建议配置：

```yaml
log:
    level: INFO              # 减少 DEBUG 日志
    maxsize: 50              # 增大单文件大小
    maxbackups: 10           # 保留更多历史日志
    maxage: 30               # 保留30天
    compress: true           # 启用压缩节省空间
```

### 数据库优化

BoltDB 配置已在 `db.go` 中优化：

```go
&bbolt.Options{
    Timeout:      5 * time.Second,     // 锁超时时间
    NoGrowSync:   false,               // 确保数据同步
    FreelistType: bbolt.FreelistArrayType, // 性能更好的空闲列表
}
```

---

## 🐛 故障排查

### 常见问题

#### 1. 启动失败：`failed to open db: timeout`

**原因：** 数据库文件被其他进程锁定

**解决方案：**
```bash
# 检查是否有其他实例在运行
ps aux | grep markdown-blog

# 删除锁文件（谨慎操作）
rm data/blog.db.lock
```

#### 2. 登录后访问受保护页面返回 401

**原因：** Cookie 未正确设置或 Session 失效

**排查步骤：**
1. 打开浏览器开发者工具 → Network 面板
2. 检查登录响应是否包含 `Set-Cookie` 头
3. 确认后续请求携带了 `Cookie`
4. 查看后端日志中的 Session 验证信息

#### 3. 文章无法显示

**原因：** Markdown 文件格式错误或路径问题

**解决方案：**
1. 确认文件位于 `md/` 目录下
2. 检查文件名是否符合 `序号@标题.md` 格式
3. 查看 `config.yaml` 中的 `ignorepaths` 和 `ignorefiles` 配置
4. 检查后端日志中的 Markdown 渲染错误

#### 4. 文件上传失败

**原因：** 权限不足或目录不存在

**解决方案：**
```bash
# 确保上传目录存在且有写权限
mkdir -p uploads
chmod 755 uploads

# 检查用户是否具有 file:create 权限
```

#### 5. 日志文件过大

**解决方案：**
```bash
# 手动清理旧日志
rm cache/logs/app.log.*

# 或调整 config.yaml 中的日志轮转配置
log:
    maxsize: 10
    maxbackups: 3
    compress: true
```

### 查看日志

日志文件位于 `cache/logs/app.log`，使用 JSON 格式：

```bash
# 实时查看日志
tail -f cache/logs/app.log

# 查看 ERROR 级别日志
cat cache/logs/app.log | jq 'select(.level == "ERROR")'

# 统计各日志级别数量
cat cache/logs/app.log | jq -r '.level' | sort | uniq -c
```

---

## 🤝 贡献指南

欢迎提交 Issue 和 Pull Request！

### 开发环境搭建

```bash
# 克隆仓库
git clone https://gitee.com/ujq/markdown-blog.git

# 安装依赖
go mod download

# 运行测试
go test ./...

# 代码格式化
go fmt ./...

# 静态分析
go vet ./...
```

### 提交规范

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/AmazingFeature`)
3. 提交更改 (`git commit -m 'Add some AmazingFeature'`)
4. 推送到分支 (`git push origin feature/AmazingFeature`)
5. 开启 Pull Request

---

## 📄 许可证

本项目采用 MIT 许可证 - 详见 [LICENSE](LICENSE) 文件

---

## 🙏 致谢

感谢以下开源项目：

- [Iris Web Framework](https://github.com/kataras/iris)
- [BoltDB](https://github.com/etcd-io/bbolt)
- [Blackfriday](https://github.com/russross/blackfriday)
- [Excelize](https://github.com/xuri/excelize)
- [Bluemonday](https://github.com/microcosm-cc/bluemonday)

---

## 📮 联系方式

- **Email**: 124111294@qq.com
- **GitHub**: [https://github.com/124111294](https://github.com/124111294)
- **微信**: 13665900094
- **QQ**: 124111294

---

## ⭐ Star History

如果这个项目对你有帮助，请给个 Star ⭐ 支持一下！

---

**Happy Blogging! 🎉**
