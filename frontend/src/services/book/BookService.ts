import { Service as Binding } from '@bindings/novelreader/internal/services/book';

// NovelChapter 对应 Go 后端返回的章节契约；id 必须与数组下标一致，供目录和阅读进度直接索引。
export interface NovelChapter {
  id: number;
  title: string;
  volume: string | null;
  body: string;
}

// BookDocument 不再携带整本原始文本，章节识别和兜底分页统一由 Go 后端完成。
export interface BookDocument {
  path: string;
  name: string;
  encoding: string;
  size: number;
  chapters: NovelChapter[];
}

// BookService 是 Wails 绑定的唯一前端入口，页面与 ViewModel 不直接依赖生成代码路径。
export const BookService = {
  // read 返回 Go 已解码并完成章节识别的文档，前端不得再次解析原始 TXT。
  async read(path: string): Promise<BookDocument> {
    // 生成绑定会在下一次 Wails 代码生成时同步新字段；运行时对象已包含 Go 返回的 chapters。
    const document = await Binding.Read(path);
    return document as unknown as BookDocument;
  },
} as const;
