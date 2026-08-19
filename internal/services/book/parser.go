package book

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// cjkNumerals 覆盖简繁中文、财务大写、俗写、半角与全角阿拉伯数字。
	// 标题规则限制最多十二位，既容纳较大的网文章号，也避免把正文数字串无限吞入标题。
	cjkNumerals = "0-9０-９零〇一二两兩三四五六七八九十百千万萬亿億壹贰貳叁參肆伍陆陸柒捌玖拾廿卅卌佰皕仟"

	// fallbackChunkSize 是无目录文本的目标分页大小；按完整文本行累积，不在句子中间硬切。
	fallbackChunkSize = 14_000
)

var (
	// markdownHeadingPrefixPattern 只用于清理展示标题，避免在每章解析时重复编译相同正则。
	markdownHeadingPrefixPattern = regexp.MustCompile(`^#{1,3}[ \t　]+`)

	// volumeHeadingPattern 独立识别分卷结构，防止“第一卷”与“第一章”的规则互相竞争。
	volumeHeadingPattern = regexp.MustCompile(fmt.Sprintf(
		`(?i)^[ \t　]{0,4}(#{1,3}[ \t　]+)?(((第[ \t　]{0,4}[%s]{1,12}[ \t　]{0,4}(卷|部|集))|((卷|部|集)[ \t　]{0,4}[%s]{1,12}))[ \t　:：、._—-]*.{0,40}|(part|book|volume)[ \t　]+([0-9０-９]{1,5}|[ivxlcdm]{1,12})[ \t　:：、._—-]*.{0,40})[ \t　]*$`,
		cjkNumerals,
		cjkNumerals,
	))

	// specialChapterPattern 始终与胜出的编号规则并行，允许“序章/尾声”混在任意章号体系中。
	// 副标题前必须出现分隔符，“正文”仅接受独立成行，避免误判“正文内容如下”等普通句子。
	specialChapterPattern = regexp.MustCompile(fmt.Sprintf(
		`(?i)^(正文|((序章|楔子|引子|前言|终章|尾声|后记|番外(篇|章)?[%s]{0,4}|完结感言|prologue|epilogue|preface|afterword|interlude|appendix|プロローグ|エピローグ|幕間)([ \t　:：、._—-]+[^ \t　].{0,39})?))$`,
		cjkNumerals,
	))
)

type volumeInferenceRule struct {
	prefix   string
	inferred string
}

// volumeInferenceRules 使用固定顺序描述可安全推断的“第二卷”写法。
// 只列出明确的第二序号，不能把任意首个分卷都武断地改写为第一卷。
var volumeInferenceRules = []volumeInferenceRule{
	{prefix: "第二卷", inferred: "第一卷"},
	{prefix: "第2卷", inferred: "第1卷"},
	{prefix: "第２卷", inferred: "第１卷"},
	{prefix: "卷二", inferred: "卷一"},
	{prefix: "卷2", inferred: "卷1"},
	{prefix: "卷２", inferred: "卷１"},
	{prefix: "第二部", inferred: "第一部"},
	{prefix: "第2部", inferred: "第1部"},
	{prefix: "第２部", inferred: "第１部"},
	{prefix: "part ii", inferred: "Part I"},
	{prefix: "part 2", inferred: "Part 1"},
	{prefix: "book ii", inferred: "Book I"},
	{prefix: "book 2", inferred: "Book 1"},
	{prefix: "volume ii", inferred: "Volume I"},
	{prefix: "volume 2", inferred: "Volume 1"},
}

// Chapter 是后端解析后的最小阅读单元。
// ID 必须与数组下标一致，前端依赖该约束进行目录选择和阅读进度持久化。
type Chapter struct {
	ID     int     `json:"id"`
	Title  string  `json:"title"`
	Volume *string `json:"volume"`
	Body   string  `json:"body"`
}

type chapterHeadingRule struct {
	name           string
	pattern        *regexp.Regexp
	minimumMatches int
}

