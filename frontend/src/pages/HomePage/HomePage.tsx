import {
  Alert,
  Box,
  Button,
  Card,
  CardActionArea,
  CardContent,
  Chip,
  CircularProgress,
  IconButton,
  Tab,
  Tabs,
  Tooltip,
  Typography,
  useTheme,
} from '@mui/material';
import AddRoundedIcon from '@mui/icons-material/AddRounded';
import AutoStoriesRoundedIcon from '@mui/icons-material/AutoStoriesRounded';
import DeleteOutlineRoundedIcon from '@mui/icons-material/DeleteOutlineRounded';
import RefreshRoundedIcon from '@mui/icons-material/RefreshRounded';
import CloudSyncRoundedIcon from '@mui/icons-material/CloudSyncRounded';
import CloudDoneRoundedIcon from '@mui/icons-material/CloudDoneRounded';
import CloudOffRoundedIcon from '@mui/icons-material/CloudOffRounded';
import SyncProblemRoundedIcon from '@mui/icons-material/SyncProblemRounded';
import LockOutlineRoundedIcon from '@mui/icons-material/LockOutlineRounded';
import PublicRoundedIcon from '@mui/icons-material/PublicRounded';
import { useState } from 'react';
import { useT } from '@/i18n';
import { NativeDialogs } from '@/services/dialogs/NativeDialogs';
import type { LibraryBook } from '@/services/library/LibraryService';
import { useHomePage } from './useHomePage';
import { homePageStyles } from './HomePage.styles';
import { SyncDialog } from './sync';
import { CatalogTab } from './CatalogTab';

export interface HomePageProps {
  // 旧脚手架路由仍会静态实例化首页；没有导航回调时书架保持可浏览，但禁用打开动作。
  onOpenBook?: (path: string) => void;
}

