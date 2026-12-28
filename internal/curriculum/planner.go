package curriculum

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/outline"
	"forklearn/internal/store"
)

// EngineResolver returns the currently active online AI engine, or nil when offline.
type EngineResolver func() ai.Engine

// PlannedOutline is the structured JSON contract returned by stage-1 AI outline planning.
type PlannedOutline struct {
	CourseTitle string           `json:"course_title"`
	Summary     string           `json:"summary"`
	Objectives  []string         `json:"objectives"`
	Chapters    []PlannedChapter `json:"chapters"`
}

// PlannedChapter represents a planned chapter with 1-based source.md line bindings.
type PlannedChapter struct {
	Title      string           `json:"title"`
	Summary    string           `json:"summary"`
	Objectives []string         `json:"objectives"`
	StartLine  int              `json:"start_line"`
	EndLine    int              `json:"end_line"`
	Sections   []PlannedSection `json:"sections"`
}

// PlannedSection represents a planned section with 1-based source.md line bindings.
type PlannedSection struct {
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Objectives []string `json:"objectives"`
	StartLine  int      `json:"start_line"`
	EndLine    int      `json:"end_line"`
}

// PlanResult summarizes the output of stage-1 course outline planning.
type PlanResult struct {
	CourseID      string
	Outline       PlannedOutline
	Nodes         []model.Node
	TargetNodeIDs []string
	UsedAI        bool
}

// Planner implements Stage 1 of the two-stage curriculum builder:
// scanning materials/source.md to extract heading skeletons + head/tail summaries,
// asking the active AI engine to plan root/chapter/section hierarchy with learning objectives
// and exact 1-based source line bindings, and materializing the nodes in SQLite.
type Planner struct {
	Store          *store.Store
	EngineResolver EngineResolver
}

// NewPlanner creates a stage-1 outline planner.
func NewPlanner(st *store.Store, resolver EngineResolver) *Planner {
	return &Planner{
		Store:          st,
		EngineResolver: resolver,
	}
}

// PlanCourseOutline plans (or re-plans) the trunk hierarchy for courseID from materials/source.md.
func (p *Planner) PlanCourseOutline(ctx context.Context, courseID string) (*PlanResult, error) {
	if p == nil || p.Store == nil {
		return nil, errors.New("planner store cannot be nil")
	}
	course, err := p.Store.GetCourse(ctx, courseID)
	if err != nil {
		return nil, fmt.Errorf("load course: %w", err)
	}

	materialsDir := p.Store.CourseMaterialsDir(course.DirName)
	sourcePath := filepath.Join(materialsDir, "source.md")
	rawBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("%s%w", i18n.T("未找到课程教材源文件 materials/source.md："), err)
	}
	sourceMD := normalizeLineEndings(string(rawBytes))
	if strings.TrimSpace(sourceMD) == "" {
		return nil, errors.New(i18n.T("课程教材 materials/source.md 为空，无法规划大纲"))
	}
	if IsBinaryOrCorruptText(sourceMD) {
		return nil, ErrBinarySourceData
	}

	_ = p.Store.UpdateCourseOutlineStatus(ctx, course.ID, "planning")

	skeleton, totalLines := ExtractHeadingSkeleton(sourceMD)
	var planned PlannedOutline
	usedAI := false

	if p.EngineResolver != nil {
		if eng := p.EngineResolver(); eng != nil {
			req := ai.StructuredRequest{
				CourseID:     course.ID,
				MaterialsDir: materialsDir,
				SystemPrompt: outlineSystemPromptText(),
				Prompt:       buildOutlinePrompt(course.Title, totalLines, skeleton),
				SchemaHint:   i18n.T(outlineSchemaHint),
			}
			rawJSON, genErr := eng.GenerateStructured(ctx, req)
			if genErr == nil {
				if parsed, parseErr := parsePlannedOutlineJSON(rawJSON); parseErr == nil && len(parsed.Chapters) > 0 {
					planned = parsed
					usedAI = true
				}
			} else if ctx.Err() != nil {
				_ = p.Store.UpdateCourseOutlineStatus(ctx, course.ID, "failed")
				return nil, ctx.Err()
			}
		}
	}

	// Deterministic local fallback when offline or if AI returned malformed JSON.
	if len(planned.Chapters) == 0 {
		planned = buildDeterministicOutline(course.Title, skeleton, totalLines)
	}
	mergePlannedChapters(&planned)
	foldPlannedSubsections(&planned)
	normalizePlannedOutline(&planned, course.Title, totalLines)
	dedupePlannedSections(&planned)

	// Materialize root -> chapter -> section nodes.
	nodes := materializePlannedNodes(course.ID, planned, sourceMD)
	if err := p.Store.ReplaceCourseOutlineNodes(ctx, course.ID, nodes); err != nil {
		_ = p.Store.UpdateCourseOutlineStatus(ctx, course.ID, "failed")
		return nil, err
	}

	// Persist updated materials/outline.json alongside source.md.
	writeOutlineJSON(materialsDir, course, planned)

	targets := LectureTargets(nodes)
	targetIDs := make([]string, 0, len(targets))
	for _, t := range targets {
		targetIDs = append(targetIDs, t.ID)
	}

	return &PlanResult{
		CourseID:      course.ID,
		Outline:       planned,
		Nodes:         nodes,
		TargetNodeIDs: targetIDs,
		UsedAI:        usedAI,
	}, nil
}

