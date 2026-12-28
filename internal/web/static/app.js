'use strict';

/* =========================================================================
 * ForkLearn Web SPA — pure vanilla JS, zero build step.
 * ========================================================================= */

const I18N = {
  'zh-CN': {
    switchCourse: '切换课程', newCourse: '新建课程', import: '导入资料', search: '搜索',
    viewMode: '视图模式', viewTree: '学习树拓扑', viewStudy: '沉浸分屏研读',
    engine: 'AI 引擎', activeEngine: '当前引擎', autoEngine: '自动选择最佳引擎',
    engineOffline: '离线检索模式', loggedIn: '已登录', notLoggedIn: '未登录', notInstalled: '未安装',
    theme: '切换明暗主题', language: '切换语言',
    noCourses: '暂无课程', selectCourseHint: '请选择或新建一门课程',
    emptyCoursesTitle: '开始你的第一门课程', emptyCoursesBody: '新建课程后即可导入 Markdown、TXT、PDF 或粘贴资料，自动生成学习树。',
    createCourse: '新建课程', courseTitle: '课程名称', courseDesc: '课程描述（可选）',
    courseTitlePlaceholder: '例如：线性代数 / 机器学习基础',
    courseDescPlaceholder: '一句话说明课程目标或范围',
    create: '创建', cancel: '取消', close: '关闭', done: '完成', save: '保存', delete: '删除',
    copy: '复制', copied: '已复制到剪贴板', send: '发送', stop: '停止', ask: '提问',
    thinking: '思考中…', working: '处理中…', loading: '加载中…',
    kindRoot: '总纲', kindChapter: '章', kindSection: '节', kindFork: '分支',
    statusTodo: '待学习', statusLearning: '学习中', statusMastered: '已掌握',
    outline: '课程大纲', courseOutline: '课程大纲', collapse: '收起', expand: '展开',
    treeFit: '适应窗口', treeCenter: '定位当前', treeExpand: '一键展开', treeCollapse: '收起小节',
    treeHint: '主干竖向延伸 · 章节左右交替生长 · 拖拽平移 · 滚轮缩放',
    treeHintHorizontal: '主干横向延伸 · 章节上下交替生长 · 拖拽平移 · 滚轮缩放',
    treeHintVertical: '主干竖向延伸 · 章节左右交替生长 · 拖拽平移 · 滚轮缩放',
    treeTurnVertical: '切换竖向', treeTurnHorizontal: '切换横向',
    tree2D: '2D', tree3D: '3D 探索', treeOrbit: '环绕', treeResetView: '重置视角',
    tree3DHint: '3D 探索：拖拽旋转 · 右键/Shift 平移 · 滚轮缩放 · 双击进入研读',
    enterStudy: '进入研读', forkCountN: '分支 {0}', exerciseCountN: '习题 {0}',
    rootOverline: '课程总纲', sectionOverline: '小节', sectionsCount: '{0} 节',
    rootStats: '{0} 章 · {1}/{2} 已掌握', chapterN: '第 {0} 章', alreadyCompiled: '已精编',
    generateLecture: '生成精讲', regenerateLecture: '重新生成精讲', generating: '正在生成…',
    generatingWithEngine: '正在生成精讲 ·', emptyLecture: '该节点暂无精讲内容，点击下方按钮生成。',
    newBranch: '新建分支', newSubFork: '新建子分支', deleteBranch: '删除分支',
    backToTrunk: '回溯主干', jumpOrigin: '打开来源', origin: '来源',
    forkBranch: '追问分支', originNode: '节点', originLessonQuote: '讲义划选', originMessageQuote: '对话引用',
    noMessages: '还没有对话，向导师提出你的第一个问题吧。',
    forkPlaceholder: '继续追问这个分支…', enterToSend: 'Enter 发送 · Shift+Enter 换行',
    you: '我', aiTutor: 'AI 导师', offline: '离线',
    tabQuickAsks: '提问批注', tabForks: '分支', tabExercises: '随堂习题',
    noQuickAsks: '划选讲义或对话中的文字即可快速提问，批注会显示在这里。',
    noForks: '当前节点还没有分支。', noExercises: '还没有随堂习题，试试上方 AI 出题或提取例题。',
    annotations: '提问批注', quickAsk: '快速提问', toFork: '转为分支', continueAsk: '继续提问',
    quotePrefix: '引用：',
    askPlaceholder: '就这段内容提问…', continueAskPlaceholder: '继续追问…',
    quickAskSaved: '提问已保存并高亮标注', locate: '定位',
    panelAskPlaceholder: '直接向 AI 提问…',
    count: '数量', type: '题型', difficulty: '难度', focusPlaceholder: '聚焦知识点（可选）',
    includeSubtree: '含子树', extractExamples: '提取例题', generateExercises: 'AI 出题',
    typeMixed: '混合', typeSingle: '单选', typeFill: '填空', typeDerivation: '推导', typeShort: '简答',
    diffBasic: '基础', diffMedium: '中等', diffAdvanced: '进阶',
    answerPlaceholder: '输入你的作答…', submitAnswer: '提交批改', grading: '批改中…',
    referenceAnswer: '参考答案', referenceAnalysis: '参考解析',
    exStatusUnanswered: '未作答', exStatusCorrect: '正确', exStatusPartial: '部分正确', exStatusReview: '待订正',
    importTitle: '导入资料', uploadTab: '上传文件', pasteTab: '粘贴文本',
    chooseFiles: '选择文件（支持 Markdown、TXT、PDF、DOCX 等，可多选）',
    pasteTitle: '资料标题（可选）', pasteTitlePlaceholder: '例如：第三章 矩阵的秩',
    pasteContent: '粘贴内容', pasteContentPlaceholder: '粘贴 Markdown / 纯文本学习资料…',
    startImport: '开始导入', importing: '正在解析并生成学习树…',
    importSuccess: '导入完成', importFailed: '导入失败', noCourseYet: '请先新建或选择一门课程',
    importNoFiles: '请先选择要上传的文件', importNoContent: '请先粘贴要导入的内容',
    forkTitle: '新建追问分支', forkTitlePlaceholder: '分支标题（留空自动生成）',
    forkQuestion: '初始问题（可选）', forkQuestionPlaceholder: '想从这个分支开始追问什么？',
    forkQuote: '引用原文', createFork: '创建分支',
    confirmDeleteForkTitle: '删除分支', confirmDeleteForkBody: '删除后将同时移除该分支的所有子分支与对话记录，且无法恢复。',
    confirmDeleteExerciseTitle: '删除习题', confirmDeleteExerciseBody: '确定要删除这道习题及其批改记录吗？',
    confirm: '确认删除',
    searchPlaceholder: '搜索节点标题、摘要与讲义内容…', searchAllCourses: '搜索全部课程',
    searchNoResults: '没有找到匹配的节点', searchHint: '输入关键词开始搜索',
    branchCreated: '分支已创建', branchDeleted: '分支已删除', quickAskDeleted: '批注已删除',
    exerciseDeleted: '习题已删除', exerciseGraded: '批改完成', exercisesCreated: '已生成 {0} 道新习题',
    statusUpdated: '学习状态已更新', lectureDone: '精讲生成完成', courseCreated: '课程已创建',
    requestFailed: '请求失败', loadFailed: '加载失败',
    noContentYet: '暂无内容',
  },
  'en': {
    switchCourse: 'Switch course', newCourse: 'New course', import: 'Import', search: 'Search',
    viewMode: 'View mode', viewTree: 'Tree topology', viewStudy: 'Split study',
    engine: 'AI engine', activeEngine: 'Active engine', autoEngine: 'Auto (best engine)',
    engineOffline: 'Offline retrieval', loggedIn: 'signed in', notLoggedIn: 'signed out', notInstalled: 'not installed',
    theme: 'Toggle theme', language: 'Switch language',
    noCourses: 'No courses', selectCourseHint: 'Select or create a course',
    emptyCoursesTitle: 'Start your first course', emptyCoursesBody: 'Create a course, then import Markdown, TXT, PDF or paste material to build a learning tree.',
    createCourse: 'New course', courseTitle: 'Course title', courseDesc: 'Description (optional)',
    courseTitlePlaceholder: 'e.g. Linear Algebra / Machine Learning',
    courseDescPlaceholder: 'One line about the goal or scope',
    create: 'Create', cancel: 'Cancel', close: 'Close', done: 'Done', save: 'Save', delete: 'Delete',
    copy: 'Copy', copied: 'Copied to clipboard', send: 'Send', stop: 'Stop', ask: 'Ask',
    thinking: 'Thinking…', working: 'Working…', loading: 'Loading…',
    kindRoot: 'Root', kindChapter: 'Chapter', kindSection: 'Section', kindFork: 'Branch',
    statusTodo: 'To learn', statusLearning: 'Learning', statusMastered: 'Mastered',
    outline: 'Outline', courseOutline: 'Course outline', collapse: 'Collapse', expand: 'Expand',
    treeFit: 'Fit view', treeCenter: 'Center active', treeExpand: 'Expand all', treeCollapse: 'Collapse sections',
    treeHint: 'Vertical trunk with alternating left/right chapters · Drag to pan · Scroll to zoom',
    treeHintHorizontal: 'Horizontal trunk with alternating upper/lower chapters · Drag to pan · Scroll to zoom',
    treeHintVertical: 'Vertical trunk with alternating left/right chapters · Drag to pan · Scroll to zoom',
    treeTurnVertical: 'Switch vertical', treeTurnHorizontal: 'Switch horizontal',
    tree2D: '2D', tree3D: '3D Explore', treeOrbit: 'Orbit', treeResetView: 'Reset view',
    tree3DHint: '3D Explore: Drag to orbit · Right-drag or Shift-drag to pan · Scroll to zoom · Double-click to study',
    enterStudy: 'Enter study', forkCountN: '{0} branches', exerciseCountN: '{0} exercises',
    rootOverline: 'Course outline', sectionOverline: 'Section', sectionsCount: '{0} sections',
    rootStats: '{0} chapters · {1}/{2} mastered', chapterN: 'Chapter {0}', alreadyCompiled: 'Compiled',
    generateLecture: 'Generate lecture', regenerateLecture: 'Regenerate lecture', generating: 'Generating…',
    generatingWithEngine: 'Generating lecture ·', emptyLecture: 'No lecture content yet. Click below to generate.',
    newBranch: 'New branch', newSubFork: 'New sub-branch', deleteBranch: 'Delete branch',
    backToTrunk: 'Back to trunk', jumpOrigin: 'Open origin', origin: 'Origin',
    forkBranch: 'Follow-up branch', originNode: 'Node', originLessonQuote: 'Lecture quote', originMessageQuote: 'Message quote',
    noMessages: 'No messages yet. Ask your first question below.',
    forkPlaceholder: 'Continue this branch…', enterToSend: 'Enter to send · Shift+Enter for newline',
    you: 'You', aiTutor: 'AI Tutor', offline: 'Offline',
    tabQuickAsks: 'Quick asks', tabForks: 'Branches', tabExercises: 'Exercises',
    noQuickAsks: 'Select text in the lecture or conversation to ask a quick question. Annotations appear here.',
    noForks: 'No branches under this node yet.', noExercises: 'No exercises yet. Try AI generation or extract examples above.',
    annotations: 'Annotations', quickAsk: 'Quick ask', toFork: 'To branch', continueAsk: 'Follow up',
    quotePrefix: 'Quote: ',
    askPlaceholder: 'Ask about this passage…', continueAskPlaceholder: 'Follow-up question…',
    quickAskSaved: 'Question saved and highlighted', locate: 'Locate',
    panelAskPlaceholder: 'Ask AI directly…',
    count: 'Count', type: 'Type', difficulty: 'Difficulty', focusPlaceholder: 'Focus topic (optional)',
    includeSubtree: 'Subtree', extractExamples: 'Extract examples', generateExercises: 'AI generate',
    typeMixed: 'Mixed', typeSingle: 'Single choice', typeFill: 'Fill blank', typeDerivation: 'Derivation', typeShort: 'Short answer',
    diffBasic: 'Basic', diffMedium: 'Medium', diffAdvanced: 'Advanced',
    answerPlaceholder: 'Type your answer…', submitAnswer: 'Submit', grading: 'Grading…',
    referenceAnswer: 'Reference answer', referenceAnalysis: 'Analysis',
    exStatusUnanswered: 'Unanswered', exStatusCorrect: 'Correct', exStatusPartial: 'Partial', exStatusReview: 'Needs review',
    importTitle: 'Import material', uploadTab: 'Upload files', pasteTab: 'Paste text',
    chooseFiles: 'Choose files (Markdown, TXT, PDF, DOCX…, multiple allowed)',
    pasteTitle: 'Material title (optional)', pasteTitlePlaceholder: 'e.g. Chapter 3 Rank of a Matrix',
    pasteContent: 'Content', pasteContentPlaceholder: 'Paste Markdown / plain text study material…',
    startImport: 'Import', importing: 'Parsing and building the learning tree…',
    importSuccess: 'Import complete', importFailed: 'Import failed', noCourseYet: 'Create or select a course first',
    importNoFiles: 'Please choose files to upload', importNoContent: 'Please paste some content first',
    forkTitle: 'New follow-up branch', forkTitlePlaceholder: 'Branch title (auto if empty)',
    forkQuestion: 'Initial question (optional)', forkQuestionPlaceholder: 'What would you like to ask in this branch?',
    forkQuote: 'Quoted text', createFork: 'Create branch',
    confirmDeleteForkTitle: 'Delete branch', confirmDeleteForkBody: 'This removes the branch, all sub-branches and its conversation history. This cannot be undone.',
    confirmDeleteExerciseTitle: 'Delete exercise', confirmDeleteExerciseBody: 'Delete this exercise and its grading record?',
    confirm: 'Delete',
    searchPlaceholder: 'Search node titles, summaries and lecture content…', searchAllCourses: 'All courses',
    searchNoResults: 'No matching nodes found', searchHint: 'Type keywords to search',
    branchCreated: 'Branch created', branchDeleted: 'Branch deleted', quickAskDeleted: 'Annotation deleted',
    exerciseDeleted: 'Exercise deleted', exerciseGraded: 'Graded', exercisesCreated: 'Created {0} new exercises',
    statusUpdated: 'Learning status updated', lectureDone: 'Lecture generated', courseCreated: 'Course created',
    requestFailed: 'Request failed', loadFailed: 'Load failed',
    noContentYet: 'No content yet',
  },
};

let lang = 'zh-CN';
function t(key, ...args) {
  let s = (I18N[lang] && I18N[lang][key]) || I18N['zh-CN'][key] || key;
  args.forEach((a, i) => { s = s.replace(new RegExp('\\{' + i + '\\}', 'g'), String(a)); });
  return s;
}

/* ------------------------------------------------------------------------- */
/* Utilities                                                                  */
/* ------------------------------------------------------------------------- */
function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]
  ));
}
function truncate(s, n) {
  s = String(s == null ? '' : s);
  return s.length > n ? s.slice(0, n) + '…' : s;
}
function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }
function cleanTitle(s) {
  return String(s || '').replace(/^#+\s*/, '').trim();
}
function escapeRegExp(s) { return String(s).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }
function kindLabel(kind) {
  switch (kind) {
    case 'root': return t('kindRoot');
    case 'chapter': return t('kindChapter');
    case 'section': return t('kindSection');
    case 'fork': return t('kindFork');
    default: return kind || '';
  }
}
function originLabel(node) {
  switch (node.origin_type) {
    case 'lesson_quote': return t('originLessonQuote');
    case 'message_quote': return t('originMessageQuote');
    case 'node': return t('originNode');
    default: return node.origin_type || t('originNode');
  }
}
function exStatusLabel(status) {
  switch (status) {
    case 'correct': return t('exStatusCorrect');
    case 'partial': return t('exStatusPartial');
    case 'review': case 'incorrect': case 'wrong': return t('exStatusReview');
    default: return t('exStatusUnanswered');
  }
}
function parseJSONSafe(raw, fallback) {
  if (raw == null) return fallback;
  if (typeof raw !== 'string') return raw;
  try { return JSON.parse(raw); } catch (e) { return fallback; }
}

/* ------------------------------------------------------------------------- */
/* API + SSE                                                                  */
/* ------------------------------------------------------------------------- */
const API = {
  async json(path, opts = {}) {
    const headers = Object.assign({}, opts.headers || {});
    if (opts.body != null && !(opts.body instanceof FormData)) headers['Content-Type'] = 'application/json';
    const res = await fetch(path, Object.assign({}, opts, { headers }));
    const ct = res.headers.get('content-type') || '';
    let data = null;
    if (ct.includes('application/json')) data = await res.json().catch(() => null);
    if (!res.ok) {
      const msg = (data && (data.error || data.message)) || ('HTTP ' + res.status);
      const err = new Error(msg);
      err.status = res.status;
      throw err;
    }
    return data;
  },
  get(path) { return API.json(path); },
  post(path, body) { return API.json(path, { method: 'POST', body: JSON.stringify(body || {}) }); },
  patch(path, body) { return API.json(path, { method: 'PATCH', body: JSON.stringify(body || {}) }); },
  del(path) { return API.json(path, { method: 'DELETE' }); },
  upload(path, formData) { return API.json(path, { method: 'POST', body: formData }); },
};

async function streamSSE(path, body, onEvent, signal) {
  const res = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Accept': 'text/event-stream' },
    body: JSON.stringify(body || {}),
    signal,
  });
  if (!res.ok) {
    let msg = 'HTTP ' + res.status;
    try {
      const data = await res.json();
      if (data && data.error) msg = data.error;
    } catch (e) { /* ignore */ }
    throw new Error(msg);
  }
  if (!res.body) throw new Error('streaming not supported');
  const reader = res.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buf = '';
  const emit = (raw) => {
    const trimmed = raw.trim();
    if (!trimmed) return;
    for (const line of trimmed.split('\n')) {
      const l = line.trim();
      if (!l.startsWith('data:')) continue;
      const payload = l.slice(5).trim();
      if (!payload || payload === '[DONE]') continue;
      try { onEvent(JSON.parse(payload)); } catch (e) { /* ignore malformed */ }
    }
  };
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    let idx;
    while ((idx = buf.indexOf('\n\n')) >= 0) {
      const frame = buf.slice(0, idx);
      buf = buf.slice(idx + 2);
      emit(frame);
    }
  }
  buf += decoder.decode();
  if (buf.trim()) emit(buf);
}

/* ------------------------------------------------------------------------- */
/* State                                                                      */
/* ------------------------------------------------------------------------- */
const state = {
  language: 'zh-CN',
  theme: localStorage.getItem('forklearn-theme') || 'light',
  courses: [],
  activeCourseId: '',
  course: null,
  nodes: [],
  outline: [],
  exerciseCounts: {},
  activeNodeId: '',
  nodeDetail: null,
  view: localStorage.getItem('forklearn-view') || 'tree',
  quickAsks: [],
  messages: [],
  exercises: [],
  engines: { clis: [], providers: [], selection: { kind: 'auto' }, active_label: '', active_id: '' },
  rightTab: 'quickasks',
  rightOpen: true,
  outlineOpen: true,
  treeCollapsed: new Set(),
  outlineCollapsed: new Set(),
  treeOrientation: (function () {
    const saved = localStorage.getItem('forklearn-tree-orientation');
    if (saved === 'horizontal' || saved === 'vertical') return saved;
    return window.innerWidth >= 900 ? 'horizontal' : 'vertical';
  })(),
  treePan: { x: 40, y: 40 },
  treeZoom: 1,
  treeNeedsFit: true,
  lastTreeLayout: null,
  tree3D: false,
  tree3DOrbit: false,
  tree3DDetailId: '',
  tree3DHoverId: '',
  tree3DCam: null,
  modal: null,
  importTab: 'upload',
  importFiles: [],
  search: { query: '', allCourses: false, hits: [], busy: false },
  selectionBubble: null,
  answerBubble: null,
  generatingNodeId: '',
  generatingText: '',
  generatingEngine: '',
  generatingError: '',
  generatingAbort: null,
  forkDraft: '',
  forkStreaming: null,
  forkAbort: null,
  panelAsk: null,
  panelQuote: null,
  quizBusy: false,
  quizError: '',
  quizForm: { count: 3, type: 'mixed', diff: 'medium', focus: '', subtree: false },
  answers: {},
  gradingId: '',
  courseSeq: 0,
  nodeSeq: 0,
  searchTimer: null,
};

