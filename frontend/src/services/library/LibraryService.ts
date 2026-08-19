// LibraryService 收口 Wails 生成绑定，页面只依赖稳定的 camelCase 数据契约。
import { Service as Binding } from '@bindings/novelreader/internal/services/library';

// LibraryBook 对应 Go 书架服务返回的卡片数据，不包含小说正文。
export interface LibraryBook {
  path: string;
  bookKey: string;
  title: string;
  author: string;
  category: string;
  size: number;
  addedAt: number;
  lastOpenedAt: number;
  available: boolean;
  // public 决定连接同步服务后是否出现在所有用户可见的书集中，默认开启。
  public: boolean;
  // 状态由 Go 根据同步提交边界计算，避免前端自行推断敏感账户数据。
  syncStatus: 'local' | 'pending' | 'synced' | 'error';
}

export const LibraryService = {
  // list 按后端定义的最近阅读顺序返回完整书架。
  async list(): Promise<LibraryBook[]> {
    return await Binding.List() as LibraryBook[];
  },

  // add 批量导入路径；去重与元数据提取统一由 Go 处理。
  async add(paths: string[]): Promise<LibraryBook[]> {
    return await Binding.Add(paths) as LibraryBook[];
  },

  // markOpened 只更新书架排序时间，不保存正文或阅读进度。
  async markOpened(path: string): Promise<void> {
    await Binding.MarkOpened(path);
  },

  // remove 仅删除书架索引，不触碰用户磁盘上的原始 TXT。
  async remove(path: string): Promise<void> {
    await Binding.Remove(path);
  },

  // setVisibility 只修改书籍共享范围，正文仍留在个人书架中。
  async setVisibility(path: string, publicBook: boolean): Promise<void> {
    await Binding.SetVisibility(path, publicBook);
  },
} as const;