func outlineSystemPromptText() string {
	return i18n.T(`你是 ForkLearn 课程大纲规划专家。
请根据提供的教材目录骨架（含 1-based 起止行号与各段首尾摘要），输出严格合法的 JSON 课程大纲。
要求：
1. 拆解为 课程总纲(summary + objectives) -> 章(chapters) -> 节(sections)；若某章内容较短未拆出小节，sections 可为空数组 []（将作为叶章节直接精编讲义）。
2. 每章和每节必须准确绑定 source.md 的 1-based start_line 与 end_line（不能超出总行数），并给出简明 summary 和 1-3 条可衡量的学习目标 objectives。
3. 严禁输出任何 JSON 之外的解释性文字。`)
}

const outlineSchemaHint = `{
  "course_title": "课程标题",
  "summary": "课程总体概述",
  "objectives": ["学习目标1", "学习目标2"],
  "chapters": [
    {
      "title": "第1章 ...",
      "summary": "章摘要",
      "objectives": ["章学习目标"],
      "start_line": 1,
      "end_line": 80,
      "sections": [
        {
          "title": "1.1 ...",
          "summary": "节摘要",
          "objectives": ["节学习目标"],
          "start_line": 3,
          "end_line": 40
        }
      ]
    }
  ]
}`

func buildOutlinePrompt(courseTitle string, totalLines int, skeleton []SkeletonHeading) string {
	var b strings.Builder
	b.WriteString(i18n.Tf("课程名称：%s\n", courseTitle))
	b.WriteString(i18n.Tf("source.md 总行数：%d\n\n", totalLines))
	b.WriteString(i18n.T("## 教材目录骨架与段落首尾摘要\n"))
	for _, h := range skeleton {
		prefix := strings.Repeat("#", clampInt(h.Level, 1, 3))
		fmt.Fprintf(&b, "- %s %s [L%d-L%d]\n", prefix, h.Title, h.StartLine, h.EndLine)
		if h.HeadText != "" {
			b.WriteString(i18n.Tf("  段首：%s\n", h.HeadText))
		}
		if h.TailText != "" {
			b.WriteString(i18n.Tf("  段尾：%s\n", h.TailText))
		}
	}
	b.WriteString(i18n.T("\n请返回符合 Schema 的严格 JSON。"))
	return b.String()
}

