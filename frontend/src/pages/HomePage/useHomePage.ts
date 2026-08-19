import { useCallback, useEffect, useState } from 'react';
import { NativeDialogs } from '@/services/dialogs/NativeDialogs';
import { LibraryService, type LibraryBook } from '@/services/library/LibraryService';
import { AppEvents } from '@/shared/events';

export interface ImportBookCopy {
  title: string;
  message: string;
  buttonText: string;
  fileType: string;
}

export interface UseHomePageResult {
  books: LibraryBook[];
  loading: boolean;
  error: string | null;
  importBooks: (copy: ImportBookCopy) => Promise<void>;
  removeBook: (path: string) => Promise<void>;
  setVisibility: (path: string, publicBook: boolean) => Promise<void>;
  refresh: () => Promise<void>;
}

// useHomePage 管理书架数据与原生文件选择；展示文案仍由页面通过 i18n 提供。
export const useHomePage = (): UseHomePageResult => {
  const [books, setBooks] = useState<LibraryBook[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async (): Promise<void> => {
    setLoading(true);
    setError(null);
    try {
      setBooks(await LibraryService.list());
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void LibraryService.list().then((items) => {
      if (!cancelled) setBooks(items);
    }).catch((reason: unknown) => {
      if (!cancelled) setError(reason instanceof Error ? reason.message : String(reason));
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    // 周期同步可能在首页打开时下载或删除书籍，完成事件后重新读取 Go 书架快照。
    const handleSyncCompleted = (): void => { void refresh(); };
    window.addEventListener(AppEvents.SettingsSynced, handleSyncCompleted);
    return () => window.removeEventListener(AppEvents.SettingsSynced, handleSyncCompleted);
  }, [refresh]);

  const importBooks = useCallback(async (copy: ImportBookCopy): Promise<void> => {
    const paths = await NativeDialogs.openFiles({
      title: copy.title,
      message: copy.message,
      buttonText: copy.buttonText,
      filters: [{ displayName: copy.fileType, pattern: '*.txt' }],
    });
    if (paths.length === 0) return;

    setLoading(true);
    setError(null);
    try {
      setBooks(await LibraryService.add(paths));
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setLoading(false);
    }
  }, []);

  const removeBook = useCallback(async (path: string): Promise<void> => {
    setError(null);
    try {
      await LibraryService.remove(path);
      setBooks((current) => current.filter((book) => book.path !== path));
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    }
  }, []);

  const setVisibility = useCallback(async (path: string, publicBook: boolean): Promise<void> => {
    setError(null);
    try {
      await LibraryService.setVisibility(path, publicBook);
      // 先就地更新避免整页闪烁；Go 已更新 UpdatedAt，下一次同步会把可见性可靠传播到服务端。
      setBooks((current) => current.map((book) => (
        book.path === path ? { ...book, public: publicBook, syncStatus: book.syncStatus === 'local' ? 'local' : 'pending' } : book
      )));
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    }
  }, []);

  return { books, loading, error, importBooks, removeBook, setVisibility, refresh };
};