const TREE_CARD_SIZES = {
  root: { w: 268, h: 78 },
  chapter: { w: 248, h: 76 },
  section: { w: 232, h: 66 },
  fork: { w: 220, h: 62 },
};
const TREE_SPINE_GAP_X = 88;
const TREE_BRANCH_INDENT_X = 64;
const TREE_CHAPTER_BAND_GAP_Y = 76;
const TREE_CHAPTER_ATTACH_LEAD_Y = 26;
const TREE_BRANCH_GAP_Y = 26;
const TREE_SIBLING_GAP_Y = 14;
const TREE_SPINE_TAIL_Y = 28;
const TREE_SPINE_MIN_TAIL_Y = 24;
const TREE_HSPINE_GAP_Y = 72;
const TREE_HBRANCH_INDENT_Y = 56;
const TREE_HCHAPTER_BAND_GAP_X = 80;
const TREE_HCHAPTER_ATTACH_LEAD_X = 26;
const TREE_HBRANCH_GAP_X = 46;
const TREE_HSIBLING_GAP_X = 38;
const TREE_HSPINE_TAIL_X = 32;
const TREE_HSPINE_MIN_TAIL_X = 26;

function treeCardSize(n) {
  return TREE_CARD_SIZES[n && n.kind] || TREE_CARD_SIZES.section;
}

function hasChildSet(nodes) {
  const ids = new Set((nodes || []).map(n => n.id));
  const out = new Set();
  for (const n of nodes || []) {
    if (n.parent_id && ids.has(n.parent_id) && n.parent_id !== n.id) out.add(n.parent_id);
  }
  return out;
}

function defaultCollapsedChapters(nodes) {
  const hasChild = hasChildSet(nodes);
  const out = new Set();
  for (const n of nodes || []) {
    if (n.kind === 'chapter' && hasChild.has(n.id)) out.add(n.id);
  }
  return out;
}

function hasAnyCollapsedOutline() {
  const hasChild = hasChildSet(state.nodes);
  for (const id of state.outlineCollapsed) {
    if (hasChild.has(id)) return true;
  }
  return false;
}

function expandAncestors(nodeId) {
  const byId = new Map((state.nodes || []).map(n => [n.id, n]));
  const seen = new Set();
  let cur = byId.get(nodeId);
  while (cur && cur.parent_id && !seen.has(cur.parent_id)) {
    seen.add(cur.parent_id);
    state.treeCollapsed.delete(cur.parent_id);
    state.outlineCollapsed.delete(cur.parent_id);
    cur = byId.get(cur.parent_id);
  }
}

function titleHasChapterNumber(title) {
  const raw = cleanTitle(title);
  if (/^第\s*.{1,8}?章/.test(raw)) return true;
  return /^chapter\s*\d+/i.test(raw);
}

function computeNodeStats(nodes) {
  const byId = new Map((nodes || []).map(n => [n.id, n]));
  const children = new Map();
  for (const n of nodes || []) {
    if (!n.parent_id || n.parent_id === n.id || !byId.has(n.parent_id)) continue;
    if (!children.has(n.parent_id)) children.set(n.parent_id, []);
    children.get(n.parent_id).push(n);
  }
  const memo = new Map();
  const visit = (id) => {
    if (memo.has(id)) return memo.get(id);
    const n = byId.get(id);
    const kids = children.get(id) || [];
    const st = {
      directChildren: kids.length,
      forks: 0,
      exercises: state.exerciseCounts[id] || 0,
      chapters: 0,
      mastered: 0,
      leaves: 0,
    };
    if (n) {
      let hasSectionChild = false;
      for (const ch of kids) {
        if (ch.kind === 'section') hasSectionChild = true;
        const cs = visit(ch.id);
        st.forks += (ch.kind === 'fork' ? 1 : 0) + cs.forks;
        st.exercises += cs.exercises;
        st.chapters += cs.chapters;
        st.mastered += cs.mastered;
        st.leaves += cs.leaves;
      }
      if (n.kind === 'chapter') st.chapters++;
      if (n.kind === 'section' || (n.kind === 'chapter' && !hasSectionChild)) {
        st.leaves++;
        if (n.learn_status === 'mastered') st.mastered++;
      }
    }
    memo.set(id, st);
    return st;
  };
  for (const n of nodes || []) visit(n.id);
  return { stats: memo, children, byId };
}

/* ------------------------------------------------------------------------- */
/* Theme / language                                                           */
/* ------------------------------------------------------------------------- */
function applyTheme() {
  document.documentElement.setAttribute('data-theme', state.theme === 'dark' ? 'dark' : 'light');
}
function toggleTheme() {
  state.theme = state.theme === 'dark' ? 'light' : 'dark';
  localStorage.setItem('forklearn-theme', state.theme);
  applyTheme();
  renderTopBar();
}
async function toggleLanguage() {
  const next = state.language === 'en' ? 'zh-CN' : 'en';
  try {
    const res = await API.post('/api/settings/language', { language: next });
    state.language = (res && res.language) || next;
  } catch (err) {
    toast(err.message, 'error');
    return;
  }
  document.documentElement.lang = state.language;
  closeSelectionBubble();
  closeAnswerBubble();
  renderAll();
}

/* ------------------------------------------------------------------------- */
/* Toasts                                                                     */
/* ------------------------------------------------------------------------- */
function toast(msg, kind) {
  const root = document.getElementById('toast-root');
  if (!root) return;
  const el = document.createElement('div');
  el.className = 'toast' + (kind === 'error' ? ' error' : '');
  el.textContent = String(msg || '');
  root.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .25s'; }, 2600);
  setTimeout(() => el.remove(), 3000);
}

async function copyText(text) {
  const s = String(text == null ? '' : text);
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(s);
    } else {
      const ta = document.createElement('textarea');
      ta.value = s; ta.style.position = 'fixed'; ta.style.opacity = '0';
      document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove();
    }
    toast(t('copied'));
  } catch (err) {
    toast(t('requestFailed') + ': ' + err.message, 'error');
  }
}

/* ------------------------------------------------------------------------- */
/* Markdown + math renderer                                                   */
/* ------------------------------------------------------------------------- */
function resolveAssetUrl(src, ctx) {
  let s = String(src || '').trim();
  if (!s) return '';
  if (/^(https?:)?\/\//i.test(s) || /^data:/i.test(s) || s.startsWith('/api/') || s.startsWith('blob:')) return s;
  if (/^file:/i.test(s)) s = s.slice(5);
  s = s.replace(/\\/g, '/');
  while (s.startsWith('./')) s = s.slice(2);
  while (s.startsWith('../')) s = s.slice(3);
  s = s.replace(/^\/+/, '');
  const courseId = (ctx && ctx.courseId) || state.activeCourseId;
  if (!courseId) return s;
  const encoded = s.split('/').filter(Boolean).map(encodeURIComponent).join('/');
  return `/api/courses/${encodeURIComponent(courseId)}/assets/${encoded}`;
}

function sanitizeHref(href) {
  const h = String(href || '').trim();
  if (/^javascript:/i.test(h)) return '#';
  return h;
}

const TEX_UNICODE_MAP = {
  because: '∵', therefore: '∴', Rightarrow: '⇒', Leftarrow: '⇐', Leftrightarrow: '⇔',
  implies: '⟹', iff: '⟺', to: '→', gets: '←', rightarrow: '→', leftarrow: '←', leftrightarrow: '↔',
  mapsto: '↦', uparrow: '↑', downarrow: '↓', updownarrow: '↕', Uparrow: '⇑', Downarrow: '⇓',
  mid: '∣', vert: '|', Vert: '‖', in: '∈', notin: '∉', ni: '∋',
  subset: '⊂', subseteq: '⊆', supset: '⊃', supseteq: '⊇', cup: '∪', cap: '∩', setminus: '∖',
  emptyset: '∅', varnothing: '∅', forall: '∀', exists: '∃', nexists: '∄', neg: '¬', lnot: '¬',
  land: '∧', lor: '∨', wedge: '∧', vee: '∨', infty: '∞', partial: '∂', nabla: '∇',
  times: '×', cdot: '·', div: '÷', ast: '∗', star: '⋆', circ: '∘', bullet: '•', pm: '±', mp: '∓',
  neq: '≠', ne: '≠', le: '≤', leq: '≤', ge: '≥', geq: '≥', equiv: '≡', approx: '≈', sim: '∼',
  simeq: '≃', cong: '≅', propto: '∝', vdash: '⊢', models: '⊨', dots: '…', ldots: '…', cdots: '⋯',
  vdots: '⋮', ddots: '⋱', langle: '⟨', rangle: '⟩', lfloor: '⌊', rfloor: '⌋', lceil: '⌈', rceil: '⌉',
  alpha: 'α', beta: 'β', gamma: 'γ', delta: 'δ', epsilon: 'ϵ', varepsilon: 'ε', zeta: 'ζ', eta: 'η',
  theta: 'θ', vartheta: 'ϑ', iota: 'ι', kappa: 'κ', lambda: 'λ', mu: 'μ', nu: 'ν', xi: 'ξ',
  pi: 'π', rho: 'ρ', sigma: 'σ', tau: 'τ', upsilon: 'υ', phi: 'ϕ', varphi: 'φ', chi: 'χ', psi: 'ψ', omega: 'ω',
  Gamma: 'Γ', Delta: 'Δ', Theta: 'Θ', Lambda: 'Λ', Xi: 'Ξ', Pi: 'Π', Sigma: 'Σ', Phi: 'Φ', Psi: 'Ψ', Omega: 'Ω',
  sum: '∑', prod: '∏', int: '∫', oint: '∮', bigcup: '⋃', bigcap: '⋂',
  '{': '{', '}': '}', '|': '‖', '%': '%', '_': '_', '&': '&', '#': '#', '$': '$',
};
const TEX_SPACE_MAP = {
  quad: '  ', qquad: '    ', enspace: ' ', thinspace: ' ', medspace: ' ', thickspace: ' ', space: ' ',
  ',': ' ', ':': ' ', ';': ' ', ' ': ' ', '!': '',
};

// fallbackTexToHTML renders TeX as readable Unicode text when KaTeX is not
// available (offline / blocked CDN), covering the symbols and aligned/cases
// environments used by textbook formulas.
function fallbackTexToHTML(raw, display) {
  let s = String(raw == null ? '' : raw).trim();
  // Drop invisible \left. / \right. delimiters, then strip \left/\right commands.
  s = s.replace(/\\(?:left|right|middle)\s*\./g, '');
  // Keep literal braces (group braces are stripped later).
  s = s.replace(/\\(?:left|right|middle)\s*\\lbrace/g, '\u0001').replace(/\\(?:left|right|middle)\s*\\rbrace/g, '\u0002');
  s = s.replace(/\\(?:left|right|middle)\s*/g, '');
  s = s.replace(/\\\{/g, '\u0001').replace(/\\\}/g, '\u0002');
  // Flatten aligned / gathered / cases / matrix environments into text rows.
  s = s.replace(/\\begin\{([a-zA-Z]+\*?)\}([\s\S]*?)\\end\{\1\}/g, (_, env, body) => {
    const rows = body.split(/\\\\/)
      .map(r => r.replace(/^\s*\[[^\]]*\]\s*/, '').replace(/&/g, '   ').trim())
      .filter(r => r.length);
    if (/^(aligned|align|align\*|alignedat\*?|split|eqnarray\*?|gathered|gather\*?|cases|dcases|rcases)$/.test(env)) {
      return '\n' + rows.join('\n') + '\n';
    }
    let open = '', close = '';
    if (env === 'pmatrix') { open = '('; close = ')'; }
    else if (env === 'bmatrix') { open = '['; close = ']'; }
    else if (env === 'Bmatrix') { open = '{'; close = '}'; }
    else if (env === 'vmatrix') { open = '|'; close = '|'; }
    else if (env === 'Vmatrix') { open = '‖'; close = '‖'; }
    return '\n' + open + rows.join(';\n') + close + '\n';
  });
  // Structural commands.
  s = s.replace(/\\(?:text|textrm|mathrm|mathbf|mathit|mathcal|mathbb|mathsf|mathtt|operatorname|textnormal|textbf)\s*\{([^{}]*)\}/g, '$1');
  s = s.replace(/\\frac\s*\{([^{}]*)\}\s*\{([^{}]*)\}/g, '($1)/($2)');
  s = s.replace(/\\sqrt\s*(?:\[([^\]]*)\])?\s*\{([^{}]*)\}/g, (_, n, x) => (n ? n + '√(' : '√(') + x + ')');
  // Spacing commands before symbol lookup.
  s = s.replace(/\\(qquad|quad|enspace|thinspace|medspace|thickspace|space)\b/g, (_, cmd) => TEX_SPACE_MAP[cmd] || ' ');
  s = s.replace(/\\([,:;! ])/g, (_, ch) => TEX_SPACE_MAP[ch] || '');
  // Remaining \\ row breaks become line breaks.
  s = s.replace(/\\\\/g, '\n');
  // Remaining symbols / Greek letters / escaped punctuation.
  s = s.replace(/\\([a-zA-Z]+|\S)/g, (_, cmd) => (
    Object.prototype.hasOwnProperty.call(TEX_UNICODE_MAP, cmd) ? TEX_UNICODE_MAP[cmd] : cmd
  ));
  s = s.replace(/[{}]/g, '').replace(/\u0001/g, '{').replace(/\u0002/g, '}');
  const lines = s.split('\n').map(line => line.replace(/[ \t]+/g, ' ').trim()).filter(Boolean);
  const text = lines.join('\n');
  return esc(text).replace(/\n/g, '<br>');
}

function renderMath(tex, display) {
  const raw = String(tex == null ? '' : tex).trim();
  if (window.katex && typeof window.katex.renderToString === 'function') {
    try {
      const html = window.katex.renderToString(raw, {
        displayMode: !!display, throwOnError: false, strict: false, trust: false,
      });
      return display ? `<div class="math-block">${html}</div>` : `<span class="math-inline">${html}</span>`;
    } catch (e) { /* fall through */ }
  }
  const cls = display ? 'math-block math-fallback' : 'math-inline math-fallback';
  return `<span class="${cls}">${fallbackTexToHTML(raw, display)}</span>`;
}

function renderInline(text, ctx) {
  if (text == null) return '';
  const tokens = [];
  const stash = (html) => {
    const key = '\u0000' + tokens.length + '\u0000';
    tokens.push(html);
    return key;
  };
  let s = String(text);
  // Inline code first (protect contents from all other rules).
  s = s.replace(/`([^`]+)`/g, (_, code) => stash(`<code>${esc(code)}</code>`));
  // TeX math: \(...\), \[...\], $$...$$ and $...$ are extracted and stashed
  // BEFORE Markdown emphasis/link/escape rules so *, |, _, \\ inside formulas
  // are never corrupted by Markdown parsing.
  s = s.replace(/\\\(([\s\S]+?)\\\)/g, (_, tex) => stash(renderMath(tex, false)));
  s = s.replace(/\\\[([\s\S]+?)\\\]/g, (_, tex) => stash(renderMath(tex, true)));
  s = s.replace(/\$\$([\s\S]+?)\$\$/g, (_, tex) => stash(renderMath(tex, true)));
  s = s.replace(/(?<!\\)\$(?!\$|\s)((?:\\[\s\S]|[^$\n])+?)(?<!\s)(?<!\\)\$/g, (_, tex) => stash(renderMath(tex, false)));
  // Images
  s = s.replace(/!\[([^\]]*)\]\(([^)\s]+)(?:\s+"([^"]*)")?\)/g, (_, alt, src, title) => {
    const url = resolveAssetUrl(src, ctx);
    const titleAttr = title ? ` title="${esc(title)}"` : '';
    return stash(`<img src="${esc(url)}" alt="${esc(alt)}"${titleAttr} loading="lazy">`);
  });
  // Links
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)(?:\s+"([^"]*)")?\)/g, (_, label, href, title) => {
    const safe = sanitizeHref(href);
    const titleAttr = title ? ` title="${esc(title)}"` : '';
    return stash(`<a href="${esc(safe)}" target="_blank" rel="noopener noreferrer"${titleAttr}>${renderInline(label, ctx)}</a>`);
  });
  // Escape the rest
  s = esc(s);
  // Emphasis
  s = s.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  s = s.replace(/__([^_]+)__/g, '<strong>$1</strong>');
  s = s.replace(/~~([^~]+)~~/g, '<del>$1</del>');
  s = s.replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, '$1<em>$2</em>');
  s = s.replace(/(^|[^_\w])_([^_\n]+)_(?!_)/g, '$1<em>$2</em>');
  // Restore tokens
  s = s.replace(/\u0000(\d+)\u0000/g, (_, idx) => tokens[Number(idx)] != null ? tokens[Number(idx)] : '');
  return s;
}

function isCJKChar(ch) {
  if (!ch) return false;
  const code = ch.charCodeAt(0);
  return (code >= 0x3000 && code <= 0x9fff) || (code >= 0xff00 && code <= 0xffef);
}
function joinSoftLines(lines) {
  let out = '';
  for (let i = 0; i < lines.length; i++) {
    const part = String(lines[i]).trim();
    if (!out) { out = part; continue; }
    const prev = out[out.length - 1];
    const next = part[0];
    out += (isCJKChar(prev) || isCJKChar(next)) ? '' : ' ';
    out += part;
  }
  return out;
}

function renderCodeBlock(code, langName) {
  const label = langName ? esc(langName) : 'text';
  return `<div class="code-block"><div class="code-head"><span>${label}</span><button class="code-copy" data-action="copy-code">${esc(t('copy'))}</button></div><pre><code>${esc(code)}</code></pre></div>`;
}

function splitTableRow(line) {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|')) s = s.slice(0, -1);
  const cells = [];
  let cur = '';
  let inDollar = false;
  let inDouble = false;
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (ch === '\\' && i + 1 < s.length) {
      cur += ch + s[i + 1];
      i++;
      continue;
    }
    if (ch === '$' && s[i + 1] === '$' && !inDollar) {
      cur += '$$';
      i++;
      inDouble = !inDouble;
      continue;
    }
    if (ch === '$' && !inDouble) {
      cur += ch;
      inDollar = !inDollar;
      continue;
    }
    if (ch === '|' && !inDollar && !inDouble) {
      cells.push(cur.trim());
      cur = '';
      continue;
    }
    cur += ch;
  }
  cells.push(cur.trim());
  return cells;
}
function isTableSeparator(line) {
  if (!line || line.indexOf('-') < 0 || line.indexOf('|') < 0) return false;
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|')) s = s.slice(0, -1);
  const cells = s.split('|').map(c => c.trim());
  return cells.length > 0 && cells.every(c => /^:?-{1,}:?$/.test(c));
}
function parseTableAlign(line) {
  return splitTableRow(line).map(c => {
    const left = c.startsWith(':');
    const right = c.endsWith(':');
    if (left && right) return 'center';
    if (right) return 'right';
    return 'left';
  });
}
function renderTable(header, aligns, rows, ctx) {
  const th = header.map((cell, i) => `<th style="text-align:${aligns[i] || 'left'}">${renderInline(cell, ctx)}</th>`).join('');
  const body = rows.map(r => `<tr>${header.map((_, i) => `<td style="text-align:${aligns[i] || 'left'}">${renderInline(r[i] || '', ctx)}</td>`).join('')}</tr>`).join('');
  return `<table><thead><tr>${th}</tr></thead><tbody>${body}</tbody></table>`;
}

function isBlockStart(line, next) {
  if (/^\s*$/.test(line)) return true;
  if (/^\s*(```+|~~~+)/.test(line)) return true;
  if (/^\s*\$\$/.test(line)) return true;
  if (/^\s*\\\[/.test(line)) return true;
  if (/^\s{0,3}#{1,6}\s+/.test(line)) return true;
  if (/^\s{0,3}([-*_])(?:\s*\1){2,}\s*$/.test(line)) return true;
  if (/^\s{0,3}>\s?/.test(line)) return true;
  if (/^\s{0,3}(?:[-*+]|\d+[.)])\s+/.test(line)) return true;
  if (line.indexOf('|') >= 0 && next != null && isTableSeparator(next)) return true;
  return false;
}

function parseList(lines, start, ctx) {
  const first = lines[start].match(/^(\s*)([-*+]|\d+[.)])\s+(.*)$/);
  const baseIndent = first[1].length;
  const ordered = /\d/.test(first[2]);
  let html = `<${ordered ? 'ol' : 'ul'}>`;
  let i = start;
  while (i < lines.length) {
    const m = lines[i].match(/^(\s*)([-*+]|\d+[.)])\s+(.*)$/);
    if (!m) break;
    const indent = m[1].length;
    if (indent < baseIndent) break;
    if (indent > baseIndent) {
      const nested = parseList(lines, i, ctx);
      html += nested.html;
      i = nested.next;
      continue;
    }
    if (/\d/.test(m[2]) !== ordered) break;
    let itemText = m[3];
    let task = null;
    const tm = itemText.match(/^\[([ xX])\]\s+(.*)$/);
    if (tm) { task = tm[1].toLowerCase() === 'x'; itemText = tm[2]; }
    i++;
    const cont = [];
    while (i < lines.length && /^\s+/.test(lines[i]) && !/^\s*(?:[-*+]|\d+[.)])\s+/.test(lines[i]) && !/^\s*$/.test(lines[i])) {
      cont.push(lines[i].trim());
      i++;
    }
    let inner = renderInline(itemText + (cont.length ? ' ' + joinSoftLines(cont) : ''), ctx);
    if (task !== null) inner = `<input type="checkbox" disabled ${task ? 'checked' : ''}> ` + inner;
    let nestedHtml = '';
    if (i < lines.length) {
      const nm = lines[i].match(/^(\s*)([-*+]|\d+[.)])\s+/);
      if (nm && nm[1].length > baseIndent) {
        const nested = parseList(lines, i, ctx);
        nestedHtml = nested.html;
        i = nested.next;
      }
    }
    html += `<li>${inner}${nestedHtml}</li>`;
  }
  html += `</${ordered ? 'ol' : 'ul'}>`;
  return { html, next: i };
}