func parsePlannedOutlineJSON(raw string) (PlannedOutline, error) {
	cleaned := extractJSONBlock(raw)
	if cleaned == "" {
		return PlannedOutline{}, errors.New("empty json response")
	}
	var out PlannedOutline
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return PlannedOutline{}, err
	}
	return out, nil
}

func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	// Strip markdown ```json ... ``` fences if present.
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(s[start : end+1])
	}
	return s
}

func buildDeterministicOutline(courseTitle string, skeleton []SkeletonHeading, totalLines int) PlannedOutline {
	out := PlannedOutline{
		CourseTitle: courseTitle,
		Summary:     i18n.Tf("基于教材原文自动梳理的 %s 学习大纲。", courseTitle),
		Objectives:  []string{i18n.T("掌握本课程的核心概念与知识脉络"), i18n.T("能够独立完成各章节关键推导与应用")},
	}

	chapterIdxByKey := make(map[string]int)
	var chapterTitles [][]string
	currentIdx := -1

	addChapter := func(key, title string, startLine, endLine int, summary string, objectives []string) int {
		ch := PlannedChapter{
			Title:      title,
			Summary:    summary,
			Objectives: objectives,
			StartLine:  startLine,
			EndLine:    endLine,
		}
		out.Chapters = append(out.Chapters, ch)
		idx := len(out.Chapters) - 1
		if key != "" {
			chapterIdxByKey[key] = idx
		}
		chapterTitles = append(chapterTitles, nil)
		return idx
	}

	ensureChapter := func(num, line int) int {
		key := fmt.Sprintf("ch:%d", num)
		if idx, ok := chapterIdxByKey[key]; ok {
			return idx
		}
		title := outline.ChapterTitleForNumber(num)
		return addChapter(key, title, line, line, "", []string{i18n.Tf("理解「%s」的核心原理与要点", title)})
	}

	addSection := func(ch *PlannedChapter, title, summary string, startLine, endLine int) {
		if info, ok := outline.ParseSectionNumber(title); ok && info.Depth > 2 {
			parentKey := "num:" + info.Section
			for si := range ch.Sections {
				if importer.SectionMergeKey(ch.Sections[si].Title) == parentKey {
					if endLine > ch.Sections[si].EndLine {
						ch.Sections[si].EndLine = endLine
					}
					if endLine > ch.EndLine {
						ch.EndLine = endLine
					}
					return
				}
			}
		}
		key := importer.SectionMergeKey(title)
		if n := len(ch.Sections); n > 0 && key != "" && importer.SectionMergeKey(ch.Sections[n-1].Title) == key {
			if endLine > ch.Sections[n-1].EndLine {
				ch.Sections[n-1].EndLine = endLine
			}
			if endLine > ch.EndLine {
				ch.EndLine = endLine
			}
			return
		}
		sec := PlannedSection{
			Title:      title,
			Summary:    summary,
			Objectives: []string{i18n.Tf("掌握「%s」的关键概念与方法", title)},
			StartLine:  startLine,
			EndLine:    endLine,
		}
		ch.Sections = append(ch.Sections, sec)
		if sec.EndLine > ch.EndLine {
			ch.EndLine = sec.EndLine
		}
	}

	for _, h := range skeleton {
		title := strings.TrimSpace(h.Title)
		info, isSecNum := outline.ParseSectionNumber(title)
		if h.Level <= 1 && !isSecNum {
			key := importer.ChapterMergeKey(title)
			cleaned := importer.CleanChapterTitle(title)
			if idx, ok := chapterIdxByKey[key]; ok && key != "" {
				ch := &out.Chapters[idx]
				chapterTitles[idx] = append(chapterTitles[idx], title)
				if h.StartLine > 0 && (ch.StartLine == 0 || h.StartLine < ch.StartLine) {
					ch.StartLine = h.StartLine
				}
				if h.EndLine > ch.EndLine {
					ch.EndLine = h.EndLine
				}
				if strings.TrimSpace(ch.Summary) == "" {
					ch.Summary = h.HeadText
				}
				if len(ch.Objectives) == 0 {
					ch.Objectives = []string{i18n.Tf("理解「%s」的核心原理与要点", title)}
				}
				if outline.IsBareChapterTitle(ch.Title) && cleaned != "" && !outline.IsBareChapterTitle(cleaned) {
					ch.Title = cleaned
				}
				currentIdx = idx
				continue
			}
			idx := addChapter(
				key,
				cleaned,
				h.StartLine,
				h.EndLine,
				h.HeadText,
				[]string{i18n.Tf("理解「%s」的核心原理与要点", title)},
			)
			chapterTitles[idx] = append(chapterTitles[idx], title)
			currentIdx = idx
			continue
		}
		if isSecNum {
			key := fmt.Sprintf("ch:%d", info.Chapter)
			idx, ok := chapterIdxByKey[key]
			if !ok {
				idx = ensureChapter(info.Chapter, h.StartLine)
			}
			currentIdx = idx
			addSection(&out.Chapters[idx], title, h.HeadText, h.StartLine, h.EndLine)
			continue
		}
		if currentIdx < 0 {
			continue
		}
		addSection(&out.Chapters[currentIdx], title, h.HeadText, h.StartLine, h.EndLine)
	}

	for i := range out.Chapters {
		out.Chapters[i].Title = chooseChapterTitle(out.Chapters[i].Title, chapterTitles[i])
	}

	if len(out.Chapters) == 0 {
		out.Chapters = []PlannedChapter{{
			Title:      courseTitle,
			Summary:    out.Summary,
			Objectives: out.Objectives,
			StartLine:  1,
			EndLine:    maxInt(1, totalLines),
		}}
	}
	return out
}

