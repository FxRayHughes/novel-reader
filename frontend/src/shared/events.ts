// 应用启动后由后端定时推送的事件名集合，
// 与 internal/events/events.go 中的常量保持同步。
export const AppEvents = {
  Time: 'time',
  // 浏览器内事件通知各 Provider 重新读取刚由 Go 同步写入 SQLite 的配置。
  SettingsSynced: 'sync:completed',
} as const;

export type AppEventName = (typeof AppEvents)[keyof typeof AppEvents];
