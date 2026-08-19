package book

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseNovelRecognisesCommonHeadingFormats(t *testing.T) {
	// 表格覆盖来自开源阅读器规则集的主要格式，新增规则时必须同时提供正文，防止只验证正则而漏掉切章边界。
	testCases := []struct {
		name           string
		text           string
		expectedTitles []string
		expectedVolume []string
	}{
		{
			name:           "简体中文章节",
			text:           "第一章 初见\n山风越过城墙。\n第二章 重逢\n故人回到门前。",
			expectedTitles: []string{"第一章 初见", "第二章 重逢"},
		},
		{
			name:           "繁体财务数字",
			text:           "第壹章 起點\n故事从这里开始。\n第貳回 轉折\n命运出现变化。",
			expectedTitles: []string{"第壹章 起點", "第貳回 轉折"},
		},
		{
			name:           "全角数字",
			text:           "第１２章 风起\n长街起风。\n第１３章 云涌\n云层翻涌。",
			expectedTitles: []string{"第１２章 风起", "第１３章 云涌"},
		},
		{
			name:           "英文章节与罗马数字",
			text:           "Chapter 1 Start\nThe journey begins.\nSection II Return\nThe traveller returns.",
			expectedTitles: []string{"Chapter 1 Start", "Section II Return"},
		},
		{
			name:           "数字顿号",
			text:           "1、开始\n第一段故事。\n2、继续\n第二段故事。",
			expectedTitles: []string{"1、开始", "2、继续"},
		},
		{
			name:           "中文序号",
			text:           "一、开始\n第一段故事。\n二、继续\n第二段故事。",
			expectedTitles: []string{"一、开始", "二、继续"},
		},
		{
			name:           "Markdown 标题",
			text:           "# 第一章 开始\n第一段故事。\n## 第二章 继续\n第二段故事。",
			expectedTitles: []string{"第一章 开始", "第二章 继续"},
		},
		{
			name:           "特殊章节",
			text:           "プロローグ 始まり\n旅が始まる。\nエピローグ 終わり\n旅が終わる。",
			expectedTitles: []string{"プロローグ 始まり", "エピローグ 終わり"},
		},
		{
			name:           "英文分卷",
			text:           "Part I Dawn\nChapter 1 Start\nMorning arrives.\nVolume 2 Dusk\nChapter 2 End\nNight arrives.",
			expectedTitles: []string{"Chapter 1 Start", "Chapter 2 End"},
			expectedVolume: []string{"Part I Dawn", "Volume 2 Dusk"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			chapters := parseNovel(testCase.text)
			actualTitles := make([]string, 0, len(chapters))
			actualVolumes := make([]string, 0, len(chapters))
			for _, chapter := range chapters {
				actualTitles = append(actualTitles, chapter.Title)
				if chapter.Volume != nil {
					actualVolumes = append(actualVolumes, *chapter.Volume)
				}
			}

			if !reflect.DeepEqual(actualTitles, testCase.expectedTitles) {
				t.Fatalf("titles = %#v, want %#v", actualTitles, testCase.expectedTitles)
			}
			if testCase.expectedVolume != nil && !reflect.DeepEqual(actualVolumes, testCase.expectedVolume) {
				t.Fatalf("volumes = %#v, want %#v", actualVolumes, testCase.expectedVolume)
			}
		})
	}
}

func TestParseNovelInfersMissingFirstVolume(t *testing.T) {
	text := "第001章 神殿\n阿蒙走进神殿。\n第二卷：原罪\n第037章 唯一的神\n新的旅程开始。"
	chapters := parseNovel(text)

	if len(chapters) != 2 {
		t.Fatalf("chapter count = %d, want 2", len(chapters))
	}
	if chapters[0].Volume == nil || *chapters[0].Volume != "第一卷" {
		t.Fatalf("first volume = %v, want 第一卷", chapters[0].Volume)
	}
	if chapters[1].Volume == nil || *chapters[1].Volume != "第二卷：原罪" {
		t.Fatalf("second volume = %v, want 第二卷：原罪", chapters[1].Volume)
	}
	if strings.Contains(chapters[0].Body, "第二卷") {
		t.Fatalf("volume heading leaked into previous chapter body: %q", chapters[0].Body)
	}
}

