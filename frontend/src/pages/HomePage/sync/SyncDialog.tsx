import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Switch, TextField, Typography, useTheme,
} from '@mui/material';
import CloudUploadRoundedIcon from '@mui/icons-material/CloudUploadRounded';
import SyncRoundedIcon from '@mui/icons-material/SyncRounded';
import { useT } from '@/i18n';
import { AdminPanel } from './AdminPanel';
import { syncDialogStyles } from './SyncDialog.styles';
import { useSyncDialog } from './useSyncDialog';

export interface SyncDialogProps {
  open: boolean;
  onClose: () => void;
}

// SyncDialog 展示脱敏状态与显式操作；同一永久密钥可在多个设备上连接同一个同步账户。
export const SyncDialog = ({ open, onClose }: SyncDialogProps) => {
  const theme = useTheme();
  const styles = syncDialogStyles(theme);
  const t = useT();
  const vm = useSyncDialog({ open });
  const busy = vm.action !== 'idle';
  const connected = vm.status?.connected ?? false;

  return (
    <Dialog open={open} onClose={busy ? undefined : onClose} fullWidth maxWidth="md">
      <DialogTitle>{t('home.sync.title')}</DialogTitle>
      <DialogContent sx={styles.content}>
        {vm.error ? <Alert severity="error">{vm.error}</Alert> : null}
        {vm.issuedKey ? (
          <Alert severity="warning" onClose={() => vm.setIssuedKey('')} action={<Button onClick={() => void navigator.clipboard.writeText(vm.issuedKey)}>复制密钥</Button>}>
            密钥只显示一次，请立即保存：<Box component="code" sx={styles.keyCode}>{vm.issuedKey}</Box>
          </Alert>
        ) : null}
        {vm.result ? (
          <Alert severity="success">
            {t('home.sync.result', {
              uploaded: vm.result.uploadedBooks, downloaded: vm.result.downloadedBooks,
              pushed: vm.result.pushedRecords, pulled: vm.result.pulledRecords,
            })}
          </Alert>
        ) : null}

        {!connected ? (
          <Box sx={styles.accountCard}>
            <TextField label={t('home.sync.serverUrl')} value={vm.serverUrl} onChange={(event) => vm.setServerUrl(event.target.value)} disabled={busy} />
            <TextField label={t('home.sync.userKey')} type="password" value={vm.userKey} onChange={(event) => vm.setUserKey(event.target.value)} disabled={busy} />
            <Typography sx={styles.statusMeta}>{t('home.sync.multiDeviceHint')}</Typography>
            <Box sx={styles.actions}>
              <Button variant="contained" disabled={busy || !vm.userKey.trim()} onClick={() => void vm.connect()}>{t('home.sync.connect')}</Button>
              <Button variant="outlined" disabled={busy} onClick={() => void vm.inspectServer()}>{t('home.sync.inspect')}</Button>
            </Box>
            {vm.publicConfig?.registrationEnabled ? (
              <Box sx={styles.applyArea}>
                <TextField label={t('home.sync.displayName')} value={vm.displayName} onChange={(event) => vm.setDisplayName(event.target.value)} disabled={busy} />
                <Button variant="outlined" disabled={busy || !vm.displayName.trim()} onClick={() => void vm.apply()}>{t('home.sync.apply')}</Button>
              </Box>
            ) : null}
          </Box>
        ) : (
          <>
            <Box sx={styles.accountCard}>
              <Typography sx={styles.statusTitle}>{vm.status?.displayName}</Typography>
              <Typography sx={styles.statusMeta}>{vm.status?.isAdmin ? '管理员 · ' : ''}{vm.status?.serverUrl}</Typography>
              <Typography sx={styles.statusMeta}>{t('home.sync.multiDeviceHint')}</Typography>
              <Typography sx={styles.statusMeta}>
                {vm.status?.lastSuccessAt
                  ? t('home.sync.lastSuccess', { date: new Date(vm.status.lastSuccessAt).toLocaleString() })
                  : t('home.sync.neverSynced')}
              </Typography>
              {vm.status?.lastError ? <Alert severity="warning">{vm.status.lastError}</Alert> : null}
            </Box>

            <Box sx={styles.autoRow}>
              <Box>
                <Typography sx={styles.statusTitle}>{t('home.sync.auto')}</Typography>
                <Typography sx={styles.statusMeta}>{t('home.sync.autoHint')}</Typography>
              </Box>
              <Switch checked={vm.status?.autoSync ?? false} disabled={busy} onChange={(event) => void vm.configure(event.target.checked, vm.status?.intervalMinutes ?? 15)} />
            </Box>
            <TextField
              key={vm.status?.intervalMinutes}
              fullWidth type="number" label={t('home.sync.interval')}
              helperText={`${vm.status?.minSyncIntervalMinutes ?? 5}–${vm.status?.maxSyncIntervalMinutes ?? 1440} 分钟`}
              defaultValue={vm.status?.intervalMinutes ?? 15}
              disabled={busy || !vm.status?.autoSync}
              slotProps={{ htmlInput: { min: vm.status?.minSyncIntervalMinutes, max: vm.status?.maxSyncIntervalMinutes } }}
              onBlur={(event) => void vm.configure(vm.status?.autoSync ?? true, Number(event.target.value))}
            />
            <Box sx={styles.actions}>
              <Button variant="contained" startIcon={<CloudUploadRoundedIcon />} disabled={busy} onClick={() => void vm.syncNow(true)}>{t('home.sync.uploadLocal')}</Button>
              <Button variant="outlined" startIcon={<SyncRoundedIcon />} disabled={busy} onClick={() => void vm.syncNow(false)}>{t('home.sync.incremental')}</Button>
              <Button color="error" disabled={busy} onClick={() => void vm.logout()}>{t('home.sync.logout')}</Button>
            </Box>
            <AdminPanel enabled={vm.status?.isAdmin ?? false} onStatusChange={vm.refresh} />
          </>
        )}
      </DialogContent>
      <DialogActions><Button disabled={busy} onClick={onClose}>{t('common.close')}</Button></DialogActions>
    </Dialog>
  );
};
