import type { SxProps, Theme } from '@mui/material';

// syncDialogStyles 保持账户表单和同步状态在窄窗口中仍可纵向滚动。
export const syncDialogStyles = (theme: Theme): Record<string, SxProps<Theme>> => {
  const fp = theme.palette.foundation;
  return {
    content: { display: 'grid', gap: 2, pt: 1 },
    accountCard: {
      display: 'grid', gap: 1.5, p: 2, border: `1px solid ${fp.divider}`,
      borderRadius: 2, backgroundColor: fp.bg.surface,
    },
    row: { display: 'flex', gap: 1.5, flexWrap: 'wrap', alignItems: 'center' },
    grow: { flex: '1 1 220px' },
    statusTitle: { color: fp.text.primary, fontWeight: 700 },
    statusMeta: { color: fp.text.secondary, fontSize: 13 },
    actions: { display: 'flex', gap: 1, flexWrap: 'wrap' },
    applyArea: { display: 'grid', gap: 1.5, pt: 1, borderTop: `1px solid ${fp.divider}` },
    adminPanel: { display: 'grid', gap: 2 },
    keyCode: { display: 'block', mt: 0.5, overflowWrap: 'anywhere', userSelect: 'all' },
    keyRow: { display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 1 },
    autoRow: {
      display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2,
      p: 1.5, borderRadius: 1.5, backgroundColor: fp.bg.elevated,
    },
  };
};
