import type { Messages } from '@/i18n';

export const readerPageEnUS: Messages = {
  reader: {
    appName: 'Inkread',
    open: 'Open TXT',
    openAnother: 'Change book',
    backToLibrary: 'Back to library',
    openDialog: {
      title: 'Choose a TXT novel',
      message: 'Supports UTF-8, UTF-16 and GB18030 encodings',
      button: 'Open',
      fileType: 'TXT text',
    },
    catalog: 'Contents',
    catalogSearch: 'Search chapters',
    catalogSummary: '{{chapters}} chapters · {{encoding}}',
    previous: 'Previous',
    next: 'Next',
    settings: 'Reading settings',
    loading: 'Opening novel…',
    error: 'Unable to open this file',
    dismiss: 'Dismiss',
    empty: {
      eyebrow: 'Local TXT reader',
      title: 'A quiet page for long stories',
      description: 'Detects common chapter formats, handles Chinese encodings, and remembers progress for every book. Files stay on this device.',
      action: 'Choose a novel',
    },
    preface: 'Start reading',
    fallbackChapter: 'Page {{index}}',
    volumeFallback: 'Text',
    chapterProgress: '{{percent}}% of chapter',
    settingsPanel: {
      fontSize: 'Font size',
      lineHeight: 'Line height',
      contentWidth: 'Page width',
      surface: 'Paper',
      paper: 'Clean',
      soft: 'Soft',
      focus: 'Focus',
    },
  },
};
