package servers

// ServerConfig 定义 Web 服务器的配置
type Config struct {
	Port               int    `mapstructure:"port" yaml:"port"`                                 // 服务监听端口
	SuperAdminUsername string `mapstructure:"super_admin_username" yaml:"super_admin_username"` // 超级管理员用户名（建议通过环境变量 BLOG_SERVER_SUPER_ADMIN_USERNAME 设置）
	SuperAdminPassword string `mapstructure:"super_admin_password" yaml:"super_admin_password"` // 超级管理员密码（建议通过环境变量 BLOG_SERVER_SUPER_ADMIN_PASSWORD 设置，生产环境请使用强密码）
	DbPath             string `mapstructure:"dbPath" yaml:"dbPath"`                             // 数据库文件路径
}

var DefaultConfig = Config{
	Port:               5006,
	SuperAdminUsername: "admin",
	SuperAdminPassword: "123456",
	DbPath:             "./data/blog.db",
}
