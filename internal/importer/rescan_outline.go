package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"forklearn/internal/model"
	"forklearn/internal/outline"
)

// rescanCanRebuildOutline reports whether a course-wide rescan covers the course's chapter/section
// nodes, in which case the outline can be rebuilt cleanly from the raw files (grouping split files
// by chapter and extracting sections) instead of appending duplicates.
func rescanCanRebuildOutline(nodes []model.Node, targets []rescanTarget, onlyFallback bool) bool {
	if len(targets) == 0 {
		return false
	}
	targetIDs := make(map[string]bool, len(targets))
	targetFiles := make(map[string]bool, len(targets))
	for _, t := range targets {
		if strings.TrimSpace(t.rawPath) == "" {
			return false
		}
		targetFiles[strings.ToLower(strings.TrimSpace(t.fileName))] = true
		if !t.create && strings.TrimSpace(t.node.ID) != "" {
			targetIDs[t.node.ID] = true
		}
	}
	trunkCount := 0
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
			continue
		}
		trunkCount++
		if onlyFallback {
			if !n.IsFallbackNode || !targetIDs[n.ID] {
				return false
			}
			continue
		}
		sf := strings.ToLower(strings.TrimSpace(n.SourceFile))
		if sf == "" || sf == "source.md" || !targetFiles[sf] {
			return false
		}
	}
	return trunkCount > 0
}

