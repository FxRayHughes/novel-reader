import { useEffect, useState } from 'react';
import {
  Alert, Box, Button, Checkbox, Divider, FormControlLabel, Switch, TextField, Typography,
} from '@mui/material';
import type { AdminUser, PublicServerConfig } from '@/services';
import { syncDialogStyles } from './SyncDialog.styles';
import { useAdminPanel } from './useAdminPanel';
import { useTheme } from '@mui/material/styles';

// AdminPanelProps 仅在已认证管理员连接下启用，并在配置变化后刷新父级脱敏状态。
export interface AdminPanelProps {
  enabled: boolean;
  onStatusChange: () => Promise<void>;
}

// AdminPanel 只展示可运行时安全修改的配置；监听地址、数据库和存储路径仍由部署环境控制。
export const AdminPanel = ({ enabled, onStatusChange }: AdminPanelProps) => {
  const theme = useTheme();
  const styles = syncDialogStyles(theme);
  const vm = useAdminPanel({ enabled });
  const [config, setConfig] = useState<PublicServerConfig | null>(null);
  const [displayName, setDisplayName] = useState('');
  const [keyLabel, setKeyLabel] = useState('primary');
  const [newAdmin, setNewAdmin] = useState(false);
  const [labels, setLabels] = useState<Record<string, string>>({});

  useEffect(() => { if (vm.state) setConfig(vm.state.config); }, [vm.state]);
  if (!enabled) return null;

  return (
    <Box sx={styles.adminPanel}>
      <Divider />
      <Typography variant="h6">服务端管理</Typography>
      {vm.error ? <Alert severity="error">{vm.error}</Alert> : null}
      {vm.issued ? (
        <Alert severity="warning" onClose={() => vm.setIssued(null)} action={<Button onClick={() => void navigator.clipboard.writeText(vm.issued?.userKey ?? '')}>复制</Button>}>
          此密钥只显示一次：<Box component="code" sx={styles.keyCode}>{vm.issued.userKey}</Box>
        </Alert>
      ) : null}

      {config ? (
        <Box sx={styles.accountCard}>
          <Typography sx={styles.statusTitle}>运行时配置</Typography>
          <FormControlLabel
            control={<Switch checked={config.registrationEnabled} disabled={vm.busy} onChange={(event) => setConfig({ ...config, registrationEnabled: event.target.checked })} />}
            label="允许新用户申请密钥"
          />
          <Box sx={styles.row}>
            <TextField sx={styles.grow} type="number" label="最大上传 MB" value={config.maxUploadMB} onChange={(event) => setConfig({ ...config, maxUploadMB: Number(event.target.value) })} />
            <TextField sx={styles.grow} type="number" label="最短同步间隔（分钟）" value={config.minSyncIntervalMinutes} onChange={(event) => setConfig({ ...config, minSyncIntervalMinutes: Number(event.target.value) })} />
            <TextField sx={styles.grow} type="number" label="最长同步间隔（分钟）" value={config.maxSyncIntervalMinutes} onChange={(event) => setConfig({ ...config, maxSyncIntervalMinutes: Number(event.target.value) })} />
          </Box>
          <Button variant="outlined" disabled={vm.busy} onClick={() => void (async () => { await vm.updateConfig(config); await onStatusChange(); })()}>保存服务端配置</Button>
        </Box>
      ) : null}

      <Box sx={styles.accountCard}>
        <Typography sx={styles.statusTitle}>创建用户</Typography>
        <Box sx={styles.row}>
          <TextField sx={styles.grow} label="显示名称" value={displayName} onChange={(event) => setDisplayName(event.target.value)} />
          <TextField sx={styles.grow} label="首枚密钥标签" value={keyLabel} onChange={(event) => setKeyLabel(event.target.value)} />
        </Box>
        <FormControlLabel control={<Checkbox checked={newAdmin} onChange={(event) => setNewAdmin(event.target.checked)} />} label="设为管理员" />
        <Button variant="outlined" disabled={vm.busy || !displayName.trim()} onClick={() => void vm.createUser(displayName, newAdmin, keyLabel)}>创建并签发密钥</Button>
      </Box>

      {vm.state?.users.map((user) => (
        <UserCard
          key={user.id}
          user={user}
          busy={vm.busy}
          keyLabel={labels[user.id] ?? ''}
          onKeyLabelChange={(value) => setLabels((current) => ({ ...current, [user.id]: value }))}
          onUpdate={(next) => void vm.updateUser(next)}
          onCreateKey={() => void vm.createKey(user.id, labels[user.id] || 'device')}
          onRevokeKey={(keyId) => void vm.revokeKey(user.id, keyId)}
        />
      ))}
    </Box>
  );
};

interface UserCardProps {
  user: AdminUser;
  busy: boolean;
  keyLabel: string;
  onKeyLabelChange: (value: string) => void;
  onUpdate: (user: AdminUser) => void;
  onCreateKey: () => void;
  onRevokeKey: (keyId: string) => void;
}

// UserCard 以完整快照更新用户，避免三个独立开关产生相互覆盖的部分状态。
const UserCard = ({ user, busy, keyLabel, onKeyLabelChange, onUpdate, onCreateKey, onRevokeKey }: UserCardProps) => {
  const theme = useTheme();
  const styles = syncDialogStyles(theme);
  return (
    <Box sx={styles.accountCard}>
      <Box sx={styles.autoRow}>
        <Box>
          <Typography sx={styles.statusTitle}>{user.displayName}</Typography>
          <Typography sx={styles.statusMeta}>{user.id}</Typography>
        </Box>
        <Box sx={styles.actions}>
          <FormControlLabel control={<Switch checked={user.isAdmin} disabled={busy} onChange={(event) => onUpdate({ ...user, isAdmin: event.target.checked })} />} label="管理员" />
          <FormControlLabel control={<Switch checked={!user.disabled} disabled={busy} onChange={(event) => onUpdate({ ...user, disabled: !event.target.checked })} />} label="启用" />
        </Box>
      </Box>
      <TextField
        key={user.displayName}
        size="small"
        label="显示名称"
        defaultValue={user.displayName}
        disabled={busy}
        onBlur={(event) => {
          const nextName = event.target.value.trim();
          if (nextName && nextName !== user.displayName) onUpdate({ ...user, displayName: nextName });
        }}
      />
      {user.keys.map((key) => (
        <Box key={key.id} sx={styles.keyRow}>
          <Typography sx={styles.statusMeta}>{key.label} · {key.disabled ? '已撤销' : '有效'} · 最近使用 {formatTime(key.lastUsedAt)}</Typography>
          {!key.disabled ? <Button size="small" color="error" disabled={busy} onClick={() => onRevokeKey(key.id)}>撤销</Button> : null}
        </Box>
      ))}
      <Box sx={styles.row}>
        <TextField size="small" sx={styles.grow} label="新密钥标签（设备名）" value={keyLabel} onChange={(event) => onKeyLabelChange(event.target.value)} />
        <Button disabled={busy} onClick={onCreateKey}>签发新密钥</Button>
      </Box>
    </Box>
  );
};

const formatTime = (value: number): string => value ? new Date(value).toLocaleString() : '从未';
