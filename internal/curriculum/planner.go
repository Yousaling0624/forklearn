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
	"strings"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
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

	var current *PlannedChapter
	var currentKey string
	var chapterTitles [][]string
	for _, h := range skeleton {
		if h.Level <= 1 {
			key := importer.ChapterMergeKey(h.Title)
			if current != nil && key != "" && currentKey == key {
				// Split files / repeated chapter headings merge into one chapter.
				chapterTitles[len(chapterTitles)-1] = append(chapterTitles[len(chapterTitles)-1], h.Title)
				if h.EndLine > current.EndLine {
					current.EndLine = h.EndLine
				}
				continue
			}
			ch := PlannedChapter{
				Title:      h.Title,
				Summary:    h.HeadText,
				Objectives: []string{i18n.Tf("理解「%s」的核心原理与要点", h.Title)},
				StartLine:  h.StartLine,
				EndLine:    h.EndLine,
			}
			out.Chapters = append(out.Chapters, ch)
			current = &out.Chapters[len(out.Chapters)-1]
			currentKey = key
			chapterTitles = append(chapterTitles, []string{h.Title})
			continue
		}
		if current == nil {
			continue
		}
		key := importer.SectionMergeKey(h.Title)
		if n := len(current.Sections); n > 0 && key != "" && importer.SectionMergeKey(current.Sections[n-1].Title) == key {
			if h.EndLine > current.Sections[n-1].EndLine {
				current.Sections[n-1].EndLine = h.EndLine
			}
			if h.EndLine > current.EndLine {
				current.EndLine = h.EndLine
			}
			continue
		}
		sec := PlannedSection{
			Title:      h.Title,
			Summary:    h.HeadText,
			Objectives: []string{i18n.Tf("掌握「%s」的关键概念与方法", h.Title)},
			StartLine:  h.StartLine,
			EndLine:    h.EndLine,
		}
		current.Sections = append(current.Sections, sec)
		if sec.EndLine > current.EndLine {
			current.EndLine = sec.EndLine
		}
	}

	for i := range out.Chapters {
		if len(chapterTitles[i]) > 1 {
			out.Chapters[i].Title = importer.CanonicalChapterTitle(chapterTitles[i])
		}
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

// mergePlannedChapters merges adjacent chapters that share the same chapter merge key
// (e.g. AI returned separate "第3章 ..." chapters for split source files).
func mergePlannedChapters(out *PlannedOutline) {
	if out == nil || len(out.Chapters) < 2 {
		return
	}
	var merged []PlannedChapter
	var titleGroups [][]string
	for _, ch := range out.Chapters {
		key := importer.ChapterMergeKey(ch.Title)
		if len(merged) > 0 && key != "" && importer.ChapterMergeKey(merged[len(merged)-1].Title) == key {
			last := &merged[len(merged)-1]
			last.Sections = append(last.Sections, ch.Sections...)
			if ch.StartLine > 0 && (last.StartLine == 0 || ch.StartLine < last.StartLine) {
				last.StartLine = ch.StartLine
			}
			if ch.EndLine > last.EndLine {
				last.EndLine = ch.EndLine
			}
			if strings.TrimSpace(last.Summary) == "" {
				last.Summary = ch.Summary
			}
			if len(last.Objectives) == 0 {
				last.Objectives = ch.Objectives
			}
			titleGroups[len(titleGroups)-1] = append(titleGroups[len(titleGroups)-1], ch.Title)
			continue
		}
		merged = append(merged, ch)
		titleGroups = append(titleGroups, []string{ch.Title})
	}
	for i := range merged {
		if len(titleGroups[i]) > 1 {
			merged[i].Title = importer.CanonicalChapterTitle(titleGroups[i])
		}
	}
	out.Chapters = merged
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
