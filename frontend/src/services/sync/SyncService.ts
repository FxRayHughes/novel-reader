// SyncService 收口 Wails 同步绑定，React 只接触脱敏状态和一次性签发结果。
import { Service as Binding } from '@bindings/novelreader/internal/services/syncclient';
import { Events } from '@wailsio/runtime';
import { AppEvents } from '@/shared/events';

// PublicServerConfig 决定申请入口可见性及客户端必须遵守的运行时限制。
export interface PublicServerConfig {
  registrationEnabled: boolean;
  maxUploadMB: number;
  minSyncIntervalMinutes: number;
  maxSyncIntervalMinutes: number;
}

// SyncStatus 是不含密钥明文的本地连接与调度快照。
export interface SyncStatus extends PublicServerConfig {
  connected: boolean;
  serverUrl: string;
  displayName: string;
  isAdmin: boolean;
  revision: number;
  autoSync: boolean;
  intervalMinutes: number;
  lastAttemptAt: number;
  lastSuccessAt: number;
  lastError: string;
  syncing: boolean;
}

// RegistrationResult 保留本次申请的一次性明文，关闭提示后无法从服务端重新读取。
export interface RegistrationResult {
  status: SyncStatus;
  userKey: string;
}

// AdminKey 描述密钥状态和审计时间，不包含不可恢复的明文。
export interface AdminKey {
  id: string;
  label: string;
  disabled: boolean;
  lastUsedAt: number;
  createdAt: number;
}

// AdminUser 聚合用户状态和其全部设备密钥元数据。
export interface AdminUser {
  id: string;
  displayName: string;
  isAdmin: boolean;
  disabled: boolean;
  createdAt: number;
  keys: AdminKey[];
}

// AdminState 是管理员页面的一致性快照。
export interface AdminState {
  config: PublicServerConfig;
  users: AdminUser[];
}

// IssuedKey 是创建用户或设备密钥时唯一一次返回的明文凭据。
export interface IssuedKey {
  userId: string;
  keyId: string;
  userKey: string;
}

// SyncResult 汇总一次同步的上传、下载和增量记录数量。
export interface SyncResult {
  revision: number;
  uploadedBooks: number;
  downloadedBooks: number;
  pushedRecords: number;
  pulledRecords: number;
  completedAt: number;
}

// CatalogBook 是客户端 Go 聚合的网站书目与服务端公开书籍摘要，不包含正文与敏感账户字段。
export interface CatalogBook {
  ownerId: string;
  ownerDisplayName: string;
  bookKey: string;
  title: string;
  author: string;
  category: string;
  fileSize: number;
  encoding: string;
  chapterCount: number;
  uploadedAt: number;
  inLibrary: boolean;
  ownedByMe: boolean;
}

export const SyncService = {
  async getStatus(): Promise<SyncStatus> {
    return await Binding.GetStatus() as SyncStatus;
  },

  async getPublicConfig(serverUrl: string): Promise<PublicServerConfig> {
    return await Binding.GetPublicConfig(serverUrl) as PublicServerConfig;
  },

  async connect(serverUrl: string, userKey: string): Promise<SyncStatus> {
    return await Binding.Connect(serverUrl, userKey) as SyncStatus;
  },

  async apply(serverUrl: string, displayName: string): Promise<RegistrationResult> {
    return await Binding.Apply(serverUrl, displayName) as RegistrationResult;
  },

  async configure(autoSync: boolean, intervalMinutes: number): Promise<SyncStatus> {
    return await Binding.Configure(autoSync, intervalMinutes) as SyncStatus;
  },

  async syncNow(uploadLocal: boolean): Promise<SyncResult> {
    return await Binding.SyncNow(uploadLocal) as SyncResult;
  },

  // listCatalog 的网页请求与本地书架判定都由 Go 完成，React 只维护筛选条件和页码。
  async listCatalog(query = '', category = '', page = 1): Promise<CatalogBook[]> {
    return await Binding.ListCatalog(query, category, page) as CatalogBook[];
  },

  async listCatalogCategories(): Promise<string[]> {
    return await Binding.ListCatalogCategories() as string[];
  },

  // addCatalogBook 由 Go 完成服务端加入及立即增量下载，React 只刷新展示状态。
  async addCatalogBook(ownerId: string, bookKey: string): Promise<SyncResult> {
    return await Binding.AddCatalogBook(ownerId, bookKey) as SyncResult;
  },

  async logout(): Promise<void> {
    await Binding.Logout();
  },

  async getAdminState(): Promise<AdminState> {
    return await Binding.GetAdminState() as AdminState;
  },

  async updateServerConfig(config: PublicServerConfig): Promise<AdminState> {
    return await Binding.UpdateServerConfig(config) as AdminState;
  },

  async createUser(displayName: string, isAdmin: boolean, keyLabel: string): Promise<IssuedKey> {
    return await Binding.CreateUser(displayName, isAdmin, keyLabel) as IssuedKey;
  },

  async updateUser(user: AdminUser): Promise<void> {
    await Binding.UpdateUser(user.id, user.displayName, user.isAdmin, user.disabled);
  },

  async createKey(userId: string, label: string): Promise<IssuedKey> {
    return await Binding.CreateKey(userId, label) as IssuedKey;
  },

  async revokeKey(userId: string, keyId: string): Promise<void> {
    await Binding.RevokeKey(userId, keyId);
  },

  // Go 的手动与周期同步共用同一完成事件，Provider 据此即时刷新已落库配置。
  onCompleted(handler: () => void): () => void {
    return Events.On(AppEvents.SettingsSynced, handler);
  },
} as const;
