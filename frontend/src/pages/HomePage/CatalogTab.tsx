import AddToPhotosRoundedIcon from '@mui/icons-material/AddToPhotosRounded';
import AutoStoriesRoundedIcon from '@mui/icons-material/AutoStoriesRounded';
import ChevronLeftRoundedIcon from '@mui/icons-material/ChevronLeftRounded';
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded';
import ClearRoundedIcon from '@mui/icons-material/ClearRounded';
import RefreshRoundedIcon from '@mui/icons-material/RefreshRounded';
import SearchRoundedIcon from '@mui/icons-material/SearchRounded';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  MenuItem,
  TextField,
  Typography,
  useTheme,
} from '@mui/material';
import { useCallback, useEffect, useState } from 'react';
import { useT } from '@/i18n';
import { SyncService, type CatalogBook } from '@/services/sync/SyncService';
import { homePageStyles } from './HomePage.styles';

interface CatalogTabProps {
  onOpenSync: () => void;
  onLibraryChanged: () => Promise<void>;
}

const formatSize = (bytes: number): string => {
  if (bytes < 1024 * 1024) return `${Math.max(Math.round(bytes / 1024), 1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
};

// CatalogTab 在选项卡挂载时才请求网络，避免只使用本地书架的用户产生无意义连接。
export const CatalogTab = ({ onOpenSync, onLibraryChanged }: CatalogTabProps) => {
  const theme = useTheme();
  const styles = homePageStyles(theme);
  const t = useT();
  const [books, setBooks] = useState<CatalogBook[]>([]);
  const [connected, setConnected] = useState<boolean | null>(null);
  const [loading, setLoading] = useState(true);
  const [addingKey, setAddingKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [categories, setCategories] = useState<string[]>([]);
  const [queryInput, setQueryInput] = useState('');
  const [categoryInput, setCategoryInput] = useState('');
  const [activeQuery, setActiveQuery] = useState('');
  const [activeCategory, setActiveCategory] = useState('');
  const [activePage, setActivePage] = useState(1);

  // 请求参数必须由调用方显式传入，避免正在编辑的输入框意外改变“刷新”和“加入后刷新”的结果集。
  const loadCatalog = useCallback(async (
    searchQuery: string,
    searchCategory: string,
    page: number,
    includeCategories = false,
  ): Promise<void> => {
    setLoading(true);
    setError(null);
    try {
      // 连接状态、网页书目和固定分类互不依赖，并行读取让纯本地用户也能直接浏览网站书集。
      const [status, catalogBooks, catalogCategories] = await Promise.all([
        SyncService.getStatus(),
        SyncService.listCatalog(searchQuery, searchCategory, page),
        includeCategories ? SyncService.listCatalogCategories() : Promise.resolve(null),
      ]);
      setConnected(status.connected);
      setBooks(catalogBooks);
      if (catalogCategories) setCategories(catalogCategories);
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    // 初始页直接读取网站最新书目，同时加载固定分类；服务端公开书籍仅在已连接时由 Go 合并。
    void loadCatalog('', '', 1, true);
  }, [loadCatalog]);

  const submitFilters = useCallback((): void => {
    const normalizedQuery = queryInput.trim();
    setActiveQuery(normalizedQuery);
    setActiveCategory(categoryInput);
    setActivePage(1);
    void loadCatalog(normalizedQuery, categoryInput, 1);
  }, [categoryInput, loadCatalog, queryInput]);

  const selectCategory = useCallback((nextCategory: string): void => {
    const normalizedQuery = queryInput.trim();
    // 分类属于即时导航，选择“全部分类”也必须立即恢复网站首页列表。
    setCategoryInput(nextCategory);
    setActiveQuery(normalizedQuery);
    setActiveCategory(nextCategory);
    setActivePage(1);
    void loadCatalog(normalizedQuery, nextCategory, 1);
  }, [loadCatalog, queryInput]);

  const clearFilters = useCallback((): void => {
    setQueryInput('');
    setCategoryInput('');
    setActiveQuery('');
    setActiveCategory('');
    setActivePage(1);
    void loadCatalog('', '', 1);
  }, [loadCatalog]);

  const changePage = useCallback((nextPage: number): void => {
    setActivePage(nextPage);
    void loadCatalog(activeQuery, activeCategory, nextPage);
  }, [activeCategory, activeQuery, loadCatalog]);

  const addBook = useCallback(async (book: CatalogBook): Promise<void> => {
    setAddingKey(`${book.ownerId}:${book.bookKey}`);
    setError(null);
    try {
      if (!connected) {
        onOpenSync();
        return;
      }
      await SyncService.addCatalogBook(book.ownerId, book.bookKey);
      await Promise.all([loadCatalog(activeQuery, activeCategory, activePage), onLibraryChanged()]);
    } catch (reason: unknown) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setAddingKey(null);
    }
  }, [activeCategory, activePage, activeQuery, connected, loadCatalog, onLibraryChanged, onOpenSync]);

  if (loading && connected === null) {
    return <Box sx={styles.loading}><CircularProgress size={28} /></Box>;
  }
  return (
    <Box>
      <Box sx={styles.catalogToolbar}>
        <Box component="form" sx={styles.catalogSearch} onSubmit={(event) => { event.preventDefault(); submitFilters(); }}>
          <TextField
            size="small"
            value={queryInput}
            label={t('home.catalog.searchLabel')}
            placeholder={t('home.catalog.searchPlaceholder')}
            onChange={(event) => setQueryInput(event.target.value)}
          />
          <TextField
            select
            size="small"
            value={categoryInput}
            label={t('home.catalog.category')}
            sx={styles.catalogCategory}
            onChange={(event) => selectCategory(event.target.value)}
          >
            <MenuItem value="">{t('home.catalog.allCategories')}</MenuItem>
            {categories.map((item) => <MenuItem key={item} value={item}>{item}</MenuItem>)}
          </TextField>
          <Button type="submit" variant="contained" startIcon={<SearchRoundedIcon />} disabled={loading}>
            {t('home.catalog.search')}
          </Button>
          <Button
            startIcon={<ClearRoundedIcon />}
            disabled={loading || (!queryInput && !categoryInput && !activeQuery && !activeCategory)}
            onClick={clearFilters}
          >
            {t('home.catalog.clear')}
          </Button>
          <Button startIcon={<RefreshRoundedIcon />} disabled={loading} onClick={() => void loadCatalog(activeQuery, activeCategory, activePage)}>
            {t('home.catalog.refresh')}
          </Button>
        </Box>
      </Box>
      <Box sx={styles.catalogSummary}>
        <Typography sx={styles.catalogHint}>{t('home.catalog.hint')}</Typography>
        <Typography sx={styles.catalogCount}>{t('home.catalog.count', { count: books.length, page: activePage })}</Typography>
      </Box>
      {connected === false ? (
        <Alert severity="info" sx={styles.catalogAlert} action={<Button onClick={onOpenSync}>{t('home.catalog.connect')}</Button>}>
          {t('home.catalog.offlineBrowse')}
        </Alert>
      ) : null}
      {error ? <Alert severity="error" sx={styles.catalogAlert}>{t('home.catalog.error', { message: error })}</Alert> : null}
      {loading && books.length === 0 ? (
        <Box sx={styles.loading}><CircularProgress size={28} /></Box>
      ) : books.length === 0 ? (
        <Box sx={styles.empty}>
          <Box sx={styles.emptyIcon}><AutoStoriesRoundedIcon /></Box>
          <Typography component="h2" sx={styles.emptyTitle}>{t('home.catalog.emptyTitle')}</Typography>
          <Typography sx={styles.emptyDescription}>{t('home.catalog.emptyDescription')}</Typography>
        </Box>
      ) : (
        <Box sx={styles.grid}>
          {books.map((book) => {
            const itemKey = `${book.ownerId}:${book.bookKey}`;
            const adding = addingKey === itemKey;
            return (
              <Card key={itemKey} sx={styles.bookCard}>
                <Box sx={styles.cover}>
                  <Chip size="small" label={book.ownedByMe ? t('home.catalog.mine') : book.ownerDisplayName} sx={styles.syncChip} />
                  <Typography sx={styles.coverTitle}>{book.title}</Typography>
                  <Typography sx={styles.coverAuthor}>{book.author || t('home.unknownAuthor')}</Typography>
                </Box>
                <CardContent sx={styles.catalogContent}>
                  <Typography sx={styles.bookMeta} noWrap>
                    {book.category ? `${book.category} · ` : ''}
                    {book.chapterCount > 0
                      ? t('home.catalog.meta', { chapters: book.chapterCount, size: formatSize(book.fileSize) })
                      : t('home.catalog.remote')}
                  </Typography>
                  <Typography sx={styles.bookActivity} noWrap>
                    {t('home.catalog.uploader', { name: book.ownerDisplayName })}
                  </Typography>
                  <Button
                    fullWidth
                    size="small"
                    variant={book.inLibrary ? 'outlined' : 'contained'}
                    startIcon={<AddToPhotosRoundedIcon />}
                    disabled={book.inLibrary || adding}
                    onClick={() => void addBook(book)}
                  >
                    {adding ? t('home.catalog.adding') : book.inLibrary ? t('home.catalog.added') : t('home.catalog.add')}
                  </Button>
                </CardContent>
              </Card>
            );
          })}
          <Box sx={styles.catalogPagination}>
            <Button
              startIcon={<ChevronLeftRoundedIcon />}
              disabled={loading || activePage === 1}
              onClick={() => changePage(activePage - 1)}
            >
              {t('home.catalog.previousPage')}
            </Button>
            <Typography sx={styles.catalogPage}>{t('home.catalog.page', { page: activePage })}</Typography>
            <Button
              endIcon={<ChevronRightRoundedIcon />}
              disabled={loading || books.filter((book) => book.ownerId === 'zxcs').length < 10}
              onClick={() => changePage(activePage + 1)}
            >
              {t('home.catalog.nextPage')}
            </Button>
          </Box>
        </Box>
      )}
    </Box>
  );
};
