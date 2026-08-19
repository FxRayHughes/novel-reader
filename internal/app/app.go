// Package app 封装 Wails 应用的启动逻辑。
// main.go 只保留 embed.FS 与 Run 调用，业务装配集中在这里。
package app

import (
	"embed"
	"fmt"
	"log/slog"
	"time"

	"novelreader/internal/events"
	"novelreader/internal/services/appsettings"
	"novelreader/internal/services/book"
	"novelreader/internal/services/greet"
	"novelreader/internal/services/library"
	"novelreader/internal/services/preferences"
	"novelreader/internal/services/storagesvc"
	"novelreader/internal/services/subprocess"
	"novelreader/internal/services/syncclient"
	"novelreader/internal/storage"
	"novelreader/internal/utils/httpx"
	"novelreader/internal/utils/logx"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Run 创建 Wails 应用、注册服务、打开主窗口并启动事件循环。
// assets 由调用方（main.go）通过 //go:embed 注入。
func Run(assets embed.FS, trayIcon []byte) error {
	// —— 工具层先就绪：日志 → HTTP UA → 后续模块都能直接用 ——
	if err := logx.Init(logx.Config{
		Level:          slog.LevelInfo,
		ConsoleEnabled: true,
	}); err != nil {
		// 日志初始化失败不应阻断启动；降级到默认 stderr logger（logx.For 内部已兜底）
		fmt.Println("warn: logx init failed:", err)
	}
	defer logx.Close()
	httpx.SetUserAgent("NovelReader/1.0 (+wails-v3)")

	events.Register()

	// —— 持久化层启动顺序 ——
	// 1) 读 storage.json：用户自定义路径 / 默认路径
	// 2) 用 effectivePath 打开 SQLite（PRAGMA + AutoMigrate + IntegrityCheck）
	// 3) 包成 Holder，业务 service 全部走 holder.Current() 拿活跃 DB
	cfgMgr, err := storage.LoadConfig()
	if err != nil {
		return fmt.Errorf("load storage config: %w", err)
	}
	dbPath, err := cfgMgr.EffectiveDBPath()
	if err != nil {
		return fmt.Errorf("resolve db path: %w", err)
	}
	db, err := storage.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	holder := storage.NewHolder(db)
	logx.For("app").Info("storage opened", "path", dbPath)

	// subprocess service 需要 *application.App 才能向前端 Emit 事件。
	// 但 application.New 又需要 services 列表 —— 用预创建 + Bind 模式：
	//   先 new 一个空 service 占位，然后在 app.New 之后回填 app 引用。
	subSvc := subprocess.New(nil) // app 暂为 nil
	childWinSvc := NewChildWindowService()
	syncSvc := syncclient.New(holder, logx.For("syncclient"))

	app := application.New(application.Options{
		Name:        "墨读",
		Description: "专注于本地 TXT 小说的桌面阅读器",
		Services: []application.Service{
			application.NewService(greet.New()),
			application.NewService(preferences.New(holder)),
			application.NewService(appsettings.New(holder)),
			application.NewService(book.New()),
			application.NewService(library.New(holder)),
			application.NewService(storagesvc.New(holder, cfgMgr)),
			application.NewService(syncSvc),
			application.NewService(subSvc),
			application.NewService(childWinSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	subSvc.AttachApp(app)
	childWinSvc.AttachApp(app)
	syncSvc.AttachApp(app)
	// 周期同步由 Go 后台调度，窗口页面卸载不会中断跨设备一致性。
	syncSvc.Start()
	defer syncSvc.Close()

	app.Window.NewWithOptions(windowOptions())

	// 系统托盘默认禁用，后续通过配置启用
	// setupSystray(app, trayIcon)

	go emitTimeLoop(app)

	return app.Run()
}

// emitTimeLoop 演示后端主动推事件给前端的链路。
// 真实业务可参考此结构注册自己的后台 goroutine。
func emitTimeLoop(app *application.App) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for range ticker.C {
		app.Event.Emit(events.Time, time.Now().Format(time.RFC1123))
	}
}
