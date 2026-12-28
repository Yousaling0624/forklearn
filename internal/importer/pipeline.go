package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/outline"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
)

// EnginePreference selects the document parsing strategy.
type EnginePreference string

const (
	EngineAgent      EnginePreference = "agent"
	EngineAuto       EnginePreference = "auto"
	EngineBuiltin    EnginePreference = "builtin"
	EngineMarkItDown EnginePreference = "markitdown"
	EngineMinerU     EnginePreference = "mineru"
	EngineCustom     EnginePreference = "custom"
)

// SupportedExtensions lists file extensions supported by the import pipeline.
var SupportedExtensions = []string{".pdf", ".pptx", ".ppt", ".docx", ".doc", ".md", ".markdown", ".txt"}

// FileStatus tracks the import outcome for a single source file.
type FileStatus struct {
	FileName   string `json:"file_name"`
	SourcePath string `json:"source_path"`
	RawPath    string `json:"raw_path"`
	EngineUsed string `json:"engine_used"`
	Status     string `json:"status"` // done | fallback | failed
	Error      string `json:"error,omitempty"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	Fallback   bool   `json:"fallback"`
}

// ImportProgress is emitted during asynchronous imports so the UI can render live progress.
type ImportProgress struct {
	JobID       string
	CourseID    string
	Status      string // running | done | partial_fallback | failed
	TotalFiles  int
	DoneFiles   int
	CurrentFile string
	EngineUsed  string
	LogLine     string
	Files       []FileStatus
}

// ImportRequest configures a multi-file or pasted-text import operation.
type ImportRequest struct {
	CourseID        string
	CourseTitle     string
	CourseDesc      string
	FilePaths       []string
	PastedTitle     string
	PastedMarkdown  string
	PreferredEngine EnginePreference
	CustomCommand   string
}

// ImportResult summarizes a completed import operation.
type ImportResult struct {
	JobID         string
	Course        model.Course
	SourceMDPath  string
	OutlinePath   string
	Files         []FileStatus
	CreatedNodes  []model.Node
	FallbackCount int
}

// OutlineDoc is serialized to courses/<dir>/materials/outline.json.
type OutlineDoc struct {
	CourseID    string         `json:"course_id"`
	CourseTitle string         `json:"course_title"`
	GeneratedAt int64          `json:"generated_at"`
	Files       []FileStatus   `json:"files"`
	Chapters    []OutlineEntry `json:"chapters"`
}

// OutlineEntry represents a chapter or section mapped to exact 1-based line ranges in source.md.
type OutlineEntry struct {
	Title       string         `json:"title"`
	Kind        model.NodeKind `json:"kind"`
	SourceFile  string         `json:"source_file"`
	StartLine   int            `json:"start_line"`
	EndLine     int            `json:"end_line"`
	SectionFile string         `json:"section_file,omitempty"`
	Sections    []OutlineEntry `json:"sections,omitempty"`
}

type parsedChunk struct {
	fileName string
	title    string
	content  string
}

type parsedChunkRole int

const (
	chunkRoleChapter parsedChunkRole = iota
	chunkRoleSection
)

type chunkMeta struct {
	role        parsedChunkRole
	title       string
	chapterKey  string
	chapterNum  int
	sectionInfo outline.SectionNumberInfo
}

type chunkGroup struct {
	key            string
	canonicalTitle string
	chunks         []parsedChunk
	metas          []chunkMeta
}

type fileSpan struct {
	fileName  string
	startLine int
	endLine   int
}

func chunkPrimaryTitle(ch parsedChunk) string {
	_, first := countTopLevelHeadings(ch.content)
	if first == "" {
		first = ch.title
	}
	return first
}

func classifyParsedChunk(ch parsedChunk) chunkMeta {
	_, firstHeading := countTopLevelHeadings(ch.content)
	heading := strings.TrimSpace(firstHeading)
	stem := strings.TrimSpace(ch.title)
	if heading != "" {
		if outline.IsChapterTitle(heading) {
			return chapterChunkMeta(heading)
		}
		if info, ok := outline.ParseSectionNumber(heading); ok {
			return sectionChunkMeta(heading, info)
		}
	}
	if stem != "" {
		if outline.IsChapterTitle(stem) {
			return chapterChunkMeta(stem)
		}
		if info, ok := outline.ParseSectionNumber(stem); ok {
			return sectionChunkMeta(stem, info)
		}
	}
	if heading != "" {
		return chapterChunkMeta(heading)
	}
	if title, info, ok := firstNumberedSubheading(ch.content); ok {
		return sectionChunkMeta(title, info)
	}
	return chapterChunkMeta(stem)
}

func chapterChunkMeta(title string) chunkMeta {
	num, _ := outline.ChapterNumber(title)
	return chunkMeta{
		role:       chunkRoleChapter,
		title:      title,
		chapterKey: outline.ChapterMergeKey(title),
		chapterNum: num,
	}
}

func sectionChunkMeta(title string, info outline.SectionNumberInfo) chunkMeta {
	return chunkMeta{
		role:        chunkRoleSection,
		title:       title,
		chapterKey:  fmt.Sprintf("ch:%d", info.Chapter),
		chapterNum:  info.Chapter,
		sectionInfo: info,
	}
}

func firstNumberedSubheading(md string) (string, outline.SectionNumberInfo, bool) {
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lvl, title, ok := parseMarkdownHeadingLine(trimmed)
		if !ok || lvl < 2 {
			continue
		}
		if info, isNum := outline.ParseSectionNumber(title); isNum {
			return title, info, true
		}
	}
	return "", outline.SectionNumberInfo{}, false
}

func firstNumberedHeadingInContent(md string) (outline.SectionNumberInfo, bool) {
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		_, title, ok := parseMarkdownHeadingLine(trimmed)
		if !ok {
			continue
		}
		if info, isNum := outline.ParseSectionNumber(title); isNum {
			return info, true
		}
	}
	return outline.SectionNumberInfo{}, false
}

func topLevelHeadings(md string) []string {
	var out []string
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "# ") {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")))
		}
	}
	return out
}

// isMergeableSectionFile reports whether a multi-top-level-heading file is actually a single
// section part with repeated page-header headings (or multiple numbered sections of one chapter).
func isMergeableSectionFile(ch parsedChunk, meta chunkMeta) bool {
	if meta.role != chunkRoleSection || meta.chapterNum <= 0 {
		return false
	}
	headings := topLevelHeadings(ch.content)
	if len(headings) == 0 {
		return false
	}
	for _, h := range headings {
		if outline.IsChapterTitle(h) {
			return false
		}
		info, ok := outline.ParseSectionNumber(h)
		if !ok || info.Chapter != meta.chapterNum {
			return false
		}
	}
	return true
}

func isChapterGroupKey(key string) bool {
	return strings.HasPrefix(key, "ch:")
}

func parseChapterKey(key string) (int, bool) {
	if !isChapterGroupKey(key) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(key, "ch:"))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// groupParsedChunks groups split files that belong to the same chapter (preserving first-seen order).
// Section-numbered files such as "3.4 自上而下分析方法" are grouped into chapter N as well.
func groupParsedChunks(chunks []parsedChunk) []chunkGroup {
	var groups []chunkGroup
	groupIdxByKey := make(map[string]int)
	for _, ch := range chunks {
		meta := classifyParsedChunk(ch)
		topCount, _ := countTopLevelHeadings(ch.content)
		if topCount > 1 && !isMergeableSectionFile(ch, meta) {
			// Multi-chapter file (e.g. full textbook): keep intact without merging into another group.
			groups = append(groups, chunkGroup{chunks: []parsedChunk{ch}, metas: []chunkMeta{meta}})
			continue
		}
		key := meta.chapterKey
		if key == "" {
			key = outline.ChapterMergeKey(meta.title)
		}
		if key != "" {
			if gi, exists := groupIdxByKey[key]; exists {
				groups[gi].chunks = append(groups[gi].chunks, ch)
				groups[gi].metas = append(groups[gi].metas, meta)
				continue
			}
			groupIdxByKey[key] = len(groups)
			groups = append(groups, chunkGroup{key: key, chunks: []parsedChunk{ch}, metas: []chunkMeta{meta}})
		} else {
			groups = append(groups, chunkGroup{chunks: []parsedChunk{ch}, metas: []chunkMeta{meta}})
		}
	}
	for gi := range groups {
		grp := &groups[gi]
		sortGroupChunks(grp)
		grp.canonicalTitle = canonicalGroupTitle(grp)
	}
	sortGroupsForOutline(groups)
	return groups
}

func canonicalGroupTitle(grp *chunkGroup) string {
	if grp == nil || len(grp.chunks) == 0 {
		return ""
	}
	if !isChapterGroupKey(grp.key) {
		if len(grp.chunks) == 1 {
			return chunkPrimaryTitle(grp.chunks[0])
		}
		titles := make([]string, len(grp.chunks))
		for i, ch := range grp.chunks {
			titles[i] = chunkPrimaryTitle(ch)
		}
		return outline.CanonicalChapterTitle(titles)
	}
	var chapterTitles []string
	chapterNum := 0
	for i := range grp.chunks {
		meta := grp.metas[i]
		if meta.role == chunkRoleSection {
			if chapterNum == 0 {
				chapterNum = meta.chapterNum
			}
			continue
		}
		if strings.TrimSpace(meta.title) != "" {
			chapterTitles = append(chapterTitles, meta.title)
		}
	}
	if len(chapterTitles) > 0 {
		return outline.CanonicalChapterTitle(chapterTitles)
	}
	if chapterNum == 0 {
		if n, ok := parseChapterKey(grp.key); ok {
			chapterNum = n
		}
	}
	if chapterNum > 0 {
		return outline.ChapterTitleForNumber(chapterNum)
	}
	if len(grp.chunks) == 1 {
		return chunkPrimaryTitle(grp.chunks[0])
	}
	return ""
}

func sortGroupChunks(grp *chunkGroup) {
	if len(grp.chunks) < 2 || !isChapterGroupKey(grp.key) {
		return
	}
	type sortItem struct {
		idx   int
		comps []int
		title string
		role  parsedChunkRole
	}
	items := make([]sortItem, len(grp.chunks))
	for i, ch := range grp.chunks {
		meta := grp.metas[i]
		var comps []int
		if meta.role == chunkRoleSection {
			comps = append(comps, meta.sectionInfo.Components...)
		} else if info, ok := firstNumberedHeadingInContent(ch.content); ok {
			comps = append(comps, info.Components...)
		} else {
			comps = []int{meta.chapterNum, 0}
		}
		items[i] = sortItem{idx: i, comps: comps, title: chunkPrimaryTitle(ch), role: meta.role}
	}
	sort.SliceStable(items, func(a, b int) bool {
		if cmp := compareIntSlices(items[a].comps, items[b].comps); cmp != 0 {
			return cmp < 0
		}
		if items[a].role != items[b].role {
			return items[a].role == chunkRoleChapter
		}
		if items[a].title != items[b].title {
			return CompareNatural(items[a].title, items[b].title) < 0
		}
		return items[a].idx < items[b].idx
	})
	newChunks := make([]parsedChunk, len(grp.chunks))
	newMetas := make([]chunkMeta, len(grp.metas))
	for pos, it := range items {
		newChunks[pos] = grp.chunks[it.idx]
		newMetas[pos] = grp.metas[it.idx]
	}
	grp.chunks = newChunks
	grp.metas = newMetas
}

func compareIntSlices(a, b []int) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func sortGroupsForOutline(groups []chunkGroup) {
	sort.SliceStable(groups, func(i, j int) bool {
		return CompareNatural(groups[i].canonicalTitle, groups[j].canonicalTitle) < 0
	})
}

// appendChunkGroups appends grouped chunks to mergedLines as Markdown and returns the
// resulting lines plus the 1-based line span of each source file.
func appendChunkGroups(mergedLines []string, groups []chunkGroup) ([]string, []fileSpan) {
	var newSpans []fileSpan
	for _, grp := range groups {
		if len(grp.chunks) == 0 {
			continue
		}
		if len(grp.chunks) == 1 && !isChapterGroupKey(grp.key) {
			// Standalone generic chunk (or multi-chapter file): preserve content as-is.
			ch := grp.chunks[0]
			if len(mergedLines) > 0 {
				mergedLines = append(mergedLines, "")
			}
			startLine := len(mergedLines) + 1
			body := ch.content
			if !hasTopLevelHeading(body) {
				body = fmt.Sprintf("# %s\n\n%s", ch.title, body)
			}
			chunkLines := strings.Split(body, "\n")
			mergedLines = append(mergedLines, chunkLines...)
			endLine := len(mergedLines)
			newSpans = append(newSpans, fileSpan{fileName: ch.fileName, startLine: startLine, endLine: endLine})
			continue
		}

		chapterTitle := grp.canonicalTitle
		if chapterTitle == "" && len(grp.chunks) > 0 {
			chapterTitle = chunkPrimaryTitle(grp.chunks[0])
		}
		if len(mergedLines) > 0 {
			mergedLines = append(mergedLines, "")
		}

		if len(grp.chunks) == 1 {
			ch := grp.chunks[0]
			meta := grp.metas[0]
			startLine := len(mergedLines) + 1
			mergedLines = append(mergedLines, "# "+chapterTitle)
			if meta.role == chunkRoleSection {
				mergedLines = append(mergedLines, "")
				mergedLines = append(mergedLines, strings.Split(buildSectionPartMarkdown(ch, meta, true), "\n")...)
			} else {
				body := buildChapterPartBody(ch, chapterTitle)
				if strings.TrimSpace(body) != "" {
					mergedLines = append(mergedLines, "")
					mergedLines = append(mergedLines, strings.Split(body, "\n")...)
				}
			}
			endLine := len(mergedLines)
			newSpans = append(newSpans, fileSpan{fileName: ch.fileName, startLine: startLine, endLine: endLine})
			continue
		}

		// Multiple files belong to the same chapter: emit one shared "# <canonicalTitle>" header
		// and append each file's sections contiguously underneath it.
		mergedLines = append(mergedLines, "# "+chapterTitle)
		emittedSections := make(map[string]bool)
		for i, ch := range grp.chunks {
			mergedLines = append(mergedLines, "")
			partStart := len(mergedLines) + 1
			meta := grp.metas[i]
			var partBody string
			if meta.role == chunkRoleSection {
				emitHeader := true
				sectionKey := meta.sectionInfo.Section
				if sectionKey != "" {
					if emittedSections[sectionKey] {
						emitHeader = false
					}
					emittedSections[sectionKey] = true
				}
				partBody = buildSectionPartMarkdown(ch, meta, emitHeader)
			} else {
				partBody = buildChapterPartBody(ch, chapterTitle)
			}
			if strings.TrimSpace(partBody) != "" {
				mergedLines = append(mergedLines, strings.Split(partBody, "\n")...)
			}
			partEnd := len(mergedLines)
			newSpans = append(newSpans, fileSpan{fileName: ch.fileName, startLine: partStart, endLine: partEnd})
		}
	}
	return mergedLines, newSpans
}

func buildChapterPartBody(ch parsedChunk, chapterTitle string) string {
	body := stripFirstTopLevelHeading(ch.content)
	_, firstH := countTopLevelHeadings(ch.content)

	subTitle := ""
	switch {
	case firstH != "" && outline.IsChapterTitle(firstH):
		_, subTitle = outline.SplitChapterTitle(firstH)
	case firstH != "":
		subTitle = strings.TrimSpace(firstH)
	case outline.IsChapterTitle(ch.title):
		_, subTitle = outline.SplitChapterTitle(ch.title)
	default:
		subTitle = strings.TrimSpace(ch.title)
	}
	if !hasSecondLevelHeading(body) && subTitle != "" && !strings.EqualFold(subTitle, chapterTitle) && !strings.Contains(body, subTitle) {
		body = fmt.Sprintf("## %s\n\n%s", subTitle, body)
	}
	return strings.TrimSpace(body)
}

func buildSectionPartMarkdown(ch parsedChunk, meta chunkMeta, emitHeader bool) string {
	secTitle := strings.TrimSpace(meta.title)
	if secTitle == "" {
		secTitle = chunkPrimaryTitle(ch)
	}
	partInfo := meta.sectionInfo
	headerTitle := secTitle
	if partInfo.Depth > 2 {
		// A standalone N.M.K subsection file must never render as its own "## N.M.K" section node;
		// synthesize the parent N.M header and keep the subsection as "### N.M.K ..." inside it.
		headerTitle = partInfo.Section
	}
	secBody := outline.SectionTitleBody(secTitle)
	lines := strings.Split(ch.content, "\n")
	out := make([]string, 0, len(lines)+2)
	inFence := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			out = append(out, raw)
			continue
		}
		if inFence {
			out = append(out, raw)
			continue
		}
		lvl, title, ok := parseMarkdownHeadingLine(trimmed)
		if !ok {
			out = append(out, raw)
			continue
		}
		hInfo, hNum := outline.ParseSectionNumber(title)
		switch {
		case lvl <= 2 && hNum && hInfo.Chapter == partInfo.Chapter && hInfo.Section == partInfo.Section && hInfo.Depth == 2:
			// Duplicate top-level section heading (original file title or repeated page header).
			continue
		case lvl <= 2 && hNum && hInfo.Chapter == partInfo.Chapter && hInfo.Section != partInfo.Section:
			// A different numbered section embedded in the same file: keep it as a section.
			out = append(out, "## "+title)
			continue
		case lvl <= 2 && hNum && hInfo.Chapter == partInfo.Chapter && hInfo.Section == partInfo.Section && hInfo.Depth > 2:
			// Sub-heading such as "3.4.1": fold inside the parent section.
			out = append(out, "### "+title)
			continue
		case lvl <= 2 && hNum && hInfo.Chapter != partInfo.Chapter:
			out = append(out, "### "+title)
			continue
		case lvl == 1 && outline.IsChapterTitle(title):
			if outline.ChapterMergeKey(title) == meta.chapterKey {
				continue
			}
			out = append(out, "### "+title)
			continue
		case lvl <= 2:
			if lvl == 1 && secBody != "" && normalizeHeadingKey(outline.SectionTitleBody(title)) == normalizeHeadingKey(secBody) {
				continue
			}
			// Unnumbered sub-heading inside a section file: fold into the section body.
			out = append(out, "### "+title)
			continue
		default:
			out = append(out, raw)
		}
	}
	body := strings.TrimSpace(strings.Join(out, "\n"))
	if partInfo.Depth > 2 && !outline.ContainsHeading(body, secTitle) {
		if body == "" {
			body = "### " + secTitle
		} else {
			body = "### " + secTitle + "\n\n" + body
		}
	}
	var b strings.Builder
	if emitHeader {
		b.WriteString("## ")
		b.WriteString(headerTitle)
		if body != "" {
			b.WriteString("\n\n")
			b.WriteString(body)
		}
	} else if body != "" {
		b.WriteString(body)
	}
	return b.String()
}

// Pipeline executes multi-format document imports, merging, slicing, and SQLite node creation.
type Pipeline struct {
	Store       *store.Store
	RuntimeMgr  *runtimeenv.Manager
	AgentParser *AgentFileParser
}

// NewPipeline constructs an import Pipeline backed by st and rt.
func NewPipeline(st *store.Store, rt *runtimeenv.Manager, agentParser *AgentFileParser) *Pipeline {
	return &Pipeline{
		Store:       st,
		RuntimeMgr:  rt,
		AgentParser: agentParser,
	}
}

// ImportFiles naturally sorts and deduplicates req.FilePaths, archives raw copies, parses each file,
// merges them into materials/source.md with accurate chapter/section line mapping, and creates nodes.
func (p *Pipeline) ImportFiles(ctx context.Context, req ImportRequest, onProgress func(ImportProgress)) (*ImportResult, error) {
	if p == nil || p.Store == nil {
		return nil, errors.New("pipeline store cannot be nil")
	}
	sorted := SortAndDedupFiles(req.FilePaths)
	if len(sorted) == 0 {
		return nil, errors.New(i18n.T("请至少选择一个可导入的文档文件"))
	}

	enginePref := req.PreferredEngine
	if enginePref == "" {
		enginePref = EngineAuto
	}

	course, existingNodes, err := p.ensureCourse(ctx, req, defaultCourseTitleFromFiles(sorted))
	if err != nil {
		return nil, err
	}

	jobID := "imp_" + randomHexID(6)
	job := model.ImportJob{
		ID:              jobID,
		CourseID:        course.ID,
		Status:          "running",
		PreferredEngine: string(enginePref),
		TotalFiles:      len(sorted),
		DoneFiles:       0,
		CurrentFile:     filepath.Base(sorted[0]),
		CreatedAt:       time.Now().Unix(),
		UpdatedAt:       time.Now().Unix(),
	}
	if err := p.Store.CreateImportJob(ctx, job); err != nil {
		return nil, err
	}

	rawDir := p.Store.CourseRawDir(course.DirName)
	materialsDir := p.Store.CourseMaterialsDir(course.DirName)
	sectionsDir := filepath.Join(materialsDir, "sections")
	assetsDir := p.Store.CourseAssetsDir(course.DirName)
	for _, d := range []string{rawDir, materialsDir, sectionsDir, assetsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("ensure course subdir %s: %w", d, err)
		}
	}

	var (
		emitMu        sync.Mutex
		logLines      []string
		fileStatuses  []FileStatus
		parsedChunks  []parsedChunk
		fallbackFiles []FileStatus
	)

	emit := func(done int, currentFile, engineUsed, logLine string) {
		emitMu.Lock()
		if logLine != "" {
			logLines = append(logLines, logLine)
			job.LogText = strings.Join(logLines, "\n")
		}
		if done >= 0 {
			job.DoneFiles = done
		}
		job.CurrentFile = currentFile
		jobSnap := job
		copied := append([]FileStatus(nil), fileStatuses...)
		emitMu.Unlock()

		_ = p.Store.UpdateImportJob(ctx, jobSnap)
		if onProgress != nil {
			onProgress(ImportProgress{
				JobID:       jobSnap.ID,
				CourseID:    course.ID,
				Status:      jobSnap.Status,
				TotalFiles:  jobSnap.TotalFiles,
				DoneFiles:   jobSnap.DoneFiles,
				CurrentFile: currentFile,
				EngineUsed:  engineUsed,
				LogLine:     logLine,
				Files:       copied,
			})
		}
	}

	// Archive and parse files concurrently with a bounded worker pool (up to 4 workers),
	// then assemble results in deterministic natural order.
	type fileImportOutcome struct {
		status   FileStatus
		chunk    parsedChunk
		ok       bool
		canceled bool
	}
	outcomes := make([]fileImportOutcome, len(sorted))
	workers := len(sorted)
	if workers > 4 {
		workers = 4
	}
	jobsCh := make(chan int, len(sorted))
	for i := range sorted {
		jobsCh <- i
	}
	close(jobsCh)

	var doneCount int
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for idx := range jobsCh {
				srcPath := sorted[idx]
				baseName := filepath.Base(srcPath)
				if ctx.Err() != nil {
					outcomes[idx] = fileImportOutcome{canceled: true}
					continue
				}

				rawDst := filepath.Join(rawDir, baseName)
				emitMu.Lock()
				curDone := doneCount
				emitMu.Unlock()
				emit(curDone, baseName, string(enginePref), i18n.Tf("[%d/%d] 正在归档并解析 %s…", idx+1, len(sorted), baseName))

				if err := copyFileBytes(srcPath, rawDst); err != nil {
					fs := FileStatus{
						FileName:   baseName,
						SourcePath: srcPath,
						EngineUsed: string(enginePref),
						Status:     "fallback",
						Error:      i18n.Tf("归档原文件失败：%v", err),
						Fallback:   true,
					}
					outcomes[idx] = fileImportOutcome{status: fs}
					emitMu.Lock()
					doneCount++
					fileStatuses = append(fileStatuses, fs)
					emitMu.Unlock()
					emit(idx+1, baseName, string(enginePref), i18n.Tf("[%d/%d] ⚠ %s 归档失败，已保留原文件：%v", idx+1, len(sorted), baseName, err))
					continue
				}

				assetPrefix := fmt.Sprintf("f%02d_%s", idx+1, strings.TrimSuffix(baseName, filepath.Ext(baseName)))
				md, usedEngine, parseErr := p.parseSingleFile(ctx, enginePref, req.CustomCommand, rawDst, materialsDir, assetsDir, assetPrefix)
				if ctx.Err() != nil {
					outcomes[idx] = fileImportOutcome{canceled: true}
					continue
				}
				if parseErr != nil {
					fs := FileStatus{
						FileName:   baseName,
						SourcePath: srcPath,
						RawPath:    rawDst,
						EngineUsed: usedEngine,
						Status:     "fallback",
						Error:      parseErr.Error(),
						Fallback:   true,
					}
					outcomes[idx] = fileImportOutcome{status: fs}
					emitMu.Lock()
					doneCount++
					fileStatuses = append(fileStatuses, fs)
					emitMu.Unlock()
					emit(idx+1, baseName, usedEngine, i18n.Tf("[%d/%d] ⚠ %s 解析失败（%v），已保留原文件并生成未解析节点", idx+1, len(sorted), baseName, parseErr))
					continue
				}

				fs := FileStatus{
					FileName:   baseName,
					SourcePath: srcPath,
					RawPath:    rawDst,
					EngineUsed: usedEngine,
					Status:     "done",
				}
				normalized := NormalizeHeadings(strings.TrimSpace(normalizeLineEndings(md)))
				outcomes[idx] = fileImportOutcome{
					status: fs,
					chunk: parsedChunk{
						fileName: baseName,
						title:    strings.TrimSuffix(baseName, filepath.Ext(baseName)),
						content:  normalized,
					},
					ok: true,
				}
				emitMu.Lock()
				doneCount++
				fileStatuses = append(fileStatuses, fs)
				emitMu.Unlock()
				emit(idx+1, baseName, usedEngine, i18n.Tf("[%d/%d] ✓ %s 解析完成（引擎：%s）", idx+1, len(sorted), baseName, usedEngine))
			}
		}()
	}
	wg.Wait()

	if ctx.Err() != nil {
		job.Status = "failed"
		emit(doneCount, "", "", i18n.T("导入已取消"))
		return nil, ctx.Err()
	}

	// Rebuild fileStatuses, parsedChunks, and fallbackFiles in deterministic natural sort order.
	fileStatuses = make([]FileStatus, 0, len(sorted))
	for _, out := range outcomes {
		if out.canceled {
			continue
		}
		fileStatuses = append(fileStatuses, out.status)
		if out.ok {
			parsedChunks = append(parsedChunks, out.chunk)
		} else {
			fallbackFiles = append(fallbackFiles, out.status)
		}
	}

	// Merge parsed chunks into materials/source.md with exact line numbers,
	// automatically grouping split files belonging to the same chapter together.
	sourcePath := filepath.Join(materialsDir, "source.md")
	existingSource := ""
	if raw, err := os.ReadFile(sourcePath); err == nil {
		existingSource = strings.TrimRight(normalizeLineEndings(string(raw)), "\n")
	}

	var mergedLines []string
	if existingSource != "" {
		mergedLines = strings.Split(existingSource, "\n")
	}
	newContentStartLine := len(mergedLines) + 1

	groups := groupParsedChunks(parsedChunks)
	var newSpans []fileSpan
	mergedLines, newSpans = appendChunkGroups(mergedLines, groups)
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

	// Extract chapters & sections with exact 1-based line ranges in materials/source.md.
	var newLines []string
	if newContentStartLine <= len(mergedLines) {
		newLines = mergedLines[newContentStartLine-1:]
	}
	chapters := extractChaptersWithLines(newLines, newContentStartLine, func(line int) string {
		for _, sp := range newSpans {
			if line >= sp.startLine && line <= sp.endLine {
				return sp.fileName
			}
		}
		if len(newSpans) > 0 {
			return newSpans[0].fileName
		}
		return "source.md"
	})

	// Write section files and outline.json.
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
	outlinePath := filepath.Join(materialsDir, "outline.json")
	if rawOutline, err := json.MarshalIndent(outlineDoc, "", "  "); err == nil {
		_ = os.WriteFile(outlinePath, append(rawOutline, '\n'), 0o644)
	}

	// Materialize nodes in SQLite.
	createdNodes, err := p.materializeNodes(ctx, course, existingNodes, mergedLines, chapters, fallbackFiles)
	if err != nil {
		job.Status = "failed"
		emit(doneCount, "", "", i18n.T("写入课程节点失败：")+err.Error())
		return nil, err
	}

	if len(fallbackFiles) > 0 {
		job.Status = "partial_fallback"
	} else {
		job.Status = "done"
	}
	_ = p.Store.UpdateCourseOutlineStatus(ctx, course.ID, "ready")
	emit(len(sorted), "", "", i18n.Tf("导入完成：共处理 %d 份文件，生成 %d 个学习节点（未解析 %d 个）", len(sorted), len(createdNodes), len(fallbackFiles)))

	return &ImportResult{
		JobID:         job.ID,
		Course:        course,
		SourceMDPath:  sourcePath,
		OutlinePath:   outlinePath,
		Files:         fileStatuses,
		CreatedNodes:  createdNodes,
		FallbackCount: len(fallbackFiles),
	}, nil
}

// ImportPastedText imports pasted Markdown or outline text directly into a course.
func (p *Pipeline) ImportPastedText(ctx context.Context, req ImportRequest, onProgress func(ImportProgress)) (*ImportResult, error) {
	text := strings.TrimSpace(normalizeLineEndings(req.PastedMarkdown))
	if text == "" {
		return nil, errors.New(i18n.T("粘贴的文本内容不能为空"))
	}
	title := strings.TrimSpace(req.PastedTitle)
	if title == "" {
		title = strings.TrimSpace(req.CourseTitle)
	}
	if title == "" {
		title = i18n.T("粘贴资料")
	}

	tmpDir, err := os.MkdirTemp("", "forklearn-paste-*")
	if err != nil {
		return nil, fmt.Errorf("create temp paste dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	fileName := sanitizeFileName(title) + ".md"
	tmpFile := filepath.Join(tmpDir, fileName)
	content := text
	if !hasTopLevelHeading(content) {
		content = fmt.Sprintf("# %s\n\n%s\n", title, content)
	}
	if err := os.WriteFile(tmpFile, []byte(content), 0o644); err != nil {
		return nil, fmt.Errorf("write temp pasted markdown: %w", err)
	}

	fileReq := req
	fileReq.FilePaths = []string{tmpFile}
	if fileReq.CourseTitle == "" {
		fileReq.CourseTitle = title
	}
	if fileReq.PreferredEngine == "" {
		fileReq.PreferredEngine = EngineBuiltin
	}
	return p.ImportFiles(ctx, fileReq, onProgress)
}

func (p *Pipeline) parseSingleFile(
	ctx context.Context,
	pref EnginePreference,
	customCmd string,
	rawPath string,
	materialsDir string,
	assetsDir string,
	assetPrefix string,
) (string, string, error) {
	ext := strings.ToLower(filepath.Ext(rawPath))

	// Lossless direct read for Markdown / TXT (with UTF-8 / UTF-16 / GB18030 detection).
	if ext == ".md" || ext == ".markdown" || ext == ".txt" {
		md, enc, err := ParseTextFile(rawPath)
		if err != nil {
			return "", "builtin:" + enc, err
		}
		return md, "builtin:" + enc, nil
	}

	// Custom command override.
	if pref == EngineCustom || (strings.TrimSpace(customCmd) != "" && pref != EngineBuiltin) {
		if p.RuntimeMgr == nil {
			return "", "custom", errors.New(i18n.T("未初始化运行时管理器，无法执行自定义命令"))
		}
		tmpOut := filepath.Join(materialsDir, ".conv_"+randomHexID(4))
		defer os.RemoveAll(tmpOut)
		md, err := p.RuntimeMgr.ConvertDocument(ctx, "", customCmd, rawPath, tmpOut)
		return md, "custom", err
	}

	// Explicit MinerU or MarkItDown.
	if pref == EngineMinerU || pref == EngineMarkItDown {
		if p.RuntimeMgr == nil {
			return "", string(pref), errors.New(i18n.Tf("未初始化运行时管理器，无法调用 %s", pref))
		}
		tmpOut := filepath.Join(materialsDir, ".conv_"+randomHexID(4))
		defer os.RemoveAll(tmpOut)
		tool := runtimeenv.ToolMinerU
		if pref == EngineMarkItDown {
			tool = runtimeenv.ToolMarkItDown
		}
		md, err := p.RuntimeMgr.ConvertDocument(ctx, tool, "", rawPath, tmpOut)
		return md, string(pref), err
	}

	// Explicit Builtin.
	if pref == EngineBuiltin {
		return p.parseWithBuiltin(rawPath, ext, assetsDir, assetPrefix)
	}

	// Fast-path EngineAuto: extract readable text locally in milliseconds before falling back
	// to installed converters or AI Agent (which is reserved for scanned PDFs / legacy binaries / failures).
	if pref == EngineAuto {
		switch ext {
		case ".docx", ".pptx":
			if md, used, bErr := p.parseWithBuiltin(rawPath, ext, assetsDir, assetPrefix); bErr == nil && strings.TrimSpace(md) != "" {
				return md, used, nil
			}
			if p.RuntimeMgr != nil {
				if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
					return md2, used2, nil
				}
			}
			if p.AgentParser != nil {
				md3, used3, _, aErr := p.AgentParser.Parse(ctx, materialsDir, rawPath, assetsDir, assetPrefix)
				if aErr == nil {
					return md3, used3, nil
				}
				return "", used3, aErr
			}
			return "", "auto", errors.New(i18n.Tf("无法解析 %s 文档", filepath.Base(rawPath)))

		case ".pdf":
			if md, bErr := ParsePDFBuiltin(rawPath); bErr == nil && IsReadableText(md) {
				return md, "builtin:pdf", nil
			}
			if p.RuntimeMgr != nil {
				if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
					return md2, used2, nil
				}
			}
			if p.AgentParser != nil {
				md3, used3, _, aErr := p.AgentParser.Parse(ctx, materialsDir, rawPath, assetsDir, assetPrefix)
				if aErr == nil {
					return md3, used3, nil
				}
				return "", "agent", fmt.Errorf("%s%w", i18n.T("扫描版/复杂 PDF 经 AI Agent 解析失败："), aErr)
			}
			return "", "auto", errors.New(i18n.T("该 PDF 未能提取可读文本（可能为扫描件），请安装 MinerU/MarkItDown 或配置可用 AI Agent"))

		default:
			if p.RuntimeMgr != nil {
				if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
					return md2, used2, nil
				}
			}
			if p.AgentParser != nil {
				md3, used3, _, aErr := p.AgentParser.Parse(ctx, materialsDir, rawPath, assetsDir, assetPrefix)
				if aErr == nil {
					return md3, used3, nil
				}
				return "", "agent", aErr
			}
			return "", "auto", errors.New(i18n.Tf("格式 %s 需要 AI Agent 或已安装的 MarkItDown/MinerU 才能解析", ext))
		}
	}

	// Explicit EngineAgent.
	if p.AgentParser != nil {
		md, used, _, err := p.AgentParser.Parse(ctx, materialsDir, rawPath, assetsDir, assetPrefix)
		if err == nil {
			return md, used, nil
		}
		// If the agent explicitly emitted PARSE_ERROR, propagate it directly.
		if errors.Is(err, ErrParseError) {
			return "", "agent", err
		}
		// For PDF: try installed MinerU/MarkItDown first, then readable pure-Go text (never binary mojibake).
		if ext == ".pdf" {
			if p.RuntimeMgr != nil {
				if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
					return md2, used2, nil
				}
			}
			if md3, bErr := ParsePDFBuiltin(rawPath); bErr == nil && IsReadableText(md3) {
				return md3, "builtin:pdf", nil
			}
			return "", "agent", fmt.Errorf("%s%w", i18n.T("AI Agent 解析 PDF 失败（已禁止回落内置乱码解析）："), err)
		}
	} else if ext == ".pdf" {
		// No AgentParser configured: try installed MinerU / MarkItDown if available, never emit binary mojibake.
		if p.RuntimeMgr != nil {
			if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
				return md2, used2, nil
			}
		}
		return "", "agent", errors.New(i18n.T("未配置可用 AI Agent 且未安装 MinerU/MarkItDown，PDF 已保留原文件并生成未解析节点"))
	}

	// For DOCX / PPTX when no CLI agent succeeded (and no PARSE_ERROR): try installed converters or reliable pure-Go OOXML.
	if ext == ".docx" || ext == ".pptx" {
		return p.parseWithBuiltin(rawPath, ext, assetsDir, assetPrefix)
	}

	// Legacy .doc / .ppt: try installed MarkItDown/MinerU, otherwise fail cleanly into fallback node.
	if p.RuntimeMgr != nil {
		if md2, used2, ok := p.tryInstalledConverters(ctx, rawPath, materialsDir); ok {
			return md2, used2, nil
		}
	}
	return "", string(pref), errors.New(i18n.Tf("格式 %s 需要 AI Agent 或已安装的 MarkItDown/MinerU 才能解析", ext))
}

func (p *Pipeline) tryInstalledConverters(ctx context.Context, rawPath, materialsDir string) (string, string, bool) {
	if p.RuntimeMgr == nil {
		return "", "", false
	}
	ext := strings.ToLower(filepath.Ext(rawPath))
	// Prefer MarkItDown before MinerU so text-based PDFs/Office docs finish in <1s
	// instead of cold-starting MinerU's heavy OCR models. For scanned PDFs where MarkItDown
	// yields unreadable/empty text, fall through cleanly to MinerU.
	for _, tool := range []runtimeenv.ToolID{runtimeenv.ToolMarkItDown, runtimeenv.ToolMinerU} {
		if st := p.RuntimeMgr.CheckStatus(tool); st.Installed {
			tmpOut := filepath.Join(materialsDir, ".conv_"+randomHexID(4))
			md, err := p.RuntimeMgr.ConvertDocument(ctx, tool, "", rawPath, tmpOut)
			_ = os.RemoveAll(tmpOut)
			if err == nil && strings.TrimSpace(md) != "" {
				if ext == ".pdf" && tool == runtimeenv.ToolMarkItDown && !IsReadableText(md) {
					continue
				}
				return md, string(tool), true
			}
		}
	}
	return "", "", false
}

func (p *Pipeline) parseWithBuiltin(rawPath, ext, assetsDir, assetPrefix string) (string, string, error) {
	switch ext {
	case ".docx":
		md, _, err := ParseDOCX(rawPath, assetsDir, assetPrefix)
		return md, "builtin:docx", err
	case ".pptx":
		md, _, err := ParsePPTX(rawPath, assetsDir, assetPrefix)
		return md, "builtin:pptx", err
	case ".pdf":
		md, err := ParsePDFBuiltin(rawPath)
		return md, "builtin:pdf", err
	default:
		return "", "builtin", errors.New(i18n.Tf("内置纯 Go 解析器不支持旧版二进制格式 %s", ext))
	}
}

func (p *Pipeline) ensureCourse(ctx context.Context, req ImportRequest, fallbackTitle string) (model.Course, []model.Node, error) {
	if strings.TrimSpace(req.CourseID) != "" {
		c, err := p.Store.GetCourse(ctx, req.CourseID)
		if err != nil {
			return model.Course{}, nil, fmt.Errorf("load target course: %w", err)
		}
		nodes, err := p.Store.ListNodes(ctx, c.ID)
		if err != nil {
			return model.Course{}, nil, fmt.Errorf("list target course nodes: %w", err)
		}
		return *c, nodes, nil
	}

	title := strings.TrimSpace(req.CourseTitle)
	if title == "" {
		title = fallbackTitle
	}
	courseID := "course_" + randomHexID(6)
	c := model.Course{
		ID:            courseID,
		Title:         title,
		Description:   strings.TrimSpace(req.CourseDesc),
		DirName:       courseID,
		OutlineStatus: "planning",
	}
	if err := p.Store.CreateCourse(ctx, c); err != nil {
		return model.Course{}, nil, err
	}
	return c, nil, nil
}

func (p *Pipeline) materializeNodes(
	ctx context.Context,
	course model.Course,
	existingNodes []model.Node,
	mergedLines []string,
	chapters []OutlineEntry,
	fallbackFiles []FileStatus,
) ([]model.Node, error) {
	var created []model.Node

	// Locate or create root node.
	var rootID string
	maxOrder := 0
	for _, n := range existingNodes {
		if n.Kind == model.NodeKindRoot && rootID == "" {
			rootID = n.ID
		}
		if n.OrderIndex > maxOrder {
			maxOrder = n.OrderIndex
		}
	}
	if rootID == "" {
		rootID = "node_" + randomHexID(6)
		summary := course.Description
		if summary == "" {
			summary = RootSummary(len(chapters), len(fallbackFiles))
		}
		rootNode := model.Node{
			ID:              rootID,
			CourseID:        course.ID,
			TrunkAncestorID: rootID,
			Kind:            model.NodeKindRoot,
			OrderIndex:      0,
			Title:           course.Title,
			Summary:         summary,
			ContentMD:       fmt.Sprintf("# %s\n\n%s\n", course.Title, summary),
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		if err := p.Store.CreateNode(ctx, rootNode); err != nil {
			return nil, err
		}
		created = append(created, rootNode)
	}

	nextOrder := maxOrder + 1
	for _, ch := range chapters {
		chID := "node_" + randomHexID(6)
		chContent := sliceLines(mergedLines, ch.StartLine, ch.EndLine)
		chNode := model.Node{
			ID:              chID,
			CourseID:        course.ID,
			ParentID:        rootID,
			TrunkAncestorID: chID,
			Kind:            model.NodeKindChapter,
			OrderIndex:      nextOrder,
			Title:           ch.Title,
			Summary:         summarizeMarkdown(chContent, ch.SourceFile),
			SourceFile:      ch.SourceFile,
			SourceStartLine: ch.StartLine,
			SourceEndLine:   ch.EndLine,
			ContentMD:       chContent,
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		nextOrder++
		if err := p.Store.CreateNode(ctx, chNode); err != nil {
			return nil, err
		}
		created = append(created, chNode)

		for _, sec := range ch.Sections {
			secID := "node_" + randomHexID(6)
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
				OrderIndex:      nextOrder,
				Title:           sec.Title,
				Summary:         summarizeMarkdown(secContent, sec.SourceFile),
				SourceFile:      sec.SourceFile,
				SourceStartLine: sec.StartLine,
				SourceEndLine:   sec.EndLine,
				ContentMD:       secContent,
				GenStatus:       model.GenStatusIdle,
				LearnStatus:     model.LearnStatusTodo,
			}
			nextOrder++
			if err := p.Store.CreateNode(ctx, secNode); err != nil {
				return nil, err
			}
			created = append(created, secNode)
		}
	}

	// Create fallback nodes (is_fallback_node = true) for files that failed to parse.
	for _, fb := range fallbackFiles {
		fbID := "node_" + randomHexID(6)
		title := FallbackNodeTitle(fb.FileName)
		content := FallbackNodeContent(fb.FileName, fb.Error)
		fbNode := model.Node{
			ID:              fbID,
			CourseID:        course.ID,
			ParentID:        rootID,
			TrunkAncestorID: fbID,
			Kind:            model.NodeKindChapter,
			OrderIndex:      nextOrder,
			Title:           title,
			Summary:         FallbackNodeSummary(fb.Error),
			SourceFile:      fb.FileName,
			ContentMD:       content,
			IsFallbackNode:  true,
			GenStatus:       model.GenStatusFailed,
			GenError:        fb.Error,
			LearnStatus:     model.LearnStatusTodo,
		}
		nextOrder++
		if err := p.Store.CreateNode(ctx, fbNode); err != nil {
			return nil, err
		}
		created = append(created, fbNode)
	}

	return created, nil
}

func hasTopLevelHeading(md string) bool {
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "# ") {
			return true
		}
	}
	return false
}

type outlineHeadingHit struct {
	level int
	title string
	line  int // 1-based global line
	idx   int // 0-based index within lines
}

func headingHasMeaningfulBody(lines []string, startIdx, endIdx int) bool {
	for i := startIdx + 1; i <= endIdx && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || t == "---" || t == "***" || t == "___" {
			continue
		}
		if isPageNumberLine(t) {
			continue
		}
		return true
	}
	return false
}

func isPageNumberLine(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// extractChaptersWithLines parses # chapters and ## sections from lines (starting at baseLine, 1-based)
// while ignoring headings inside fenced code blocks, returning exact 1-based StartLine and EndLine.
// Repeated page-header headings and table-of-contents stubs are collapsed so each logical section
// appears once.
func extractChaptersWithLines(lines []string, baseLine int, sourceForLine func(int) string) []OutlineEntry {
	if len(lines) == 0 {
		return nil
	}
	lastGlobalLine := baseLine + len(lines) - 1

	var hits []outlineHeadingHit
	inFence := false
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		var lvl int
		var title string
		switch {
		case strings.HasPrefix(trimmed, "# "):
			lvl = 1
			title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		case strings.HasPrefix(trimmed, "## "):
			lvl = 2
			title = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
		default:
			continue
		}
		if IsNoiseHeadingTitle(title) {
			continue
		}
		hits = append(hits, outlineHeadingHit{level: lvl, title: title, line: baseLine + i, idx: i})
	}
	if len(hits) == 0 {
		return []OutlineEntry{{
			Title:      i18n.T("导入内容"),
			Kind:       model.NodeKindChapter,
			SourceFile: sourceForLine(baseLine),
			StartLine:  baseLine,
			EndLine:    lastGlobalLine,
		}}
	}

	// Drop section headings with no body content before the next heading (table-of-contents stubs).
	filtered := make([]outlineHeadingHit, 0, len(hits))
	for i, h := range hits {
		nextIdx := len(lines)
		if i+1 < len(hits) {
			nextIdx = hits[i+1].idx
		}
		if h.level == 2 && !headingHasMeaningfulBody(lines, h.idx, nextIdx-1) {
			continue
		}
		filtered = append(filtered, h)
	}
	if len(filtered) == 0 {
		filtered = hits
	}

	type sectionDraft struct {
		title     string
		key       string
		start     int
		synthetic bool
	}
	type chapterDraft struct {
		title        string
		key          string
		start        int
		chapterNum   int
		hasRealTitle bool
		sections     []*sectionDraft
	}
	var chapters []*chapterDraft
	var current *chapterDraft
	chapterByKey := make(map[string]*chapterDraft)

	findOrCreateChapterForNumber := func(n, line int) *chapterDraft {
		key := fmt.Sprintf("ch:%d", n)
		if ch, ok := chapterByKey[key]; ok {
			if line < ch.start {
				ch.start = line
			}
			return ch
		}
		ch := &chapterDraft{
			title:      outline.ChapterTitleForNumber(n),
			key:        key,
			start:      line,
			chapterNum: n,
		}
		chapters = append(chapters, ch)
		chapterByKey[key] = ch
		return ch
	}

	addSectionHit := func(ch *chapterDraft, h outlineHeadingHit, info outline.SectionNumberInfo) {
		if info.Depth > 2 {
			parentKey := "num:" + info.Section
			for _, sec := range ch.sections {
				if sec.key == parentKey {
					// Fold sub-headings such as "3.4.1" into their parent section; their lines stay
					// inside the parent section's span and content.
					return
				}
			}
			// Standalone N.M.K heading/file without an explicit N.M parent: synthesize the parent
			// section so the subsection can never become a sibling section node.
			ch.sections = append(ch.sections, &sectionDraft{
				title:     info.Section,
				key:       parentKey,
				start:     h.line,
				synthetic: true,
			})
			return
		}
		key := SectionMergeKey(h.title)
		if key != "" {
			for _, sec := range ch.sections {
				if sec.key == key && sec.synthetic {
					sec.title = h.title
					sec.synthetic = false
					if h.line < sec.start {
						sec.start = h.line
					}
					return
				}
			}
		}
		if n := len(ch.sections); n > 0 && key != "" && ch.sections[n-1].key == key {
			// Consecutive repeated section heading (e.g. PDF page header): extend previous section.
			return
		}
		ch.sections = append(ch.sections, &sectionDraft{title: h.title, key: key, start: h.line})
	}

	for _, h := range filtered {
		if h.level == 1 {
			title := strings.TrimSpace(h.title)
			if info, ok := outline.ParseSectionNumber(title); ok && info.Depth >= 2 {
				// Section-numbered top-level heading such as "3.4 自上而下分析方法": belongs to chapter N.
				ch := findOrCreateChapterForNumber(info.Chapter, h.line)
				current = ch
				addSectionHit(ch, h, info)
				continue
			}
			key := chapterMergeKey(title)
			cleaned := outline.CleanChapterTitle(title)
			if key != "" {
				if existing, ok := chapterByKey[key]; ok {
					if (!existing.hasRealTitle || outline.IsBareChapterTitle(existing.title)) &&
						cleaned != "" && !outline.IsBareChapterTitle(cleaned) {
						existing.title = cleaned
						existing.hasRealTitle = true
					}
					if h.line < existing.start {
						existing.start = h.line
					}
					current = existing
					continue
				}
				ch := &chapterDraft{
					title:        cleaned,
					key:          key,
					start:        h.line,
					hasRealTitle: !outline.IsBareChapterTitle(cleaned),
				}
				if n, ok := outline.ChapterNumber(cleaned); ok {
					ch.chapterNum = n
				}
				chapters = append(chapters, ch)
				chapterByKey[key] = ch
				current = ch
				continue
			}
			ch := &chapterDraft{title: cleaned, key: key, start: h.line}
			chapters = append(chapters, ch)
			current = ch
			continue
		}
		if current == nil {
			current = &chapterDraft{title: i18n.T("导入章节"), start: baseLine}
			chapters = append(chapters, current)
		}
		title := strings.TrimSpace(h.title)
		if info, ok := outline.ParseSectionNumber(title); ok && info.Depth >= 2 {
			if current.chapterNum > 0 && info.Chapter != current.chapterNum {
				current = findOrCreateChapterForNumber(info.Chapter, h.line)
			}
			addSectionHit(current, h, info)
			continue
		}
		key := SectionMergeKey(title)
		if n := len(current.sections); n > 0 && key != "" && current.sections[n-1].key == key {
			// Consecutive repeated section heading (e.g. PDF page header): extend previous section.
			continue
		}
		current.sections = append(current.sections, &sectionDraft{title: title, key: key, start: h.line})
	}

	out := make([]OutlineEntry, 0, len(chapters))
	for ci, ch := range chapters {
		chEnd := lastGlobalLine
		if ci+1 < len(chapters) {
			chEnd = trimTrailingBlankLine(lines, baseLine, chapters[ci+1].start-1)
		}
		chEnd = trimTrailingBlankLine(lines, baseLine, chEnd)
		if chEnd < ch.start {
			chEnd = ch.start
		}

		// Compute raw spans so duplicate section keys can keep the most substantial occurrence
		// (e.g. the real section instead of a stray table-of-contents entry).
		spans := make([]struct{ start, end int }, len(ch.sections))
		for si, sec := range ch.sections {
			end := chEnd
			if si+1 < len(ch.sections) {
				end = trimTrailingBlankLine(lines, baseLine, ch.sections[si+1].start-1)
			}
			if end < sec.start {
				end = sec.start
			}
			spans[si] = struct{ start, end int }{sec.start, end}
		}
		bestByKey := make(map[string]int, len(ch.sections))
		for si, sec := range ch.sections {
			if sec.key == "" {
				continue
			}
			prev, ok := bestByKey[sec.key]
			if !ok || spans[si].end-spans[si].start > spans[prev].end-spans[prev].start {
				bestByKey[sec.key] = si
			}
		}
		kept := make([]*sectionDraft, 0, len(ch.sections))
		for si, sec := range ch.sections {
			if sec.key != "" {
				if best, ok := bestByKey[sec.key]; ok && best != si {
					continue
				}
			}
			kept = append(kept, sec)
		}

		chapterTitle := outline.CleanChapterTitle(ch.title)
		if chapterTitle == "" {
			chapterTitle = ch.title
		}
		entry := OutlineEntry{
			Title:      chapterTitle,
			Kind:       model.NodeKindChapter,
			SourceFile: sourceForLine(ch.start),
			StartLine:  ch.start,
			EndLine:    chEnd,
		}
		for ki, sec := range kept {
			secEnd := chEnd
			if ki+1 < len(kept) {
				secEnd = trimTrailingBlankLine(lines, baseLine, kept[ki+1].start-1)
			}
			if secEnd < sec.start {
				secEnd = sec.start
			}
			entry.Sections = append(entry.Sections, OutlineEntry{
				Title:      sec.title,
				Kind:       model.NodeKindSection,
				SourceFile: sourceForLine(sec.start),
				StartLine:  sec.start,
				EndLine:    secEnd,
			})
		}
		out = append(out, entry)
	}
	return out
}

func trimTrailingBlankLine(lines []string, baseLine, globalEnd int) int {
	for globalEnd > baseLine {
		idx := globalEnd - baseLine
		if idx >= 0 && idx < len(lines) && strings.TrimSpace(lines[idx]) == "" {
			globalEnd--
			continue
		}
		break
	}
	return globalEnd
}

func sliceLines(allLines []string, startLine, endLine int) string {
	if startLine < 1 {
		startLine = 1
	}
	if endLine > len(allLines) {
		endLine = len(allLines)
	}
	if startLine > endLine || len(allLines) == 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(allLines[startLine-1:endLine], "\n"))
}

func summarizeMarkdown(md, sourceFile string) string {
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "![") || strings.HasPrefix(trimmed, "```") {
			continue
		}
		runes := []rune(trimmed)
		if len(runes) > 72 {
			return string(runes[:72]) + "…"
		}
		return trimmed
	}
	if sourceFile != "" {
		return i18n.T("来自 ") + sourceFile
	}
	return ""
}

func defaultCourseTitleFromFiles(paths []string) string {
	if len(paths) == 0 {
		return i18n.T("新导入课程")
	}
	base := filepath.Base(paths[0])
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "" {
		return i18n.T("新导入课程")
	}
	return name
}
