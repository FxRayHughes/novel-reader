import { useCallback, useEffect, useState } from 'react';
import { SyncService, type PublicServerConfig, type SyncResult, type SyncStatus } from '@/services';

export type SyncAction = 'idle' | 'loading' | 'inspect' | 'connect' | 'apply' | 'configure' | 'sync' | 'logout';

// UseSyncDialogOptions 控制弹窗打开时才读取本地同步状态。
export interface UseSyncDialogOptions {
  open: boolean;
}

// useSyncDialog 只管理表单与调用状态；永久密钥持久化、鉴权和同步都由 Go 完成。
export const useSyncDialog = ({ open }: UseSyncDialogOptions) => {
  const [status, setStatus] = useState<SyncStatus | null>(null);
  const [publicConfig, setPublicConfig] = useState<PublicServerConfig | null>(null);
  const [serverUrl, setServerUrl] = useState('http://127.0.0.1:8080');
  const [userKey, setUserKey] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [issuedKey, setIssuedKey] = useState('');
  const [action, setAction] = useState<SyncAction>('idle');
  const [error, setError] = useState('');
  const [result, setResult] = useState<SyncResult | null>(null);

  const refresh = useCallback(async (): Promise<void> => {
    setAction((current) => current === 'idle' ? 'loading' : current);
    try {
      const next = await SyncService.getStatus();
      setStatus(next);
      if (next.serverUrl) setServerUrl(next.serverUrl);
      setError('');
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setAction((current) => current === 'loading' ? 'idle' : current);
    }
  }, []);

  useEffect(() => {
    if (open) void refresh();
  }, [open, refresh]);

  useEffect(() => {
    if (!open || status?.connected) return;
    // 服务地址输入稳定后匿名探测，只有服务端明确开放申请才渲染申请表单。
    let cancelled = false;
    const timer = window.setTimeout(() => {
      void SyncService.getPublicConfig(serverUrl)
        .then((config) => { if (!cancelled) setPublicConfig(config); })
        .catch(() => { if (!cancelled) setPublicConfig(null); });
    }, 400);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [open, serverUrl, status?.connected]);

  const inspectServer = useCallback(async (): Promise<void> => {
    setAction('inspect');
    setError('');
    try {
      setPublicConfig(await SyncService.getPublicConfig(serverUrl));
    } catch (reason) {
      setPublicConfig(null);
      setError(errorMessage(reason));
    } finally {
      setAction('idle');
    }
  }, [serverUrl]);

  const connect = useCallback(async (): Promise<void> => {
    setAction('connect');
    setError('');
    setResult(null);
    try {
      const next = await SyncService.connect(serverUrl, userKey);
      setStatus(next);
      setPublicConfig(next);
      setUserKey('');
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setAction('idle');
    }
  }, [serverUrl, userKey]);

  const apply = useCallback(async (): Promise<void> => {
    setAction('apply');
    setError('');
    setResult(null);
    try {
      const registered = await SyncService.apply(serverUrl, displayName);
      setStatus(registered.status);
      setPublicConfig(registered.status);
      setIssuedKey(registered.userKey);
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setAction('idle');
    }
  }, [displayName, serverUrl]);

  const configure = useCallback(async (autoSync: boolean, intervalMinutes: number): Promise<void> => {
    setAction('configure');
    setError('');
    try {
      setStatus(await SyncService.configure(autoSync, intervalMinutes));
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setAction('idle');
    }
  }, []);

  const syncNow = useCallback(async (uploadLocal: boolean): Promise<void> => {
    setAction('sync');
    setError('');
    setResult(null);
    try {
      setResult(await SyncService.syncNow(uploadLocal));
      await refresh();
    } catch (reason) {
      setError(errorMessage(reason));
      await refresh();
    } finally {
      setAction('idle');
    }
  }, [refresh]);

  const logout = useCallback(async (): Promise<void> => {
    setAction('logout');
    setError('');
    try {
      await SyncService.logout();
      setStatus(await SyncService.getStatus());
      setIssuedKey('');
      setResult(null);
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setAction('idle');
    }
  }, []);

  return {
    status, publicConfig, serverUrl, userKey, displayName, issuedKey, action, error, result,
    setServerUrl, setUserKey, setDisplayName, setIssuedKey,
    refresh, inspectServer, connect, apply, configure, syncNow, logout,
  };
};

const errorMessage = (reason: unknown): string => reason instanceof Error ? reason.message : String(reason);
