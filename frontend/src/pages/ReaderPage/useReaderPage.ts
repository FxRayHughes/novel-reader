import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { NativeDialogs } from '@/services/dialogs/NativeDialogs';
import { PreferencesService } from '@/services/preferences/PreferencesService';
import { BookService } from '@/services/book/BookService';
import { LibraryService } from '@/services/library/LibraryService';
import { SyncService } from '@/services/sync/SyncService';
import type { LoadedNovel, OpenBookCopy, ReaderProgress, ReaderSettings } from './types';

// 持久化键带版本号，后续调整结构时可以迁移而不误读旧数据。
const SETTINGS_KEY = 'reader.settings.v1';
const LAST_BOOK_KEY = 'reader.lastBook.v1';
const PROGRESS_PREFIX = 'reader.progress.v1:';

export const DEFAULT_READER_SETTINGS: ReaderSettings = {
  fontSize: 19,
  lineHeight: 1.9,
  contentWidth: 760,
  surface: 'paper',
};

const isReaderSettings = (value: unknown): value is ReaderSettings => {
  if (typeof value !== 'object' || value === null) return false;
  const settings = value as Partial<ReaderSettings>;
  return typeof settings.fontSize === 'number'
    && typeof settings.lineHeight === 'number'
    && typeof settings.contentWidth === 'number'
    && (settings.surface === 'paper' || settings.surface === 'soft' || settings.surface === 'focus');
};

const progressKey = (path: string): string => `${PROGRESS_PREFIX}${path}`;

export interface UseReaderPageResult {
  novel: LoadedNovel | null;
  activeChapterIndex: number;
  settings: ReaderSettings;
  loading: boolean;
  errorDetail: string | null;
  catalogOpen: boolean;
  restoreScrollRatio: number;
  openBook: (copy: OpenBookCopy) => Promise<void>;
  selectChapter: (index: number) => void;
  previousChapter: () => void;
  nextChapter: () => void;
  updateSettings: (patch: Partial<ReaderSettings>) => void;
  updateScrollProgress: (ratio: number) => void;
  toggleCatalog: () => void;
  dismissError: () => void;
}

export interface UseReaderPageOptions {
  initialPath?: string;
}