// extractDelimitedMath collects a display-math block opened by open ($$ or \[)
// and closed by close ($$ or \]) at the start of lines[start]. It supports
// single-line and multi-line bodies and returns the index after the closing line.
function extractDelimitedMath(lines, start, open, close) {
  const line = lines[start];
  const startIdx = line.indexOf(open);
  const rest = line.slice(startIdx + open.length);
  const sameIdx = rest.indexOf(close);
  if (sameIdx >= 0) {
    return { tex: rest.slice(0, sameIdx), leftover: rest.slice(sameIdx + close.length), next: start + 1 };
  }
  const buf = [];
  if (rest.trim()) buf.push(rest);
  for (let i = start + 1; i < lines.length; i++) {
    const idx = lines[i].indexOf(close);
    if (idx >= 0) {
      const before = lines[i].slice(0, idx);
      if (before.trim() || buf.length) buf.push(before);
      return { tex: buf.join('\n'), leftover: lines[i].slice(idx + close.length), next: i + 1 };
    }
    buf.push(lines[i]);
  }
  return { tex: buf.join('\n'), leftover: '', next: lines.length };
}

function renderBlocks(lines, ctx) {
  const out = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (/^\s*$/.test(line)) { i++; continue; }
    // Fenced code block
    const fence = line.match(/^(\s*)(`{3,}|~{3,})\s*([\w#+.-]*)\s*$/);
    if (fence) {
      const marker = fence[2];
      const langName = fence[3] || '';
      i++;
      const buf = [];
      while (i < lines.length) {
        const trimmed = lines[i].trim();
        if (trimmed.startsWith(marker[0].repeat(marker.length)) && /^(`+|~+)\s*$/.test(trimmed)) { i++; break; }
        buf.push(lines[i]);
        i++;
      }
      out.push(renderCodeBlock(buf.join('\n'), langName));
      continue;
    }
    // Display math block: $$...$$ (single or multi-line) or \[...\]
    if (/^\s*\$\$/.test(line) || /^\s*\\\[/.test(line)) {
      const isDollar = /^\s*\$\$/.test(line);
      const open = isDollar ? '$$' : '\\[';
      const close = isDollar ? '$$' : '\\]';
      const res = extractDelimitedMath(lines, i, open, close);
      out.push(renderMath(res.tex, true));
      if (res.leftover.trim()) out.push(`<p>${renderInline(res.leftover.trim(), ctx)}</p>`);
      i = res.next;
      continue;
    }
    // Heading
    const h = line.match(/^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$/);
    if (h) {
      const lvl = h[1].length;
      out.push(`<h${lvl}>${renderInline(h[2], ctx)}</h${lvl}>`);
      i++;
      continue;
    }
    // Horizontal rule
    if (/^\s{0,3}([-*_])(?:\s*\1){2,}\s*$/.test(line)) { out.push('<hr>'); i++; continue; }
    // Blockquote
    if (/^\s{0,3}>\s?/.test(line)) {
      const buf = [];
      while (i < lines.length && (/^\s{0,3}>\s?/.test(lines[i]) || (/^\s*$/.test(lines[i]) && i + 1 < lines.length && /^\s{0,3}>\s?/.test(lines[i + 1])))) {
        if (/^\s*$/.test(lines[i])) buf.push('');
        else buf.push(lines[i].replace(/^\s{0,3}>\s?/, ''));
        i++;
      }
      out.push(`<blockquote>${renderBlocks(buf, ctx)}</blockquote>`);
      continue;
    }
    // Table
    if (line.indexOf('|') >= 0 && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const header = splitTableRow(line);
      const aligns = parseTableAlign(lines[i + 1]);
      i += 2;
      const rows = [];
      while (i < lines.length && lines[i].indexOf('|') >= 0 && !/^\s*$/.test(lines[i])) {
        rows.push(splitTableRow(lines[i]));
        i++;
      }
      out.push(renderTable(header, aligns, rows, ctx));
      continue;
    }
    // List
    if (/^\s{0,3}(?:[-*+]|\d+[.)])\s+/.test(line)) {
      const res = parseList(lines, i, ctx);
      out.push(res.html);
      i = res.next;
      continue;
    }
    // Paragraph
    const buf = [];
    while (i < lines.length && !/^\s*$/.test(lines[i]) && !isBlockStart(lines[i], lines[i + 1])) {
      buf.push(lines[i].trim());
      i++;
    }
    if (buf.length) out.push(`<p>${renderInline(joinSoftLines(buf), ctx)}</p>`);
    else i++;
  }
  return out.join('\n');
}

function renderMarkdown(md, ctx) {
  if (!md) return '';
  const lines = String(md).replace(/\r\n?/g, '\n').split('\n');
  return renderBlocks(lines, ctx || {});
}

/* ------------------------------------------------------------------------- */
/* Data loading                                                               */
/* ------------------------------------------------------------------------- */
async function loadEngines() {
  try {
    state.engines = await API.get('/api/engines');
  } catch (err) {
    console.warn('loadEngines failed', err);
  }
}

async function loadCourses() {
  try {
    state.courses = (await API.get('/api/courses')) || [];
  } catch (err) {
    state.courses = [];
    toast(err.message, 'error');
  }
  if (state.activeCourseId && !state.courses.some(c => c.id === state.activeCourseId)) state.activeCourseId = '';
  if (!state.activeCourseId && state.courses.length) {
    const saved = localStorage.getItem('forklearn-course');
    const found = state.courses.find(c => c.id === saved);
    state.activeCourseId = (found || state.courses[0]).id;
  }
}