// rebuildOutlineFromRescan rebuilds source.md, outline.json, and the course's chapter/section
// nodes from freshly parsed raw files: split files belonging to the same chapter are merged
// under one chapter node, and ## headings become section nodes.
func (p *Pipeline) rebuildOutlineFromRescan(
	ctx context.Context,
	course *model.Course,
	nodes []model.Node,
	targets []rescanTarget,
	outcomes []rescanParseOutcome,
	materialsDir, sectionsDir, sourcePath string,
	res *RescanResult,
	emit func(done int, currentFile, usedEngine, logLine string),
) (*RescanResult, error) {
	var chunks []parsedChunk
	var fallbackFiles []FileStatus
	var fileStatuses []FileStatus
	res.SuccessCount = 0
	res.FallbackCount = 0

	for idx, t := range targets {
		stem := strings.TrimSuffix(t.fileName, filepath.Ext(t.fileName))
		out := outcomes[idx]
		if out.err != nil {
			fs := FileStatus{
				FileName:   t.fileName,
				RawPath:    t.rawPath,
				EngineUsed: out.usedEngine,
				Status:     "fallback",
				Error:      out.err.Error(),
				Fallback:   true,
			}
			fileStatuses = append(fileStatuses, fs)
			fallbackFiles = append(fallbackFiles, fs)
			res.FallbackCount++
			emit(idx+1, t.fileName, out.usedEngine, fmt.Sprintf("[%d/%d] ⚠ %s 解析失败：%v", idx+1, len(targets), t.fileName, out.err))
			continue
		}

		cleanMD := NormalizeHeadings(strings.TrimSpace(normalizeLineEndings(out.md)))
		cleanTitle := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t.node.Title), "[待整理]"))
		if cleanTitle == "" {
			cleanTitle = stem
		}
		if !hasTopLevelHeading(cleanMD) {
			cleanMD = fmt.Sprintf("# %s\n\n%s", cleanTitle, cleanMD)
		}
		chunks = append(chunks, parsedChunk{fileName: t.fileName, title: stem, content: cleanMD})
		fileStatuses = append(fileStatuses, FileStatus{
			FileName:   t.fileName,
			RawPath:    t.rawPath,
			EngineUsed: out.usedEngine,
			Status:     "done",
		})
		res.SuccessCount++
		emit(idx+1, t.fileName, out.usedEngine, fmt.Sprintf("[%d/%d] ✓ %s 解析完成（引擎：%s）", idx+1, len(targets), t.fileName, out.usedEngine))
	}

	groups := groupParsedChunks(chunks)
	var mergedLines []string
	var newSpans []fileSpan
	if len(groups) > 0 {
		mergedLines, newSpans = appendChunkGroups(nil, groups)
	}

	var chapters []OutlineEntry
	if len(mergedLines) > 0 {
		sourceForLine := func(line int) string {
			for _, sp := range newSpans {
				if line >= sp.startLine && line <= sp.endLine {
					return sp.fileName
				}
			}
			if len(newSpans) > 0 {
				return newSpans[0].fileName
			}
			return "source.md"
		}
		chapters = extractChaptersWithLines(mergedLines, 1, sourceForLine)
		for _, sp := range newSpans {
			for i := range fileStatuses {
				if fileStatuses[i].FileName == sp.fileName && !fileStatuses[i].Fallback {
					fileStatuses[i].StartLine = sp.startLine
					fileStatuses[i].EndLine = sp.endLine
				}
			}
		}
		mergedText := strings.Join(mergedLines, "\n")
		if mergedText != "" {
			mergedText += "\n"
		}
		if err := os.WriteFile(sourcePath, []byte(mergedText), 0o644); err != nil {
			return nil, fmt.Errorf("write materials/source.md: %w", err)
		}
	}

	for ci := range chapters {
		chFile := fmt.Sprintf("%02d_%s.md", ci+1, sanitizeFileName(chapters[ci].Title))
		chSlice := sliceLines(mergedLines, chapters[ci].StartLine, chapters[ci].EndLine)
		_ = os.WriteFile(filepath.Join(sectionsDir, chFile), []byte(chSlice+"\n"), 0o644)
		chapters[ci].SectionFile = "sections/" + chFile
		for si := range chapters[ci].Sections {
			sec := &chapters[ci].Sections[si]
			secFile := fmt.Sprintf("%02d_%02d_%s.md", ci+1, si+1, sanitizeFileName(sec.Title))
			secSlice := sliceLines(mergedLines, sec.StartLine, sec.EndLine)
			_ = os.WriteFile(filepath.Join(sectionsDir, secFile), []byte(secSlice+"\n"), 0o644)
			sec.SectionFile = "sections/" + secFile
		}
	}

	outlineDoc := OutlineDoc{
		CourseID:    course.ID,
		CourseTitle: course.Title,
		GeneratedAt: time.Now().Unix(),
		Files:       fileStatuses,
		Chapters:    chapters,
	}
	if rawOutline, err := json.MarshalIndent(outlineDoc, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(materialsDir, "outline.json"), append(rawOutline, '\n'), 0o644)
	}

	rootID := ""
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot {
			rootID = n.ID
			break
		}
	}
	if rootID == "" {
		rootID = "node_" + randomHexID(6)
		rootNode := model.Node{
			ID:              rootID,
			CourseID:        course.ID,
			TrunkAncestorID: rootID,
			Kind:            model.NodeKindRoot,
			OrderIndex:      0,
			Title:           course.Title,
			Summary:         course.Description,
			ContentMD:       fmt.Sprintf("# %s\n", course.Title),
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		if err := p.Store.CreateNode(ctx, rootNode); err != nil {
			return nil, err
		}
	}

	chapterByKey := make(map[string]model.Node)
	chapterByTitle := make(map[string]model.Node)
	sectionByTitle := make(map[string]model.Node)
	sectionByNum := make(map[string]model.Node)
	fallbackByFile := make(map[string]model.Node)
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
			continue
		}
		if n.IsFallbackNode {
			key := strings.ToLower(strings.TrimSpace(n.SourceFile))
			if key != "" {
				if _, ok := fallbackByFile[key]; !ok {
					fallbackByFile[key] = n
				}
			}
			continue
		}
		switch n.Kind {
		case model.NodeKindChapter:
			// A legacy misplaced section-numbered chapter node (e.g. "3.4 ...") should be reused
			// as the corresponding section node when the outline is rebuilt, preserving its ID and
			// all attached user data.
			if info, ok := outline.ParseSectionNumber(n.Title); ok && info.Depth >= 2 {
				if key := normalizeHeadingKey(n.Title); key != "" {
					if _, exists := sectionByTitle[key]; !exists {
						sectionByTitle[key] = n
					}
				}
				if info.Depth == 2 {
					numKey := "num:" + info.Section
					if _, exists := sectionByNum[numKey]; !exists {
						sectionByNum[numKey] = n
					}
				}
				continue
			}
			if key := ChapterMergeKey(n.Title); key != "" {
				if _, ok := chapterByKey[key]; !ok {
					chapterByKey[key] = n
				}
			}
			if key := normalizeHeadingKey(n.Title); key != "" {
				if _, ok := chapterByTitle[key]; !ok {
					chapterByTitle[key] = n
				}
			}
		case model.NodeKindSection:
			if key := normalizeHeadingKey(n.Title); key != "" {
				if _, ok := sectionByTitle[key]; !ok {
					sectionByTitle[key] = n
				}
			}
			if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth == 2 {
				numKey := "num:" + info.Section
				if _, exists := sectionByNum[numKey]; !exists {
					sectionByNum[numKey] = n
				}
			}
		}
	}

	usedExisting := make(map[string]bool)
	var newNodes []model.Node
	order := 1
	for ci := range chapters {
		ch := &chapters[ci]
		var reused *model.Node
		if n, ok := chapterByKey[ChapterMergeKey(ch.Title)]; ok && !usedExisting[n.ID] {
			reused = &n
		} else if n, ok := chapterByTitle[normalizeHeadingKey(ch.Title)]; ok && !usedExisting[n.ID] {
			reused = &n
		}
		chID := "node_" + randomHexID(6)
		if reused != nil {
			chID = reused.ID
		}
		content := sliceLines(mergedLines, ch.StartLine, ch.EndLine)
		if strings.TrimSpace(content) == "" {
			content = fmt.Sprintf("# %s\n", ch.Title)
		}
		chNode := model.Node{
			ID:              chID,
			CourseID:        course.ID,
			ParentID:        rootID,
			TrunkAncestorID: chID,
			Kind:            model.NodeKindChapter,
			OrderIndex:      order,
			Title:           ch.Title,
			Summary:         summarizeMarkdown(content, ch.SourceFile),
			SourceFile:      ch.SourceFile,
			SourceStartLine: ch.StartLine,
			SourceEndLine:   ch.EndLine,
			ContentMD:       content,
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		if reused != nil {
			chNode.CreatedAt = reused.CreatedAt
			chNode.LearnStatus = reused.LearnStatus
			chNode.ObjectivesJSON = reused.ObjectivesJSON
		}
		order++
		newNodes = append(newNodes, chNode)
		usedExisting[chID] = true

		for si := range ch.Sections {
			sec := &ch.Sections[si]
			var secReused *model.Node
			if n, ok := sectionByTitle[normalizeHeadingKey(sec.Title)]; ok && !usedExisting[n.ID] {
				secReused = &n
			} else if info, ok := outline.ParseSectionNumber(strings.TrimSpace(sec.Title)); ok && info.Depth == 2 {
				if n, ok := sectionByNum["num:"+info.Section]; ok && !usedExisting[n.ID] {
					secReused = &n
					if outline.IsBareSectionNumberTitle(sec.Title) && !outline.IsBareSectionNumberTitle(n.Title) {
						sec.Title = n.Title
					}
				}
			}
			secID := "node_" + randomHexID(6)
			if secReused != nil {
				secID = secReused.ID
			}
			secContent := sliceLines(mergedLines, sec.StartLine, sec.EndLine)
			if strings.TrimSpace(secContent) == "" {
				secContent = fmt.Sprintf("## %s\n", sec.Title)
			}
			secContent = outline.NormalizeSubsectionHeadings(secContent)
			secNode := model.Node{
				ID:              secID,
				CourseID:        course.ID,
				ParentID:        chID,
				TrunkAncestorID: secID,
				Kind:            model.NodeKindSection,
				OrderIndex:      order,
				Title:           sec.Title,
				Summary:         summarizeMarkdown(secContent, sec.SourceFile),
				SourceFile:      sec.SourceFile,
				SourceStartLine: sec.StartLine,
				SourceEndLine:   sec.EndLine,
				ContentMD:       secContent,
				GenStatus:       model.GenStatusIdle,
				LearnStatus:     model.LearnStatusTodo,
			}
			if secReused != nil {
				secNode.CreatedAt = secReused.CreatedAt
				secNode.LearnStatus = secReused.LearnStatus
				secNode.ObjectivesJSON = secReused.ObjectivesJSON
			}
			order++
			newNodes = append(newNodes, secNode)
			usedExisting[secID] = true
		}
	}

	for _, fb := range fallbackFiles {
		fbTitle := FallbackNodeTitle(fb.FileName)
		fbContent := FallbackNodeContent(fb.FileName, fb.Error)
		fbSummary := FallbackNodeSummary(fb.Error)
		var reused *model.Node
		if n, ok := fallbackByFile[strings.ToLower(strings.TrimSpace(fb.FileName))]; ok && !usedExisting[n.ID] {
			reused = &n
		}
		fbID := "node_" + randomHexID(6)
		if reused != nil {
			fbID = reused.ID
		}
		fbNode := model.Node{
			ID:              fbID,
			CourseID:        course.ID,
			ParentID:        rootID,
			TrunkAncestorID: fbID,
			Kind:            model.NodeKindChapter,
			OrderIndex:      order,
			Title:           fbTitle,
			Summary:         fbSummary,
			SourceFile:      fb.FileName,
			ContentMD:       fbContent,
			IsFallbackNode:  true,
			GenStatus:       model.GenStatusFailed,
			GenError:        fb.Error,
			LearnStatus:     model.LearnStatusTodo,
		}
		if reused != nil {
			fbNode.CreatedAt = reused.CreatedAt
			fbNode.LearnStatus = reused.LearnStatus
		}
		order++
		newNodes = append(newNodes, fbNode)
		usedExisting[fbID] = true
	}

	newSectionByNum := make(map[string]model.Node)
	for _, n := range newNodes {
		if n.Kind != model.NodeKindSection {
			continue
		}
		if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth == 2 {
			numKey := "num:" + info.Section
			if _, exists := newSectionByNum[numKey]; !exists {
				newSectionByNum[numKey] = n
			}
		}
	}

	var deleteIDs []string
	migrations := make(map[string]string)
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
			continue
		}
		if usedExisting[n.ID] {
			continue
		}
		deleteIDs = append(deleteIDs, n.ID)
		if info, ok := outline.ParseSectionNumber(strings.TrimSpace(n.Title)); ok && info.Depth >= 2 {
			if target, ok := newSectionByNum["num:"+info.Section]; ok && target.ID != n.ID {
				migrations[n.ID] = target.ID
			}
		}
	}
	if err := p.Store.UpsertCourseOutlineNodesWithMigrations(ctx, course.ID, newNodes, deleteIDs, migrations); err != nil {
		return nil, err
	}

	res.Files = fileStatuses
	if len(newNodes) > 0 {
		res.UpdatedNodeID = newNodes[0].ID
	}
	return res, nil
}
