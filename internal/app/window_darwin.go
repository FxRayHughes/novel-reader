//go:build darwin

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// windowOptions 为 macOS 平台返回沉浸式标题栏配置，
// 保留系统红绿灯按钮（traffic lights），但隐藏标题栏背景，
// 让前端在按钮右侧绘制自定义标题文本。必须使用 Hidden 而非 HiddenInset：
// HiddenInset 会创建原生 toolbar，并把红绿灯垂直居中到自绘标题栏下方。
func windowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:            "墨读",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
		Mac: application.MacWindow{
			// 拖拽热区与前端 36px 标题栏一致；它不负责控制红绿灯坐标。
			InvisibleTitleBarHeight: 36,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHidden,
		},
	}
}