// useReaderPage 集中管理文件读取、章节状态和 SQLite 持久化；View 只负责呈现与 DOM 滚动。
export const useReaderPage = ({ initialPath }: UseReaderPageOptions = {}): UseReaderPageResult => {
  const [novel, setNovel] = useState<LoadedNovel | null>(null);
  const [activeChapterIndex, setActiveChapterIndex] = useState(0);
  const [settings, setSettings] = useState<ReaderSettings>(DEFAULT_READER_SETTINGS);
  const [loading, setLoading] = useState(false);
  const [errorDetail, setErrorDetail] = useState<string | null>(null);
  const [catalogOpen, setCatalogOpen] = useState(true);
  const [restoreScrollRatio, setRestoreScrollRatio] = useState(0);
  const settingsTimerRef = useRef<number | null>(null);
  const progressTimerRef = useRef<number | null>(null);

  const loadBook = useCallback(async (path: string): Promise<void> => {
    setLoading(true);
    setErrorDetail(null);
    try {
      const document = await BookService.read(path);
      const [savedProgress] = await Promise.all([
        PreferencesService.get<ReaderProgress>(progressKey(document.path)),
        // 书架排序写入失败不应阻断本地阅读，阅读进度仍按原流程保存。
        LibraryService.markOpened(document.path).catch(() => undefined),
      ]);
      const chapterIndex = Math.min(
        Math.max(savedProgress?.chapterIndex ?? 0, 0),
        Math.max(document.chapters.length - 1, 0),
      );

      setNovel(document);
      setActiveChapterIndex(chapterIndex);
      setRestoreScrollRatio(savedProgress?.scrollRatio ?? 0);
      await PreferencesService.set(LAST_BOOK_KEY, document.path);
    } catch (error: unknown) {
      setErrorDetail(error instanceof Error ? error.message : String(error));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    const restoredPath = initialPath
      ? Promise.resolve(initialPath)
      : PreferencesService.get<string>(LAST_BOOK_KEY);
    void Promise.all([
      PreferencesService.get<ReaderSettings>(SETTINGS_KEY),
      restoredPath,
    ]).then(([savedSettings, bookPath]) => {
      if (cancelled) return;
      if (isReaderSettings(savedSettings)) setSettings(savedSettings);
      if (bookPath) void loadBook(bookPath);
    }).catch(() => {
      // 启动恢复失败不阻断空白阅读器，用户仍可重新打开文件。
    });
    return () => {
      cancelled = true;
    };
  }, [initialPath, loadBook]);

  useEffect(() => () => {
    if (settingsTimerRef.current !== null) window.clearTimeout(settingsTimerRef.current);
    if (progressTimerRef.current !== null) window.clearTimeout(progressTimerRef.current);
  }, []);

  const openBook = useCallback(async (copy: OpenBookCopy): Promise<void> => {
    const path = await NativeDialogs.openFile({
      title: copy.title,
      message: copy.message,
      buttonText: copy.buttonText,
      filters: [{ displayName: copy.fileType, pattern: '*.txt' }],
    });
    if (path) await loadBook(path);
  }, [loadBook]);

  const persistProgress = useCallback((chapterIndex: number, scrollRatio: number): void => {
    if (!novel) return;
    if (progressTimerRef.current !== null) window.clearTimeout(progressTimerRef.current);
    progressTimerRef.current = window.setTimeout(() => {
      void PreferencesService.set(progressKey(novel.path), { chapterIndex, scrollRatio });
    }, 240);
  }, [novel]);

  const selectChapter = useCallback((index: number): void => {
    if (!novel || index < 0 || index >= novel.chapters.length) return;
    setActiveChapterIndex(index);
    setRestoreScrollRatio(0);
    persistProgress(index, 0);
  }, [novel, persistProgress]);

  const previousChapter = useCallback((): void => {
    selectChapter(activeChapterIndex - 1);
  }, [activeChapterIndex, selectChapter]);

  const nextChapter = useCallback((): void => {
    if (!novel || activeChapterIndex >= novel.chapters.length - 1) return;
    const nextIndex = activeChapterIndex + 1;
    setActiveChapterIndex(nextIndex);
    setRestoreScrollRatio(0);
    if (progressTimerRef.current !== null) window.clearTimeout(progressTimerRef.current);
    // 翻到下一章是明确的阅读检查点：先立即落库，再触发增量同步，确保服务端拿到新章节。
    void PreferencesService.set(progressKey(novel.path), { chapterIndex: nextIndex, scrollRatio: 0 })
      .then(async () => {
        const status = await SyncService.getStatus();
        if (status.connected) await SyncService.syncNow(false);
      })
      .catch(() => {
        // 本地页面切换不因网络或同步账户状态失败而回滚，错误会记录在同步档案中供首页展示。
      });
  }, [activeChapterIndex, novel]);

  const updateSettings = useCallback((patch: Partial<ReaderSettings>): void => {
    setSettings((current) => {
      const next = { ...current, ...patch };
      if (settingsTimerRef.current !== null) window.clearTimeout(settingsTimerRef.current);
      settingsTimerRef.current = window.setTimeout(() => {
        void PreferencesService.set(SETTINGS_KEY, next);
      }, 180);
      return next;
    });
  }, []);

  const updateScrollProgress = useCallback((ratio: number): void => {
    setRestoreScrollRatio(ratio);
    persistProgress(activeChapterIndex, ratio);
  }, [activeChapterIndex, persistProgress]);

  const value = useMemo<UseReaderPageResult>(() => ({
    novel,
    activeChapterIndex,
    settings,
    loading,
    errorDetail,
    catalogOpen,
    restoreScrollRatio,
    openBook,
    selectChapter,
    previousChapter,
    nextChapter,
    updateSettings,
    updateScrollProgress,
    toggleCatalog: () => setCatalogOpen((current) => !current),
    dismissError: () => setErrorDetail(null),
  }), [
    novel,
    activeChapterIndex,
    settings,
    loading,
    errorDetail,
    catalogOpen,
    restoreScrollRatio,
    openBook,
    selectChapter,
    previousChapter,
    nextChapter,
    updateSettings,
    updateScrollProgress,
  ]);

  return value;
};
