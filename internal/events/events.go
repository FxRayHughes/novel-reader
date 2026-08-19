package events

import "github.com/wailsapp/wails/v3/pkg/application"

// Names 集中声明前后端共享的事件名，避免硬编码字符串散落各处。
const (
	Time          = "time"
	SyncCompleted = "sync:completed"
)

// Register 在 application 初始化前注册所有强类型事件，
// Wails 的 binding 生成器会据此为前端生成类型化 API。
func Register() {
	application.RegisterEvent[string](Time)
	// 同步事件只携带完成时间；具体数据已经落入 SQLite，各 Provider 收到后按职责重新读取。
	application.RegisterEvent[int64](SyncCompleted)
}