// chapterHeadingRules 借鉴成熟阅读器的候选规则竞争：全书只启用一种普通章号格式。
// 纯数字、中文序号和 Markdown 的误判风险较高，必须重复出现后才有资格胜出。
var chapterHeadingRules = []chapterHeadingRule{
	{
		name: "standard",
		pattern: regexp.MustCompile(fmt.Sprintf(
			`(?i)^[\[【〔〖「『〈［]?[ \t　]*(((第[ \t　]{0,4}[%s]{1,12}[ \t　]{0,4}(章|回|节|话|篇|幕|场))|((章|回)[ \t　]{0,4}[%s]{1,12})).{0,40}|(chapter|section|episode|no\.)[ \t　]*([0-9０-９]{1,5}|[ivxlcdm]{1,12}).{0,40})[\]】〕〗」』〉］]?$`,
			cjkNumerals,
			cjkNumerals,
		)),
		minimumMatches: 1,
	},
	{
		name:           "markdown",
		pattern:        regexp.MustCompile(`^#{1,3}[ \t　]+[^ \t　].{0,60}$`),
		minimumMatches: 2,
	},
	{
		name:           "numeric",
		pattern:        regexp.MustCompile(`^[0-9０-９]{1,5}[ \t　]*[:：,.，、_—-][ \t　]*[^ \t　].{0,40}$`),
		minimumMatches: 2,
	},
	{
		name: "cjk-ordered",
		pattern: regexp.MustCompile(fmt.Sprintf(
			`^[%s]{1,8}[ \t　]*[、._—-][ \t　]*[^ \t　].{0,40}$`,
			cjkNumerals,
		)),
		minimumMatches: 2,
	},
}

type chapterMarker struct {
	line   int
	title  string
	volume *string
}