type plannedChapterAccumulator struct {
	chapter   PlannedChapter
	titles    []string
	key       string
	synthetic bool
}

func mergePlannedChapterInto(dst *PlannedChapter, src PlannedChapter) {
	dst.Sections = append(dst.Sections, src.Sections...)
	if src.StartLine > 0 && (dst.StartLine == 0 || src.StartLine < dst.StartLine) {
		dst.StartLine = src.StartLine
	}
	if src.EndLine > dst.EndLine {
		dst.EndLine = src.EndLine
	}
	if strings.TrimSpace(dst.Summary) == "" {
		dst.Summary = src.Summary
	}
	if len(dst.Objectives) == 0 && len(src.Objectives) > 0 {
		dst.Objectives = append([]string(nil), src.Objectives...)
	}
}

// mergePlannedChapters normalizes and merges chapter entries that belong to the same logical
// chapter: split-part titles share ChapterMergeKey "ch:N", and misplaced chapter entries titled
// like "3.4 自上而下分析方法" or "5.3 赋值语句的翻译" are folded into a section under chapter N.
func mergePlannedChapters(out *PlannedOutline) {
	if out == nil || len(out.Chapters) == 0 {
		return
	}
	var accs []*plannedChapterAccumulator
	byKey := make(map[string]*plannedChapterAccumulator)

	foldSectionChapter := func(ch PlannedChapter, info outline.SectionNumberInfo) {
		key := fmt.Sprintf("ch:%d", info.Chapter)
		acc := byKey[key]
		if acc == nil {
			acc = &plannedChapterAccumulator{
				chapter: PlannedChapter{
					Title:     outline.ChapterTitleForNumber(info.Chapter),
					StartLine: ch.StartLine,
					EndLine:   ch.EndLine,
				},
				key:       key,
				synthetic: true,
			}
			accs = append(accs, acc)
			byKey[key] = acc
		}
		sec := PlannedSection{
			Title:      strings.TrimSpace(ch.Title),
			Summary:    ch.Summary,
			Objectives: append([]string(nil), ch.Objectives...),
			StartLine:  ch.StartLine,
			EndLine:    ch.EndLine,
		}
		// The misplaced chapter's child sections (e.g. 3.4.1/3.4.2) are folded into the
		// section span so content is preserved without creating duplicate sibling sections.
		for _, sub := range ch.Sections {
			if sub.StartLine > 0 && (sec.StartLine == 0 || sub.StartLine < sec.StartLine) {
				sec.StartLine = sub.StartLine
			}
			if sub.EndLine > sec.EndLine {
				sec.EndLine = sub.EndLine
			}
		}
		acc.chapter.Sections = append(acc.chapter.Sections, sec)
		if sec.StartLine > 0 && (acc.chapter.StartLine == 0 || sec.StartLine < acc.chapter.StartLine) {
			acc.chapter.StartLine = sec.StartLine
		}
		if sec.EndLine > acc.chapter.EndLine {
			acc.chapter.EndLine = sec.EndLine
		}
		if strings.TrimSpace(acc.chapter.Summary) == "" {
			acc.chapter.Summary = ch.Summary
		}
		if len(acc.chapter.Objectives) == 0 && len(ch.Objectives) > 0 {
			acc.chapter.Objectives = append([]string(nil), ch.Objectives...)
		}
	}

	for _, ch := range out.Chapters {
		title := strings.TrimSpace(ch.Title)
		if info, ok := outline.ParseSectionNumber(title); ok && info.Depth >= 2 {
			foldSectionChapter(ch, info)
			continue
		}
		key := importer.ChapterMergeKey(title)
		if key != "" {
			if acc, ok := byKey[key]; ok {
				acc.titles = append(acc.titles, title)
				mergePlannedChapterInto(&acc.chapter, ch)
				continue
			}
		}
		copyCh := ch
		copyCh.Title = importer.CleanChapterTitle(title)
		acc := &plannedChapterAccumulator{chapter: copyCh, key: key}
		if title != "" {
			acc.titles = append(acc.titles, title)
		}
		accs = append(accs, acc)
		if key != "" {
			byKey[key] = acc
		}
	}

	merged := make([]PlannedChapter, 0, len(accs))
	for _, acc := range accs {
		acc.chapter.Title = chooseChapterTitle(acc.chapter.Title, acc.titles)
		if len(acc.chapter.Sections) > 1 {
			sort.SliceStable(acc.chapter.Sections, func(i, j int) bool {
				si, sj := acc.chapter.Sections[i], acc.chapter.Sections[j]
				if si.StartLine > 0 && sj.StartLine > 0 && si.StartLine != sj.StartLine {
					return si.StartLine < sj.StartLine
				}
				return false
			})
		}
		merged = append(merged, acc.chapter)
	}
	out.Chapters = merged
}