func TestParseNovelAvoidsWeakSingleHeadingFalsePositive(t *testing.T) {
	text := "购物清单\n1、苹果\n正文内容如下，这一行不是章节标题。\n今天去市场买东西。"
	chapters := parseNovel(text)

	if len(chapters) != 1 || chapters[0].Title != "1" {
		t.Fatalf("fallback chapters = %#v, want one fallback page", chapters)
	}
}

func TestParseNovelKeepsIDsAlignedWithIndexes(t *testing.T) {
	// 足够长的书前信息会生成 preface；后续章节 ID 仍必须连续，保证前端可直接按 ID 选择数组项。
	preface := strings.Repeat("这是书籍介绍。", 20)
	chapters := parseNovel(preface + "\n第一章 开始\n第一章正文。\n第二章 继续\n第二章正文。")

	for index, chapter := range chapters {
		if chapter.ID != index {
			t.Fatalf("chapter %d has ID %d", index, chapter.ID)
		}
	}
}

func TestParseNovelExternalFixture(t *testing.T) {
	// 外部大文件不进入仓库；设置环境变量后可复用真实小说验证编码、分卷和章节边界。
	fixturePath := os.Getenv("NOVEL_READER_TEST_BOOK")
	if fixturePath == "" {
		t.Skip("NOVEL_READER_TEST_BOOK is not set")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	text, _, err := decodeText(raw)
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	chapters := parseNovel(text)
	if len(chapters) < 350 || len(chapters) > 450 {
		t.Fatalf("chapter count = %d, want a plausible long-novel count", len(chapters))
	}
	volumes := make(map[string]struct{})
	for index, chapter := range chapters {
		if chapter.ID != index {
			t.Fatalf("chapter %d has ID %d", index, chapter.ID)
		}
		if strings.TrimSpace(chapter.Body) == "" {
			t.Fatalf("chapter %d has an empty body", index)
		}
		if chapter.Volume != nil {
			volumes[*chapter.Volume] = struct{}{}
		}
	}
	firstStoryChapter := chapters[0]
	if firstStoryChapter.Title == "preface" && len(chapters) > 1 {
		firstStoryChapter = chapters[1]
	}
	if firstStoryChapter.Volume == nil || *firstStoryChapter.Volume != "第一卷" {
		t.Fatalf("first story chapter volume = %v, want inferred 第一卷", firstStoryChapter.Volume)
	}
	if len(volumes) != 10 {
		t.Fatalf("volume count = %d, want 10", len(volumes))
	}
	t.Logf("fixture parsed into %d chapters across %d volumes", len(chapters), len(volumes))
}

func TestParseNovelFixtureDirectory(t *testing.T) {
	// 目录模式用于批量验证从不同来源下载的真实 TXT；测试样本留在仓库外，避免分发受版权保护的正文。
	fixtureDirectory := os.Getenv("NOVEL_READER_TEST_BOOK_DIR")
	if fixtureDirectory == "" {
		t.Skip("NOVEL_READER_TEST_BOOK_DIR is not set")
	}
	entries, err := os.ReadDir(fixtureDirectory)
	if err != nil {
		t.Fatalf("read fixture directory: %v", err)
	}

	tested := 0
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".txt" {
			continue
		}
		tested++
		t.Run(entry.Name(), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(fixtureDirectory, entry.Name()))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			text, encodingName, err := decodeText(raw)
			if err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			chapters := parseNovel(text)
			if len(chapters) < 10 {
				t.Fatalf("chapter count = %d, expected a long novel", len(chapters))
			}
			volumes := make(map[string]struct{})
			for index, chapter := range chapters {
				if chapter.ID != index || strings.TrimSpace(chapter.Body) == "" {
					t.Fatalf("invalid chapter at index %d: %#v", index, chapter)
				}
				if chapter.Volume != nil {
					volumes[*chapter.Volume] = struct{}{}
				}
			}
			t.Logf("encoding=%s chapters=%d volumes=%d", encodingName, len(chapters), len(volumes))
		})
	}
	if tested == 0 {
		t.Fatal("fixture directory contains no TXT files")
	}
}