async function selectCourse(courseId, nodeId, opts = {}) {
  if (!courseId) return;
  const seq = ++state.courseSeq;
  state.activeCourseId = courseId;
  localStorage.setItem('forklearn-course', courseId);
  try {
    const data = await API.get(`/api/courses/${encodeURIComponent(courseId)}/nodes`);
    if (seq !== state.courseSeq) return;
    state.course = data.course;
    state.nodes = data.nodes || [];
    state.outline = data.outline || [];
    state.exerciseCounts = data.exercise_counts || {};
    state.treeCollapsed = defaultCollapsedChapters(state.nodes);
    state.outlineCollapsed = defaultCollapsedChapters(state.nodes);
    state.treeNeedsFit = true;
    let target = nodeId;
    if (!target || !state.nodes.some(n => n.id === target)) {
      const saved = localStorage.getItem('forklearn-node:' + courseId);
      const savedNode = state.nodes.find(n => n.id === saved);
      target = (savedNode && savedNode.id) ||
        (state.nodes.find(n => n.kind === 'root') || {}).id ||
        (state.nodes[0] || {}).id || '';
    }
    if (target) {
      await selectNode(target, { silent: true });
    } else {
      state.activeNodeId = '';
      state.nodeDetail = null;
      state.quickAsks = [];
      state.panelQuote = null;
      state.exercises = [];
      state.messages = [];
    }
    if (!opts.skipRender) renderAll();
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function selectNode(nodeId, opts = {}) {
  if (!nodeId) return;
  const seq = ++state.nodeSeq;
  state.activeNodeId = nodeId;
  expandAncestors(nodeId);
  localStorage.setItem('forklearn-node:' + state.activeCourseId, nodeId);
  try {
    const detail = await API.get(`/api/nodes/${encodeURIComponent(nodeId)}`);
    if (seq !== state.nodeSeq) return;
    const node = detail.node || {};
    if (node.course_id && node.course_id !== state.activeCourseId) {
      state.activeCourseId = node.course_id;
      localStorage.setItem('forklearn-course', node.course_id);
      try {
        const courseData = await API.get(`/api/courses/${encodeURIComponent(node.course_id)}/nodes`);
        if (seq === state.nodeSeq) {
          state.course = courseData.course;
          state.nodes = courseData.nodes || [];
          state.outline = courseData.outline || [];
          state.exerciseCounts = courseData.exercise_counts || {};
          state.treeCollapsed = defaultCollapsedChapters(state.nodes);
          state.outlineCollapsed = defaultCollapsedChapters(state.nodes);
          expandAncestors(nodeId);
        }
      } catch (e) { /* ignore */ }
    }
    const [qas, exs, msgs] = await Promise.all([
      API.get(`/api/nodes/${encodeURIComponent(nodeId)}/quickasks`),
      API.get(`/api/nodes/${encodeURIComponent(nodeId)}/exercises`),
      node.kind === 'fork' ? API.get(`/api/nodes/${encodeURIComponent(nodeId)}/messages`) : Promise.resolve([]),
    ]);
    if (seq !== state.nodeSeq) return;
    state.nodeDetail = detail;
    state.quickAsks = qas || [];
    state.exercises = exs || [];
    state.messages = msgs || [];
    state.answers = {};
    state.forkDraft = '';
    state.forkStreaming = null;
    state.panelAsk = null;
    state.panelQuote = null;
    state.quizError = '';
    state.selectionBubble = null;
    state.answerBubble = null;
    renderSelectionBubble();
    renderAnswerBubble();
    if (!opts.silent) {
      renderAll();
    } else {
      renderTopBar();
      renderMain();
      renderModal();
    }
  } catch (err) {
    if (seq === state.nodeSeq) toast(err.message, 'error');
  }
}

async function refreshCourseData() {
  if (!state.activeCourseId) return;
  try {
    const data = await API.get(`/api/courses/${encodeURIComponent(state.activeCourseId)}/nodes`);
    state.course = data.course;
    state.nodes = data.nodes || [];
    state.outline = data.outline || [];
    state.exerciseCounts = data.exercise_counts || {};
  } catch (err) {
    console.warn('refreshCourseData failed', err);
  }
}

async function reloadActiveNodeData() {
  const id = state.activeNodeId;
  if (!id) return;
  try {
    const detail = await API.get(`/api/nodes/${encodeURIComponent(id)}`);
    if (id !== state.activeNodeId) return;
    state.nodeDetail = detail;
    const [qas, exs, msgs] = await Promise.all([
      API.get(`/api/nodes/${encodeURIComponent(id)}/quickasks`),
      API.get(`/api/nodes/${encodeURIComponent(id)}/exercises`),
      detail.node && detail.node.kind === 'fork' ? API.get(`/api/nodes/${encodeURIComponent(id)}/messages`) : Promise.resolve([]),
    ]);
    if (id !== state.activeNodeId) return;
    state.quickAsks = qas || [];
    state.exercises = exs || [];
    state.messages = msgs || [];
  } catch (err) {
    console.warn('reloadActiveNodeData failed', err);
  }
}

async function openNode(nodeId) {
  if (!nodeId) return;
  if (!state.nodes.some(n => n.id === nodeId)) {
    try {
      const detail = await API.get(`/api/nodes/${encodeURIComponent(nodeId)}`);
      const courseId = (detail.node && detail.node.course_id) || (detail.course && detail.course.id);
      if (courseId && courseId !== state.activeCourseId) {
        state.view = 'study';
        localStorage.setItem('forklearn-view', 'study');
        await selectCourse(courseId, nodeId);
        return;
      }
    } catch (err) {
      toast(err.message, 'error');
      return;
    }
  }
  state.view = 'study';
  localStorage.setItem('forklearn-view', 'study');
  await selectNode(nodeId);
}

function activeNode() {
  const n = state.nodeDetail && state.nodeDetail.node;
  if (n && n.id === state.activeNodeId) return n;
  return (state.nodes || []).find(x => x.id === state.activeNodeId) || null;
}

/* ------------------------------------------------------------------------- */
/* Top bar                                                                    */
/* ------------------------------------------------------------------------- */
function engineOptionsHTML() {
  const e = state.engines || {};
  const sel = e.selection || { kind: 'auto' };
  const opts = [];
  opts.push(`<option value="auto" ${(!sel.kind || sel.kind === 'auto') ? 'selected' : ''}>${esc(t('autoEngine'))}</option>`);
  (e.clis || []).forEach(c => {
    const kind = c.Kind || c.kind || '';
    const name = c.Name || c.name || kind;
    const installed = !!(c.Installed != null ? c.Installed : c.installed);
    const logged = !!(c.LoggedIn != null ? c.LoggedIn : c.logged_in);
    const suffix = installed ? (logged ? t('loggedIn') : t('notLoggedIn')) : t('notInstalled');
    const checked = sel.kind === 'cli' && sel.cli === kind;
    opts.push(`<option value="cli:${esc(kind)}" ${checked ? 'selected' : ''} ${installed ? '' : 'disabled'}>CLI · ${esc(name)} (${esc(suffix)})</option>`);
  });
  (e.providers || []).forEach(p => {
    const models = parseJSONSafe(p.models_json, []);
    if (!Array.isArray(models) || !models.length) return;
    models.forEach(m => {
      const checked = sel.kind === 'provider' && sel.provider_id === p.id && sel.model === m;
      const val = 'provider:' + encodeURIComponent(p.id) + ':' + encodeURIComponent(m);
      opts.push(`<option value="${esc(val)}" ${checked ? 'selected' : ''}>${esc(p.name)} · ${esc(m)}</option>`);
    });
  });
  opts.push(`<option value="offline" ${sel.kind === 'offline' ? 'selected' : ''}>${esc(t('engineOffline'))}</option>`);
  return opts.join('');
}

function parseEngineValue(v) {
  if (v === 'auto') return { kind: 'auto' };
  if (v === 'offline') return { kind: 'offline' };
  if (v.indexOf('cli:') === 0) return { kind: 'cli', cli: v.slice(4) };
  if (v.indexOf('provider:') === 0) {
    const rest = v.slice(9);
    const i = rest.indexOf(':');
    if (i > 0) return { kind: 'provider', provider_id: decodeURIComponent(rest.slice(0, i)), model: decodeURIComponent(rest.slice(i + 1)) };
  }
  return { kind: 'auto' };
}

function renderTopBar() {
  const el = document.getElementById('topbar');
  if (!el) return;
  const courses = state.courses || [];
  const courseOpts = courses.map(c => `<option value="${esc(c.id)}" ${c.id === state.activeCourseId ? 'selected' : ''}>${esc(c.title)}</option>`).join('');
  const activeLabel = (state.engines && state.engines.active_label) || t('engineOffline');
  const themeIcon = state.theme === 'dark' ? '☀' : '☾';
  el.innerHTML = `
    <div class="brand"><img src="/icon.png" alt=""><span class="brand-text">ForkLearn</span></div>
    <div class="top-divider"></div>
    <select id="course-select" class="select course-select" title="${esc(t('switchCourse'))}" aria-label="${esc(t('switchCourse'))}">
      ${courseOpts || `<option value="">${esc(t('noCourses'))}</option>`}
    </select>
    <button class="btn" data-action="open-new-course" title="${esc(t('newCourse'))}">+ ${esc(t('newCourse'))}</button>
    <button class="btn" data-action="open-import" title="${esc(t('import'))}">${esc(t('import'))}</button>
    <div class="spacer"></div>
    <div class="segmented" role="tablist" aria-label="${esc(t('viewMode'))}">
      <button class="${state.view === 'tree' ? 'active' : ''}" data-action="set-view" data-view="tree">${esc(t('viewTree'))}</button>
      <button class="${state.view === 'study' ? 'active' : ''}" data-action="set-view" data-view="study">${esc(t('viewStudy'))}</button>
    </div>
    <div class="spacer"></div>
    <button class="btn search-btn" data-action="open-search" title="${esc(t('search'))}">⌕ ${esc(t('search'))} <span class="kbd">Ctrl K</span></button>
    <div class="engine-wrap">
      <span class="engine-dot" title="${esc(t('activeEngine') + ': ' + activeLabel)}">●</span>
      <select id="engine-select" class="select engine-select" title="${esc(t('engine') + ': ' + activeLabel)}" aria-label="${esc(t('engine'))}">${engineOptionsHTML()}</select>
    </div>
    <button class="icon-btn" data-action="toggle-theme" title="${esc(t('theme'))}">${themeIcon}</button>
    <button class="btn" data-action="toggle-language" title="${esc(t('language'))}">${state.language === 'en' ? '中' : 'EN'}</button>
  `;
}

/* ------------------------------------------------------------------------- */
/* Render orchestration                                                       */
/* ------------------------------------------------------------------------- */
function renderAll() {
  renderTopBar();
  renderMain();
  renderModal();
  renderSelectionBubble();
  renderAnswerBubble();
}

function emptyCoursesHTML() {
  return `<div style="height:100%;display:flex;align-items:center;justify-content:center;padding:24px;">
    <div style="max-width:420px;text-align:center;display:flex;flex-direction:column;gap:12px;align-items:center;">
      <img src="/icon.png" alt="" style="width:48px;height:48px;border-radius:12px;">
      <div style="font-size:19px;font-weight:600;">${esc(t('emptyCoursesTitle'))}</div>
      <div class="muted" style="line-height:1.6;">${esc(t('emptyCoursesBody'))}</div>
      <div style="display:flex;gap:8px;">
        <button class="btn primary" data-action="open-new-course">+ ${esc(t('createCourse'))}</button>
      </div>
    </div>
  </div>`;
}

function renderMain() {
  const main = document.getElementById('main');
  if (!main) return;
  if (!state.courses.length) {
    main.innerHTML = emptyCoursesHTML();
    return;
  }
  if (!state.activeCourseId) {
    main.innerHTML = `<div class="empty-hint">${esc(t('selectCourseHint'))}</div>`;
    return;
  }
  if (state.view === 'tree') {
    renderTreeView();
  } else {
    if (window.ForkLearnTree3D) window.ForkLearnTree3D.stop();
    renderStudyView();
  }
}

/* ------------------------------------------------------------------------- */
/* Tree topology view                                                         */
/* ------------------------------------------------------------------------- */
function buildTreeLayout() {
  const nodes = state.nodes || [];
  const orientation = state.treeOrientation === 'vertical' ? 'vertical' : 'horizontal';
  const horizontal = orientation === 'horizontal';
  const byId = new Map(nodes.map(n => [n.id, n]));
  const cmp = (a, b) => (a.order_index - b.order_index) || (a.created_at - b.created_at) || String(a.id).localeCompare(String(b.id));
  let root = nodes.find(n => n.kind === 'root');
  if (!root) {
    const roots = nodes.filter(n => !n.parent_id || !byId.has(n.parent_id) || n.parent_id === n.id).sort(cmp);
    root = roots[0] || nodes[0];
  }
  if (!root) return { items: [], edges: [], width: 1, height: 1, trunk: null, orientation };

  const children = new Map();
  for (const n of nodes) {
    if (n.id === root.id) continue;
    let pid = n.parent_id;
    if (!pid || pid === n.id || !byId.has(pid)) pid = root.id;
    if (!children.has(pid)) children.set(pid, []);
    children.get(pid).push(n);
  }
  for (const arr of children.values()) arr.sort(cmp);

  const items = [];
  const itemByID = new Map();
  const activePath = new Set();
  {
    let cur = byId.get(state.activeNodeId);
    const seen = new Set();
    while (cur && !seen.has(cur.id)) {
      seen.add(cur.id);
      activePath.add(cur.id);
      cur = (cur.parent_id && byId.has(cur.parent_id)) ? byId.get(cur.parent_id) : null;
    }
  }

  const rootSize = treeCardSize(root);
  const rootKids = children.get(root.id) || [];
  const rootItem = horizontal ? {
    node: root, x: 0, y: -rootSize.h / 2, w: rootSize.w, h: rootSize.h, depth: 0, wing: 0,
    hasChildren: rootKids.length > 0, directChildren: rootKids.length,
    collapsed: state.treeCollapsed.has(root.id), chapterOrdinal: 0,
  } : {
    node: root, x: -rootSize.w / 2, y: 0, w: rootSize.w, h: rootSize.h, depth: 0, wing: 0,
    hasChildren: rootKids.length > 0, directChildren: rootKids.length,
    collapsed: state.treeCollapsed.has(root.id), chapterOrdinal: 0,
  };
  items.push(rootItem);
  itemByID.set(root.id, rootItem);

  const branchAttach = new Map();
  let trunk;

  if (horizontal) {
    // Horizontal central spine: measure visible subtree width bottom-up so later
    // chapters shift cleanly right when an earlier chapter expands.
    const widthMemo = new Map();
    function measureWidth(n) {
      if (widthMemo.has(n.id)) return widthMemo.get(n.id);
      const size = treeCardSize(n);
      widthMemo.set(n.id, size.w);
      const allKids = children.get(n.id) || [];
      const kids = state.treeCollapsed.has(n.id) ? [] : allKids;
      if (!kids.length) return size.w;
      let total = size.w + TREE_HBRANCH_GAP_X;
      kids.forEach((ch, i) => {
        if (i > 0) total += TREE_HSIBLING_GAP_X;
        total += measureWidth(ch);
      });
      widthMemo.set(n.id, total);
      return total;
    }

    const trunkStartX = rootItem.x + rootItem.w;
    let trunkEndX = trunkStartX + TREE_HSPINE_MIN_TAIL_X;
    let trunkActiveX = trunkStartX;

    function placeSubtreeH(n, wing, chapterOrdinal, depth, leftX) {
      const size = treeCardSize(n);
      const allKids = children.get(n.id) || [];
      const collapsed = state.treeCollapsed.has(n.id);
      const offset = TREE_HSPINE_GAP_Y + (depth - 1) * TREE_HBRANCH_INDENT_Y;
      const y = wing < 0 ? -offset - size.h : offset;
      const item = {
        node: n, x: leftX, y, w: size.w, h: size.h, depth, wing,
        hasChildren: allKids.length > 0, directChildren: allKids.length,
        collapsed, chapterOrdinal,
      };
      items.push(item);
      itemByID.set(n.id, item);
      if (!allKids.length || collapsed) return;
      let childLeft = leftX + size.w + TREE_HBRANCH_GAP_X;
      for (const ch of allKids) {
        placeSubtreeH(ch, wing, chapterOrdinal, depth + 1, childLeft);
        childLeft += measureWidth(ch) + TREE_HSIBLING_GAP_X;
      }
    }

    if (!rootItem.collapsed && rootKids.length) {
      let chapterOrd = 0;
      let miscOrd = 0;
      let bandLeft = trunkStartX + TREE_HCHAPTER_BAND_GAP_X;
      let lastAttachX = trunkStartX;
      for (const ch of rootKids) {
        // Odd chapters branch upward (-1), even chapters downward (+1).
        let wing = -1;
        let ordinal = 0;
        if (ch.kind === 'chapter') {
          chapterOrd++;
          ordinal = chapterOrd;
          if (chapterOrd % 2 === 0) wing = 1;
        } else {
          miscOrd++;
          if (miscOrd % 2 === 0) wing = 1;
        }
        let attachX = bandLeft - TREE_HCHAPTER_ATTACH_LEAD_X;
        if (attachX < lastAttachX + 16) attachX = lastAttachX + 16;
        branchAttach.set(ch.id, attachX);
        lastAttachX = attachX;
        placeSubtreeH(ch, wing, ordinal, 1, bandLeft);
        bandLeft += measureWidth(ch) + TREE_HCHAPTER_BAND_GAP_X;
      }
      trunkEndX = lastAttachX + TREE_HSPINE_TAIL_X;
      for (const ch of rootKids) {
        if (activePath.has(ch.id)) {
          trunkActiveX = branchAttach.get(ch.id);
          break;
        }
      }
    }
    trunk = { x1: trunkStartX, y1: 0, x2: trunkEndX, y2: 0, ax: trunkActiveX, ay: 0, horizontal: true };
  } else {
    // Vertical central spine: measure visible subtree height bottom-up.
    const heightMemo = new Map();
    function measureHeight(n) {
      if (heightMemo.has(n.id)) return heightMemo.get(n.id);
      const size = treeCardSize(n);
      heightMemo.set(n.id, size.h);
      const allKids = children.get(n.id) || [];
      const kids = state.treeCollapsed.has(n.id) ? [] : allKids;
      if (!kids.length) return size.h;
      let total = size.h + TREE_BRANCH_GAP_Y;
      kids.forEach((ch, i) => {
        if (i > 0) total += TREE_SIBLING_GAP_Y;
        total += measureHeight(ch);
      });
      heightMemo.set(n.id, total);
      return total;
    }

    const vTrunk = {
      x1: 0, y1: rootSize.h, x2: 0, y2: rootSize.h + TREE_SPINE_MIN_TAIL_Y,
      ax: 0, ay: rootSize.h, horizontal: false,
    };

    function placeSubtree(n, wing, chapterOrdinal, depth, topY) {
      const size = treeCardSize(n);
      const allKids = children.get(n.id) || [];
      const collapsed = state.treeCollapsed.has(n.id);
      const offset = TREE_SPINE_GAP_X + (depth - 1) * TREE_BRANCH_INDENT_X;
      const x = wing > 0 ? offset : -offset - size.w;
      const item = {
        node: n, x, y: topY, w: size.w, h: size.h, depth, wing,
        hasChildren: allKids.length > 0, directChildren: allKids.length,
        collapsed, chapterOrdinal,
      };
      items.push(item);
      itemByID.set(n.id, item);
      if (!allKids.length || collapsed) return;
      let childTop = topY + size.h + TREE_BRANCH_GAP_Y;
      for (const ch of allKids) {
        placeSubtree(ch, wing, chapterOrdinal, depth + 1, childTop);
        childTop += measureHeight(ch) + TREE_SIBLING_GAP_Y;
      }
    }

    if (!rootItem.collapsed && rootKids.length) {
      let chapterOrd = 0;
      let miscOrd = 0;
      let bandTop = rootSize.h + TREE_CHAPTER_BAND_GAP_Y;
      let lastAttachY = rootSize.h;
      for (const ch of rootKids) {
        let wing = 1;
        let ordinal = 0;
        if (ch.kind === 'chapter') {
          chapterOrd++;
          ordinal = chapterOrd;
          if (chapterOrd % 2 === 0) wing = -1;
        } else {
          miscOrd++;
          if (miscOrd % 2 === 0) wing = -1;
        }
        let attachY = bandTop - TREE_CHAPTER_ATTACH_LEAD_Y;
        if (attachY < lastAttachY + 16) attachY = lastAttachY + 16;
        branchAttach.set(ch.id, attachY);
        lastAttachY = attachY;
        placeSubtree(ch, wing, ordinal, 1, bandTop);
        bandTop += measureHeight(ch) + TREE_CHAPTER_BAND_GAP_Y;
      }
      vTrunk.y2 = lastAttachY + TREE_SPINE_TAIL_Y;
      for (const ch of rootKids) {
        if (activePath.has(ch.id)) {
          vTrunk.ay = branchAttach.get(ch.id);
          break;
        }
      }
    }
    trunk = vTrunk;
  }

  // Shift world coordinates so the canvas starts at (0, 0).
  let minX = 0, minY = 0;
  for (const it of items) {
    if (it.x < minX) minX = it.x;
    if (it.y < minY) minY = it.y;
  }
  const shiftX = -minX, shiftY = -minY;
  for (const it of items) { it.x += shiftX; it.y += shiftY; }
  trunk.x1 += shiftX; trunk.y1 += shiftY;
  trunk.x2 += shiftX; trunk.y2 += shiftY;
  trunk.ax += shiftX; trunk.ay += shiftY;
  const attachShift = horizontal ? shiftX : shiftY;
  for (const [id, v] of branchAttach) branchAttach.set(id, v + attachShift);

  const edges = [];
  for (const item of items) {
    if (item === rootItem) continue;
    const n = item.node;
    let pid = n.parent_id;
    if (!pid || pid === n.id || !itemByID.has(pid)) pid = root.id;
    const parentItem = itemByID.get(pid);
    if (!parentItem) continue;
    let fx, fy, tx, ty, c1x, c1y, c2x, c2y;
    if (horizontal) {
      if (parentItem.wing === 0) {
        // Chapter branch leaves the horizontal spine at (attachX, 0) and curves
        // rightward/outward into the card's inner edge (bottom for up, top for down).
        fx = branchAttach.has(n.id) ? branchAttach.get(n.id) : trunk.x1;
        fy = trunk.y1;
        tx = item.x + item.w * 0.42;
        ty = item.wing < 0 ? item.y + item.h : item.y;
        const dx = tx - fx;
        const dy = ty - fy;
        c1x = fx + dx * 0.55; c1y = fy;
        c2x = tx; c2y = fy + dy * 0.65;
      } else {
        // Section/fork branch cascades rightward and outward in the parent's wing.
        fx = parentItem.x + parentItem.w;
        tx = item.x;
        if (item.wing < 0) {
          fy = parentItem.y + parentItem.h - 26;
          ty = item.y + item.h - 26;
        } else {
          fy = parentItem.y + 26;
          ty = item.y + 26;
        }
        const dx = tx - fx;
        const dy = ty - fy;
        c1x = fx + dx * 0.45; c1y = fy + dy * 0.15;
        c2x = tx - dx * 0.45; c2y = ty - dy * 0.05;
      }
    } else if (parentItem.wing === 0) {
      // Chapter branch leaves the vertical spine at X=0 and curves outward/down into the card.
      fx = trunk.x1;
      fy = branchAttach.has(n.id) ? branchAttach.get(n.id) : trunk.y1;
      tx = item.wing > 0 ? item.x : item.x + item.w;
      ty = item.y + item.h * 0.42;
      const dx = tx - fx;
      const dy = ty - fy;
      c1x = fx; c1y = fy + dy * 0.55;
      c2x = fx + dx * 0.65; c2y = ty;
    } else {
      // Section/fork branch cascades downward and outward on the parent's wing side.
      const dir = item.wing < 0 ? -1 : 1;
      if (dir > 0) {
        fx = parentItem.x + 26;
        tx = item.x + 26;
      } else {
        fx = parentItem.x + parentItem.w - 26;
        tx = item.x + item.w - 26;
      }
      fy = parentItem.y + parentItem.h;
      ty = item.y;
      const dx = tx - fx;
      const dy = ty - fy;
      c1x = fx + dx * 0.15; c1y = fy + dy * 0.45;
      c2x = tx - dx * 0.05; c2y = ty - dy * 0.45;
    }
    edges.push({
      parent: parentItem,
      child: item,
      px: fx, py: fy, cx: tx, cy: ty,
      d: `M ${fx} ${fy} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${tx} ${ty}`,
      isFork: item.node.kind === 'fork' || parentItem.node.kind === 'fork',
      active: activePath.has(parentItem.node.id) && activePath.has(item.node.id),
    });
  }

  let width = Math.max(trunk.x1, trunk.x2, 1), height = Math.max(trunk.y1, trunk.y2, 1);
  for (const it of items) {
    width = Math.max(width, it.x + it.w);
    height = Math.max(height, it.y + it.h);
  }
  return { items, edges, width: Math.max(width, 1), height: Math.max(height, 1), trunk, orientation };
}

function renderTreeView() {
  if (state.tree3D && window.ForkLearnTree3D) {
    window.ForkLearnTree3D.renderTreeView();
    return;
  }
  if (window.ForkLearnTree3D) window.ForkLearnTree3D.stop();
  const main = document.getElementById('main');
  if (!main) return;
  const layout = buildTreeLayout();
  state.lastTreeLayout = layout;
  const activeId = state.activeNodeId;
  const { stats } = computeNodeStats(state.nodes);
  let spineHTML = '';
  if (layout.trunk) {
    const tr = layout.trunk;
    spineHTML = `<line class="tree-spine" x1="${tr.x1}" y1="${tr.y1}" x2="${tr.x2}" y2="${tr.y2}"/>`;
    const activeLen = Math.hypot(tr.ax - tr.x1, tr.ay - tr.y1);
    if (activeLen > 0.5) {
      spineHTML += `<line class="tree-spine active" x1="${tr.x1}" y1="${tr.y1}" x2="${tr.ax}" y2="${tr.ay}"/>`;
    }
    spineHTML += `<circle class="tree-spine-cap" cx="${tr.x2}" cy="${tr.y2}" r="2.4"/>`;
  }
  const edgesHTML = layout.edges.map(e => {
    const cls = [e.isFork ? 'fork' : '', e.active ? 'active' : ''].filter(Boolean).join(' ');
    const clsAttr = cls ? ` class="tree-edge ${cls}"` : ' class="tree-edge"';
    return `<path${clsAttr} d="${e.d}"/><circle class="tree-port ${cls}" cx="${e.px}" cy="${e.py}" r="2.8"/><circle class="tree-port ${cls}" cx="${e.cx}" cy="${e.cy}" r="2.8"/>`;
  }).join('');
  const cardsHTML = layout.items.map(it => {
    const n = it.node;
    const st = stats.get(n.id) || { directChildren: it.directChildren, forks: 0, exercises: 0, chapters: 0, mastered: 0, leaves: 0 };
    const isActive = n.id === activeId;
    const status = n.learn_status || 'todo';
    const isPending = !!(n.is_fallback_node || n.gen_status === 'failed');
    const statusCls = isPending ? 'status-todo' : ('status-' + status);
    const toggle = it.hasChildren
      ? `<button class="tree-toggle ${it.collapsed ? 'collapsed' : ''}" data-action="toggle-tree" data-node-id="${esc(n.id)}" title="${esc(it.collapsed ? t('expand') : t('collapse'))}">${it.collapsed ? `+${it.directChildren}` : '−'}</button>`
      : '';
    let inner = '';
    if (n.kind === 'root') {
      inner = `
        <div class="tree-card-head root-head">
          <span class="tree-card-overline root-overline">${esc(t('rootOverline'))}</span>
          <span class="tree-card-stats">${esc(t('rootStats', st.chapters, st.mastered, st.leaves))}</span>
          ${toggle}
        </div>
        <div class="tree-card-title">${esc(cleanTitle(n.title))}</div>`;
    } else if (n.kind === 'fork') {
      inner = `
        <div class="tree-card-head">
          <span class="status-dot ${statusCls}"></span>
          <span class="tree-card-overline fork-overline">⎇ ${esc(t('forkBranch'))}</span>
          ${toggle}
        </div>
        <div class="tree-card-title">${esc(cleanTitle(n.title))}</div>`;
    } else if (n.kind === 'chapter') {
      const overline = titleHasChapterNumber(n.title) ? kindLabel('chapter') : t('chapterN', it.chapterOrdinal || 1);
      const accent = isActive ? 'learning' : (status === 'mastered' ? 'mastered' : (status === 'learning' ? 'learning' : 'todo'));
      const pill = it.directChildren > 0 ? `<span class="tree-card-pill">${esc(t('sectionsCount', it.directChildren))}</span>` : '';
      const ratio = st.leaves > 0 ? clamp(st.mastered / st.leaves, 0, 1) : 0;
      const progress = (it.directChildren > 0 && st.leaves > 0)
        ? `<div class="tree-progress"><span class="progress-${accent}" style="width:${Math.round(ratio * 100)}%"></span></div>`
        : '';
      inner = `<span class="tree-accent accent-${accent}"></span>
        <div class="tree-card-head">
          <span class="status-dot ${statusCls}"></span>
          <span class="tree-card-overline">${esc(overline)}</span>
          ${pill}
          ${toggle}
        </div>
        <div class="tree-card-title">${esc(cleanTitle(n.title))}</div>
        ${progress}`;
    } else {
      const parts = [t('sectionOverline')];
      if (!isPending && n.content_md) parts.push(t('alreadyCompiled'));
      if (st.forks > 0) parts.push('⎇' + st.forks);
      if (st.exercises > 0) parts.push('✎' + st.exercises);
      inner = `
        <div class="tree-card-head">
          <span class="status-dot ${statusCls}"></span>
          <span class="tree-card-overline">${esc(parts.join(' · '))}</span>
          ${toggle}
        </div>
        <div class="tree-card-title">${esc(cleanTitle(n.title))}</div>`;
    }
    return `<div class="tree-card kind-${esc(n.kind)} ${isActive ? 'active' : ''}" data-action="open-node" data-node-id="${esc(n.id)}" style="left:${it.x}px;top:${it.y}px;width:${it.w}px;height:${it.h}px;">
      ${inner}
    </div>`;
  }).join('');
  const orientBtn = layout.orientation === 'vertical' ? t('treeTurnHorizontal') : t('treeTurnVertical');
  const treeHint = layout.orientation === 'vertical' ? t('treeHintVertical') : t('treeHintHorizontal');
  main.innerHTML = `<div class="tree-view">
    <div class="tree-toolbar">
      <button class="btn" data-action="tree-fit">${esc(t('treeFit'))}</button>
      <button class="btn" data-action="tree-center">${esc(t('treeCenter'))}</button>
      <button class="btn" data-action="tree-orientation">${esc(orientBtn)}</button>
      <button class="btn" data-action="tree-expand">${esc(t('treeExpand'))}</button>
      <button class="btn" data-action="tree-collapse">${esc(t('treeCollapse'))}</button>
      <span class="tree-toolbar-sep"></span>
      <button class="btn active" data-action="tree-mode-2d">${esc(t('tree2D'))}</button>
      <button class="btn" data-action="tree-mode-3d">${esc(t('tree3D'))}</button>
      <span class="tree-hint">${esc(treeHint)}</span>
    </div>
    <div class="tree-viewport" id="tree-viewport">
      <div class="tree-canvas" id="tree-canvas" style="width:${Math.max(layout.width, 1)}px;height:${Math.max(layout.height, 1)}px;">
        <svg class="tree-edges" width="${Math.max(layout.width, 1)}" height="${Math.max(layout.height, 1)}">${spineHTML}${edgesHTML}</svg>
        ${cardsHTML}
      </div>
    </div>
  </div>`;
  attachTreeInteractions();
  applyTreeTransform();
  if (state.treeNeedsFit) {
    state.treeNeedsFit = false;
    requestAnimationFrame(fitTree);
  }
}

function applyTreeTransform() {
  const canvas = document.getElementById('tree-canvas');
  if (!canvas) return;
  canvas.style.transform = `translate(${state.treePan.x}px, ${state.treePan.y}px) scale(${state.treeZoom})`;
}

function fitTree() {
  const layout = state.lastTreeLayout;
  const vp = document.getElementById('tree-viewport');
  if (!layout || !vp) return;
  const rect = vp.getBoundingClientRect();
  if (rect.width < 10 || rect.height < 10) return;
  const pad = 60;
  const availW = Math.max(rect.width - pad * 2, 120);
  const availH = Math.max(rect.height - pad * 2, 120);
  const zx = availW / Math.max(layout.width, 1);
  const zy = availH / Math.max(layout.height, 1);
  let zoom = Math.min(zx, zy, 1);
  if (layout.orientation === 'horizontal') {
    // Horizontal trees use wide desktop viewports: fit the full span across the canvas.
    zoom = clamp(zoom, 0.3, 1.2);
  } else {
    // Prefer a comfortable readable zoom (~0.85-1.0) for tall vertical trees instead
    // of shrinking cards to microscopic size; anchor the tree near the top-center.
    if (zoom < 0.85 && zy < 0.85 && zx >= 0.85) zoom = 0.85;
    zoom = clamp(zoom, 0.3, 1.2);
  }
  state.treeZoom = zoom;
  const contentH = layout.height * zoom;
  const below = availH - contentH;
  const topOffset = below > 0 ? pad + below / 2 : pad;
  state.treePan.x = (rect.width - layout.width * zoom) / 2;
  state.treePan.y = topOffset;
  applyTreeTransform();
}

function attachTreeInteractions() {
  const vp = document.getElementById('tree-viewport');
  if (!vp) return;
  let dragging = false, sx = 0, sy = 0, ox = 0, oy = 0;
  vp.addEventListener('pointerdown', (e) => {
    if (e.button !== 0) return;
    if (e.target.closest('.tree-card')) return;
    dragging = true;
    sx = e.clientX; sy = e.clientY;
    ox = state.treePan.x; oy = state.treePan.y;
    try { vp.setPointerCapture(e.pointerId); } catch (err) { /* ignore */ }
    vp.classList.add('dragging');
  });
  vp.addEventListener('pointermove', (e) => {
    if (!dragging) return;
    state.treePan.x = ox + (e.clientX - sx);
    state.treePan.y = oy + (e.clientY - sy);
    applyTreeTransform();
  });
  const endDrag = (e) => {
    if (!dragging) return;
    dragging = false;
    vp.classList.remove('dragging');
    try { vp.releasePointerCapture(e.pointerId); } catch (err) { /* ignore */ }
  };
  vp.addEventListener('pointerup', endDrag);
  vp.addEventListener('pointercancel', endDrag);
  vp.addEventListener('wheel', (e) => {
    e.preventDefault();
    const rect = vp.getBoundingClientRect();
    const mx = e.clientX - rect.left;
    const my = e.clientY - rect.top;
    const oldZoom = state.treeZoom;
    const factor = e.deltaY < 0 ? 1.1 : 0.9;
    const next = clamp(oldZoom * factor, 0.25, 2.5);
    if (next === oldZoom) return;
    const wx = (mx - state.treePan.x) / oldZoom;
    const wy = (my - state.treePan.y) / oldZoom;
    state.treeZoom = next;
    state.treePan.x = mx - wx * next;
    state.treePan.y = my - wy * next;
    applyTreeTransform();
  }, { passive: false });
}

function centerTreeOnActive() {
  const node = activeNode();
  if (!node) return;
  let cur = state.nodes.find(n => n.id === node.id);
  let changed = false;
  while (cur && cur.parent_id) {
    if (state.treeCollapsed.has(cur.parent_id)) {
      state.treeCollapsed.delete(cur.parent_id);
      changed = true;
    }
    cur = state.nodes.find(n => n.id === cur.parent_id);
  }
  if (changed) renderMain();
  const layout = state.lastTreeLayout;
  const vp = document.getElementById('tree-viewport');
  if (!layout || !vp) return;
  const item = layout.items.find(it => it.node.id === node.id);
  if (!item) return;
  const rect = vp.getBoundingClientRect();
  const cx = item.x + item.w / 2;
  const cy = item.y + item.h / 2;
  state.treePan.x = rect.width / 2 - cx * state.treeZoom;
  state.treePan.y = rect.height / 2 - cy * state.treeZoom;
  applyTreeTransform();
}

/* ------------------------------------------------------------------------- */
/* Study split view                                                           */
/* ------------------------------------------------------------------------- */
function renderOutlineHTML() {
  const rows = state.outline || [];
  const { children } = computeNodeStats(state.nodes);
  let hideBelow = -1;
  const visible = [];
  for (const row of rows) {
    const depth = row.depth || 0;
    if (hideBelow >= 0) {
      if (depth > hideBelow) continue;
      hideBelow = -1;
    }
    visible.push(row);
    const childCount = (children.get(row.id) || []).length;
    if (childCount > 0 && state.outlineCollapsed.has(row.id)) hideBelow = depth;
  }
  const allLabel = hasAnyCollapsedOutline() ? t('treeExpand') : t('treeCollapse');
  return `<aside class="outline-pane">
    <div class="pane-head">
      <span class="pane-title">${esc(t('courseOutline'))}</span>
      <button class="outline-all-btn" data-action="outline-toggle-all" title="${esc(allLabel)}">${esc(allLabel)}</button>
      <button class="icon-btn" data-action="toggle-outline" title="${esc(t('collapse'))}">«</button>
    </div>
    <div class="outline-list">
      ${visible.map(row => {
        const depth = row.depth || 0;
        const kids = children.get(row.id) || [];
        const hasChildren = kids.length > 0;
        const collapsed = hasChildren && state.outlineCollapsed.has(row.id);
        const count = state.exerciseCounts[row.id] || 0;
        const chevron = hasChildren
          ? `<button class="outline-chevron" data-action="toggle-outline-node" data-node-id="${esc(row.id)}" title="${esc(collapsed ? t('expand') : t('collapse'))}">${collapsed ? '▸' : '▾'}</button>`
          : `<span class="outline-chevron-spacer"></span>`;
        return `<div class="outline-row ${row.id === state.activeNodeId ? 'active' : ''}" data-action="open-node" data-node-id="${esc(row.id)}" style="padding-left:${8 + depth * 14}px">
          ${chevron}
          <span class="status-dot status-${esc(row.learn_status || 'todo')}"></span>
          <span class="outline-kind">${esc(kindLabel(row.kind))}</span>
          <span class="outline-title">${esc(cleanTitle(row.title))}</span>
          ${collapsed ? `<span class="outline-child-pill">${kids.length}</span>` : ''}
          ${count ? `<span class="outline-count">${count}</span>` : ''}
        </div>`;
      }).join('')}
    </div>
  </aside>`;
}

function statusSelectorHTML(node) {
  const opts = [['todo', t('statusTodo')], ['learning', t('statusLearning')], ['mastered', t('statusMastered')]];
  return `<div class="status-seg">${opts.map(([v, l]) =>
    `<button class="status-btn ${node.learn_status === v ? 'active' : ''}" data-action="set-status" data-status="${v}" data-node-id="${esc(node.id)}"><span class="status-dot status-${v}"></span>${esc(l)}</button>`
  ).join('')}</div>`;
}

function renderReaderHeader(node, ancestors) {
  const crumbs = (ancestors || []).map(a =>
    `<button class="crumb" data-action="open-node" data-node-id="${esc(a.id)}">${esc(cleanTitle(a.title))}</button>`
  ).join('<span class="crumb-sep">›</span>');
  const isFork = node.kind === 'fork';
  const generating = state.generatingNodeId === node.id;
  const genBtn = !isFork
    ? `<button class="btn small" data-action="generate-lecture" data-node-id="${esc(node.id)}" ${generating ? 'disabled' : ''}>${generating ? esc(t('generating')) : esc(node.content_md ? t('regenerateLecture') : t('generateLecture'))}</button>`
    : '';
  const newBranchBtn = !isFork
    ? `<button class="btn small" data-action="new-fork" data-node-id="${esc(node.id)}">${esc(t('newBranch'))}</button>`
    : '';
  return `<div class="reader-header">
    <div class="breadcrumbs">${crumbs}</div>
    <div class="reader-title-row">
      <span class="kind-badge kind-${esc(node.kind)}">${esc(kindLabel(node.kind))}</span>
      <h1 class="reader-title">${esc(cleanTitle(node.title))}</h1>
      ${statusSelectorHTML(node)}
    </div>
    <div class="reader-actions">
      ${newBranchBtn}${genBtn}
      ${node.summary ? `<div class="reader-summary">${esc(node.summary)}</div>` : ''}
    </div>
  </div>`;
}

function renderMessagesHTML() {
  const msgs = state.messages || [];
  let html = msgs.map(m => `
    <div class="msg msg-${esc(m.role)}">
      <div class="msg-meta">${m.role === 'user' ? esc(t('you')) : esc(t('aiTutor'))}
        ${m.engine_used ? `<span class="engine-badge">${esc(m.engine_used)}</span>` : ''}
        ${m.is_offline_fallback ? `<span class="badge">${esc(t('offline'))}</span>` : ''}
      </div>
      <div class="msg-body md-content" data-target-type="message" data-target-id="${esc(m.id)}">${renderMarkdown(m.content_md || '', { courseId: state.activeCourseId })}</div>
    </div>`).join('');
  if (state.forkStreaming) {
    const st = state.forkStreaming;
    html += `<div class="msg msg-assistant streaming" id="fork-stream-bubble">
      <div class="msg-meta">${esc(t('aiTutor'))}
        ${st.engine ? `<span class="engine-badge">${esc(st.engine)}</span>` : ''}
        ${st.offline ? `<span class="badge">${esc(t('offline'))}</span>` : ''}
      </div>
      <div class="msg-body md-content" id="fork-stream-content">${st.text ? renderMarkdown(st.text, { courseId: state.activeCourseId }) : `<span class="muted">${esc(t('thinking'))}</span>`}</div>
      ${st.error ? `<div class="error-text">${esc(st.error)}</div>` : ''}
    </div>`;
  }
  if (!msgs.length && !state.forkStreaming) {
    html = `<div class="empty-hint">${esc(t('noMessages'))}</div>`;
  }
  return html;
}

function renderForkWorkspace(node, ancestors) {
  const trunkId = node.trunk_ancestor_id || ((ancestors || []).filter(a => a.kind !== 'fork').pop() || {}).id || '';
  const originJump = node.origin_ref_id && node.origin_type !== 'node'
    ? `<button class="btn small" data-action="jump-origin" data-node-id="${esc(node.origin_ref_id)}">${esc(t('jumpOrigin'))}</button>` : '';
  return `<div class="fork-workspace">
    <div class="fork-origin-card">
      <div class="fork-origin-head">
        <span class="kind-badge kind-fork">${esc(t('forkBranch'))}</span>
        <span class="muted small">${esc(t('origin'))}: ${esc(originLabel(node))}</span>
        <div class="spacer"></div>
        ${trunkId ? `<button class="btn small" data-action="jump-trunk" data-node-id="${esc(trunkId)}">${esc(t('backToTrunk'))}</button>` : ''}
        ${originJump}
        <button class="btn small" data-action="new-fork" data-node-id="${esc(node.id)}">${esc(t('newSubFork'))}</button>
        <button class="btn small danger" data-action="delete-fork" data-node-id="${esc(node.id)}">${esc(t('deleteBranch'))}</button>
      </div>
      ${node.quote_text ? `<blockquote class="fork-quote">${esc(node.quote_text)}</blockquote>` : ''}
      ${node.summary ? `<div class="muted small">${esc(node.summary)}</div>` : ''}
    </div>
    <div class="fork-messages" id="fork-messages">${renderMessagesHTML()}</div>
    <div class="fork-composer">
      <textarea id="fork-input" rows="2" placeholder="${esc(t('forkPlaceholder'))}">${esc(state.forkDraft || '')}</textarea>
      <div class="composer-actions">
        <span class="muted small">${esc(t('enterToSend'))}</span>
        <div class="spacer"></div>
        ${state.forkStreaming ? `<button class="btn small" data-action="fork-stop">${esc(t('stop'))}</button>` : ''}
        <button class="btn primary" data-action="fork-send" ${state.forkStreaming ? 'disabled' : ''}>${esc(t('send'))}</button>
      </div>
    </div>
  </div>`;
}

function renderLectureReader(node) {
  const generating = state.generatingNodeId === node.id;
  const content = generating ? state.generatingText : (node.content_md || '');
  let bodyHTML;
  if (generating) {
    bodyHTML = `<div class="stream-banner"><span class="spinner"></span>${esc(t('generatingWithEngine'))} ${esc(state.generatingEngine || '')}</div>
      <div class="md-content" id="lecture-content">${renderMarkdown(content, { courseId: state.activeCourseId })}<span class="cursor-blink">▍</span></div>`;
  } else if (content) {
    bodyHTML = `<div class="md-content" id="lecture-content" data-target-type="lesson" data-target-id="${esc(node.id)}">${renderMarkdown(content, { courseId: state.activeCourseId })}</div>`;
  } else {
    bodyHTML = `<div class="empty-lecture">
      <div>${esc(t('emptyLecture'))}</div>
      <button class="btn primary" data-action="generate-lecture" data-node-id="${esc(node.id)}">${esc(t('generateLecture'))}</button>
    </div>`;
  }
  if (state.generatingError) {
    bodyHTML += `<div class="error-text">${esc(state.generatingError)}</div>`;
  }
  return bodyHTML;
}

function renderStudyView() {
  const main = document.getElementById('main');
  if (!main) return;
  const node = activeNode();
  if (!node) {
    main.innerHTML = `<div class="empty-hint">${esc(t('selectCourseHint'))}</div>`;
    return;
  }
  const detail = state.nodeDetail && state.nodeDetail.node && state.nodeDetail.node.id === node.id ? state.nodeDetail : { node, ancestors: [], forks: [] };
  const ancestors = detail.ancestors || [];
  const isFork = node.kind === 'fork';
  const body = isFork ? renderForkWorkspace(node, ancestors) : renderLectureReader(node);
  main.innerHTML = `<div class="study-view">
    ${state.outlineOpen ? renderOutlineHTML() : `<button class="pane-reopen left-reopen" data-action="toggle-outline" title="${esc(t('expand'))}">»</button>`}
    <section class="reader-pane" id="reader-pane">
      <div class="reader-inner">
        ${renderReaderHeader(node, ancestors)}
        ${body}
      </div>
    </section>
    ${state.rightOpen ? `<div id="right-slot">${rightPanelHTML()}</div>` : `<button class="pane-reopen right-reopen" data-action="toggle-right" title="${esc(t('expand'))}">«</button>`}
  </div>`;
  applyHighlights(main);
  if (isFork) requestAnimationFrame(scrollForkToBottom);
}

function rerenderStudyPreserveScroll() {
  const sc = document.getElementById('reader-pane');
  const top = sc ? sc.scrollTop : 0;
  renderStudyView();
  const nsc = document.getElementById('reader-pane');
  if (nsc) nsc.scrollTop = top;
}

function scrollForkToBottom() {
  const sc = document.getElementById('reader-pane');
  if (sc) sc.scrollTop = sc.scrollHeight;
}

/* ------------------------------------------------------------------------- */
/* Right panel                                                                */
/* ------------------------------------------------------------------------- */
function rightPanelHTML() {
  const node = activeNode();
  const qas = state.quickAsks || [];
  const forks = (state.nodeDetail && state.nodeDetail.forks) || [];
  const exs = state.exercises || [];
  const tab = state.rightTab;
  let body;
  if (tab === 'quickasks') body = renderQuickAskTab(qas);
  else if (tab === 'forks') body = renderForksTab(forks);
  else body = renderExercisesTab(exs);
  return `<aside class="right-pane" id="right-pane">
    <div class="pane-head">
      <div class="tabs">
        <button class="tab ${tab === 'quickasks' ? 'active' : ''}" data-action="right-tab" data-tab="quickasks">${esc(t('tabQuickAsks'))}${qas.length ? ` (${qas.length})` : ''}</button>
        <button class="tab ${tab === 'forks' ? 'active' : ''}" data-action="right-tab" data-tab="forks">${esc(t('tabForks'))}${forks.length ? ` (${forks.length})` : ''}</button>
        <button class="tab ${tab === 'exercises' ? 'active' : ''}" data-action="right-tab" data-tab="exercises">${esc(t('tabExercises'))}${exs.length ? ` (${exs.length})` : ''}</button>
      </div>
      <button class="icon-btn" data-action="toggle-right" title="${esc(t('collapse'))}">»</button>
    </div>
    <div class="pane-body" id="right-body">${body}</div>
  </aside>`;
}

function refreshRightPanel() {
  const slot = document.getElementById('right-slot');
  if (slot) slot.innerHTML = rightPanelHTML();
}

function renderQuickAskTab(qas) {
  let html = '';
  if (state.panelAsk) {
    const pa = state.panelAsk;
    html += `<div class="card">
      <div class="qa-question">${esc(pa.question)}</div>
      <div class="md-content" id="panel-ask-answer">${pa.answer ? renderMarkdown(pa.answer, { courseId: state.activeCourseId }) : `<span class="muted">${esc(t('thinking'))}</span>`}</div>
      ${pa.error ? `<div class="error-text">${esc(pa.error)}</div>` : ''}
    </div>`;
  }
  if (qas.length) {
    html += qas.map(qa => `<div class="card qa-card" data-qa-id="${esc(qa.id)}">
      ${qa.quote_text ? `<div class="qa-quote">“${esc(truncate(qa.quote_text, 120))}”</div>` : ''}
      <div class="qa-question">${esc(qa.question)}</div>
      <div class="md-content">${renderMarkdown(qa.answer_md || '', { courseId: state.activeCourseId })}</div>
      <div class="card-foot">
        ${qa.engine_used ? `<span class="engine-badge">${esc(qa.engine_used)}</span>` : ''}
        <div class="spacer"></div>
        ${qa.quote_text ? `<button class="btn small" data-action="locate-qa" data-qa-id="${esc(qa.id)}">${esc(t('locate'))}</button>` : ''}
        <button class="btn small" data-action="qa-to-fork" data-qa-id="${esc(qa.id)}">${esc(t('toFork'))}</button>
        <button class="btn small danger" data-action="delete-qa" data-qa-id="${esc(qa.id)}">${esc(t('delete'))}</button>
      </div>
    </div>`).join('');
  } else {
    html += `<div class="empty-hint">${esc(t('noQuickAsks'))}</div>`;
  }
  const pq = state.panelQuote;
  const quoteBar = pq && pq.quote
    ? `<div class="panel-quote qa-quote"><span>${esc(t('quotePrefix'))}“${esc(truncate(pq.quote, 60))}”</span><button class="icon-btn" data-action="panel-quote-clear" title="${esc(t('close'))}">×</button></div>`
    : '';
  html += `<div class="panel-composer-wrap">
    ${quoteBar}
    <div class="panel-composer">
      <input id="panel-ask-input" type="text" placeholder="${esc(t('panelAskPlaceholder'))}" value="${esc(state.panelAsk ? state.panelAsk.question : '')}" ${state.panelAsk && state.panelAsk.streaming ? 'disabled' : ''}>
      <button class="btn primary" data-action="panel-ask-send" ${state.panelAsk && state.panelAsk.streaming ? 'disabled' : ''}>${state.panelAsk && state.panelAsk.streaming ? esc(t('thinking')) : esc(t('ask'))}</button>
    </div>
  </div>`;
  return html;
}

function renderForksTab(forks) {
  let html = `<div class="tab-toolbar"><button class="btn small" data-action="new-fork" data-node-id="${esc(state.activeNodeId)}">+ ${esc(t('newBranch'))}</button></div>`;
  if (!forks.length) {
    html += `<div class="empty-hint">${esc(t('noForks'))}</div>`;
    return html;
  }
  html += forks.map(f => `<div class="card fork-card" data-action="open-node" data-node-id="${esc(f.id)}">
    <div class="fork-card-head"><span class="status-dot status-${esc(f.learn_status || 'todo')}"></span><span class="fork-card-title">${esc(cleanTitle(f.title))}</span></div>
    ${f.quote_text ? `<div class="qa-quote">“${esc(truncate(f.quote_text, 100))}”</div>` : ''}
    ${f.summary ? `<div class="muted small">${esc(truncate(f.summary, 100))}</div>` : ''}
  </div>`).join('');
  return html;
}

function optionLetter(opt, index) {
  const m = String(opt || '').match(/^\s*([A-Fa-f])\s*[\.\)、．:：\s]/);
  if (m) return m[1].toUpperCase();
  return String.fromCharCode(65 + index);
}

function renderExerciseCard(ex) {
  const opts = parseJSONSafe(ex.options_json, []);
  const isChoice = ex.q_type === 'single_choice' && Array.isArray(opts) && opts.length > 0;
  let selected = state.answers[ex.id] != null ? String(state.answers[ex.id]) : (ex.user_answer || '');
  if (isChoice && selected && selected.length > 1) {
    const lead = selected.trim().match(/^([A-Fa-f])\s*[\.\)、．:：\s]/);
    if (lead) selected = lead[1].toUpperCase();
  }
  let answerHTML;
  if (isChoice) {
    answerHTML = `<div class="option-list">${opts.map((opt, i) => {
      const letter = optionLetter(opt, i);
      const isSel = selected === letter;
      const text = /^\s*[A-Fa-f]\s*[\.\)、．:：\s]/.test(opt) ? opt : `${letter}. ${opt}`;
      return `<label class="option-row ${isSel ? 'selected' : ''}">
        <input type="radio" name="ex-${esc(ex.id)}" value="${esc(letter)}" data-exercise-option="${esc(ex.id)}" ${isSel ? 'checked' : ''}>
        <span>${renderInline(text, { courseId: state.activeCourseId })}</span>
      </label>`;
    }).join('')}</div>`;
  } else {
    const val = state.answers[ex.id] != null ? state.answers[ex.id] : (ex.user_answer || '');
    answerHTML = `<textarea class="ex-answer" rows="2" data-exercise-answer="${esc(ex.id)}" placeholder="${esc(t('answerPlaceholder'))}">${esc(val)}</textarea>`;
  }
  const grading = state.gradingId === ex.id;
  return `<div class="card exercise-card" data-exercise-id="${esc(ex.id)}">
    <div class="ex-badges">
      <span class="kind-badge">${esc(t('type' + ({ single_choice: 'Single', fill_blank: 'Fill', derivation: 'Derivation', short_answer: 'Short' }[ex.q_type] || 'Mixed')))}</span>
      ${ex.difficulty ? `<span class="kind-badge">${esc(ex.difficulty)}</span>` : ''}
      ${ex.status && ex.status !== 'unanswered' ? `<span class="kind-badge" style="color:var(--success)">${esc(exStatusLabel(ex.status))}</span>` : ''}
      <div class="spacer"></div>
      <button class="btn small danger" data-action="delete-exercise" data-exercise-id="${esc(ex.id)}">${esc(t('delete'))}</button>
    </div>
    <div class="ex-stem md-content">${renderMarkdown(ex.stem_md || '', { courseId: state.activeCourseId })}</div>
    ${answerHTML}
    <div class="card-foot">
      <div class="spacer"></div>
      <button class="btn small primary" data-action="grade-exercise" data-exercise-id="${esc(ex.id)}" ${grading ? 'disabled' : ''}>${grading ? esc(t('grading')) : esc(t('submitAnswer'))}</button>
    </div>
    ${ex.ai_feedback_md ? `<div class="feedback-box md-content">${renderMarkdown(ex.ai_feedback_md, { courseId: state.activeCourseId })}</div>` : ''}
    ${(ex.answer_md || ex.analysis_md) ? `<details class="ex-details"><summary>${esc(t('referenceAnswer'))} / ${esc(t('referenceAnalysis'))}</summary>
      ${ex.answer_md ? `<div class="md-content">${renderMarkdown(ex.answer_md, { courseId: state.activeCourseId })}</div>` : ''}
      ${ex.analysis_md ? `<div class="md-content">${renderMarkdown(ex.analysis_md, { courseId: state.activeCourseId })}</div>` : ''}
    </details>` : ''}
  </div>`;
}

