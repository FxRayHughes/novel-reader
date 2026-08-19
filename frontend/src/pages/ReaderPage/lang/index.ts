import { localeRegistry } from '@/i18n';
import { readerPageEnUS } from './en-US';
import { readerPageZhCN } from './zh-CN';

let registered = false;

// registerReaderPageLocales 将阅读器文案合并到基座语言注册表，保持页面模块可独立拆分。
export const registerReaderPageLocales = (): void => {
  if (registered) return;
  localeRegistry.extend('zh-CN', readerPageZhCN);
  localeRegistry.extend('en-US', readerPageEnUS);
  registered = true;
};