func chooseChapterTitle(current string, titles []string) string {
	var descriptive []string
	for _, t := range titles {
		c := importer.CleanChapterTitle(t)
		if c != "" && !outline.IsBareChapterTitle(c) {
			descriptive = append(descriptive, c)
		}
	}
	if len(descriptive) == 1 {
		return descriptive[0]
	}
	if len(descriptive) > 1 {
		return outline.CanonicalChapterTitle(descriptive)
	}
	if c := importer.CleanChapterTitle(current); c != "" {
		return c
	}
	for _, t := range titles {
		if c := importer.CleanChapterTitle(t); c != "" {
			return c
		}
	}
	return ""
}

func mergePlannedSectionInto(dst *PlannedSection, src PlannedSection) {
	if src.StartLine > 0 && (dst.StartLine == 0 || src.StartLine < dst.StartLine) {
		dst.StartLine = src.StartLine
	}
	if src.EndLine > dst.EndLine {
		dst.EndLine = src.EndLine
	}
	if strings.TrimSpace(dst.Summary) == "" {
		dst.Summary = src.Summary
	}
	if len(dst.Objectives) == 0 && len(src.Objectives) > 0 {
		dst.Objectives = append([]string(nil), src.Objectives...)
	}
	if outline.IsBareSectionNumberTitle(dst.Title) && !outline.IsBareSectionNumberTitle(src.Title) &&
		importer.SectionMergeKey(dst.Title) == importer.SectionMergeKey(src.Title) {
		dst.Title = src.Title
	}
}

