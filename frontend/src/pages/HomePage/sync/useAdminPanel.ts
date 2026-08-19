import { useCallback, useEffect, useState } from 'react';
import { SyncService, type AdminState, type AdminUser, type IssuedKey, type PublicServerConfig } from '@/services';

// UseAdminPanelOptions 防止普通用户触发管理员端点的预加载请求。
export interface UseAdminPanelOptions {
  enabled: boolean;
}

// useAdminPanel 将管理操作集中串行化，避免一次性密钥提示被并发刷新覆盖。
export const useAdminPanel = ({ enabled }: UseAdminPanelOptions) => {
  const [state, setState] = useState<AdminState | null>(null);
  const [issued, setIssued] = useState<IssuedKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const run = useCallback(async (operation: () => Promise<void>): Promise<void> => {
    setBusy(true);
    setError('');
    try {
      await operation();
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setBusy(false);
    }
  }, []);

  const refresh = useCallback(async (): Promise<void> => {
    if (!enabled) return;
    setBusy(true);
    try {
      setState(await SyncService.getAdminState());
      setError('');
    } catch (reason) {
      setError(errorMessage(reason));
    } finally {
      setBusy(false);
    }
  }, [enabled]);

  useEffect(() => { void refresh(); }, [refresh]);

  const updateConfig = useCallback(async (config: PublicServerConfig): Promise<void> => {
    await run(async () => setState(await SyncService.updateServerConfig(config)));
  }, [run]);

  const createUser = useCallback(async (displayName: string, isAdmin: boolean, keyLabel: string): Promise<void> => {
    await run(async () => {
      setIssued(await SyncService.createUser(displayName, isAdmin, keyLabel));
      setState(await SyncService.getAdminState());
    });
  }, [run]);

  const updateUser = useCallback(async (user: AdminUser): Promise<void> => {
    await run(async () => {
      await SyncService.updateUser(user);
      setState(await SyncService.getAdminState());
    });
  }, [run]);

  const createKey = useCallback(async (userId: string, label: string): Promise<void> => {
    await run(async () => {
      setIssued(await SyncService.createKey(userId, label));
      setState(await SyncService.getAdminState());
    });
  }, [run]);

  const revokeKey = useCallback(async (userId: string, keyId: string): Promise<void> => {
    await run(async () => {
      await SyncService.revokeKey(userId, keyId);
      setState(await SyncService.getAdminState());
    });
  }, [run]);

  return { state, issued, busy, error, setIssued, updateConfig, createUser, updateUser, createKey, revokeKey };
};

const errorMessage = (reason: unknown): string => reason instanceof Error ? reason.message : String(reason);
