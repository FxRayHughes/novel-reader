import type { Messages } from '@/i18n';

export const readerPageZhCN: Messages = {
  reader: {
    appName: '墨读',
    open: '打开 TXT',
    openAnother: '更换书籍',
    backToLibrary: '返回书架',
    openDialog: {
      title: '选择 TXT 小说',
      message: '支持 UTF-8、UTF-16 和 GB18030 编码',
      button: '打开',
      fileType: 'TXT 文本',
    },
    catalog: '目录',
    catalogSearch: '搜索章节',
    catalogSummary: '{{chapters}} 章 · {{encoding}}',
    previous: '上一章',
    next: '下一章',
    settings: '阅读设置',
    loading: '正在读取小说…',
    error: '无法读取这个文件',
    dismiss: '关闭提示',
    empty: {
      eyebrow: '本地 TXT 阅读器',
      title: '把长篇故事装进一张安静的书页',
      description: '自动识别常见章节格式，支持中文编码，并为每本书保存阅读进度。文件只在本机读取。',
      action: '选择小说',
    },
    preface: '开始阅读',
    fallbackChapter: '第 {{index}} 页',
    volumeFallback: '正文',
    chapterProgress: '本章 {{percent}}%',
    settingsPanel: {
      fontSize: '字号',
      lineHeight: '行距',
      contentWidth: '版心宽度',
      surface: '纸张',
      paper: '明净',
      soft: '柔和',
      focus: '专注',
    },
  },
};