// foldPlannedSubsections enforces the canonical Root -> Chapter -> Section hierarchy for every
// planned chapter: sibling N.M.K sections (from AI output or deterministic skeleton order) are
// folded into their N.M parent's source span instead of being materialized as section nodes. A
// missing N.M parent is synthesized so a subsection can never survive as a sibling section.
func foldPlannedSubsections(out *PlannedOutline) {
	if out == nil {
		return
	}
	type pendingSubsection struct {
		sec  PlannedSection
		info outline.SectionNumberInfo
	}
	for ci := range out.Chapters {
		ch := &out.Chapters[ci]
		if len(ch.Sections) == 0 {
			continue
		}
		baseSections := make([]PlannedSection, 0, len(ch.Sections))
		baseIndexBySection := make(map[string]int)
		var subsections []pendingSubsection
		for _, sec := range ch.Sections {
			title := strings.TrimSpace(sec.Title)
			if info, ok := outline.ParseSectionNumber(title); ok {
				if info.Depth > 2 {
					subsections = append(subsections, pendingSubsection{sec: sec, info: info})
					continue
				}
				if info.Depth == 2 {
					if idx, exists := baseIndexBySection[info.Section]; exists {
						mergePlannedSectionInto(&baseSections[idx], sec)
						continue
					}
					baseIndexBySection[info.Section] = len(baseSections)
				}
			}
			baseSections = append(baseSections, sec)
		}
		if len(subsections) == 0 {
			continue
		}
		for _, sub := range subsections {
			idx, exists := baseIndexBySection[sub.info.Section]
			if !exists {
				baseSections = append(baseSections, PlannedSection{
					Title:     sub.info.Section,
					StartLine: sub.sec.StartLine,
					EndLine:   sub.sec.EndLine,
				})
				idx = len(baseSections) - 1
				baseIndexBySection[sub.info.Section] = idx
				continue
			}
			parent := &baseSections[idx]
			if sub.sec.StartLine > 0 && (parent.StartLine == 0 || sub.sec.StartLine < parent.StartLine) {
				parent.StartLine = sub.sec.StartLine
			}
			if sub.sec.EndLine > parent.EndLine {
				parent.EndLine = sub.sec.EndLine
			}
			if strings.TrimSpace(parent.Summary) == "" {
				parent.Summary = sub.sec.Summary
			}
		}
		sort.SliceStable(baseSections, func(i, j int) bool {
			si, sj := baseSections[i], baseSections[j]
			if si.StartLine > 0 && sj.StartLine > 0 && si.StartLine != sj.StartLine {
				return si.StartLine < sj.StartLine
			}
			return false
		})
		ch.Sections = baseSections
	}
}

// dedupePlannedSections collapses consecutive repeated sections and removes duplicate
// section keys within a chapter (keeping the occurrence with the widest source span).
func dedupePlannedSections(out *PlannedOutline) {
	if out == nil {
		return
	}
	for ci := range out.Chapters {
		ch := &out.Chapters[ci]
		if len(ch.Sections) == 0 {
			continue
		}
		var merged []PlannedSection
		for _, sec := range ch.Sections {
			key := importer.SectionMergeKey(sec.Title)
			if n := len(merged); n > 0 && key != "" && importer.SectionMergeKey(merged[n-1].Title) == key {
				if sec.EndLine > merged[n-1].EndLine {
					merged[n-1].EndLine = sec.EndLine
				}
				continue
			}
			merged = append(merged, sec)
		}
		bestByKey := make(map[string]int, len(merged))
		for i, sec := range merged {
			key := importer.SectionMergeKey(sec.Title)
			if key == "" {
				continue
			}
			prev, ok := bestByKey[key]
			if !ok || merged[i].EndLine-merged[i].StartLine > merged[prev].EndLine-merged[prev].StartLine {
				bestByKey[key] = i
			}
		}
		kept := make([]PlannedSection, 0, len(merged))
		for i, sec := range merged {
			key := importer.SectionMergeKey(sec.Title)
			if key != "" {
				if best, ok := bestByKey[key]; ok && best != i {
					continue
				}
			}
			kept = append(kept, sec)
		}
		ch.Sections = kept
	}
}

