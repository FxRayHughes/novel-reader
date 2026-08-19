import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  IconButton,
  InputAdornment,
  LinearProgress,
  List,
  ListItemButton,
  ListItemText,
  Menu,
  Slider,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
  Typography,
  useTheme,
} from '@mui/material';
import AutoStoriesRoundedIcon from '@mui/icons-material/AutoStoriesRounded';
import ArrowBackRoundedIcon from '@mui/icons-material/ArrowBackRounded';
import ChevronLeftRoundedIcon from '@mui/icons-material/ChevronLeftRounded';
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded';
import CloseRoundedIcon from '@mui/icons-material/CloseRounded';
import FolderOpenRoundedIcon from '@mui/icons-material/FolderOpenRounded';
import MenuBookRoundedIcon from '@mui/icons-material/MenuBookRounded';
import SearchRoundedIcon from '@mui/icons-material/SearchRounded';
import TuneRoundedIcon from '@mui/icons-material/TuneRounded';
import { useT } from '@/i18n';
import { splitParagraphs } from './textPresentation';
import { readerPageStyles } from './ReaderPage.styles';
import { useReaderPage } from './useReaderPage';
import type { ReadingSurface } from './types';

export interface ReaderPageProps {
  initialPath?: string;
  onBack?: () => void;
}