// parseNovel 将已解码的 TXT 转换为可直接渲染的章节列表。
// 识别、分卷、兜底分页都在 Go 完成，避免不同前端页面复制或改变核心解析语义。
func parseNovel(text string) []Chapter {
	normalised := strings.TrimPrefix(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\uFEFF")
	lines := strings.Split(normalised, "\n")
	chapterRule := chooseChapterRule(lines)
	markers := make([]chapterMarker, 0)
	structuralLines := make(map[int]struct{})
	var currentVolume *string

	for lineIndex, rawLine := range lines {
		line, ok := normaliseHeadingLine(rawLine)
		if !ok {
			continue
		}

		if volumeHeadingPattern.MatchString(line) {
			volume := cleanHeadingTitle(line)
			currentVolume = stringPointer(volume)
			structuralLines[lineIndex] = struct{}{}
			continue
		}

		if specialChapterPattern.MatchString(line) || matchesChapterRule(chapterRule, line) {
			markers = append(markers, chapterMarker{
				line:   lineIndex,
				title:  cleanHeadingTitle(line),
				volume: cloneStringPointer(currentVolume),
			})
		}
	}

	if len(markers) == 0 {
		return buildFallbackChapters(normalised)
	}

	chapters := make([]Chapter, 0, len(markers)+1)
	inferredFirstVolume := inferMissingFirstVolume(markers)
	preface := joinContentLines(lines, 0, markers[0].line, structuralLines)
	if utf8.RuneCountInString(preface) >= 80 {
		chapters = append(chapters, Chapter{ID: 0, Title: "preface", Body: preface})
	}

	for markerIndex, marker := range markers {
		nextLine := len(lines)
		if markerIndex+1 < len(markers) {
			nextLine = markers[markerIndex+1].line
		}
		body := joinContentLines(lines, marker.line+1, nextLine, structuralLines)
		if body == "" {
			// 连续标题、残留目录和只有标题的分卷说明没有可阅读正文，不应占用目录索引。
			continue
		}

		volume := cloneStringPointer(marker.volume)
		if volume == nil {
			volume = cloneStringPointer(inferredFirstVolume)
		}
		chapters = append(chapters, Chapter{
			ID:     len(chapters),
			Title:  marker.title,
			Volume: volume,
			Body:   body,
		})
	}

	if len(chapters) == 0 {
		return buildFallbackChapters(normalised)
	}
	return chapters
}

// chooseChapterRule 统计每条候选规则在全书中的命中数。
// 标准“第 N 章”重复出现时优先；否则在达到最低门槛的弱规则中选择命中最多者。
func chooseChapterRule(lines []string) *chapterHeadingRule {
	matchCounts := make([]int, len(chapterHeadingRules))
	for _, rawLine := range lines {
		line, ok := normaliseHeadingLine(rawLine)
		if !ok || volumeHeadingPattern.MatchString(line) || specialChapterPattern.MatchString(line) {
			continue
		}
		for ruleIndex := range chapterHeadingRules {
			if matchesChapterRule(&chapterHeadingRules[ruleIndex], line) {
				matchCounts[ruleIndex]++
			}
		}
	}

	if matchCounts[0] >= 2 {
		return &chapterHeadingRules[0]
	}

	bestIndex := -1
	for ruleIndex := 1; ruleIndex < len(chapterHeadingRules); ruleIndex++ {
		if matchCounts[ruleIndex] < chapterHeadingRules[ruleIndex].minimumMatches {
			continue
		}
		if bestIndex == -1 || matchCounts[ruleIndex] > matchCounts[bestIndex] {
			bestIndex = ruleIndex
		}
	}
	if bestIndex >= 0 {
		return &chapterHeadingRules[bestIndex]
	}
	if matchCounts[0] >= chapterHeadingRules[0].minimumMatches {
		return &chapterHeadingRules[0]
	}
	return nil
}

func matchesChapterRule(rule *chapterHeadingRule, line string) bool {
	if rule == nil || !rule.pattern.MatchString(line) {
		return false
	}
	if rule.name != "standard" {
		return true
	}

	// Go 的 RE2 不支持负向前瞻，这些成熟规则中的排除项在匹配后显式处理。
	// 它们针对“第 N 节课”“第 N 篇张贴”等常见正文短句，不影响正常章节标题。
	compact := strings.NewReplacer(" ", "", "\t", "", "　", "").Replace(line)
	return !strings.Contains(compact, "节课") && !strings.Contains(compact, "篇张")
}

// normaliseHeadingLine 仅清理标题判断会受影响的字符，不修改最终章节正文。
// 最多允许四个前导空白，降低正文段落以“第一章……”开头时被误判的概率。
func normaliseHeadingLine(line string) (string, bool) {
	withoutInvisible := strings.Map(func(character rune) rune {
		switch character {
		case '\u200B', '\u200C', '\u200D', '\uFEFF':
			return -1
		default:
			return character
		}
	}, line)
	withoutInvisible = strings.TrimRight(withoutInvisible, " \t　")

	leadingWhitespace := 0
	for _, character := range withoutInvisible {
		if character != ' ' && character != '\t' && character != '　' {
			break
		}
		leadingWhitespace++
	}
	if leadingWhitespace > 4 {
		return "", false
	}
	line = strings.Trim(withoutInvisible, " \t　")
	return line, line != ""
}

// cleanHeadingTitle 只移除 Markdown 排版前缀；其他括号和符号可能属于作者原始标题，必须保留。
func cleanHeadingTitle(line string) string {
	return strings.TrimSpace(markdownHeadingPrefixPattern.ReplaceAllString(line, ""))
}

// inferMissingFirstVolume 只在明确看到“第二卷/Part II”时补第一卷。
// 该约束用于修复发布站裁掉首卷标题的 TXT，又不会给无分卷小说凭空增加层级。
func inferMissingFirstVolume(markers []chapterMarker) *string {
	for _, marker := range markers {
		if marker.volume == nil {
			continue
		}
		volume := strings.ToLower(*marker.volume)
		for _, rule := range volumeInferenceRules {
			if strings.HasPrefix(volume, rule.prefix) {
				return stringPointer(rule.inferred)
			}
		}
		return nil
	}
	return nil
}

// joinContentLines 统一清除正文边界空白，并排除已识别的分卷标题行。
// 分卷行位于两章之间时属于结构元数据，不应落入上一章正文。
func joinContentLines(lines []string, start int, end int, structuralLines map[int]struct{}) string {
	content := make([]string, 0, end-start)
	for lineIndex := start; lineIndex < end; lineIndex++ {
		if _, structural := structuralLines[lineIndex]; structural {
			continue
		}
		content = append(content, lines[lineIndex])
	}
	return strings.TrimSpace(strings.Join(content, "\n"))
}

// buildFallbackChapters 为无规范章节标题的文本提供稳定分页。
// 每个非空文本行视为最小段落，可同时兼容空行分段和逐行缩进的传统 TXT。
func buildFallbackChapters(text string) []Chapter {
	lines := strings.Split(text, "\n")
	chunks := make([]string, 0)
	current := make([]string, 0)
	currentLength := 0

	flush := func() {
		if len(current) == 0 {
			return
		}
		chunks = append(chunks, strings.Join(current, "\n\n"))
		current = current[:0]
		currentLength = 0
	}

	for _, line := range lines {
		paragraph := strings.TrimSpace(line)
		if paragraph == "" {
			continue
		}
		paragraphLength := utf8.RuneCountInString(paragraph)
		if currentLength > 0 && currentLength+paragraphLength > fallbackChunkSize {
			flush()
		}
		current = append(current, paragraph)
		currentLength += paragraphLength
	}
	flush()
	if len(chunks) == 0 {
		chunks = append(chunks, strings.TrimSpace(text))
	}

	chapters := make([]Chapter, 0, len(chunks))
	for index, body := range chunks {
		chapters = append(chapters, Chapter{
			ID:    index,
			Title: fmt.Sprintf("%d", index+1),
			Body:  body,
		})
	}
	return chapters
}

func stringPointer(value string) *string {
	return &value
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	return stringPointer(*value)
}