func normalizePlannedOutline(out *PlannedOutline, fallbackTitle string, totalLines int) {
	if totalLines < 1 {
		totalLines = 1
	}
	if strings.TrimSpace(out.CourseTitle) == "" {
		out.CourseTitle = fallbackTitle
	}
	if strings.TrimSpace(out.Summary) == "" {
		out.Summary = i18n.Tf("《%s》课程总纲，共 %d 章。", out.CourseTitle, len(out.Chapters))
	}

	for ci := range out.Chapters {
		ch := &out.Chapters[ci]
		if strings.TrimSpace(ch.Title) != "" {
			ch.Title = importer.CleanChapterTitle(ch.Title)
		}
		if strings.TrimSpace(ch.Title) == "" {
			ch.Title = i18n.Tf("第 %d 章", ci+1)
		}
		if ch.StartLine <= 0 {
			ch.StartLine = 1
		}
		if ch.EndLine < ch.StartLine {
			ch.EndLine = ch.StartLine
		}
		ch.StartLine = clampInt(ch.StartLine, 1, totalLines)
		ch.EndLine = clampInt(ch.EndLine, ch.StartLine, totalLines)

		for si := range ch.Sections {
			sec := &ch.Sections[si]
			if strings.TrimSpace(sec.Title) == "" {
				sec.Title = i18n.Tf("%d.%d 小节", ci+1, si+1)
			}
			if sec.StartLine <= 0 {
				sec.StartLine = ch.StartLine
			}
			if sec.EndLine < sec.StartLine {
				sec.EndLine = ch.EndLine
			}
			sec.StartLine = clampInt(sec.StartLine, 1, totalLines)
			sec.EndLine = clampInt(sec.EndLine, sec.StartLine, totalLines)
			if sec.EndLine > ch.EndLine {
				ch.EndLine = sec.EndLine
			}
		}
	}
}

