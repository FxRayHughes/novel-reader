// splitParagraphs 只负责把后端章节正文转换成 React 渲染段落，不参与章节或分卷识别。
// 保留作者原有换行可兼容连续空行和逐行缩进两类传统 TXT 排版。
export const splitParagraphs = (body: string): string[] =>
  body.split(/\n+/).map((paragraph) => paragraph.trim()).filter(Boolean);