function renderExercisesTab(exs) {
  const busy = state.quizBusy;
  const f = state.quizForm;
  const typeOpts = [['mixed', t('typeMixed')], ['single_choice', t('typeSingle')], ['fill_blank', t('typeFill')], ['derivation', t('typeDerivation')], ['short_answer', t('typeShort')]];
  const diffOpts = [['basic', t('diffBasic')], ['medium', t('diffMedium')], ['advanced', t('diffAdvanced')]];
  let html = `<div class="card quiz-gen">
    <div class="quiz-gen-row">
      <label>${esc(t('count'))} <select id="quiz-count">${[1, 2, 3, 4, 5, 6].map(n => `<option value="${n}" ${Number(f.count) === n ? 'selected' : ''}>${n}</option>`).join('')}</select></label>
      <label>${esc(t('type'))} <select id="quiz-type">${typeOpts.map(([v, l]) => `<option value="${v}" ${f.type === v ? 'selected' : ''}>${esc(l)}</option>`).join('')}</select></label>
      <label>${esc(t('difficulty'))} <select id="quiz-diff">${diffOpts.map(([v, l]) => `<option value="${v}" ${f.diff === v ? 'selected' : ''}>${esc(l)}</option>`).join('')}</select></label>
    </div>
    <div class="quiz-gen-row">
      <input id="quiz-focus" type="text" placeholder="${esc(t('focusPlaceholder'))}" value="${esc(f.focus || '')}">
      <label class="checkbox-label"><input type="checkbox" id="quiz-subtree" ${f.subtree ? 'checked' : ''}> ${esc(t('includeSubtree'))}</label>
    </div>
    <div class="quiz-gen-actions">
      <button class="btn small" data-action="quiz-extract" ${busy ? 'disabled' : ''}>${busy ? esc(t('working')) : esc(t('extractExamples'))}</button>
      <button class="btn small primary" data-action="quiz-generate" ${busy ? 'disabled' : ''}>${busy ? esc(t('working')) : esc(t('generateExercises'))}</button>
    </div>
    ${state.quizError ? `<div class="error-text">${esc(state.quizError)}</div>` : ''}
  </div>`;
  html += exs.length ? exs.map(renderExerciseCard).join('') : `<div class="empty-hint">${esc(t('noExercises'))}</div>`;
  return html;
}

