import { useEffect, useState } from 'react';
import { Box } from '@mui/material';
import { I18nProvider, registerFoundationLocales } from '@/i18n';
import { TitleBar } from '@/components/TitleBar';
import { HomePage, registerHomePageLocales } from '@/pages/HomePage';
import { ReaderPage, registerReaderPageLocales } from '@/pages/ReaderPage';
import { FoundationThemeProvider, registerFoundationThemes } from '@/styles/themes';
import { SyncService } from '@/services';
import { AppEvents } from '@/shared/events';

// 注册顺序必须保持“基础资源 → 页面扩展”，否则页面语言包找不到目标 locale。
registerFoundationThemes();
registerFoundationLocales();
registerHomePageLocales();
registerReaderPageLocales();

// App 只负责书架与阅读器之间的主任务切换；具体数据分别由两个页面的 ViewModel 管理。
export const App = () => {
  const [readerPath, setReaderPath] = useState<string | null>(null);

  useEffect(() => SyncService.onCompleted(() => {
    // Wails 事件桥接为浏览器事件，让多个 Provider 无需各自重复订阅原生运行时。
    window.dispatchEvent(new Event(AppEvents.SettingsSynced));
  }), []);

  return (
    <I18nProvider>
      <FoundationThemeProvider>
        <Box sx={{ height: '100vh', display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
          <TitleBar />
          {readerPath ? (
            <ReaderPage initialPath={readerPath} onBack={() => setReaderPath(null)} />
          ) : (
            <HomePage onOpenBook={setReaderPath} />
          )}
        </Box>
      </FoundationThemeProvider>
    </I18nProvider>
  );
};
