import { Box, useTheme } from '@mui/material';
import { Skeleton, SkeletonText } from '@/components/Skeleton';
import { homePageStyles } from './HomePage.styles';

// HomePage 骨架屏：复刻真实页面的版式节奏，避免"骨架→真实"切换时布局抖动。
// 不包含任何文字 / aria-label 中文 —— 加载占位不消费 i18n。
export const HomePageSkeleton = () => {
  const theme = useTheme();
  const styles = homePageStyles(theme);

  return (
    <Box sx={styles.root}>
      <Box sx={styles.body}>
        <Box sx={styles.header}>
          <Box sx={{ flex: 1 }}>
            <Skeleton variant="text" width={100} height={12} />
            <Skeleton variant="rect" width={220} height={38} sx={{ mt: 1, borderRadius: 1 }} />
            <Skeleton variant="text" width={320} height={14} sx={{ mt: 1 }} />
          </Box>
          <Skeleton variant="rect" width={116} height={36} sx={{ borderRadius: 1 }} />
        </Box>
        <Box sx={styles.grid}>
          {[0, 1, 2, 3].map((index) => (
            <Box key={index} sx={styles.bookCard}>
              <Skeleton variant="rect" height={190} />
              <Box sx={{ p: 2 }}>
                <SkeletonText lines={3} lineHeight={13} gap={8} lastLineWidth="55%" />
              </Box>
            </Box>
          ))}
        </Box>
      </Box>
    </Box>
  );
};