/* ------------------------------------------------------------------------- */
/* Highlights + quickask anchoring                                            */
/* ------------------------------------------------------------------------- */
function findOccurrences(haystack, needle) {
  const out = [];
  const q = String(needle || '').trim();
  if (!q) return out;
  let idx = 0;
  while (true) {
    const found = haystack.indexOf(q, idx);
    if (found < 0) break;
    out.push({ start: found, end: found + q.length });
    idx = found + Math.max(1, q.length);
  }
  if (out.length) return out;
  // Whitespace-tolerant fallback
  const parts = q.split(/\s+/).filter(Boolean).map(escapeRegExp);
  if (!parts.length) return out;
  try {
    const re = new RegExp(parts.join('\\s+'), 'g');
    let m;
    while ((m = re.exec(haystack)) !== null) {
      if (m[0].length === 0) { re.lastIndex++; continue; }
      out.push({ start: m.index, end: m.index + m[0].length });
    }
  } catch (e) { /* ignore */ }
  return out;
}

function countOccurrences(haystack, needle) {
  return findOccurrences(haystack, needle).length;
}

function applyHighlights(root) {
  if (!root) return;
  const containers = root.querySelectorAll ? root.querySelectorAll('.md-content[data-target-type]') : [];
  containers.forEach(container => {
    const type = container.dataset.targetType;
    const tid = container.dataset.targetId;
    const qas = (state.quickAsks || []).filter(qa => {
      if (!qa.quote_text || !String(qa.quote_text).trim()) return false;
      if (type === 'lesson') return qa.target_type !== 'message';
      return qa.target_type === 'message' && (qa.target_id === tid || !qa.target_id);
    });
    if (!qas.length) return;
    highlightContainer(container, qas);
  });
}

function highlightContainer(container, qas) {
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      if (!node.nodeValue || !node.nodeValue.trim()) return NodeFilter.FILTER_REJECT;
      const p = node.parentElement;
      if (!p) return NodeFilter.FILTER_REJECT;
      if (p.closest('pre, code, .katex, .katex-display, script, style, svg, button, .code-block, .math-block, .math-fallback, mark.qa-mark')) return NodeFilter.FILTER_REJECT;
      return NodeFilter.FILTER_ACCEPT;
    },
  });
  const entries = [];
  let full = '';
  let n;
  while ((n = walker.nextNode())) {
    const start = full.length;
    full += n.nodeValue;
    entries.push({ node: n, start, end: full.length });
  }
  if (!full) return;
  const ranges = [];
  for (const qa of qas) {
    const occ = findOccurrences(full, qa.quote_text);
    if (!occ.length) continue;
    const occNo = Math.max(1, Number(qa.occurrence) || 1);
    const pick = occ[Math.min(occNo - 1, occ.length - 1)] || occ[0];
    ranges.push({ start: pick.start, end: pick.end, qaId: qa.id });
  }
  if (!ranges.length) return;
  for (const entry of entries) {
    const nodeStart = entry.start, nodeEnd = entry.end;
    const localRanges = [];
    const breaks = new Set([0, nodeEnd - nodeStart]);
    for (const r of ranges) {
      if (r.end <= nodeStart || r.start >= nodeEnd) continue;
      const s = Math.max(r.start, nodeStart) - nodeStart;
      const e = Math.min(r.end, nodeEnd) - nodeStart;
      if (e <= s) continue;
      localRanges.push({ start: s, end: e, qaId: r.qaId });
      breaks.add(s); breaks.add(e);
    }
    if (!localRanges.length) continue;
    const points = Array.from(breaks).sort((a, b) => a - b);
    const text = entry.node.nodeValue;
    const frag = document.createDocumentFragment();
    let anyMark = false;
    for (let i = 0; i < points.length - 1; i++) {
      const a = points[i], b = points[i + 1];
      if (b <= a) continue;
      const ids = [];
      for (const r of localRanges) {
        if (r.start <= a && r.end >= b && ids.indexOf(r.qaId) < 0) ids.push(r.qaId);
      }
      const seg = text.slice(a, b);
      if (ids.length) {
        const mark = document.createElement('mark');
        mark.className = 'qa-mark';
        mark.dataset.qaIds = ids.join(',');
        mark.textContent = seg;
        frag.appendChild(mark);
        anyMark = true;
      } else {
        frag.appendChild(document.createTextNode(seg));
      }
    }
    if (anyMark && entry.node.parentNode) entry.node.parentNode.replaceChild(frag, entry.node);
  }
}

function findMarkForQA(qaId) {
  const marks = document.querySelectorAll('.qa-mark');
  for (const m of marks) {
    const ids = (m.dataset.qaIds || '').split(',');
    if (ids.indexOf(qaId) >= 0) return m;
  }
  return null;
}

function refreshLectureContent() {
  if (state.view !== 'study' || !state.nodeDetail) return;
  const node = activeNode();
  if (!node) return;
  if (node.kind === 'fork') {
    const el = document.getElementById('fork-messages');
    if (el) {
      el.innerHTML = renderMessagesHTML();
      applyHighlights(el);
    }
    return;
  }
  if (state.generatingNodeId === node.id) return;
  const el = document.getElementById('lecture-content');
  if (el) {
    el.innerHTML = renderMarkdown(node.content_md || '', { courseId: state.activeCourseId });
    applyHighlights(el);
  }
}

function refreshOutlineAndHeader() {
  const outlineSlot = document.querySelector('.outline-pane');
  if (outlineSlot) {
    const list = outlineSlot.querySelector('.outline-list');
    if (list) {
      // Re-render the outline via a temporary wrapper.
      const tmp = document.createElement('div');
      tmp.innerHTML = renderOutlineHTML();
      const newPane = tmp.firstElementChild;
      if (newPane) outlineSlot.replaceWith(newPane);
    }
  }
  const node = activeNode();
  const header = document.querySelector('.reader-header');
  if (node && header) {
    const detail = state.nodeDetail && state.nodeDetail.node && state.nodeDetail.node.id === node.id ? state.nodeDetail : { ancestors: [] };
    const tmp = document.createElement('div');
    tmp.innerHTML = renderReaderHeader(node, detail.ancestors || []);
    if (tmp.firstElementChild) header.replaceWith(tmp.firstElementChild);
  }
}

/* ------------------------------------------------------------------------- */
/* Selection bubble                                                           */
/* ------------------------------------------------------------------------- */
function captureSelection() {
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null;
  const quote = sel.toString().trim();
  if (!quote) return null;
  const range = sel.getRangeAt(0);
  const startNode = range.startContainer;
  const endNode = range.endContainer;
  const startEl = startNode.nodeType === 1 ? startNode : startNode.parentElement;
  const endEl = endNode.nodeType === 1 ? endNode : endNode.parentElement;
  if (!startEl || !endEl) return null;
  const container = startEl.closest('.md-content[data-target-type]');
  if (!container || !container.contains(endEl)) return null;
  const rects = range.getClientRects();
  const rect = rects.length ? rects[0] : range.getBoundingClientRect();
  if (!rect || (rect.width === 0 && rect.height === 0)) return null;
  let before = '';
  try {
    const pre = document.createRange();
    pre.selectNodeContents(container);
    pre.setEnd(range.startContainer, range.startOffset);
    before = pre.toString();
  } catch (e) { before = ''; }
  let after = '';
  try {
    const post = document.createRange();
    post.selectNodeContents(container);
    post.setStart(range.endContainer, range.endOffset);
    after = post.toString();
  } catch (e) { after = ''; }
  const occurrence = countOccurrences(before, quote) + 1;
  return {
    quote,
    prefix: before.slice(-40),
    suffix: after.slice(0, 40),
    occurrence,
    targetType: container.dataset.targetType || 'lesson',
    targetId: container.dataset.targetId || state.activeNodeId,
    anchor: { left: rect.left, top: rect.top, width: rect.width, height: rect.height, right: rect.right, bottom: rect.bottom },
  };
}

function positionFloating(el, anchor, prefer) {
  if (!el || !anchor) return;
  el.style.visibility = 'hidden';
  el.style.left = '0px';
  el.style.top = '0px';
  const r = el.getBoundingClientRect();
  let left, top;
  if (prefer === 'right') {
    left = anchor.right + 10;
    top = anchor.top - 8;
    if (left + r.width > window.innerWidth - 12) left = anchor.left - r.width - 10;
  } else {
    left = anchor.left + anchor.width / 2 - r.width / 2;
    top = anchor.top - r.height - 10;
  }
  if (left + r.width > window.innerWidth - 12) left = window.innerWidth - r.width - 12;
  if (left < 12) left = 12;
  if (top < 12) top = anchor.bottom + 10;
  if (top + r.height > window.innerHeight - 12) top = Math.max(12, window.innerHeight - r.height - 12);
  el.style.left = Math.round(left) + 'px';
  el.style.top = Math.round(top) + 'px';
  el.style.visibility = 'visible';
}

function renderSelectionBubble() {
  let el = document.getElementById('selection-bubble');
  if (!state.selectionBubble) {
    if (el) el.remove();
    return;
  }
  if (!el) {
    el = document.createElement('div');
    el.id = 'selection-bubble';
    el.className = 'selection-bubble';
    document.getElementById('bubble-root').appendChild(el);
  }
  const b = state.selectionBubble;
  el.innerHTML = `<div class="sel-pill">
    <button data-action="sel-ask">${esc(t('quickAsk'))}</button>
    <button data-action="sel-fork">${esc(t('toFork'))}</button>
    <button data-action="sel-copy">${esc(t('copy'))}</button>
    <button class="sel-close" data-action="sel-close" title="${esc(t('close'))}">×</button>
  </div>`;
  positionFloating(el, b.anchor, 'above');
}

function closeSelectionBubble() {
  state.selectionBubble = null;
  renderSelectionBubble();
}

function forkFromSelection() {
  const b = state.selectionBubble;
  if (!b) return;
  const info = {
    quote: b.quote,
    originType: b.targetType === 'message' ? 'message_quote' : 'lesson_quote',
    originRefId: b.targetId,
  };
  closeSelectionBubble();
  try { window.getSelection().removeAllRanges(); } catch (e) { /* ignore */ }
  openForkModal(state.activeNodeId, info);
}

function focusPanelAskInput() {
  requestAnimationFrame(() => {
    const inp = document.getElementById('panel-ask-input');
    if (!inp) return;
    inp.focus();
    try { inp.setSelectionRange(inp.value.length, inp.value.length); } catch (e) { /* ignore */ }
  });
}

function openQuickAskSideChat(info) {
  const src = info || {};
  const quote = String(src.quote || '').trim();
  if (quote) {
    state.panelQuote = {
      quote,
      prefix: src.prefix || '',
      suffix: src.suffix || '',
      occurrence: Number(src.occurrence) || 1,
      targetType: src.targetType || src.target_type || 'lesson',
      targetId: src.targetId || src.target_id || state.activeNodeId,
    };
  } else {
    state.panelQuote = null;
  }
  state.rightOpen = true;
  state.rightTab = 'quickasks';
  closeSelectionBubble();
  try { window.getSelection().removeAllRanges(); } catch (e) { /* ignore */ }
  rerenderStudyPreserveScroll();
  focusPanelAskInput();
}

/* ------------------------------------------------------------------------- */
/* Answer bubble (click highlighted mark)                                     */
/* ------------------------------------------------------------------------- */
function anchorRect(el) {
  const r = el.getBoundingClientRect();
  return { left: r.left, top: r.top, width: r.width, height: r.height, right: r.right, bottom: r.bottom };
}

function openAnswerBubbleFromMark(mark) {
  const ids = (mark.dataset.qaIds || '').split(',').filter(Boolean);
  if (!ids.length) return;
  state.answerBubble = { ids, anchor: anchorRect(mark) };
  renderAnswerBubble();
}

function closeAnswerBubble() {
  state.answerBubble = null;
  renderAnswerBubble();
}

function renderAnswerBubble() {
  let el = document.getElementById('answer-bubble');
  if (!state.answerBubble) {
    if (el) el.remove();
    return;
  }
  const b = state.answerBubble;
  const qas = (state.quickAsks || []).filter(q => b.ids.indexOf(q.id) >= 0);
  if (!qas.length) {
    state.answerBubble = null;
    if (el) el.remove();
    return;
  }
  if (!el) {
    el = document.createElement('div');
    el.id = 'answer-bubble';
    el.className = 'answer-bubble';
    document.getElementById('bubble-root').appendChild(el);
  }
  let html = `<div class="answer-bubble-head"><span>${esc(t('annotations'))} · ${qas.length}</span><div class="spacer"></div><button class="icon-btn" data-action="ans-close" title="${esc(t('close'))}">×</button></div>`;
  for (const qa of qas) {
    html += `<div class="answer-qa">
      ${qa.quote_text ? `<div class="qa-quote">“${esc(truncate(qa.quote_text, 120))}”</div>` : ''}
      <div class="qa-question">${esc(qa.question)}</div>
      <div class="md-content">${renderMarkdown(qa.answer_md || '', { courseId: state.activeCourseId })}</div>
      <div class="card-foot">
        ${qa.engine_used ? `<span class="engine-badge">${esc(qa.engine_used)}</span>` : ''}
        <div class="spacer"></div>
        <button class="btn small" data-action="ans-follow" data-qa-id="${esc(qa.id)}">${esc(t('continueAsk'))}</button>
        <button class="btn small" data-action="ans-fork" data-qa-id="${esc(qa.id)}">${esc(t('toFork'))}</button>
        <button class="btn small danger" data-action="ans-delete" data-qa-id="${esc(qa.id)}">${esc(t('delete'))}</button>
      </div>
    </div>`;
  }
  el.innerHTML = html;
  positionFloating(el, b.anchor, 'right');
}

function continueAskFromQA(qaId) {
  const qa = (state.quickAsks || []).find(q => q.id === qaId);
  if (!qa) return;
  closeAnswerBubble();
  openQuickAskSideChat({
    quote: qa.quote_text || '',
    prefix: qa.prefix_text || '',
    suffix: qa.suffix_text || '',
    occurrence: qa.occurrence || 1,
    targetType: qa.target_type || 'lesson',
    targetId: qa.target_id || state.activeNodeId,
  });
}

/* ------------------------------------------------------------------------- */
/* Streaming helpers                                                          */
/* ------------------------------------------------------------------------- */
const streamFrames = {};
function scheduleStreamUpdate(elementId, renderFn) {
  if (streamFrames[elementId]) return;
  streamFrames[elementId] = requestAnimationFrame(() => {
    delete streamFrames[elementId];
    const el = document.getElementById(elementId);
    if (el) el.innerHTML = renderFn();
  });
}

async function runQuickAsk(opts) {
  const nodeId = opts.nodeId || state.activeNodeId;
  try {
    await streamSSE(`/api/nodes/${encodeURIComponent(nodeId)}/quickasks/stream`, {
      question: opts.question,
      quote_text: opts.quote_text || '',
      prefix_text: opts.prefix_text || '',
      suffix_text: opts.suffix_text || '',
      occurrence: opts.occurrence || 1,
      target_type: opts.target_type || 'lesson',
      target_id: opts.target_id || nodeId,
    }, (ev) => {
      if (ev.type === 'delta') opts.onDelta && opts.onDelta(ev.delta || '', ev);
      else if (ev.type === 'reset') opts.onReset && opts.onReset(ev);
      else if (ev.type === 'done') opts.onDone && opts.onDone(ev);
      else if (ev.type === 'error') opts.onError && opts.onError(ev.error || t('requestFailed'));
    });
  } catch (err) {
    if (err && err.name !== 'AbortError') opts.onError && opts.onError(err.message);
  }
}

/* ------------------------------------------------------------------------- */
/* Lecture generation                                                         */
/* ------------------------------------------------------------------------- */
async function generateLecture(nodeId) {
  if (!nodeId || state.generatingNodeId) return;
  state.generatingNodeId = nodeId;
  state.generatingText = '';
  state.generatingEngine = '';
  state.generatingError = '';
  const ctrl = new AbortController();
  state.generatingAbort = ctrl;
  if (state.view === 'study' && state.activeNodeId === nodeId) rerenderStudyPreserveScroll();
  let gotError = false;
  try {
    await streamSSE(`/api/nodes/${encodeURIComponent(nodeId)}/generate/stream`, {}, (ev) => {
      if (ev.type === 'start') {
        if (ev.engine_label) state.generatingEngine = ev.engine_label;
        else if (ev.engine) state.generatingEngine = ev.engine;
      } else if (ev.type === 'reset') {
        state.generatingText = '';
        if (ev.engine) state.generatingEngine = ev.engine;
        scheduleGeneratingPreview();
      } else if (ev.type === 'delta') {
        state.generatingText += ev.delta || '';
        if (ev.engine) state.generatingEngine = ev.engine;
        scheduleGeneratingPreview();
      } else if (ev.type === 'error') {
        gotError = true;
        state.generatingError = ev.error || t('requestFailed');
      } else if (ev.type === 'done') {
        if (ev.content) state.generatingText = ev.content;
      }
    }, ctrl.signal);
  } catch (err) {
    if (err && err.name === 'AbortError') {
      // Cancelled by user; server restored previous status.
    } else {
      gotError = true;
      state.generatingError = err.message;
    }
  }
  state.generatingNodeId = '';
  state.generatingText = '';
  state.generatingAbort = null;
  await refreshCourseData();
  await reloadActiveNodeData();
  const stillActive = state.activeNodeId === nodeId;
  if (!stillActive) {
    // Still refresh UI for current node/course.
    renderTopBar();
    renderMain();
    return;
  }
  if (gotError) {
    toast(state.generatingError || t('requestFailed'), 'error');
  } else {
    toast(t('lectureDone'));
  }
  state.generatingError = '';
  rerenderStudyPreserveScroll();
  refreshRightPanel();
}

function scheduleGeneratingPreview() {
  if (state.view !== 'study' || state.activeNodeId !== state.generatingNodeId) return;
  scheduleStreamUpdate('lecture-content', () => renderMarkdown(state.generatingText, { courseId: state.activeCourseId }) + '<span class="cursor-blink">▍</span>');
}

function stopLectureGeneration() {
  if (state.generatingAbort) state.generatingAbort.abort();
}

