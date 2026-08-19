import type { BookDocument } from '@/services/book/BookService';

// LoadedNovel 保留页面语义名称，但数据已由 Go 后端一次性组装完成。
export type LoadedNovel = BookDocument;

export type ReadingSurface = 'paper' | 'soft' | 'focus';

export interface ReaderSettings {
  fontSize: number;
  lineHeight: number;
  contentWidth: number;
  surface: ReadingSurface;
}

export interface ReaderProgress {
  chapterIndex: number;
  scrollRatio: number;
}

export interface OpenBookCopy {
  title: string;
  message: string;
  buttonText: string;
  fileType: string;
}
