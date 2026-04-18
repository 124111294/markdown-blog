package site

// ContactConfig 站长联系方式配置
type ContactConfig struct {
	Email  string `mapstructure:"email" yaml:"email"`   // 联系邮箱
	GitHub string `mapstructure:"github" yaml:"github"` // GitHub 主页链接
	WeChat string `mapstructure:"wechat" yaml:"wechat"` // 微信号
	QQ     string `mapstructure:"qq" yaml:"qq"`         // QQ 号
}

// Config 站点基础配置
type Config struct {
	Title     string        `mapstructure:"title" yaml:"title"`         // 网站标题
	Index     string        `mapstructure:"index" yaml:"index"`         // 首页路径 (例如: home 或 README)
	ICP       string        `mapstructure:"icp" yaml:"icp"`             // ICP 备案号
	ISF       string        `mapstructure:"isf" yaml:"isf"`             // 公安备案号或其他标识
	Copyright int64         `mapstructure:"copyright" yaml:"copyright"` // 版权起始年份
	Contact   ContactConfig `mapstructure:"contact" yaml:"contact"`     // 站长联系方式配置
}

// DefaultConfig 返回默认的站点配置
var DefaultConfig = Config{
	Title:     "My Markdown Blog",
	Index:     "", // 空表示自动选择第一个文章
	ICP:       "ICP 备 00000000 号",
	ISF:       "ISF 备 00000000 号",
	Copyright: 2023, // 默认当前年份或固定年份
	Contact: ContactConfig{
		Email:  "124111294@qq.com",
		GitHub: "https://github.com/124111294",
		WeChat: "13665900094",
		QQ:     "124111294",
	},
}
