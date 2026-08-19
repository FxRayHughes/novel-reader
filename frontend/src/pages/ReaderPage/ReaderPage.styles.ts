import type { SxProps, Theme } from '@mui/material';
import type { ReaderSettings } from './types';

export const readerPageStyles = (theme: Theme, settings: ReaderSettings): Record<string, SxProps<Theme>> => {
  const fp = theme.palette.foundation;
  const readingBackground = settings.surface === 'paper'
    ? fp.bg.content
    : settings.surface === 'soft'
      ? fp.bg.surface
      : fp.bg.elevated;

  return {
    root: {
      flex: 1,
      minHeight: 0,
      position: 'relative',
      display: 'flex',
      flexDirection: 'column',
      color: fp.text.primary,
      backgroundColor: fp.bg.content,
      overflow: 'hidden',
    },
    toolbar: {
      minHeight: 54,
      px: 1.5,
      display: 'flex',
      alignItems: 'center',
      gap: 1,
      borderBottom: `1px solid ${fp.divider}`,
      backgroundColor: fp.bg.base,
    },
    toolbarTitle: {
      minWidth: 0,
      flex: 1,
      fontSize: 14,
      fontWeight: 650,
      overflow: 'hidden',
      textOverflow: 'ellipsis',
      whiteSpace: 'nowrap',
    },
    body: {
      flex: 1,
      minHeight: 0,
      display: 'flex',
      overflow: 'hidden',
    },
    catalog: {
      width: 300,
      flexShrink: 0,
      display: 'flex',
      flexDirection: 'column',
      borderRight: `1px solid ${fp.divider}`,
      backgroundColor: fp.bg.sidebar,
      overflow: 'hidden',
    },
    catalogHeader: {
      p: 1.5,
      display: 'flex',
      flexDirection: 'column',
      gap: 1.25,
      borderBottom: `1px solid ${fp.divider}`,
    },
    catalogMeta: {
      color: fp.text.muted,
      fontSize: 12,
    },
    catalogList: {
      flex: 1,
      overflowY: 'auto',
      p: 1,
    },
    catalogItem: {
      minHeight: 42,
      borderRadius: 1,
      px: 1.25,
      contentVisibility: 'auto',
      containIntrinsicSize: '42px',
      '&.Mui-selected': {
        color: fp.accent,
        backgroundColor: fp.bg.active,
      },
      '&.Mui-selected:hover': {
        backgroundColor: fp.bg.active,
      },
    },
    readingPane: {
      flex: 1,
      minWidth: 0,
      position: 'relative',
      display: 'flex',
      flexDirection: 'column',
      backgroundColor: readingBackground,
      overflow: 'hidden',
    },
    scroller: {
      flex: 1,
      overflowY: 'auto',
      scrollBehavior: 'smooth',
    },
    article: {
      width: '100%',
      maxWidth: settings.contentWidth,
      minHeight: '100%',
      mx: 'auto',
      px: { xs: 3, md: 6 },
      py: { xs: 5, md: 8 },
      boxSizing: 'border-box',
    },
    chapterEyebrow: {
      color: fp.text.muted,
      fontSize: 12,
      letterSpacing: 0.8,
      mb: 1.5,
    },
    chapterTitle: {
      m: 0,
      mb: 5,
      color: fp.text.primary,
      fontFamily: '"Songti SC", "Noto Serif CJK SC", "Source Han Serif SC", serif',
      fontSize: Math.min(settings.fontSize * 1.7, 38),
      lineHeight: 1.35,
      fontWeight: 700,
    },
    paragraph: {
      m: 0,
      mb: `${settings.lineHeight * 0.72}em`,
      color: fp.text.primary,
      fontFamily: '"Songti SC", "Noto Serif CJK SC", "Source Han Serif SC", serif',
      fontSize: settings.fontSize,
      lineHeight: settings.lineHeight,
      letterSpacing: '0.035em',
      textIndent: '2em',
      overflowWrap: 'anywhere',
    },
    chapterFooter: {
      mt: 7,
      pt: 3,
      display: 'flex',
      justifyContent: 'space-between',
      borderTop: `1px solid ${fp.divider}`,
    },
    progressTrack: {
      height: 2,
      flexShrink: 0,
      backgroundColor: fp.bg.elevated,
    },
    empty: {
      flex: 1,
      display: 'grid',
      placeItems: 'center',
      p: 4,
      backgroundColor: fp.bg.content,
    },
    emptyCard: {
      width: '100%',
      maxWidth: 520,
      p: 5,
      display: 'flex',
      flexDirection: 'column',
      alignItems: 'flex-start',
      gap: 2,
      border: `1px solid ${fp.divider}`,
      borderRadius: 2,
      backgroundColor: fp.bg.surface,
    },
    emptyIcon: {
      width: 48,
      height: 48,
      display: 'grid',
      placeItems: 'center',
      color: fp.accent,
      borderRadius: 2,
      backgroundColor: fp.bg.active,
    },
    settingsPanel: {
      width: 300,
      p: 2.5,
      display: 'flex',
      flexDirection: 'column',
      gap: 2.5,
    },
    settingRow: {
      display: 'flex',
      flexDirection: 'column',
      gap: 1,
    },
    settingLabel: {
      display: 'flex',
      justifyContent: 'space-between',
      color: fp.text.secondary,
      fontSize: 13,
    },
    error: {
      m: 1.5,
    },
  };
};