const formatSize = (bytes: number): string => {
  if (bytes < 1024 * 1024) return `${Math.max(Math.round(bytes / 1024), 1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
};

// 同步状态图标与颜色保持稳定，卡片只负责把 Go 返回的状态映射为可读提示。
const syncPresentation = (status: LibraryBook['syncStatus']) => {
  switch (status) {
    case 'synced': return { color: 'success' as const, icon: <CloudDoneRoundedIcon />, label: 'synced' };
    case 'pending': return { color: 'warning' as const, icon: <CloudSyncRoundedIcon />, label: 'pending' };
    case 'error': return { color: 'error' as const, icon: <SyncProblemRoundedIcon />, label: 'error' };
    default: return { color: 'default' as const, icon: <CloudOffRoundedIcon />, label: 'local' };
  }
};

// BookSyncChip 单次计算展示模型，避免书架重渲染时为同一卡片重复创建图标对象。
const BookSyncChip = ({ book }: { book: LibraryBook }) => {
  const theme = useTheme();
  const t = useT();
  const presentation = syncPresentation(book.syncStatus);
  return (
    <Chip
      size="small"
      color={presentation.color}
      icon={presentation.icon}
      label={t(`home.syncStatus.${presentation.label}`)}
      sx={homePageStyles(theme).syncChip}
    />
  );
};

// HomePage 展示持久化书架；打开文件、移除确认等系统交互仍通过统一服务完成。
export const HomePage = ({ onOpenBook }: HomePageProps) => {
  const theme = useTheme();
  const styles = homePageStyles(theme);
  const t = useT();
  const vm = useHomePage();
  const [syncOpen, setSyncOpen] = useState(false);
  const [activeTab, setActiveTab] = useState(0);

  const importBooks = (): void => {
    void vm.importBooks({
      title: t('home.importDialog.title'),
      message: t('home.importDialog.message'),
      buttonText: t('home.importDialog.button'),
      fileType: t('home.importDialog.fileType'),
    });
  };

  const removeBook = async (book: LibraryBook): Promise<void> => {
    const confirmed = await NativeDialogs.confirm({
      title: t('home.removeDialog.title'),
      message: t('home.removeDialog.message', { title: book.title }),
      okLabel: t('home.removeDialog.confirm'),
      cancelLabel: t('common.cancel'),
    });
    if (confirmed) await vm.removeBook(book.path);
  };

  return (
    <Box sx={styles.root}>
      <Box sx={styles.body}>
        <Box sx={styles.header}>
          <Box>
            <Typography sx={styles.eyebrow}>{t('home.eyebrow')}</Typography>
            <Typography component="h1" sx={styles.hero}>{t('home.hero')}</Typography>
            <Typography sx={styles.subtitle}>{t('home.subtitle', { count: vm.books.length })}</Typography>
          </Box>
          <Box sx={styles.actions}>
            <Button variant="outlined" startIcon={<CloudSyncRoundedIcon />} onClick={() => setSyncOpen(true)}>
              {t('home.sync.action')}
            </Button>
            <Tooltip title={t('home.refresh')}>
              <span>
                <IconButton aria-label={t('home.refresh')} disabled={vm.loading} onClick={() => void vm.refresh()}>
                  <RefreshRoundedIcon />
                </IconButton>
              </span>
            </Tooltip>
            <Button variant="contained" startIcon={<AddRoundedIcon />} disabled={vm.loading} onClick={importBooks}>
              {t('home.import')}
            </Button>
          </Box>
        </Box>

        <Tabs
          value={activeTab}
          aria-label={t('home.tabs.label')}
          sx={styles.tabs}
          onChange={(_event, value: number) => setActiveTab(value)}
        >
          <Tab label={t('home.tabs.library')} />
          <Tab label={t('home.tabs.catalog')} />
        </Tabs>

        {vm.error ? <Alert severity="error">{t('home.error', { message: vm.error })}</Alert> : null}

        {activeTab === 1 ? (
          <CatalogTab onOpenSync={() => setSyncOpen(true)} onLibraryChanged={vm.refresh} />
        ) : vm.loading && vm.books.length === 0 ? (
          <Box sx={styles.loading}><CircularProgress size={28} /></Box>
        ) : vm.books.length === 0 ? (
          <Box sx={styles.empty}>
            <Box sx={styles.emptyIcon}><AutoStoriesRoundedIcon /></Box>
            <Typography component="h2" sx={styles.emptyTitle}>{t('home.empty.title')}</Typography>
            <Typography sx={styles.emptyDescription}>{t('home.empty.description')}</Typography>
            <Button variant="contained" startIcon={<AddRoundedIcon />} onClick={importBooks}>
              {t('home.empty.action')}
            </Button>
          </Box>
        ) : (
          <Box sx={styles.grid}>
            {vm.books.map((book, index) => (
              <Card key={book.path} sx={styles.bookCard}>
                <Tooltip title={book.public ? t('home.visibility.makePrivate') : t('home.visibility.makePublic')}>
                  <IconButton
                    size="small"
                    aria-label={book.public ? t('home.visibility.makePrivate') : t('home.visibility.makePublic')}
                    sx={styles.visibilityButton}
                    onClick={() => void vm.setVisibility(book.path, !book.public)}
                  >
                    {book.public ? <PublicRoundedIcon fontSize="small" /> : <LockOutlineRoundedIcon fontSize="small" />}
                  </IconButton>
                </Tooltip>
                <CardActionArea
                  disabled={!book.available || !onOpenBook}
                  aria-label={t('home.openBook', { title: book.title })}
                  onClick={() => onOpenBook?.(book.path)}
                >
                  <Box sx={styles.cover}>
                    <Typography sx={styles.coverIndex}>{String(index + 1).padStart(2, '0')}</Typography>
                    <BookSyncChip book={book} />
                    <Typography sx={styles.coverTitle}>{book.title}</Typography>
                    <Typography sx={styles.coverAuthor}>{book.author || t('home.unknownAuthor')}</Typography>
                  </Box>
                  <CardContent sx={styles.bookContent}>
                    <Box sx={styles.bookTitleRow}>
                      <Typography sx={styles.bookTitle} title={book.title}>{book.title}</Typography>
                      {!book.available ? <Chip color="warning" size="small" label={t('home.missing')} /> : null}
                    </Box>
                    <Typography sx={styles.bookMeta} noWrap>
                      {book.author || t('home.unknownAuthor')} · {formatSize(book.size)}
                    </Typography>
                    <Typography sx={styles.bookActivity}>
                      {book.lastOpenedAt > 0
                        ? t('home.lastRead', { date: new Date(book.lastOpenedAt).toLocaleDateString() })
                        : t('home.notRead')}
                    </Typography>
                  </CardContent>
                </CardActionArea>
                <Tooltip title={t('home.remove')}>
                  <IconButton
                    aria-label={t('home.removeBook', { title: book.title })}
                    size="small"
                    sx={styles.removeButton}
                    onClick={() => void removeBook(book)}
                  >
                    <DeleteOutlineRoundedIcon fontSize="small" />
                  </IconButton>
                </Tooltip>
              </Card>
            ))}
          </Box>
        )}
      </Box>
      <SyncDialog open={syncOpen} onClose={() => setSyncOpen(false)} />
    </Box>
  );
};
