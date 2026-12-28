package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
)

// RescanRequest configures re-scanning/re-parsing archived raw/ files for an existing course or node.
type RescanRequest struct {
	CourseID        string
	OnlyNodeID      string
	OnlyFallback    bool
	PreferredEngine EnginePreference
	CustomCommand   string
}

// RescanResult summarizes an in-place re-parse operation.
type RescanResult struct {
	Course        model.Course
	TotalFiles    int
	SuccessCount  int
	FallbackCount int
	Files         []FileStatus
	UpdatedNodeID string
}

type rescanTarget struct {
	node     model.Node
	rawPath  string
	fileName string
	create   bool
}

type rescanParseOutcome struct {
	md         string
	usedEngine string
	err        error
}

// RescanCourseFiles re-parses archived files in <course>/raw/ and updates the corresponding
// nodes in place (removing [待整理] fallback state when parsing succeeds).
func (p *Pipeline) RescanCourseFiles(ctx context.Context, req RescanRequest, onProgress func(ImportProgress)) (*RescanResult, error) {
	if p == nil || p.Store == nil {
		return nil, fmt.Errorf("importer pipeline store is nil")
	}
	if strings.TrimSpace(req.CourseID) == "" {
		return nil, errors.New(i18n.T("未指定要重新扫描的课程"))
	}

	course, err := p.Store.GetCourse(ctx, req.CourseID)
	if err != nil {
		return nil, fmt.Errorf("load course: %w", err)
	}
	nodes, err := p.Store.ListNodes(ctx, course.ID)
	if err != nil {
		return nil, fmt.Errorf("list course nodes: %w", err)
	}

	rawDir := p.Store.CourseRawDir(course.DirName)
	materialsDir := p.Store.CourseMaterialsDir(course.DirName)
	sectionsDir := filepath.Join(materialsDir, "sections")
	assetsDir := p.Store.CourseAssetsDir(course.DirName)
	for _, d := range []string{rawDir, materialsDir, sectionsDir, assetsDir} {
		if mkErr := os.MkdirAll(d, 0o755); mkErr != nil {
			return nil, fmt.Errorf("ensure course subdir %s: %w", d, mkErr)
		}
	}

	rawEntries, _ := os.ReadDir(rawDir)
	rawByName := make(map[string]string, len(rawEntries))
	rawByStem := make(map[string]string, len(rawEntries))
	for _, e := range rawEntries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		full := filepath.Join(rawDir, name)
		rawByName[strings.ToLower(name)] = full
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		rawByStem[strings.ToLower(strings.TrimSpace(stem))] = full
	}

	resolveRawForNode := func(n model.Node) (string, string) {
		if sf := strings.TrimSpace(n.SourceFile); sf != "" {
			if full, ok := rawByName[strings.ToLower(sf)]; ok {
				return full, filepath.Base(full)
			}
		}
		cleanTitle := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(n.Title), "[待整理]"))
		if full, ok := rawByStem[strings.ToLower(cleanTitle)]; ok {
			return full, filepath.Base(full)
		}
		return "", ""
	}

	var targets []rescanTarget
	seenRaw := make(map[string]struct{})
	addTarget := func(t rescanTarget) {
		key := strings.ToLower(filepath.Clean(t.rawPath))
		if _, dup := seenRaw[key]; dup {
			return
		}
		seenRaw[key] = struct{}{}
		targets = append(targets, t)
	}

	if strings.TrimSpace(req.OnlyNodeID) != "" {
		for _, n := range nodes {
			if n.ID == req.OnlyNodeID {
				rp, fn := resolveRawForNode(n)
				if rp == "" {
					return nil, errors.New(i18n.Tf("未在课程 raw/ 目录中找到节点「%s」对应的原始文件", n.Title))
				}
				targets = append(targets, rescanTarget{node: n, rawPath: rp, fileName: fn})
				break
			}
		}
		if len(targets) == 0 {
			return nil, errors.New(i18n.T("未找到目标节点"))
		}
	} else {
		// First collect fallback/failed nodes that have a raw/ file (deduplicated by rawPath).
		for _, n := range nodes {
			if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
				continue
			}
			if req.OnlyFallback && !n.IsFallbackNode {
				continue
			}
			rp, fn := resolveRawForNode(n)
			if rp != "" {
				addTarget(rescanTarget{node: n, rawPath: rp, fileName: fn})
			}
		}
		if req.OnlyFallback && len(targets) == 0 {
			return nil, errors.New(i18n.T("当前课程没有未能解析的文件"))
		}
		// Full rescans must cover every supported raw file, even when several files were merged into
		// one section node (e.g. standalone 3.4.1/3.4.2 files folded under section 3.4 whose
		// SourceFile points only at one of them) or when outline planning rewrote SourceFile to
		// "source.md"/"".
		if !req.OnlyFallback && len(rawEntries) > 0 {
			var rawPaths []string
			for _, e := range rawEntries {
				if e.IsDir() {
					continue
				}
				if !isSupportedImportExt(filepath.Ext(e.Name())) {
					continue
				}
				full := filepath.Join(rawDir, e.Name())
				if _, seen := seenRaw[strings.ToLower(filepath.Clean(full))]; seen {
					continue
				}
				rawPaths = append(rawPaths, full)
			}
			for _, rp := range SortAndDedupFiles(rawPaths) {
				fn := filepath.Base(rp)
				stem := strings.TrimSpace(strings.TrimSuffix(fn, filepath.Ext(fn)))
				var matched model.Node
				foundMatch := false
				for _, n := range nodes {
					if n.Kind == model.NodeKindChapter && strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(n.Title, "[待整理]")), stem) {
						matched = n
						foundMatch = true
						break
					}
				}
				if foundMatch {
					addTarget(rescanTarget{node: matched, rawPath: rp, fileName: fn})
				} else {
					addTarget(rescanTarget{
						node: model.Node{
							CourseID:   course.ID,
							Kind:       model.NodeKindChapter,
							Title:      stem,
							SourceFile: fn,
						},
						rawPath:  rp,
						fileName: fn,
						create:   true,
					})
				}
			}
		}
	}

	if len(targets) == 0 {
		return nil, errors.New(i18n.T("当前课程 raw/ 目录中没有可重新扫描的原始文件"))
	}

	// Track root node and max order index for creating missing chapter nodes if raw/ files were unmatched.
	var rootNodeID string
	maxOrder := 0
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot && rootNodeID == "" {
			rootNodeID = n.ID
		}
		if n.OrderIndex > maxOrder {
			maxOrder = n.OrderIndex
		}
	}
	ensureRootID := func() (string, error) {
		if rootNodeID != "" {
			return rootNodeID, nil
		}
		rootNodeID = "node_" + randomHexID(6)
		rootNode := model.Node{
			ID:              rootNodeID,
			CourseID:        course.ID,
			TrunkAncestorID: rootNodeID,
			Kind:            model.NodeKindRoot,
			OrderIndex:      0,
			Title:           course.Title,
			Summary:         course.Description,
			ContentMD:       fmt.Sprintf("# %s\n", course.Title),
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		if err := p.Store.CreateNode(ctx, rootNode); err != nil {
			return "", err
		}
		return rootNodeID, nil
	}

	enginePref := req.PreferredEngine
	if enginePref == "" {
		enginePref = EngineAuto
	}

	// Read existing source.md so successfully re-parsed files can be updated cleanly with exact line numbers.
	sourcePath := filepath.Join(materialsDir, "source.md")
	existingSourceBytes, _ := os.ReadFile(sourcePath)
	sourceLines := []string{}
	if len(existingSourceBytes) > 0 {
		sourceLines = strings.Split(normalizeLineEndings(string(existingSourceBytes)), "\n")
	}

	res := &RescanResult{
		Course:     *course,
		TotalFiles: len(targets),
	}
	var fileStatuses []FileStatus
	var emitMu sync.Mutex

	emit := func(done int, currentFile, usedEngine, logLine string) {
		if onProgress == nil {
			return
		}
		emitMu.Lock()
		copied := append([]FileStatus(nil), fileStatuses...)
		emitMu.Unlock()
		onProgress(ImportProgress{
			CourseID:    course.ID,
			Status:      "running",
			TotalFiles:  len(targets),
			DoneFiles:   done,
			CurrentFile: currentFile,
			EngineUsed:  usedEngine,
			LogLine:     logLine,
			Files:       copied,
		})
	}

	// Parse files concurrently with a bounded worker pool (up to 4 workers) to avoid serial bottlenecks.
	outcomes := make([]rescanParseOutcome, len(targets))
	workers := len(targets)
	if workers > 4 {
		workers = 4
	}
	jobs := make(chan int, len(targets))
	for i := range targets {
		jobs <- i
	}
	close(jobs)

	var doneCount int
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					outcomes[idx] = rescanParseOutcome{err: ctx.Err()}
					continue
				}
				t := targets[idx]
				emitMu.Lock()
				curDone := doneCount
				emitMu.Unlock()
				emit(curDone, t.fileName, string(enginePref), i18n.Tf("正在解析 %s…", t.fileName))

				stem := strings.TrimSuffix(t.fileName, filepath.Ext(t.fileName))
				assetPrefix := fmt.Sprintf("rescan_%02d_%s", idx+1, stem)
				md, usedEngine, parseErr := p.parseSingleFile(ctx, enginePref, req.CustomCommand, t.rawPath, materialsDir, assetsDir, assetPrefix)
				outcomes[idx] = rescanParseOutcome{
					md:         md,
					usedEngine: usedEngine,
					err:        parseErr,
				}
				emitMu.Lock()
				doneCount++
				emitMu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if req.OnlyNodeID == "" && rescanCanRebuildOutline(nodes, targets, req.OnlyFallback) {
		return p.rebuildOutlineFromRescan(ctx, course, nodes, targets, outcomes, materialsDir, sectionsDir, sourcePath, res, emit)
	}

	for idx, t := range targets {
		stem := strings.TrimSuffix(t.fileName, filepath.Ext(t.fileName))
		md := outcomes[idx].md
		usedEngine := outcomes[idx].usedEngine
		parseErr := outcomes[idx].err
		if parseErr != nil {
			fs := FileStatus{
				FileName:   t.fileName,
				RawPath:    t.rawPath,
				EngineUsed: usedEngine,
				Status:     "fallback",
				Error:      parseErr.Error(),
				Fallback:   true,
			}
			fileStatuses = append(fileStatuses, fs)
			res.FallbackCount++

			fbTitle := FallbackNodeTitle(t.fileName)
			fbContent := FallbackNodeContent(t.fileName, parseErr.Error())
			fbSummary := FallbackNodeSummary(parseErr.Error())
			if t.create {
				rID, rErr := ensureRootID()
				if rErr != nil {
					return nil, rErr
				}
				maxOrder++
				newID := "node_" + randomHexID(6)
				_ = p.Store.CreateNode(ctx, model.Node{
					ID:              newID,
					CourseID:        course.ID,
					ParentID:        rID,
					TrunkAncestorID: newID,
					Kind:            model.NodeKindChapter,
					OrderIndex:      maxOrder,
					Title:           fbTitle,
					Summary:         fbSummary,
					SourceFile:      t.fileName,
					ContentMD:       fbContent,
					IsFallbackNode:  true,
					GenStatus:       model.GenStatusFailed,
					GenError:        parseErr.Error(),
					LearnStatus:     model.LearnStatusTodo,
				})
				if res.UpdatedNodeID == "" {
					res.UpdatedNodeID = newID
				}
			} else {
				_ = p.Store.UpdateNodeRescanResult(
					ctx,
					t.node.ID,
					fbTitle,
					fbSummary,
					fbContent,
					true,
					model.GenStatusFailed,
					parseErr.Error(),
					t.node.SourceStartLine,
					t.node.SourceEndLine,
				)
			}
			emit(idx+1, t.fileName, usedEngine, i18n.Tf("[%d/%d] ⚠ %s 解析失败：%v", idx+1, len(targets), t.fileName, parseErr))
			continue
		}

		cleanMD := NormalizeHeadings(strings.TrimSpace(normalizeLineEndings(md)))
		cleanTitle := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t.node.Title), "[待整理]"))
		if cleanTitle == "" {
			cleanTitle = stem
		}
		if !hasTopLevelHeading(cleanMD) {
			cleanMD = fmt.Sprintf("# %s\n\n%s", cleanTitle, cleanMD)
		}

		chunkLines := strings.Split(cleanMD, "\n")
		var startLine, endLine int
		// Replace the existing source.md range in place when valid and not a fallback node,
		// preventing unbounded duplication on repeated rescans.
		if !t.create && !t.node.IsFallbackNode &&
			t.node.SourceStartLine > 0 &&
			t.node.SourceEndLine >= t.node.SourceStartLine &&
			t.node.SourceEndLine <= len(sourceLines) {
			oldStart := t.node.SourceStartLine - 1
			oldEnd := t.node.SourceEndLine
			updated := make([]string, 0, len(sourceLines)-(oldEnd-oldStart)+len(chunkLines))
			updated = append(updated, sourceLines[:oldStart]...)
			updated = append(updated, chunkLines...)
			updated = append(updated, sourceLines[oldEnd:]...)
			sourceLines = updated
			startLine = oldStart + 1
			endLine = oldStart + len(chunkLines)
		} else {
			startLine = len(sourceLines) + 1
			if len(sourceLines) > 0 && strings.TrimSpace(sourceLines[len(sourceLines)-1]) != "" {
				sourceLines = append(sourceLines, "")
				startLine = len(sourceLines) + 1
			}
			sourceLines = append(sourceLines, chunkLines...)
			endLine = len(sourceLines)
		}

		// Also save per-section file in materials/sections/.
		secFile := filepath.Join(sectionsDir, fmt.Sprintf("rescan_%02d_%s.md", idx+1, safeRescanSlug(cleanTitle)))
		_ = os.WriteFile(secFile, []byte(cleanMD+"\n"), 0o644)

		summary := firstSummaryLine(cleanMD)
		if summary == "" {
			summary = i18n.Tf("已从 %s 重新解析提取讲义正文", t.fileName)
		}

		nodeID := t.node.ID
		if t.create {
			rID, rErr := ensureRootID()
			if rErr != nil {
				return nil, rErr
			}
			maxOrder++
			nodeID = "node_" + randomHexID(6)
			if createErr := p.Store.CreateNode(ctx, model.Node{
				ID:              nodeID,
				CourseID:        course.ID,
				ParentID:        rID,
				TrunkAncestorID: nodeID,
				Kind:            model.NodeKindChapter,
				OrderIndex:      maxOrder,
				Title:           cleanTitle,
				Summary:         summary,
				SourceFile:      t.fileName,
				SourceStartLine: startLine,
				SourceEndLine:   endLine,
				ContentMD:       cleanMD,
				IsFallbackNode:  false,
				GenStatus:       model.GenStatusIdle,
				LearnStatus:     model.LearnStatusTodo,
			}); createErr != nil {
				return nil, createErr
			}
		} else if updErr := p.Store.UpdateNodeRescanResult(
			ctx,
			t.node.ID,
			cleanTitle,
			summary,
			cleanMD,
			false,
			model.GenStatusIdle,
			"",
			startLine,
			endLine,
		); updErr != nil {
			return nil, updErr
		}

		fileStatuses = append(fileStatuses, FileStatus{
			FileName:   t.fileName,
			RawPath:    t.rawPath,
			EngineUsed: usedEngine,
			Status:     "done",
		})
		res.SuccessCount++
		if res.UpdatedNodeID == "" {
			res.UpdatedNodeID = nodeID
		}
		emit(idx+1, t.fileName, usedEngine, i18n.Tf("[%d/%d] ✓ %s 解析完成（引擎：%s）", idx+1, len(targets), t.fileName, usedEngine))
	}

	if res.SuccessCount > 0 {
		_ = os.WriteFile(sourcePath, []byte(strings.Join(sourceLines, "\n")+"\n"), 0o644)
	}
	res.Files = fileStatuses
	return res, nil
}

func isSupportedImportExt(ext string) bool {
	e := strings.ToLower(strings.TrimSpace(ext))
	for _, sup := range SupportedExtensions {
		if e == sup {
			return true
		}
	}
	return false
}

func firstSummaryLine(md string) string {
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "---") {
			continue
		}
		t = strings.TrimLeft(t, ">-* ")
		if t == "" {
			continue
		}
		runes := []rune(t)
		if len(runes) > 120 {
			return string(runes[:120]) + "…"
		}
		return t
	}
	return ""
}

func safeRescanSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r >= 0x4E00 && r <= 0x9FFF:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "section"
	}
	runes := []rune(out)
	if len(runes) > 36 {
		return string(runes[:36])
	}
	return out
}