// ReaderPage 只渲染当前章节；目录与偏好交互委托给 ViewModel，避免大文本造成整页重复渲染。
export const ReaderPage = ({ initialPath, onBack }: ReaderPageProps) => {
  const theme = useTheme();
  const t = useT();
  const vm = useReaderPage({ initialPath });
  const styles = readerPageStyles(theme, vm.settings);
  const scrollerRef = useRef<HTMLDivElement | null>(null);
  const catalogListRef = useRef<HTMLUListElement | null>(null);
  const [catalogQuery, setCatalogQuery] = useState('');
  const [settingsAnchor, setSettingsAnchor] = useState<HTMLElement | null>(null);

  const activeChapter = vm.novel?.chapters[vm.activeChapterIndex] ?? null;
  const paragraphs = useMemo(() => splitParagraphs(activeChapter?.body ?? ''), [activeChapter?.body]);
  const filteredChapters = useMemo(() => {
    const query = catalogQuery.trim().toLocaleLowerCase();
    if (!vm.novel || !query) return vm.novel?.chapters ?? [];
    return vm.novel.chapters.filter((chapter) =>
      chapter.title.toLocaleLowerCase().includes(query)
      || chapter.volume?.toLocaleLowerCase().includes(query));
  }, [catalogQuery, vm.novel]);

  useEffect(() => {
    const scroller = scrollerRef.current;
    if (!scroller) return;
    const maxScroll = Math.max(scroller.scrollHeight - scroller.clientHeight, 0);
    scroller.scrollTop = maxScroll * vm.restoreScrollRatio;
  }, [vm.activeChapterIndex, vm.novel?.path]);

  useEffect(() => {
    if (!vm.catalogOpen) return;
    const catalogList = catalogListRef.current;
    if (!catalogList) return;

    // 只把选中项滚动到最近的可见边缘，既能跟随正文，又保留用户正在查看的目录上下文。
    const activeItem = catalogList.querySelector<HTMLElement>(
      `[data-chapter-id="${vm.activeChapterIndex}"]`,
    );
    activeItem?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [catalogQuery, vm.activeChapterIndex, vm.catalogOpen, vm.novel?.path]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent): void => {
      if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
      if (event.key === 'ArrowLeft') vm.previousChapter();
      if (event.key === 'ArrowRight') vm.nextChapter();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [vm.nextChapter, vm.previousChapter]);

  const openBook = (): void => {
    void vm.openBook({
      title: t('reader.openDialog.title'),
      message: t('reader.openDialog.message'),
      buttonText: t('reader.openDialog.button'),
      fileType: t('reader.openDialog.fileType'),
    });
  };

  const onScroll = (): void => {
    const scroller = scrollerRef.current;
    if (!scroller) return;
    const maxScroll = scroller.scrollHeight - scroller.clientHeight;
    vm.updateScrollProgress(maxScroll <= 0 ? 1 : scroller.scrollTop / maxScroll);
  };

  if (!vm.novel) {
    return (
      <Box sx={styles.root}>
        {onBack ? (
          <Box sx={{ p: 1.5 }}>
            <Button startIcon={<ArrowBackRoundedIcon />} onClick={onBack}>
              {t('reader.backToLibrary')}
            </Button>
          </Box>
        ) : null}
        {vm.errorDetail ? (
          <Alert
            severity="error"
            sx={styles.error}
            action={(
              <IconButton aria-label={t('reader.dismiss')} size="small" onClick={vm.dismissError}>
                <CloseRoundedIcon fontSize="small" />
              </IconButton>
            )}
          >
            {t('reader.error')}
          </Alert>
        ) : null}
        <Box sx={styles.empty}>
          <Box sx={styles.emptyCard}>
            <Box sx={styles.emptyIcon}><AutoStoriesRoundedIcon /></Box>
            <Typography sx={{ color: theme.palette.foundation.text.muted, fontSize: 12, letterSpacing: 1 }}>
              {t('reader.empty.eyebrow')}
            </Typography>
            <Typography component="h1" sx={{ m: 0, fontSize: 30, lineHeight: 1.25, fontWeight: 750 }}>
              {t('reader.empty.title')}
            </Typography>
            <Typography sx={{ color: theme.palette.foundation.text.secondary, lineHeight: 1.7 }}>
              {t('reader.empty.description')}
            </Typography>
            <Button variant="contained" startIcon={<FolderOpenRoundedIcon />} disabled={vm.loading} onClick={openBook}>
              {vm.loading ? t('reader.loading') : t('reader.empty.action')}
            </Button>
          </Box>
        </Box>
      </Box>
    );
  }

  const progressPercent = Math.round(vm.restoreScrollRatio * 100);

  return (
    <Box sx={styles.root}>
      <Box sx={styles.toolbar}>
        {onBack ? (
          <Tooltip title={t('reader.backToLibrary')}>
            <IconButton aria-label={t('reader.backToLibrary')} onClick={onBack}>
              <ArrowBackRoundedIcon />
            </IconButton>
          </Tooltip>
        ) : null}
        <Tooltip title={t('reader.catalog')}>
          <IconButton aria-label={t('reader.catalog')} onClick={vm.toggleCatalog}>
            <MenuBookRoundedIcon />
          </IconButton>
        </Tooltip>
        <Typography sx={styles.toolbarTitle}>{vm.novel.name}</Typography>
        <Button size="small" startIcon={<FolderOpenRoundedIcon />} onClick={openBook}>
          {t('reader.openAnother')}
        </Button>
        <Tooltip title={t('reader.previous')}>
          <span>
            <IconButton aria-label={t('reader.previous')} disabled={vm.activeChapterIndex === 0} onClick={vm.previousChapter}>
              <ChevronLeftRoundedIcon />
            </IconButton>
          </span>
        </Tooltip>
        <Tooltip title={t('reader.next')}>
          <span>
            <IconButton
              aria-label={t('reader.next')}
              disabled={vm.activeChapterIndex >= vm.novel.chapters.length - 1}
              onClick={vm.nextChapter}
            >
              <ChevronRightRoundedIcon />
            </IconButton>
          </span>
        </Tooltip>
        <Tooltip title={t('reader.settings')}>
          <IconButton aria-label={t('reader.settings')} onClick={(event) => setSettingsAnchor(event.currentTarget)}>
            <TuneRoundedIcon />
          </IconButton>
        </Tooltip>
      </Box>

      {vm.errorDetail ? (
        <Alert severity="error" sx={styles.error} onClose={vm.dismissError}>
          {t('reader.error')}
        </Alert>
      ) : null}

      <Box sx={styles.body}>
        {vm.catalogOpen ? (
          <Box component="aside" sx={styles.catalog}>
            <Box sx={styles.catalogHeader}>
              <Typography sx={{ fontWeight: 700 }}>{t('reader.catalog')}</Typography>
              <Typography sx={styles.catalogMeta}>
                {t('reader.catalogSummary', { chapters: vm.novel.chapters.length, encoding: vm.novel.encoding })}
              </Typography>
              <TextField
                size="small"
                value={catalogQuery}
                onChange={(event) => setCatalogQuery(event.target.value)}
                placeholder={t('reader.catalogSearch')}
                slotProps={{
                  input: {
                    startAdornment: (
                      <InputAdornment position="start"><SearchRoundedIcon fontSize="small" /></InputAdornment>
                    ),
                  },
                }}
              />
            </Box>
            <List ref={catalogListRef} dense disablePadding sx={styles.catalogList}>
              {filteredChapters.map((chapter) => (
                <ListItemButton
                  key={chapter.id}
                  data-chapter-id={chapter.id}
                  selected={chapter.id === vm.activeChapterIndex}
                  sx={styles.catalogItem}
                  onClick={() => vm.selectChapter(chapter.id)}
                >
                  <ListItemText
                    primary={chapter.title === 'preface'
                      ? t('reader.preface')
                      : /^\d+$/.test(chapter.title)
                        ? t('reader.fallbackChapter', { index: chapter.title })
                        : chapter.title}
                    secondary={chapter.volume}
                    slotProps={{
                      primary: { noWrap: true, sx: { fontSize: 13 } },
                      secondary: { noWrap: true, sx: { fontSize: 11 } },
                    }}
                  />
                </ListItemButton>
              ))}
            </List>
          </Box>
        ) : null}

        <Box sx={styles.readingPane}>
          {vm.loading ? <LinearProgress /> : null}
          <Box ref={scrollerRef} sx={styles.scroller} onScroll={onScroll}>
            <Box component="article" sx={styles.article}>
              {activeChapter?.volume ? (
                <Typography sx={styles.chapterEyebrow}>{activeChapter.volume}</Typography>
              ) : null}
              <Typography component="h1" sx={styles.chapterTitle}>
                {activeChapter?.title === 'preface'
                  ? t('reader.preface')
                  : /^\d+$/.test(activeChapter?.title ?? '')
                    ? t('reader.fallbackChapter', { index: activeChapter?.title ?? 1 })
                    : activeChapter?.title}
              </Typography>
              {paragraphs.map((paragraph, index) => (
                <Typography component="p" sx={styles.paragraph} key={`${activeChapter?.id ?? 0}-${index}`}>
                  {paragraph}
                </Typography>
              ))}
              <Box sx={styles.chapterFooter}>
                <Button
                  startIcon={<ChevronLeftRoundedIcon />}
                  disabled={vm.activeChapterIndex === 0}
                  onClick={vm.previousChapter}
                >
                  {t('reader.previous')}
                </Button>
                <Button
                  endIcon={<ChevronRightRoundedIcon />}
                  disabled={vm.activeChapterIndex >= vm.novel.chapters.length - 1}
                  onClick={vm.nextChapter}
                >
                  {t('reader.next')}
                </Button>
              </Box>
            </Box>
          </Box>
          <Box sx={styles.progressTrack}>
            <LinearProgress variant="determinate" value={progressPercent} sx={{ height: 2 }} />
          </Box>
        </Box>
      </Box>

      <Menu anchorEl={settingsAnchor} open={Boolean(settingsAnchor)} onClose={() => setSettingsAnchor(null)}>
        <Box sx={styles.settingsPanel}>
          <Typography sx={{ fontWeight: 700 }}>{t('reader.settings')}</Typography>
          <Box sx={styles.settingRow}>
            <Typography sx={styles.settingLabel}>
              <span>{t('reader.settingsPanel.fontSize')}</span><span>{vm.settings.fontSize}</span>
            </Typography>
            <Slider min={14} max={30} value={vm.settings.fontSize} onChange={(_, value) => vm.updateSettings({ fontSize: value as number })} />
          </Box>
          <Box sx={styles.settingRow}>
            <Typography sx={styles.settingLabel}>
              <span>{t('reader.settingsPanel.lineHeight')}</span><span>{vm.settings.lineHeight.toFixed(1)}</span>
            </Typography>
            <Slider min={1.4} max={2.6} step={0.1} value={vm.settings.lineHeight} onChange={(_, value) => vm.updateSettings({ lineHeight: value as number })} />
          </Box>
          <Box sx={styles.settingRow}>
            <Typography sx={styles.settingLabel}>
              <span>{t('reader.settingsPanel.contentWidth')}</span><span>{vm.settings.contentWidth}</span>
            </Typography>
            <Slider min={560} max={1080} step={20} value={vm.settings.contentWidth} onChange={(_, value) => vm.updateSettings({ contentWidth: value as number })} />
          </Box>
          <Box sx={styles.settingRow}>
            <Typography sx={styles.settingLabel}>{t('reader.settingsPanel.surface')}</Typography>
            <ToggleButtonGroup
              exclusive
              fullWidth
              size="small"
              value={vm.settings.surface}
              onChange={(_, value: ReadingSurface | null) => value && vm.updateSettings({ surface: value })}
            >
              <ToggleButton value="paper">{t('reader.settingsPanel.paper')}</ToggleButton>
              <ToggleButton value="soft">{t('reader.settingsPanel.soft')}</ToggleButton>
              <ToggleButton value="focus">{t('reader.settingsPanel.focus')}</ToggleButton>
            </ToggleButtonGroup>
          </Box>
        </Box>
      </Menu>

      {vm.loading ? (
        <Box sx={{ position: 'absolute', inset: 0, display: 'grid', placeItems: 'center', pointerEvents: 'none' }}>
          <CircularProgress size={28} />
        </Box>
      ) : null}
    </Box>
  );
};