/* ------------------------------------------------------------------------- */
/* Fork workspace actions                                                     */
/* ------------------------------------------------------------------------- */
function openForkModal(parentId, info = {}) {
  const parent = (state.nodes || []).find(n => n.id === parentId) || activeNode();
  state.modal = {
    type: 'fork',
    parentId: parentId || state.activeNodeId,
    parentTitle: parent ? parent.title : '',
    quote: info.quote || '',
    originType: info.originType || '',
    originRefId: info.originRefId || parentId || state.activeNodeId,
    defaultQuestion: info.question || '',
    error: '',
  };
  renderModal();
}

async function sendForkMessage(overrideText) {
  const nodeId = state.activeNodeId;
  const input = document.getElementById('fork-input');
  const text = String(overrideText != null ? overrideText : ((input && input.value) || state.forkDraft || '')).trim();
  if (!text || state.forkStreaming) return;
  state.forkDraft = '';
  if (input) input.value = '';
  state.forkStreaming = { text: '', engine: '', offline: false, error: '' };
  const ctrl = new AbortController();
  state.forkAbort = ctrl;
  // Reflect streaming state in UI (render messages + stop button).
  const messagesEl = document.getElementById('fork-messages');
  if (messagesEl) messagesEl.innerHTML = renderMessagesHTML();
  const composer = document.querySelector('.fork-composer');
  if (composer) {
    const tmp = document.createElement('div');
    tmp.innerHTML = renderForkWorkspace(activeNode(), (state.nodeDetail && state.nodeDetail.ancestors) || []);
    const newComposer = tmp.querySelector('.fork-composer');
    if (newComposer) composer.replaceWith(newComposer);
  }
  requestAnimationFrame(scrollForkToBottom);
  let finished = false;
  try {
    await streamSSE(`/api/nodes/${encodeURIComponent(nodeId)}/messages/stream`, { message: text }, (ev) => {
      if (nodeId !== state.activeNodeId) return;
      if (ev.type === 'user_message' && ev.message) {
        state.messages.push(ev.message);
        const mel = document.getElementById('fork-messages');
        if (mel) { mel.innerHTML = renderMessagesHTML(); applyHighlights(mel); }
        requestAnimationFrame(scrollForkToBottom);
      } else if (ev.type === 'reset') {
        if (state.forkStreaming) state.forkStreaming.text = '';
        if (ev.engine && state.forkStreaming) state.forkStreaming.engine = ev.engine;
        if (ev.offline && state.forkStreaming) state.forkStreaming.offline = true;
        scheduleForkStreamUpdate();
      } else if (ev.type === 'delta') {
        if (state.forkStreaming) {
          state.forkStreaming.text += ev.delta || '';
          if (ev.engine) state.forkStreaming.engine = ev.engine;
          if (ev.offline) state.forkStreaming.offline = true;
        }
        scheduleForkStreamUpdate();
        scrollForkToBottom();
      } else if (ev.type === 'done') {
        finished = true;
        state.messages = ev.messages || state.messages;
        state.forkStreaming = null;
        const mel = document.getElementById('fork-messages');
        if (mel) { mel.innerHTML = renderMessagesHTML(); applyHighlights(mel); }
        const comp = document.querySelector('.fork-composer');
        if (comp) {
          const tmp = document.createElement('div');
          tmp.innerHTML = renderForkWorkspace(activeNode(), (state.nodeDetail && state.nodeDetail.ancestors) || []);
          const nc = tmp.querySelector('.fork-composer');
          if (nc) comp.replaceWith(nc);
        }
        requestAnimationFrame(scrollForkToBottom);
      } else if (ev.type === 'error') {
        finished = true;
        if (state.forkStreaming) state.forkStreaming.error = ev.error || t('requestFailed');
        const mel = document.getElementById('fork-messages');
        if (mel) { mel.innerHTML = renderMessagesHTML(); applyHighlights(mel); }
      }
    }, ctrl.signal);
  } catch (err) {
    if (err && err.name === 'AbortError') {
      // aborted
    } else {
      toast(err.message, 'error');
    }
  }
  if (!finished) {
    state.forkStreaming = null;
    try {
      const msgs = await API.get(`/api/nodes/${encodeURIComponent(nodeId)}/messages`);
      if (nodeId === state.activeNodeId) state.messages = msgs || [];
    } catch (e) { /* ignore */ }
    if (nodeId === state.activeNodeId) {
      const mel = document.getElementById('fork-messages');
      if (mel) { mel.innerHTML = renderMessagesHTML(); applyHighlights(mel); }
      const comp = document.querySelector('.fork-composer');
      if (comp) {
        const tmp = document.createElement('div');
        tmp.innerHTML = renderForkWorkspace(activeNode(), (state.nodeDetail && state.nodeDetail.ancestors) || []);
        const nc = tmp.querySelector('.fork-composer');
        if (nc) comp.replaceWith(nc);
      }
    }
  }
  state.forkAbort = null;
}

function scheduleForkStreamUpdate() {
  if (!state.forkStreaming) return;
  scheduleStreamUpdate('fork-stream-content', () => {
    const st = state.forkStreaming;
    if (!st) return '';
    return st.text ? renderMarkdown(st.text, { courseId: state.activeCourseId }) : `<span class="muted">${esc(t('thinking'))}</span>`;
  });
}

async function createForkFromModal() {
  const m = state.modal;
  if (!m || m.type !== 'fork') return;
  const titleEl = document.getElementById('fork-title-input');
  const qEl = document.getElementById('fork-question-input');
  const title = String((titleEl && titleEl.value) || '').trim();
  const question = String((qEl && qEl.value) || '').trim();
  const btn = document.querySelector('[data-action="modal-primary"]');
  if (btn) btn.disabled = true;
  try {
    const res = await API.post(`/api/nodes/${encodeURIComponent(m.parentId)}/forks`, {
      title,
      quote_text: m.quote || '',
      origin_type: m.originType || '',
      origin_ref_id: m.originRefId || m.parentId,
    });
    const created = res && res.node;
    state.modal = null;
    renderModal();
    await refreshCourseData();
    state.view = 'study';
    localStorage.setItem('forklearn-view', 'study');
    await selectNode(created.id);
    toast(t('branchCreated'));
    if (question) {
      await sendForkMessage(question);
    }
  } catch (err) {
    if (btn) btn.disabled = false;
    if (state.modal && state.modal.type === 'fork') {
      state.modal.error = err.message;
      renderModal();
    } else {
      toast(err.message, 'error');
    }
  }
}