func materializePlannedNodes(courseID string, planned PlannedOutline, sourceMD string) []model.Node {
	lines := strings.Split(sourceMD, "\n")
	now := time.Now().Unix()

	rootID := "node_" + randomHex(6)
	rootObjJSON, _ := json.Marshal(planned.Objectives)
	var rootMD strings.Builder
	fmt.Fprintf(&rootMD, "# %s\n\n%s\n", planned.CourseTitle, planned.Summary)
	if len(planned.Objectives) > 0 {
		rootMD.WriteString(i18n.T("\n## 学习目标\n"))
		for _, o := range planned.Objectives {
			fmt.Fprintf(&rootMD, "- %s\n", o)
		}
	}

	nodes := []model.Node{{
		ID:              rootID,
		CourseID:        courseID,
		TrunkAncestorID: rootID,
		Kind:            model.NodeKindRoot,
		OrderIndex:      0,
		Title:           planned.CourseTitle,
		Summary:         planned.Summary,
		ObjectivesJSON:  string(rootObjJSON),
		SourceFile:      "source.md",
		SourceStartLine: 1,
		SourceEndLine:   len(lines),
		ContentMD:       rootMD.String(),
		GenStatus:       model.GenStatusIdle,
		LearnStatus:     model.LearnStatusTodo,
		CreatedAt:       now,
		UpdatedAt:       now,
	}}

	order := 1
	for _, ch := range planned.Chapters {
		chID := "node_" + randomHex(6)
		chObjJSON, _ := json.Marshal(ch.Objectives)
		isLeafChapter := len(ch.Sections) == 0
		chStatus := model.GenStatusIdle
		if isLeafChapter {
			chStatus = model.GenStatusQueued
		}
		chContent := sliceLinesText(lines, ch.StartLine, ch.EndLine)
		if chContent == "" {
			chContent = fmt.Sprintf("# %s\n\n%s\n", ch.Title, ch.Summary)
		}
		nodes = append(nodes, model.Node{
			ID:              chID,
			CourseID:        courseID,
			ParentID:        rootID,
			TrunkAncestorID: chID,
			Kind:            model.NodeKindChapter,
			OrderIndex:      order,
			Title:           ch.Title,
			Summary:         ch.Summary,
			ObjectivesJSON:  string(chObjJSON),
			SourceFile:      "source.md",
			SourceStartLine: ch.StartLine,
			SourceEndLine:   ch.EndLine,
			ContentMD:       chContent,
			GenStatus:       chStatus,
			LearnStatus:     model.LearnStatusTodo,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
		order++

		for _, sec := range ch.Sections {
			secID := "node_" + randomHex(6)
			secObjJSON, _ := json.Marshal(sec.Objectives)
			secContent := sliceLinesText(lines, sec.StartLine, sec.EndLine)
			if secContent == "" {
				secContent = fmt.Sprintf("## %s\n\n%s\n", sec.Title, sec.Summary)
			} else {
				secContent = outline.NormalizeSubsectionHeadings(secContent)
				secContent = outline.EnsureSectionHeading(secContent, sec.Title)
			}
			nodes = append(nodes, model.Node{
				ID:              secID,
				CourseID:        courseID,
				ParentID:        chID,
				TrunkAncestorID: secID,
				Kind:            model.NodeKindSection,
				OrderIndex:      order,
				Title:           sec.Title,
				Summary:         sec.Summary,
				ObjectivesJSON:  string(secObjJSON),
				SourceFile:      "source.md",
				SourceStartLine: sec.StartLine,
				SourceEndLine:   sec.EndLine,
				ContentMD:       secContent,
				GenStatus:       model.GenStatusQueued,
				LearnStatus:     model.LearnStatusTodo,
				CreatedAt:       now,
				UpdatedAt:       now,
			})
			order++
		}
	}

	return nodes
}

func sliceLinesText(lines []string, startLine, endLine int) string {
	if len(lines) == 0 || startLine <= 0 || endLine < startLine {
		return ""
	}
	s := clampInt(startLine-1, 0, len(lines)-1)
	e := clampInt(endLine-1, s, len(lines)-1)
	return strings.TrimSpace(strings.Join(lines[s:e+1], "\n"))
}

func writeOutlineJSON(materialsDir string, course *model.Course, planned PlannedOutline) {
	doc := importer.OutlineDoc{
		CourseID:    course.ID,
		CourseTitle: planned.CourseTitle,
		GeneratedAt: time.Now().Unix(),
	}
	for _, ch := range planned.Chapters {
		entry := importer.OutlineEntry{
			Title:      ch.Title,
			Kind:       model.NodeKindChapter,
			SourceFile: "source.md",
			StartLine:  ch.StartLine,
			EndLine:    ch.EndLine,
		}
		for _, sec := range ch.Sections {
			entry.Sections = append(entry.Sections, importer.OutlineEntry{
				Title:      sec.Title,
				Kind:       model.NodeKindSection,
				SourceFile: "source.md",
				StartLine:  sec.StartLine,
				EndLine:    sec.EndLine,
			})
		}
		doc.Chapters = append(doc.Chapters, entry)
	}
	if raw, err := json.MarshalIndent(doc, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(materialsDir, "outline.json"), append(raw, '\n'), 0o644)
	}
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