async function deleteFork(nodeId) {
  try {
    const detail = await API.get(`/api/nodes/${encodeURIComponent(nodeId)}`);
    const parentId = detail.node && detail.node.parent_id;
    await API.del(`/api/nodes/${encodeURIComponent(nodeId)}/fork`);
    await refreshCourseData();
    if (state.activeNodeId === nodeId) {
      state.activeNodeId = '';
      const fallback = (parentId && state.nodes.some(n => n.id === parentId)) ? parentId
        : ((state.nodes.find(n => n.kind === 'root') || state.nodes[0] || {}).id || '');
      if (fallback) await selectNode(fallback);
      else renderAll();
    } else {
      await reloadActiveNodeData();
      renderAll();
    }
    toast(t('branchDeleted'));
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ------------------------------------------------------------------------- */
/* QuickAsk panel actions                                                     */
/* ------------------------------------------------------------------------- */
function forkFromQA(qaId) {
  const qa = (state.quickAsks || []).find(q => q.id === qaId);
  if (!qa) return;
  closeAnswerBubble();
  closeSelectionBubble();
  openForkModal(state.activeNodeId, {
    quote: qa.quote_text || '',
    originType: qa.target_type === 'message' ? 'message_quote' : 'lesson_quote',
    originRefId: qa.target_id || state.activeNodeId,
    question: qa.question || '',
  });
}

async function deleteQuickAsk(qaId) {
  try {
    await API.del(`/api/quickasks/${encodeURIComponent(qaId)}`);
    state.quickAsks = (state.quickAsks || []).filter(q => q.id !== qaId);
    if (state.answerBubble) {
      state.answerBubble.ids = state.answerBubble.ids.filter(id => id !== qaId);
      if (!state.answerBubble.ids.length) state.answerBubble = null;
      else {
        const mark = findMarkForQA(state.answerBubble.ids[0]);
        if (mark) state.answerBubble.anchor = anchorRect(mark);
      }
    }
    refreshLectureContent();
    refreshRightPanel();
    renderAnswerBubble();
    toast(t('quickAskDeleted'));
  } catch (err) {
    toast(err.message, 'error');
  }
}

function locateQuickAsk(qaId) {
  const mark = findMarkForQA(qaId);
  if (!mark) {
    toast(t('noContentYet'), 'error');
    return;
  }
  mark.scrollIntoView({ behavior: 'smooth', block: 'center' });
  state.answerBubble = { ids: [qaId], anchor: anchorRect(mark) };
  renderAnswerBubble();
}

async function sendPanelAsk() {
  if (state.panelAsk && state.panelAsk.streaming) return;
  const input = document.getElementById('panel-ask-input');
  const question = String((input && input.value) || (state.panelAsk && state.panelAsk.question) || '').trim();
  if (!question) return;
  const nodeId = state.activeNodeId;
  const pq = state.panelQuote;
  state.panelQuote = null;
  state.panelAsk = { question, streaming: true, answer: '', engine: '', offline: false, error: '' };
  refreshRightPanel();
  await runQuickAsk({
    nodeId,
    question,
    quote_text: pq ? pq.quote || '' : '',
    prefix_text: pq ? pq.prefix || '' : '',
    suffix_text: pq ? pq.suffix || '' : '',
    occurrence: pq ? pq.occurrence || 1 : 1,
    target_type: pq ? pq.targetType || 'lesson' : 'lesson',
    target_id: pq ? pq.targetId || nodeId : nodeId,
    onDelta: (delta, ev) => {
      if (!state.panelAsk) return;
      state.panelAsk.answer += delta || '';
      if (ev.engine) state.panelAsk.engine = ev.engine;
      if (ev.offline) state.panelAsk.offline = true;
      scheduleStreamUpdate('panel-ask-answer', () => renderMarkdown(state.panelAsk ? state.panelAsk.answer : '', { courseId: state.activeCourseId }));
    },
    onReset: () => {
      if (!state.panelAsk) return;
      state.panelAsk.answer = '';
      scheduleStreamUpdate('panel-ask-answer', () => `<span class="muted">${esc(t('thinking'))}</span>`);
    },
    onDone: (ev) => {
      if (ev.quick_asks) state.quickAsks = ev.quick_asks;
      state.panelAsk = null;
      refreshLectureContent();
      refreshRightPanel();
      toast(t('quickAskSaved'));
    },
    onError: (msg) => {
      if (state.panelAsk) {
        state.panelAsk.streaming = false;
        state.panelAsk.error = msg;
      }
      refreshRightPanel();
    },
  });
}

/* ------------------------------------------------------------------------- */
/* Exercises                                                                  */
/* ------------------------------------------------------------------------- */
function readQuizFormFromDOM() {
  const countEl = document.getElementById('quiz-count');
  const typeEl = document.getElementById('quiz-type');
  const diffEl = document.getElementById('quiz-diff');
  const focusEl = document.getElementById('quiz-focus');
  const subEl = document.getElementById('quiz-subtree');
  if (countEl) state.quizForm.count = Number(countEl.value) || 3;
  if (typeEl) state.quizForm.type = typeEl.value || 'mixed';
  if (diffEl) state.quizForm.diff = diffEl.value || 'medium';
  if (focusEl) state.quizForm.focus = focusEl.value || '';
  if (subEl) state.quizForm.subtree = !!subEl.checked;
}

async function generateExercises(mode) {
  if (state.quizBusy) return;
  readQuizFormFromDOM();
  state.quizBusy = true;
  state.quizError = '';
  refreshRightPanel();
  const nodeId = state.activeNodeId;
  try {
    const res = await API.post(`/api/nodes/${encodeURIComponent(nodeId)}/exercises/generate`, {
      mode: mode === 'extract' ? 'extract' : 'generate',
      count: state.quizForm.count,
      q_type_pref: state.quizForm.type,
      difficulty: state.quizForm.diff,
      focus: state.quizForm.focus,
      include_subtree: state.quizForm.subtree,
    });
    state.quizBusy = false;
    if (nodeId === state.activeNodeId) {
      state.exercises = (res && res.exercises) || state.exercises;
      state.answers = {};
      await refreshCourseData();
      refreshRightPanel();
      const createdCount = res && res.created ? res.created.length : 0;
      if (mode === 'extract' && res && res.fallback_reason) {
        toast(res.fallback_reason);
      } else {
        toast(t('exercisesCreated', createdCount));
      }
    }
  } catch (err) {
    state.quizBusy = false;
    state.quizError = err.message;
    if (nodeId === state.activeNodeId) refreshRightPanel();
    toast(err.message, 'error');
  }
}

async function gradeExercise(exId) {
  if (state.gradingId) return;
  const ex = (state.exercises || []).find(e => e.id === exId);
  if (!ex) return;
  let answer = state.answers[exId];
  if (answer == null) answer = ex.user_answer || '';
  answer = String(answer).trim();
  if (!answer) {
    toast(t('answerPlaceholder'), 'error');
    return;
  }
  state.gradingId = exId;
  refreshRightPanel();
  try {
    const res = await API.post(`/api/exercises/${encodeURIComponent(exId)}/grade`, { answer });
    state.gradingId = '';
    if (res && res.exercise) {
      const idx = state.exercises.findIndex(e => e.id === exId);
      if (idx >= 0) state.exercises[idx] = res.exercise;
    }
    refreshRightPanel();
    toast(t('exerciseGraded'));
  } catch (err) {
    state.gradingId = '';
    refreshRightPanel();
    toast(err.message, 'error');
  }
}

async function deleteExercise(exId) {
  try {
    await API.del(`/api/exercises/${encodeURIComponent(exId)}`);
    state.exercises = (state.exercises || []).filter(e => e.id !== exId);
    delete state.answers[exId];
    await refreshCourseData();
    refreshRightPanel();
    toast(t('exerciseDeleted'));
  } catch (err) {
    toast(err.message, 'error');
  }
}

/* ------------------------------------------------------------------------- */
/* Status + courses + import                                                  */
/* ------------------------------------------------------------------------- */
async function updateStatus(status) {
  const node = activeNode();
  if (!node) return;
  try {
    const res = await API.patch(`/api/nodes/${encodeURIComponent(node.id)}/status`, { learn_status: status });
    if (res && res.node) {
      node.learn_status = res.node.learn_status;
      const inNodes = state.nodes.find(n => n.id === node.id);
      if (inNodes) inNodes.learn_status = res.node.learn_status;
      const inOutline = state.outline.find(n => n.id === node.id);
      if (inOutline) inOutline.learn_status = res.node.learn_status;
    } else {
      node.learn_status = status;
    }
    refreshOutlineAndHeader();
    toast(t('statusUpdated'));
  } catch (err) {
    toast(err.message, 'error');
  }
}

async function createCourseFromModal() {
  const titleEl = document.getElementById('new-course-title');
  const descEl = document.getElementById('new-course-desc');
  const title = String((titleEl && titleEl.value) || '').trim();
  const desc = String((descEl && descEl.value) || '').trim();
  if (!title) {
    state.modal.error = t('courseTitle');
    renderModal();
    return;
  }
  const btn = document.querySelector('[data-action="modal-primary"]');
  if (btn) btn.disabled = true;
  try {
    const res = await API.post('/api/courses', { title, description: desc });
    const course = res && res.course;
    const root = res && res.root_node;
    state.modal = null;
    renderModal();
    await loadCourses();
    if (course) {
      await selectCourse(course.id, root && root.id);
    }
    toast(t('courseCreated'));
  } catch (err) {
    if (btn) btn.disabled = false;
    if (state.modal) { state.modal.error = err.message; renderModal(); }
  }
}

async function submitImport() {
  const m = state.modal;
  if (!m || m.type !== 'import' || m.busy) return;
  const courseId = state.activeCourseId;
  if (!courseId) {
    m.error = t('noCourseYet');
    renderModal();
    return;
  }
  if (m.tab === 'upload') {
    if (!state.importFiles || !state.importFiles.length) {
      m.error = t('importNoFiles');
      renderModal();
      return;
    }
  } else {
    const contentEl = document.getElementById('import-paste-content');
    if (!contentEl || !contentEl.value.trim()) {
      m.error = t('importNoContent');
      renderModal();
      return;
    }
  }
  m.busy = true;
  m.error = '';
  m.progress = t('importing');
  renderModal();
  updateProgressBanner(t('importing'));
  try {
    let res;
    if (m.tab === 'upload') {
      const fd = new FormData();
      state.importFiles.forEach(f => fd.append('files', f, f.name));
      res = await API.upload(`/api/courses/${encodeURIComponent(courseId)}/import/upload`, fd);
    } else {
      const titleEl = document.getElementById('import-paste-title');
      const contentEl = document.getElementById('import-paste-content');
      res = await API.post(`/api/courses/${encodeURIComponent(courseId)}/import/paste`, {
        title: titleEl ? titleEl.value.trim() : '',
        content: contentEl ? contentEl.value : '',
      });
    }
    state.modal = null;
    state.importFiles = [];
    renderModal();
    hideProgressBanner();
    await loadCourses();
    const created = (res && res.created_nodes) || [];
    const firstId = created.length ? created[0].id : null;
    state.view = 'study';
    localStorage.setItem('forklearn-view', 'study');
    await selectCourse(courseId, firstId);
    toast(t('importSuccess') + (created.length ? ' · ' + created.length : ''));
  } catch (err) {
    hideProgressBanner();
    if (state.modal && state.modal.type === 'import') {
      state.modal.busy = false;
      state.modal.error = err.message;
      renderModal();
    } else {
      toast(err.message, 'error');
    }
  }
}

function updateProgressBanner(text) {
  const el = document.getElementById('progress-banner');
  if (!el) return;
  el.classList.remove('hidden');
  el.innerHTML = `<span class="spinner"></span><span>${esc(text)}</span>`;
}
function hideProgressBanner() {
  const el = document.getElementById('progress-banner');
  if (el) el.classList.add('hidden');
}

/* ------------------------------------------------------------------------- */
/* Search                                                                     */
/* ------------------------------------------------------------------------- */
function openSearch() {
  state.modal = { type: 'search', error: '' };
  state.search.query = '';
  state.search.hits = [];
  state.search.busy = false;
  renderModal();
  requestAnimationFrame(() => {
    const input = document.getElementById('search-input');
    if (input) input.focus();
  });
}

function scheduleSearch() {
  if (state.searchTimer) clearTimeout(state.searchTimer);
  state.searchTimer = setTimeout(runSearch, 180);
}

async function runSearch() {
  const q = String(state.search.query || '').trim();
  const resultsEl = document.getElementById('search-results');
  if (!q) {
    state.search.hits = [];
    if (resultsEl) resultsEl.innerHTML = `<div class="empty-hint">${esc(t('searchHint'))}</div>`;
    return;
  }
  state.search.busy = true;
  try {
    const params = new URLSearchParams();
    params.set('q', q);
    if (!state.search.allCourses && state.activeCourseId) params.set('course_id', state.activeCourseId);
    const hits = await API.get('/api/search?' + params.toString());
    state.search.hits = hits || [];
    state.search.busy = false;
    renderSearchResults();
  } catch (err) {
    state.search.busy = false;
    if (resultsEl) resultsEl.innerHTML = `<div class="error-text">${esc(err.message)}</div>`;
  }
}

function renderSearchResults() {
  const el = document.getElementById('search-results');
  if (!el) return;
  const hits = state.search.hits || [];
  if (!hits.length) {
    el.innerHTML = `<div class="empty-hint">${esc(t('searchNoResults'))}</div>`;
    return;
  }
  el.innerHTML = hits.map(h => `<button class="search-hit" data-action="search-hit" data-course-id="${esc(h.course_id)}" data-node-id="${esc(h.node_id)}">
    <span class="search-hit-title"><span class="kind-badge kind-${esc(h.kind)}">${esc(kindLabel(h.kind))}</span> ${esc(cleanTitle(h.title))}</span>
    <span class="search-hit-snippet">${esc(h.snippet || h.summary || '')}</span>
  </button>`).join('');
}

/* ------------------------------------------------------------------------- */
/* Modals                                                                     */
/* ------------------------------------------------------------------------- */
function closeModal() {
  if (state.modal && state.modal.busy) return;
  state.modal = null;
  renderModal();
}

function renderModal() {
  const root = document.getElementById('modal-root');
  if (!root) return;
  const m = state.modal;
  if (!m) {
    root.innerHTML = '';
    return;
  }
  let body = '';
  if (m.type === 'new-course') {
    body = `<div class="modal-card">
      <div class="modal-head"><h2 class="modal-title">${esc(t('createCourse'))}</h2><button class="icon-btn" data-action="modal-close">×</button></div>
      <div class="field"><label>${esc(t('courseTitle'))}</label><input id="new-course-title" type="text" placeholder="${esc(t('courseTitlePlaceholder'))}" autocomplete="off"></div>
      <div class="field"><label>${esc(t('courseDesc'))}</label><textarea id="new-course-desc" rows="3" placeholder="${esc(t('courseDescPlaceholder'))}"></textarea></div>
      ${m.error ? `<div class="error-text">${esc(m.error)}</div>` : ''}
      <div class="modal-actions">
        <button class="btn" data-action="modal-close">${esc(t('cancel'))}</button>
        <button class="btn primary" data-action="modal-primary">${esc(t('create'))}</button>
      </div>
    </div>`;
  } else if (m.type === 'import') {
    const courseTitle = state.course ? state.course.title : '';
    const filesHTML = (state.importFiles || []).length
      ? `<ul class="file-list">${state.importFiles.map(f => `<li>${esc(f.name)}</li>`).join('')}</ul>` : '';
    const tabBody = m.tab === 'upload'
      ? `<div class="file-drop">
          <div>${esc(t('chooseFiles'))}</div>
          <input id="import-file-input" type="file" multiple accept=".md,.markdown,.txt,.pdf,.docx,.doc,.pptx,.xlsx,.html,.htm,.epub,.rtf">
          <div id="file-list">${filesHTML}</div>
        </div>`
      : `<div class="field"><label>${esc(t('pasteTitle'))}</label><input id="import-paste-title" type="text" placeholder="${esc(t('pasteTitlePlaceholder'))}" autocomplete="off"></div>
         <div class="field"><label>${esc(t('pasteContent'))}</label><textarea id="import-paste-content" rows="10" placeholder="${esc(t('pasteContentPlaceholder'))}"></textarea></div>`;
    body = `<div class="modal-card wide">
      <div class="modal-head"><h2 class="modal-title">${esc(t('importTitle'))}${courseTitle ? ' · ' + esc(courseTitle) : ''}</h2><button class="icon-btn" data-action="modal-close" ${m.busy ? 'disabled' : ''}>×</button></div>
      <div class="tab-strip">
        <button class="${m.tab === 'upload' ? 'active' : ''}" data-action="modal-tab" data-tab="upload">${esc(t('uploadTab'))}</button>
        <button class="${m.tab === 'paste' ? 'active' : ''}" data-action="modal-tab" data-tab="paste">${esc(t('pasteTab'))}</button>
      </div>
      ${tabBody}
      ${m.error ? `<div class="error-text">${esc(m.error)}</div>` : ''}
      ${m.busy ? `<div class="muted small" style="display:flex;align-items:center;gap:6px;"><span class="spinner"></span>${esc(m.progress || t('importing'))}</div>` : ''}
      <div class="modal-actions">
        <button class="btn" data-action="modal-close" ${m.busy ? 'disabled' : ''}>${esc(t('cancel'))}</button>
        <button class="btn primary" data-action="modal-primary" ${m.busy ? 'disabled' : ''}>${m.busy ? esc(t('importing')) : esc(t('startImport'))}</button>
      </div>
    </div>`;
  } else if (m.type === 'fork') {
    body = `<div class="modal-card">
      <div class="modal-head"><h2 class="modal-title">${esc(t('forkTitle'))}</h2><button class="icon-btn" data-action="modal-close">×</button></div>
      ${m.quote ? `<div class="field"><label>${esc(t('forkQuote'))}</label><div class="fork-quote">${esc(m.quote)}</div></div>` : ''}
      <div class="field"><label>${esc(t('forkTitlePlaceholder'))}</label><input id="fork-title-input" type="text" placeholder="${esc(t('forkTitlePlaceholder'))}" autocomplete="off"></div>
      <div class="field"><label>${esc(t('forkQuestion'))}</label><textarea id="fork-question-input" rows="3" placeholder="${esc(t('forkQuestionPlaceholder'))}"></textarea></div>
      ${m.error ? `<div class="error-text">${esc(m.error)}</div>` : ''}
      <div class="modal-actions">
        <button class="btn" data-action="modal-close">${esc(t('cancel'))}</button>
        <button class="btn primary" data-action="modal-primary">${esc(t('createFork'))}</button>
      </div>
    </div>`;
  } else if (m.type === 'confirm') {
    body = `<div class="modal-card">
      <div class="modal-head"><h2 class="modal-title">${esc(m.title || '')}</h2><button class="icon-btn" data-action="modal-close">×</button></div>
      <div class="muted" style="line-height:1.6;">${esc(m.body || '')}</div>
      <div class="modal-actions">
        <button class="btn" data-action="modal-close">${esc(t('cancel'))}</button>
        <button class="btn ${m.danger ? 'danger' : 'primary'}" data-action="modal-confirm">${esc(m.confirmLabel || t('confirm'))}</button>
      </div>
    </div>`;
  } else if (m.type === 'search') {
    body = `<div class="modal-card wide">
      <div class="modal-head"><h2 class="modal-title">${esc(t('search'))}</h2><button class="icon-btn" data-action="modal-close">×</button></div>
      <div class="search-input-row">
        <input id="search-input" type="text" placeholder="${esc(t('searchPlaceholder'))}" value="${esc(state.search.query || '')}" autocomplete="off">
        <label class="checkbox-label"><input type="checkbox" id="search-all" ${state.search.allCourses ? 'checked' : ''}> ${esc(t('searchAllCourses'))}</label>
      </div>
      <div class="search-hits" id="search-results">${state.search.hits.length ? '' : `<div class="empty-hint">${esc(state.search.query ? t('searchNoResults') : t('searchHint'))}</div>`}</div>
    </div>`;
  }
  root.innerHTML = `<div class="modal-overlay">${body}</div>`;
  if (m.type === 'search' && state.search.hits.length) renderSearchResults();
  if (m.type === 'fork') {
    requestAnimationFrame(() => {
      const inp = document.getElementById('fork-title-input');
      if (inp) inp.focus();
    });
  }
  if (m.type === 'new-course') {
    requestAnimationFrame(() => {
      const inp = document.getElementById('new-course-title');
      if (inp) inp.focus();
    });
  }
}

function submitModal() {
  const m = state.modal;
  if (!m) return;
  if (m.type === 'new-course') createCourseFromModal();
  else if (m.type === 'import') submitImport();
  else if (m.type === 'fork') createForkFromModal();
}

async function confirmModal() {
  const m = state.modal;
  if (!m || m.type !== 'confirm') return;
  const fn = m.onConfirm;
  state.modal = null;
  renderModal();
  if (typeof fn === 'function') {
    try { await fn(); } catch (err) { toast(err.message, 'error'); }
  }
}

function openConfirm(title, body, confirmLabel, onConfirm, danger) {
  state.modal = { type: 'confirm', title, body, confirmLabel, onConfirm, danger: danger !== false };
  renderModal();
}

/* ------------------------------------------------------------------------- */
/* Engine selection                                                           */
/* ------------------------------------------------------------------------- */
async function selectEngineFromValue(value) {
  const sel = parseEngineValue(value);
  try {
    await API.post('/api/engines/select', sel);
    await loadEngines();
    renderTopBar();
    toast(t('engine') + ': ' + ((state.engines && state.engines.active_label) || ''));
  } catch (err) {
    toast(err.message, 'error');
    renderTopBar();
  }
}

/* ------------------------------------------------------------------------- */
/* Event handlers                                                             */
/* ------------------------------------------------------------------------- */
async function handleAction(action, el, e) {
  switch (action) {
    case 'set-view': {
      const v = el.dataset.view === 'study' ? 'study' : 'tree';
      if (state.view === v) return;
      state.view = v;
      localStorage.setItem('forklearn-view', v);
      closeSelectionBubble();
      closeAnswerBubble();
      if (v === 'tree') state.treeNeedsFit = true;
      renderTopBar();
      renderMain();
      break;
    }
    case 'toggle-theme': toggleTheme(); break;
    case 'toggle-language': await toggleLanguage(); break;
    case 'open-new-course':
      state.modal = { type: 'new-course', error: '' };
      renderModal();
      break;
    case 'open-import':
      if (!state.activeCourseId) { toast(t('noCourseYet'), 'error'); return; }
      state.importFiles = [];
      state.modal = { type: 'import', tab: state.importTab || 'upload', error: '', busy: false };
      renderModal();
      break;
    case 'open-search': openSearch(); break;
    case 'tree-mode-2d':
      state.tree3D = false;
      state.tree3DOrbit = false;
      state.tree3DDetailId = '';
      state.tree3DHoverId = '';
      if (window.ForkLearnTree3D) window.ForkLearnTree3D.stop();
      renderMain();
      break;
    case 'tree-mode-3d':
      state.tree3D = true;
      state.tree3DOrbit = false;
      state.tree3DDetailId = '';
      state.tree3DHoverId = '';
      if (window.ForkLearnTree3D) window.ForkLearnTree3D.enterMode();
      renderMain();
      break;
    case 'tree-orbit':
      if (state.tree3D && window.ForkLearnTree3D) window.ForkLearnTree3D.toggleOrbit();
      break;
    case 'tree-reset':
      if (state.tree3D && window.ForkLearnTree3D) window.ForkLearnTree3D.resetView();
      break;
    case 'tree-zoom-in':
      if (state.tree3D && window.ForkLearnTree3D) window.ForkLearnTree3D.zoomBy(1.15);
      break;
    case 'tree-zoom-out':
      if (state.tree3D && window.ForkLearnTree3D) window.ForkLearnTree3D.zoomBy(1 / 1.15);
      break;
    case 'tree-fit':
      if (state.tree3D && window.ForkLearnTree3D) { window.ForkLearnTree3D.fitView(); break; }
      fitTree();
      break;
    case 'tree-center':
      if (state.tree3D && window.ForkLearnTree3D) { window.ForkLearnTree3D.centerActive(); break; }
      centerTreeOnActive();
      break;
    case 'tree-orientation': {
      if (state.tree3D) break;
      state.treeOrientation = state.treeOrientation === 'vertical' ? 'horizontal' : 'vertical';
      localStorage.setItem('forklearn-tree-orientation', state.treeOrientation);
      state.treeNeedsFit = true;
      renderMain();
      break;
    }
    case 'tree-expand':
      state.treeCollapsed = new Set();
      if (state.tree3D && window.ForkLearnTree3D) { window.ForkLearnTree3D.refit(); break; }
      renderMain();
      fitTree();
      break;
    case 'tree-collapse':
      state.treeCollapsed = defaultCollapsedChapters(state.nodes);
      if (state.tree3D && window.ForkLearnTree3D) { window.ForkLearnTree3D.refit(); break; }
      renderMain();
      fitTree();
      break;
    case 'toggle-tree': {
      const id = el.dataset.nodeId;
      if (!id) return;
      if (state.treeCollapsed.has(id)) state.treeCollapsed.delete(id);
      else state.treeCollapsed.add(id);
      renderMain();
      break;
    }
    case 'toggle-outline-node': {
      const id = el.dataset.nodeId;
      if (!id) return;
      if (state.outlineCollapsed.has(id)) state.outlineCollapsed.delete(id);
      else state.outlineCollapsed.add(id);
      refreshOutlineAndHeader();
      break;
    }
    case 'outline-toggle-all': {
      if (hasAnyCollapsedOutline()) state.outlineCollapsed = new Set();
      else state.outlineCollapsed = defaultCollapsedChapters(state.nodes);
      refreshOutlineAndHeader();
      break;
    }
    case 'open-node': await openNode(el.dataset.nodeId); break;
    case 'toggle-outline':
      state.outlineOpen = !state.outlineOpen;
      rerenderStudyPreserveScroll();
      break;
    case 'toggle-right':
      state.rightOpen = !state.rightOpen;
      rerenderStudyPreserveScroll();
      break;
    case 'right-tab':
      state.rightTab = el.dataset.tab || 'quickasks';
      refreshRightPanel();
      break;
    case 'set-status': await updateStatus(el.dataset.status); break;
    case 'generate-lecture': await generateLecture(el.dataset.nodeId || state.activeNodeId); break;
    case 'new-fork': openForkModal(el.dataset.nodeId || state.activeNodeId); break;
    case 'delete-fork': {
      const nodeId = el.dataset.nodeId || state.activeNodeId;
      openConfirm(t('confirmDeleteForkTitle'), t('confirmDeleteForkBody'), t('confirm'), () => deleteFork(nodeId), true);
      break;
    }
    case 'jump-trunk':
    case 'jump-origin':
      await openNode(el.dataset.nodeId);
      break;
    case 'fork-send': await sendForkMessage(); break;
    case 'fork-stop':
      if (state.forkAbort) state.forkAbort.abort();
      break;
    case 'sel-ask': {
      if (!state.selectionBubble) return;
      openQuickAskSideChat(state.selectionBubble);
      break;
    }
    case 'sel-fork': forkFromSelection(); break;
    case 'sel-copy':
      if (state.selectionBubble) copyText(state.selectionBubble.quote);
      break;
    case 'sel-close': closeSelectionBubble(); break;
    case 'ans-close': closeAnswerBubble(); break;
    case 'ans-follow': continueAskFromQA(el.dataset.qaId); break;
    case 'ans-fork': forkFromQA(el.dataset.qaId); break;
    case 'ans-delete': await deleteQuickAsk(el.dataset.qaId); break;
    case 'qa-to-fork': forkFromQA(el.dataset.qaId); break;
    case 'delete-qa': await deleteQuickAsk(el.dataset.qaId); break;
    case 'locate-qa': locateQuickAsk(el.dataset.qaId); break;
    case 'panel-quote-clear':
      state.panelQuote = null;
      refreshRightPanel();
      focusPanelAskInput();
      break;
    case 'panel-ask-send': await sendPanelAsk(); break;
    case 'quiz-generate': await generateExercises('generate'); break;
    case 'quiz-extract': await generateExercises('extract'); break;
    case 'grade-exercise': await gradeExercise(el.dataset.exerciseId); break;
    case 'delete-exercise': {
      const exId = el.dataset.exerciseId;
      openConfirm(t('confirmDeleteExerciseTitle'), t('confirmDeleteExerciseBody'), t('confirm'), () => deleteExercise(exId), true);
      break;
    }
    case 'copy-code': {
      const block = el.closest('.code-block');
      const code = block ? block.querySelector('code') : null;
      if (code) copyText(code.textContent || '');
      break;
    }
    case 'modal-close':
      closeModal();
      break;
    case 'modal-primary':
      submitModal();
      break;
    case 'modal-confirm':
      await confirmModal();
      break;
    case 'modal-tab': {
      if (!state.modal) return;
      state.modal.tab = el.dataset.tab === 'paste' ? 'paste' : 'upload';
      state.modal.error = '';
      renderModal();
      break;
    }
    case 'search-hit':
      closeModal();
      state.view = 'study';
      localStorage.setItem('forklearn-view', 'study');
      if (el.dataset.courseId && el.dataset.courseId !== state.activeCourseId) {
        await selectCourse(el.dataset.courseId, el.dataset.nodeId);
      } else {
        await selectNode(el.dataset.nodeId);
      }
      break;
    default:
      break;
  }
}

function bindEvents() {
  document.addEventListener('click', (e) => {
    const tgt = e.target;
    if (tgt && tgt.classList && tgt.classList.contains('modal-overlay')) {
      closeModal();
      return;
    }
    const mark = tgt && tgt.closest ? tgt.closest('.qa-mark') : null;
    if (mark) {
      e.preventDefault();
      closeSelectionBubble();
      openAnswerBubbleFromMark(mark);
      return;
    }
    const actionEl = tgt && tgt.closest ? tgt.closest('[data-action]') : null;
    if (actionEl) {
      const action = actionEl.dataset.action;
      const maybePromise = handleAction(action, actionEl, e);
      if (maybePromise && typeof maybePromise.catch === 'function') {
        maybePromise.catch(err => toast(err.message || String(err), 'error'));
      }
      return;
    }
    const inSelection = tgt && tgt.closest ? tgt.closest('.selection-bubble') : null;
    const inAnswer = tgt && tgt.closest ? tgt.closest('.answer-bubble') : null;
    if (!inSelection) closeSelectionBubble();
    if (!inAnswer) closeAnswerBubble();
  });

  document.addEventListener('change', async (e) => {
    const tgt = e.target;
    if (!tgt) return;
    if (tgt.id === 'course-select') {
      const v = tgt.value;
      if (v && v !== state.activeCourseId) {
        closeSelectionBubble();
        closeAnswerBubble();
        await selectCourse(v, null);
      }
      return;
    }
    if (tgt.id === 'engine-select') {
      await selectEngineFromValue(tgt.value);
      return;
    }
    if (tgt.id === 'quiz-count') { state.quizForm.count = Number(tgt.value) || 3; return; }
    if (tgt.id === 'quiz-type') { state.quizForm.type = tgt.value || 'mixed'; return; }
    if (tgt.id === 'quiz-diff') { state.quizForm.diff = tgt.value || 'medium'; return; }
    if (tgt.id === 'quiz-subtree') { state.quizForm.subtree = !!tgt.checked; return; }
    if (tgt.id === 'import-file-input') {
      state.importFiles = Array.from(tgt.files || []);
      const listEl = document.getElementById('file-list');
      if (listEl) {
        listEl.innerHTML = state.importFiles.length
          ? `<ul class="file-list">${state.importFiles.map(f => `<li>${esc(f.name)}</li>`).join('')}</ul>` : '';
      }
      return;
    }
    if (tgt.id === 'search-all') {
      state.search.allCourses = !!tgt.checked;
      runSearch();
      return;
    }
    if (tgt.dataset && tgt.dataset.exerciseOption) {
      const exId = tgt.dataset.exerciseOption;
      state.answers[exId] = tgt.value;
      const list = tgt.closest('.option-list');
      if (list) {
        list.querySelectorAll('.option-row').forEach(row => {
          const input = row.querySelector('input[type="radio"]');
          row.classList.toggle('selected', !!(input && input.checked));
        });
      }
      return;
    }
  });

  document.addEventListener('input', (e) => {
    const tgt = e.target;
    if (!tgt) return;
    if (tgt.id === 'panel-ask-input') {
      if (state.panelAsk) state.panelAsk.question = tgt.value;
      return;
    }
    if (tgt.id === 'fork-input') { state.forkDraft = tgt.value; return; }
    if (tgt.id === 'quiz-focus') { state.quizForm.focus = tgt.value; return; }
    if (tgt.dataset && tgt.dataset.exerciseAnswer) {
      state.answers[tgt.dataset.exerciseAnswer] = tgt.value;
      return;
    }
    if (tgt.id === 'search-input') {
      state.search.query = tgt.value;
      scheduleSearch();
      return;
    }
  });

  document.addEventListener('keydown', (e) => {
    const tgt = e.target;
    const mod = e.ctrlKey || e.metaKey;
    if (mod && (e.key === 'k' || e.key === 'K')) {
      e.preventDefault();
      if (state.modal && state.modal.type === 'search') {
        const inp = document.getElementById('search-input');
        if (inp) { inp.focus(); inp.select(); }
      } else {
        openSearch();
      }
      return;
    }
    if (e.key === 'Escape') {
      if (state.modal) {
        if (state.modal.type === 'import' && state.modal.busy) return;
        closeModal();
      } else if (state.answerBubble) {
        closeAnswerBubble();
      } else if (state.selectionBubble) {
        closeSelectionBubble();
      }
      return;
    }
    if (!tgt || !tgt.id) return;
    if (tgt.id === 'panel-ask-input' && e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      sendPanelAsk();
      return;
    }
    if (tgt.id === 'fork-input' && e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      sendForkMessage();
      return;
    }
  });

  document.addEventListener('mouseup', (e) => {
    const tgt = e.target;
    if (tgt && tgt.closest && tgt.closest('.selection-bubble, .answer-bubble, .modal-overlay')) return;
    if (state.view !== 'study' || state.modal) return;
    setTimeout(() => {
      if (state.view !== 'study' || state.modal) return;
      const sel = window.getSelection();
      if (!sel || sel.isCollapsed) return;
      const info = captureSelection();
      if (!info) return;
      state.selectionBubble = info;
      renderSelectionBubble();
    }, 0);
  });

  window.addEventListener('katex-ready', () => {
    if (!window.katex) return;
    if (state.view === 'study') {
      rerenderStudyPreserveScroll();
      refreshRightPanel();
    }
    if (state.selectionBubble) renderSelectionBubble();
    if (state.answerBubble) renderAnswerBubble();
  });
}

/* ------------------------------------------------------------------------- */
/* Boot                                                                       */
/* ------------------------------------------------------------------------- */
async function boot() {
  applyTheme();
  bindEvents();
  try {
    const settings = await API.get('/api/settings');
    state.language = (settings && settings.language) || 'zh-CN';
  } catch (err) {
    state.language = 'zh-CN';
  }
  document.documentElement.lang = state.language;
  await loadEngines();
  await loadCourses();
  if (state.activeCourseId) {
    await selectCourse(state.activeCourseId, null, { skipRender: true });
  }
  renderAll();
}

boot();
