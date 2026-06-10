const API_BASE = '/api';
const SHARE_HASH_PREFIX = 'state=';
const SHORT_LINK_PATH_MARKER = '/z/';
const LAYOUT_STORAGE_KEY = 'comp-exe-layout-v1';
const MOBILE_PANE_STORAGE_KEY = 'comp-exe-mobile-pane-v1';
const ASM_FILTER_STORAGE_KEY = 'comp-exe-asm-filters-v2';
const MIN_PANE_PERCENT = 16;
const KEYBOARD_LAYOUT_STEP = 2;
const MOBILE_PANES = Object.freeze(['source', 'assembly', 'output']);

const DEFAULT_ASM_FILTERS = Object.freeze({
  directives: true,
  comments: true,
  labels: false,
  metadata: true,
  blank: true
});

const LifecycleState = Object.freeze({
  IDLE: 'idle',
  COMPILING: 'compiling',
  RUNNING: 'running',
  SUCCESS: 'success',
  FAILURE: 'failure',
  TIMEOUT: 'timeout',
  CANCELED: 'canceled'
});

const ACTIONS = Object.freeze({
  asm: {
    workingState: LifecycleState.COMPILING,
    buttonId: 'compile-btn',
    statusId: 'asm-badge-status',
    cacheId: 'asm-badge-cache',
    durationId: 'asm-badge-duration',
    idleButtonLabel: 'Compile',
    workingButtonLabel: 'Compiling...',
    defaultOutput: '; Press Compile to see assembly.',
    workingOutput: 'Compiling...',
    timeoutOutput: '; Compile timed out.',
    failureFallback: 'Compilation failed.'
  },
  exec: {
    workingState: LifecycleState.RUNNING,
    buttonId: 'run-btn',
    statusId: 'exec-badge-status',
    cacheId: 'exec-badge-cache',
    durationId: 'exec-badge-duration',
    idleButtonLabel: 'Run',
    workingButtonLabel: 'Running...',
    defaultOutput: '; Press Run to execute.',
    workingOutput: 'Running...',
    timeoutOutput: '; Run timed out.',
    failureFallback: 'Execution failed.'
  }
});

const DEFAULT_LAYOUT = Object.freeze({
  left: 33.34,
  middle: 33.33,
  right: 33.33
});

let compilers = [];
let compilerById = {};
let srcEditor;
let asmEditor;
let outEditor;
let shareSyncTimer = null;
let editorLayoutFrame = 0;
let layoutState = loadLayoutState();
let mobilePane = loadMobilePane();
let asmFilters = loadAsmFilters();
let shareResolveMessage = '';

const asmMappingState = {
  sourceToAsm: new Map(),
  asmToSource: new Map(),
  sourceDecorationIDs: [],
  asmDecorationIDs: []
};

const colorMappingState = {
  sourceDecorationIDs: [],
  asmDecorationIDs: []
};

const actionState = {
  asm: createActionState(ACTIONS.asm.defaultOutput),
  exec: createActionState(ACTIONS.exec.defaultOutput)
};

const dom = {
  langSelect: document.getElementById('lang-select'),
  optionsInput: document.getElementById('options-input'),
  sourceTabLabel: document.getElementById('source-tab-label'),
  asmTabLabel: document.getElementById('asm-tab-label'),
  compileBtn: document.getElementById('compile-btn'),
  runBtn: document.getElementById('run-btn'),
  resetLayoutBtn: document.getElementById('reset-layout-btn'),
  paneLayout: document.getElementById('pane-layout'),
  splitterLeft: document.getElementById('splitter-left'),
  splitterRight: document.getElementById('splitter-right'),
  mobileTabs: document.getElementById('mobile-tabs'),
  mobileTabSource: document.getElementById('mobile-tab-source'),
  mobileTabAssembly: document.getElementById('mobile-tab-assembly'),
  mobileTabOutput: document.getElementById('mobile-tab-output'),
  mobileTabAssemblyBadge: document.getElementById('mobile-tab-assembly-badge'),
  mobileTabOutputBadge: document.getElementById('mobile-tab-output-badge'),
  filterDirectives: document.getElementById('asm-filter-directives'),
  filterComments: document.getElementById('asm-filter-comments'),
  filterLabels: document.getElementById('asm-filter-labels'),
  filterMetadata: document.getElementById('asm-filter-metadata'),
  filterBlank: document.getElementById('asm-filter-blank')
};

const editorOpts = {
  fontSize: 14,
  lineNumbers: 'on',
  minimap: { enabled: false },
  fontFamily: "'JetBrains Mono', 'Fira Code', Consolas, monospace",
  scrollBeyondLastLine: false,
  automaticLayout: false,
  padding: { top: 12 }
};

const readonlyOpts = { ...editorOpts, readOnly: true, domReadOnly: true };

require.config({ paths: { vs: 'https://cdnjs.cloudflare.com/ajax/libs/monaco-editor/0.45.0/min/vs' } });

let asmLanguageRegistered = false;

function registerEditorLanguagesAndTheme() {
  if (asmLanguageRegistered) return;
  asmLanguageRegistered = true;

  monaco.languages.register({ id: 'godbolt-asm' });
  monaco.languages.setMonarchTokensProvider('godbolt-asm', {
    tokenizer: {
      root: [
        [/[#;].*$/, 'comment'],
        [/\/\/.*$/, 'comment'],
        [/^(\s*[A-Za-z_.$][\w.$@]*:)(\s+)([A-Za-z][A-Za-z0-9.]+)/, ['asm.label', '', 'asm.opcode']],
        [/^\s*[A-Za-z_.$][\w.$@]*:/, 'asm.label'],
        [/^\s+[A-Za-z][A-Za-z0-9.]+/, 'asm.opcode'],
        [/\.(?:[A-Za-z_][\w.]*)/, 'asm.directive'],
        [/%?(?:r(?:1[0-5]|[0-9])(?:b|w|d)?|(?:r|e)?(?:ax|bx|cx|dx|si|di|bp|sp)|[abcd][lh]|(?:si|di|bp|sp)l|rip|eip|xmm\d+|ymm\d+|zmm\d+)\b/i, 'asm.register'],
        [/\b(?:byte|word|dword|qword|ptr|offset|global|type)\b/i, 'asm.keyword'],
        [/0x[0-9a-f]+|\b\d+\b/i, 'number'],
        [/\b(?:mov|lea|push|pop|call|ret|cmp|test|add|sub|imul|idiv|mul|div|and|or|xor|shl|shr|sar|sal|jmp|j\w+|cmov\w+|set\w+|nop|int3|v\w+|adc|sbb|inc|dec|neg|not|ucomi\w*|cvt\w*|mov\w*|ld\w*|st\w*)\b/i, 'asm.opcode'],
        [/\b(?:call|jmp|je|jne|jg|jge|jl|jle|ja|jae|jb|jbe|jz|jnz|js|jns|jo|jno)\s+([A-Za-z_.$][\w.$@()<>:,\s*&]*)/, ['asm.opcode']],
      ]
    }
  });

  monaco.editor.defineTheme('fake-godbolt-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      { token: 'asm.label', foreground: 'f472b6', fontStyle: 'bold' },
      { token: 'asm.directive', foreground: '7dd3fc' },
      { token: 'asm.register', foreground: '34d399' },
      { token: 'asm.keyword', foreground: '93c5fd' },
      { token: 'asm.opcode', foreground: 'fbbf24', fontStyle: 'bold' },
      { token: 'number', foreground: 'c4b5fd' }
    ],
    colors: {}
  });
}

function createActionState(defaultOutput) {
  return {
    status: LifecycleState.IDLE,
    cached: false,
    durationMs: null,
    output: defaultOutput,
    asmLines: null,
    stderrText: '',
    controller: null,
    requestId: 0
  };
}

function clamp(value, minValue, maxValue) {
  return Math.min(maxValue, Math.max(minValue, value));
}

function normalizeLayout(layout) {
  const left = Number(layout.left);
  const middle = Number(layout.middle);
  const right = Number(layout.right);

  if (!Number.isFinite(left) || !Number.isFinite(middle) || !Number.isFinite(right)) {
    return { ...DEFAULT_LAYOUT };
  }

  const total = left + middle + right;
  if (total <= 0) {
    return { ...DEFAULT_LAYOUT };
  }

  const normalized = {
    left: (left / total) * 100,
    middle: (middle / total) * 100,
    right: (right / total) * 100
  };

  if (
    normalized.left < MIN_PANE_PERCENT ||
    normalized.middle < MIN_PANE_PERCENT ||
    normalized.right < MIN_PANE_PERCENT
  ) {
    return { ...DEFAULT_LAYOUT };
  }

  return normalized;
}

function loadLayoutState() {
  try {
    const raw = localStorage.getItem(LAYOUT_STORAGE_KEY);
    if (!raw) return { ...DEFAULT_LAYOUT };
    const parsed = JSON.parse(raw);
    return normalizeLayout(parsed);
  } catch {
    return { ...DEFAULT_LAYOUT };
  }
}

function saveLayoutState() {
  localStorage.setItem(LAYOUT_STORAGE_KEY, JSON.stringify(layoutState));
}

function clearStoredState(key) {
  try {
    localStorage.removeItem(key);
  } catch {
    // Ignore storage cleanup failures.
  }
}

function loadMobilePane() {
  try {
    const saved = localStorage.getItem(MOBILE_PANE_STORAGE_KEY);
    if (saved && MOBILE_PANES.includes(saved)) return saved;
  } catch {
    // Ignore storage read failures.
  }
  return 'source';
}

function saveMobilePane() {
  try {
    localStorage.setItem(MOBILE_PANE_STORAGE_KEY, mobilePane);
  } catch {
    // Ignore storage write failures.
  }
}

function normalizeAsmFilters(raw) {
  if (!raw || typeof raw !== 'object') {
    return { ...DEFAULT_ASM_FILTERS };
  }

  return {
    directives: typeof raw.directives === 'boolean' ? raw.directives : DEFAULT_ASM_FILTERS.directives,
    comments: typeof raw.comments === 'boolean' ? raw.comments : DEFAULT_ASM_FILTERS.comments,
    labels: typeof raw.labels === 'boolean' ? raw.labels : DEFAULT_ASM_FILTERS.labels,
    metadata: typeof raw.metadata === 'boolean' ? raw.metadata : DEFAULT_ASM_FILTERS.metadata,
    blank: typeof raw.blank === 'boolean' ? raw.blank : DEFAULT_ASM_FILTERS.blank
  };
}

function loadAsmFilters() {
  try {
    const raw = localStorage.getItem(ASM_FILTER_STORAGE_KEY);
    if (!raw) return { ...DEFAULT_ASM_FILTERS };
    return normalizeAsmFilters(JSON.parse(raw));
  } catch {
    return { ...DEFAULT_ASM_FILTERS };
  }
}

function saveAsmFilters() {
  try {
    localStorage.setItem(ASM_FILTER_STORAGE_KEY, JSON.stringify(asmFilters));
  } catch {
    // Ignore storage write failures.
  }
}

function queueEditorLayout() {
  if (editorLayoutFrame !== 0) return;
  editorLayoutFrame = window.requestAnimationFrame(() => {
    editorLayoutFrame = 0;
    if (srcEditor) srcEditor.layout();
    if (asmEditor) asmEditor.layout();
    if (outEditor) outEditor.layout();
  });
}

function applyLayoutState() {
  dom.paneLayout.style.setProperty('--pane-left', `${layoutState.left.toFixed(4)}%`);
  dom.paneLayout.style.setProperty('--pane-middle', `${layoutState.middle.toFixed(4)}%`);
  dom.paneLayout.style.setProperty('--pane-right', `${layoutState.right.toFixed(4)}%`);
  queueEditorLayout();
}

function applySplitterDelta(splitter, startLayout, deltaPercent, persist) {
  if (splitter === 'left') {
    const right = startLayout.right;
    const maxLeft = 100 - right - MIN_PANE_PERCENT;
    const left = clamp(startLayout.left + deltaPercent, MIN_PANE_PERCENT, maxLeft);
    const middle = 100 - right - left;
    layoutState = { left, middle, right };
  } else {
    const left = startLayout.left;
    const maxMiddle = 100 - left - MIN_PANE_PERCENT;
    const middle = clamp(startLayout.middle + deltaPercent, MIN_PANE_PERCENT, maxMiddle);
    const right = 100 - left - middle;
    layoutState = { left, middle, right };
  }

  applyLayoutState();
  if (persist) saveLayoutState();
}

function beginSplitterDrag(splitter, startX, moveEventName, stopEventNames, readClientX, cleanup) {
  const width = dom.paneLayout.getBoundingClientRect().width;
  if (!width) return;

  const startLayout = { ...layoutState };

  const handleMove = (event) => {
    const currentX = readClientX(event);
    const deltaPercent = ((currentX - startX) / width) * 100;
    applySplitterDelta(splitter, startLayout, deltaPercent, false);
  };

  const handleStop = () => {
    window.removeEventListener(moveEventName, handleMove);
    for (const eventName of stopEventNames) {
      window.removeEventListener(eventName, handleStop);
    }
    dom.splitterLeft.classList.remove('is-dragging');
    dom.splitterRight.classList.remove('is-dragging');
    saveLayoutState();
    if (typeof cleanup === 'function') cleanup();
  };

  window.addEventListener(moveEventName, handleMove);
  for (const eventName of stopEventNames) {
    window.addEventListener(eventName, handleStop);
  }
}

function handlePointerDragStart(event, splitter, element) {
  if (event.pointerType === 'mouse' && event.button !== 0) return;
  event.preventDefault();
  element.classList.add('is-dragging');
  if (typeof element.setPointerCapture === 'function') {
    element.setPointerCapture(event.pointerId);
  }

  beginSplitterDrag(
    splitter,
    event.clientX,
    'pointermove',
    ['pointerup', 'pointercancel'],
    (moveEvent) => moveEvent.clientX,
    () => {
      if (typeof element.releasePointerCapture === 'function') {
        try {
          element.releasePointerCapture(event.pointerId);
        } catch {
          // Ignore pointer capture cleanup failures.
        }
      }
    }
  );
}

function handleMouseDragStart(event, splitter, element) {
  if (event.button !== 0) return;
  event.preventDefault();
  element.classList.add('is-dragging');
  beginSplitterDrag(
    splitter,
    event.clientX,
    'mousemove',
    ['mouseup'],
    (moveEvent) => moveEvent.clientX
  );
}

function handleSplitterKeyDown(event, splitter) {
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
  event.preventDefault();
  const step = (event.shiftKey ? KEYBOARD_LAYOUT_STEP * 2 : KEYBOARD_LAYOUT_STEP) * (event.key === 'ArrowLeft' ? -1 : 1);
  applySplitterDelta(splitter, { ...layoutState }, step, true);
}

function setupLayoutControls() {
  applyLayoutState();

  const supportsPointer = typeof window.PointerEvent !== 'undefined';
  if (supportsPointer) {
    dom.splitterLeft.addEventListener('pointerdown', (event) => handlePointerDragStart(event, 'left', dom.splitterLeft));
    dom.splitterRight.addEventListener('pointerdown', (event) => handlePointerDragStart(event, 'right', dom.splitterRight));
  } else {
    dom.splitterLeft.addEventListener('mousedown', (event) => handleMouseDragStart(event, 'left', dom.splitterLeft));
    dom.splitterRight.addEventListener('mousedown', (event) => handleMouseDragStart(event, 'right', dom.splitterRight));
  }

  dom.splitterLeft.addEventListener('keydown', (event) => handleSplitterKeyDown(event, 'left'));
  dom.splitterRight.addEventListener('keydown', (event) => handleSplitterKeyDown(event, 'right'));

  dom.resetLayoutBtn.addEventListener('click', resetWorkspace);

  window.addEventListener('resize', queueEditorLayout);
}

function mobileBadgeStateClass(state) {
  switch (state) {
    case LifecycleState.COMPILING:
    case LifecycleState.RUNNING:
      return 'state-working';
    case LifecycleState.SUCCESS:
      return 'state-success';
    case LifecycleState.FAILURE:
      return 'state-failure';
    case LifecycleState.TIMEOUT:
      return 'state-timeout';
    case LifecycleState.CANCELED:
      return 'state-canceled';
    case LifecycleState.IDLE:
    default:
      return '';
  }
}

function renderMobileBadges() {
  if (!dom.mobileTabAssemblyBadge || !dom.mobileTabOutputBadge) return;

  const applyBadge = (element, state) => {
    const nextText = badgeStateText(state);
    element.textContent = nextText;
    element.classList.remove('state-working', 'state-success', 'state-failure', 'state-timeout', 'state-canceled');
    const className = mobileBadgeStateClass(state);
    if (className) element.classList.add(className);
  };

  applyBadge(dom.mobileTabAssemblyBadge, actionState.asm.status);
  applyBadge(dom.mobileTabOutputBadge, actionState.exec.status);
}

function setActiveMobilePane(pane) {
  if (!MOBILE_PANES.includes(pane)) return;
  mobilePane = pane;
  saveMobilePane();

  if (dom.paneLayout) {
    dom.paneLayout.setAttribute('data-mobile-pane', pane);
  }

  const tabs = [dom.mobileTabSource, dom.mobileTabAssembly, dom.mobileTabOutput];
  for (const tab of tabs) {
    if (!tab) continue;
    const isActive = tab.dataset.pane === pane;
    tab.classList.toggle('is-active', isActive);
    tab.setAttribute('aria-selected', isActive ? 'true' : 'false');
  }

  queueEditorLayout();
}

function setupMobileTabs() {
  if (!dom.mobileTabs) return;

  const tabs = [dom.mobileTabSource, dom.mobileTabAssembly, dom.mobileTabOutput];
  for (const tab of tabs) {
    if (!tab) continue;
    tab.addEventListener('click', () => {
      setActiveMobilePane(tab.dataset.pane);
    });
  }

  setActiveMobilePane(mobilePane);
  renderMobileBadges();
}

function syncAsmFilterControls() {
  if (dom.filterDirectives) dom.filterDirectives.setAttribute('aria-pressed', String(asmFilters.directives));
  if (dom.filterComments) dom.filterComments.setAttribute('aria-pressed', String(asmFilters.comments));
  if (dom.filterLabels) dom.filterLabels.setAttribute('aria-pressed', String(asmFilters.labels));
  if (dom.filterMetadata) dom.filterMetadata.setAttribute('aria-pressed', String(asmFilters.metadata));
  if (dom.filterBlank) dom.filterBlank.setAttribute('aria-pressed', String(asmFilters.blank));
}

function readAsmFiltersFromControls() {
  asmFilters = {
    directives: dom.filterDirectives ? dom.filterDirectives.getAttribute('aria-pressed') === 'true' : true,
    comments: dom.filterComments ? dom.filterComments.getAttribute('aria-pressed') === 'true' : true,
    labels: dom.filterLabels ? dom.filterLabels.getAttribute('aria-pressed') === 'true' : true,
    metadata: dom.filterMetadata ? dom.filterMetadata.getAttribute('aria-pressed') === 'true' : true,
    blank: dom.filterBlank ? dom.filterBlank.getAttribute('aria-pressed') === 'true' : true
  };
  saveAsmFilters();
}

function setupAsmFilterControls() {
  syncAsmFilterControls();

  const controls = [
    dom.filterDirectives,
    dom.filterComments,
    dom.filterLabels,
    dom.filterMetadata,
    dom.filterBlank
  ];

  for (const control of controls) {
    if (!control) continue;
    control.addEventListener('click', () => {
      const pressed = control.getAttribute('aria-pressed') === 'true';
      control.setAttribute('aria-pressed', String(!pressed));
      readAsmFiltersFromControls();
      renderAction('asm');
      scheduleShareHashSync();
    });
  }
}

function clearAsmHoverDecorations() {
  if (srcEditor) {
    asmMappingState.sourceDecorationIDs = srcEditor.deltaDecorations(asmMappingState.sourceDecorationIDs, []);
  }
  if (asmEditor) {
    asmMappingState.asmDecorationIDs = asmEditor.deltaDecorations(asmMappingState.asmDecorationIDs, []);
  }
}

function highlightAsmMapping(sourceLine) {
  if (!srcEditor || !asmEditor) return;
  if (!Number.isInteger(sourceLine) || sourceLine <= 0) {
    clearAsmHoverDecorations();
    return;
  }

  const linkedAsmLines = asmMappingState.sourceToAsm.get(sourceLine) || [];
  if (linkedAsmLines.length === 0) {
    clearAsmHoverDecorations();
    return;
  }

  asmMappingState.sourceDecorationIDs = srcEditor.deltaDecorations(asmMappingState.sourceDecorationIDs, [
    {
      range: new monaco.Range(sourceLine, 1, sourceLine, 1),
      options: {
        isWholeLine: true,
        className: 'linked-source-line'
      }
    }
  ]);

  asmMappingState.asmDecorationIDs = asmEditor.deltaDecorations(
    asmMappingState.asmDecorationIDs,
    linkedAsmLines.map((lineNumber) => ({
      range: new monaco.Range(lineNumber, 1, lineNumber, 1),
      options: {
        isWholeLine: true,
        className: 'linked-asm-line'
      }
    }))
  );
}

function setupAsmMappingInteractions() {
  if (!srcEditor || !asmEditor) return;

  srcEditor.onMouseMove((event) => {
    if (!event.target || !event.target.position) {
      clearAsmHoverDecorations();
      return;
    }
    highlightAsmMapping(event.target.position.lineNumber);
  });

  asmEditor.onMouseMove((event) => {
    if (!event.target || !event.target.position) {
      clearAsmHoverDecorations();
      return;
    }
    highlightAsmMapping(asmMappingState.asmToSource.get(event.target.position.lineNumber) || 0);
  });

  srcEditor.onMouseLeave(() => clearAsmHoverDecorations());
  asmEditor.onMouseLeave(() => clearAsmHoverDecorations());
}

function normalizeAsmLines(lines) {
  if (!Array.isArray(lines)) return [];
  return lines
    .filter((line) => line && typeof line === 'object')
    .map((line) => {
      const source = line.source && Number.isInteger(line.source.line) && line.source.line > 0
        ? {
          line: line.source.line,
          file: typeof line.source.file === 'string' ? line.source.file : ''
        }
        : null;

      return {
        text: typeof line.text === 'string' ? line.text : '',
        kind: typeof line.kind === 'string' ? line.kind : 'instruction',
        source
      };
    });
}

function basenamePath(pathValue) {
  if (typeof pathValue !== 'string' || pathValue === '') return '';
  const normalized = pathValue.replace(/\\/g, '/');
  const parts = normalized.split('/');
  return parts[parts.length - 1] || '';
}

function detectPrimarySourceFile(lines) {
  const counts = new Map();
  const preferredOrder = ['main.cpp', 'main.c', 'main.swift', 'Main.kt', 'Main.java', 'main.m', 'main.mm'];

  for (const line of lines) {
    if (!line.source || !line.source.file) continue;
    const base = basenamePath(line.source.file);
    if (!base) continue;
    counts.set(base, (counts.get(base) || 0) + 1);
  }

  for (const name of preferredOrder) {
    if (counts.has(name)) return name;
  }

  let best = '';
  let bestCount = 0;
  for (const [name, count] of counts.entries()) {
    if (count > bestCount) {
      best = name;
      bestCount = count;
    }
  }
  return best;
}

function extractAsmLabelName(text) {
  if (typeof text !== 'string') return '';
  const trimmed = text.trimStart();
  // Strip trailing comment (#, ;, //)
  const noComment = trimmed.replace(/\s*(?:\/\/|[#;]).*$/, '').trimEnd();
  if (!noComment.endsWith(':')) return '';
  const candidate = noComment.slice(0, -1).trim();
  // Must start with a letter, underscore, dot, or dollar
  if (!candidate || !/^[A-Za-z_.$]/.test(candidate)) return '';
  return candidate;
}

function isLocalNoiseLabel(name) {
  if (!name) return true;
  return /^\.L/.test(name)
    || /^LBB\d+_\d+/.test(name)
    || /^Ltmp\d+/.test(name)
    || /^\.Lfunc_begin/.test(name)
    || /^\.Lfunc_end/.test(name)
    || /^\.LFB\d+/.test(name)
    || /^\.LFE\d+/.test(name)
    // GCC/clang exception & unwind tables
    || /^GCC_except_table/.test(name)
    || /^__clang_call_terminate/.test(name)
    || /^DW\.ref\./.test(name)
    // ObjC runtime metadata
    || /^__objc_class_name_/.test(name)
    || /^__objc_class_ref_/.test(name)
    || /^_OBJC_METACLASS_/.test(name)
    || /^_OBJC_CLASS_/.test(name)
    || /^_OBJC_SELECTOR_/.test(name)
    // Compiler-generated unnamed labels
    || /^__unnamed_\d+/.test(name);
}

function isFunctionLabel(name) {
  return Boolean(name) && !isLocalNoiseLabel(name) && !name.startsWith('.');
}

function prettyFunctionLabel(name) {
  if (!name) return '';
  return `${name}:`;
}

function shouldFilterAsmLine(kind) {
  switch (kind) {
    case 'directive':
      return asmFilters.directives;
    case 'comment':
      return asmFilters.comments;
    case 'label':
      return asmFilters.labels;
    case 'metadata':
      return asmFilters.metadata;
    case 'blank':
      return asmFilters.blank;
    default:
      return false;
  }
}

function renderStructuredAsm(state) {
  if (!asmEditor) return;

  const lines = normalizeAsmLines(state.asmLines);
  const primarySourceFile = detectPrimarySourceFile(lines);

  // ── Pre-pass: Reclassify demangled C++ labels the backend missed ──
  // The backend regex can't match names like fib(int): or std::vector<T>::foo():
  // so they arrive as kind:'instruction'. Detect and fix them here.
  for (const line of lines) {
    if (line.kind === 'instruction' || line.kind === 'directive') {
      const name = extractAsmLabelName(line.text);
      if (name) {
        line.kind = 'label';
      }
    }
  }

  // ── Pass 1: Collect labels and build dependency graph ──
  const allLabels = new Set();
  const labelBlocks = new Map(); // labelName -> [line objects]
  let currentLabel = '__preamble__';

  for (const line of lines) {
    if (line.kind === 'label') {
      const name = extractAsmLabelName(line.text);
      if (name) {
        allLabels.add(name);
        currentLabel = name;
        if (!labelBlocks.has(name)) labelBlocks.set(name, []);
        labelBlocks.get(name).push(line);
        continue;
      }
    }
    if (!labelBlocks.has(currentLabel)) labelBlocks.set(currentLabel, []);
    labelBlocks.get(currentLabel).push(line);
  }

  // ── Pass 2: Mark used labels (referenced by instructions) ──
  const usedLabels = new Set();
  for (const line of lines) {
    if (line.kind !== 'instruction' && line.kind !== 'bytecode') continue;
    for (const label of allLabels) {
      if (line.text.includes(label)) usedLabels.add(label);
    }
  }

  // Transitive closure: if a used label's block references another label, mark it too
  let changed = true;
  while (changed) {
    changed = false;
    for (const label of usedLabels) {
      const block = labelBlocks.get(label);
      if (!block) continue;
      for (const line of block) {
        if (line.kind !== 'instruction' && line.kind !== 'bytecode') continue;
        for (const other of allLabels) {
          if (!usedLabels.has(other) && line.text.includes(other)) {
            usedLabels.add(other);
            changed = true;
          }
        }
      }
    }
  }

  // ── Pass 3: Determine which function blocks have source mappings ──
  const functionLabelsWithSource = new Set();
  let curFn = '';
  for (const line of lines) {
    if (line.kind === 'label') {
      const name = extractAsmLabelName(line.text);
      if (isFunctionLabel(name)) curFn = name;
    } else if (line.source && curFn) {
      if (!primarySourceFile || !line.source.file || basenamePath(line.source.file) === primarySourceFile) {
        functionLabelsWithSource.add(curFn);
      }
    }
  }

  // ── Pass 4: Build output with mark-and-sweep filtering ──
  const sourceToAsm = new Map();
  const asmToSource = new Map();
  const rendered = [];
  let displayLine = 0;
  const hasLabels = allLabels.size > 0;
  let inRelevantBlock = !hasLabels; // JVM: no labels → show everything
  let inDataBlock = false; // true when under a used local label (data section)

  for (const line of lines) {
    if (line.kind === 'label') {
      const labelName = extractAsmLabelName(line.text);

      if (isFunctionLabel(labelName)) {
        // Global/function label: keep if it has source-mapped code
        inRelevantBlock = functionLabelsWithSource.has(labelName) || functionLabelsWithSource.size === 0;
        inDataBlock = false; // entering a code block
        if (inRelevantBlock && !asmFilters.labels) {
          rendered.push(line.text);
          displayLine += 1;
        }
      } else if (isLocalNoiseLabel(labelName)) {
        // Used local labels (jump targets, string data) shown even outside fn blocks
        if (usedLabels.has(labelName) && !asmFilters.labels) {
          rendered.push(line.text);
          displayLine += 1;
          inDataBlock = true; // data content follows this label
          inRelevantBlock = true; // keep showing content
        } else {
          inDataBlock = false;
        }
      }
      continue;
    }

    if (!inRelevantBlock) continue;

    // Within source-mapped functions, skip unmapped instructions (compiler noise)
    // But keep data content under used local labels (e.g. .string "Hello")
    if (hasLabels && functionLabelsWithSource.size > 0 && !line.source && !inDataBlock) continue;

    // Filter by source file
    if (line.source && primarySourceFile && line.source.file) {
      if (basenamePath(line.source.file) !== primarySourceFile) continue;
    }

    // Data-block content (.string, .long, etc.) bypasses the directive filter
    // but section/metadata directives (.text, .globl, .type) are still filtered
    if (inDataBlock) {
      if (line.kind === 'directive') {
        const isDataDirective = /^\s*\.(?:string|ascii|asciz|byte|short|word|long|quad|zero|float|double|value|2byte|4byte|8byte|size|align)\b/.test(line.text);
        if (!isDataDirective) { inDataBlock = false; }
        else {
          rendered.push(line.text);
          displayLine += 1;
          continue;
        }
      } else {
        inDataBlock = false;
      }
    }
    if (shouldFilterAsmLine(line.kind)) continue;

    rendered.push(line.text);
    displayLine += 1;

    if (line.source && Number.isInteger(line.source.line)) {
      if (!sourceToAsm.has(line.source.line)) sourceToAsm.set(line.source.line, []);
      sourceToAsm.get(line.source.line).push(displayLine);
      if (!asmToSource.has(displayLine)) asmToSource.set(displayLine, line.source.line);
    }
  }

  asmMappingState.sourceToAsm = sourceToAsm;
  asmMappingState.asmToSource = asmToSource;
  clearAsmHoverDecorations();

  let output = rendered.join('\n').trimEnd();
  if (!output) output = '(no output)';

  const stderr = typeof state.stderrText === 'string' ? state.stderrText.trimEnd() : '';
  if (stderr) {
    output = `${output}\n\n--- stderr ---\n${stderr}`;
  }

  if (asmEditor.getValue() !== output) {
    asmEditor.setValue(output);
  }

  applyPersistentColorMapping();
}

function applyPersistentColorMapping() {
  if (!srcEditor || !asmEditor) return;

  colorMappingState.sourceDecorationIDs = srcEditor.deltaDecorations(colorMappingState.sourceDecorationIDs, []);
  colorMappingState.asmDecorationIDs = asmEditor.deltaDecorations(colorMappingState.asmDecorationIDs, []);

  const { sourceToAsm } = asmMappingState;
  if (sourceToAsm.size === 0) return;

  const srcDecos = [];
  const asmDecos = [];
  let colorIndex = 0;
  const sortedSrcLines = [...sourceToAsm.keys()].sort((a, b) => a - b);

  for (const srcLine of sortedSrcLines) {
    const asmLines = sourceToAsm.get(srcLine);
    if (!asmLines || asmLines.length === 0) continue;
    const ci = colorIndex % 8;

    srcDecos.push({
      range: new monaco.Range(srcLine, 1, srcLine, 1),
      options: { isWholeLine: true, className: `cmap-line-${ci}` }
    });

    for (const al of asmLines) {
      asmDecos.push({
        range: new monaco.Range(al, 1, al, 1),
        options: { isWholeLine: true, className: `cmap-line-${ci}` }
      });
    }
    colorIndex++;
  }

  colorMappingState.sourceDecorationIDs = srcEditor.deltaDecorations([], srcDecos);
  colorMappingState.asmDecorationIDs = asmEditor.deltaDecorations([], asmDecos);
}

function getSelectedCompiler() {
  return compilerById[dom.langSelect.value] || null;
}

function parseOptions() {
  const optionsRaw = dom.optionsInput.value.trim();
  return optionsRaw ? optionsRaw.split(/\s+/) : [];
}

function badgeStateClass(state) {
  switch (state) {
    case LifecycleState.COMPILING:
    case LifecycleState.RUNNING:
      return 'badge-working';
    case LifecycleState.SUCCESS:
      return 'badge-success';
    case LifecycleState.FAILURE:
      return 'badge-failure';
    case LifecycleState.TIMEOUT:
      return 'badge-timeout';
    case LifecycleState.CANCELED:
      return 'badge-canceled';
    case LifecycleState.IDLE:
    default:
      return 'badge-idle';
  }
}

function badgeStateText(state) {
  switch (state) {
    case LifecycleState.COMPILING:
      return 'compiling';
    case LifecycleState.RUNNING:
      return 'running';
    case LifecycleState.SUCCESS:
      return 'success';
    case LifecycleState.FAILURE:
      return 'failure';
    case LifecycleState.TIMEOUT:
      return 'timeout';
    case LifecycleState.CANCELED:
      return 'canceled';
    case LifecycleState.IDLE:
    default:
      return 'idle';
  }
}

function renderAction(action) {
  const config = ACTIONS[action];
  const state = actionState[action];
  const statusEl = document.getElementById(config.statusId);
  const cacheEl = document.getElementById(config.cacheId);
  const durationEl = document.getElementById(config.durationId);
  const actionBtn = document.getElementById(config.buttonId);

  const isWorking = state.status === config.workingState;
  const badgeClass = badgeStateClass(state.status);
  const badgeText = badgeStateText(state.status);

  statusEl.innerHTML = `<span class="badge ${badgeClass}">${badgeText}</span>`;
  cacheEl.innerHTML = state.cached ? '<span class="badge badge-cached">cached</span>' : '';
  durationEl.textContent = Number.isFinite(state.durationMs) ? `${state.durationMs} ms` : '';

  const btnLabel = isWorking ? config.workingButtonLabel : config.idleButtonLabel;
  const btnSvg = actionBtn.querySelector('svg');
  actionBtn.textContent = '';
  if (btnSvg) actionBtn.appendChild(btnSvg);

  const compiler = getSelectedCompiler();
  const isSupported = compiler && compiler.modes && compiler.modes.includes(action);
  actionBtn.appendChild(document.createTextNode(' ' + btnLabel));
  actionBtn.disabled = isWorking || !isSupported;

  if (action === 'asm' && asmEditor) {
    const compiler = getSelectedCompiler();
    monaco.editor.setModelLanguage(asmEditor.getModel(), (compiler && compiler.asmLanguage) || 'plaintext');

    if (Array.isArray(state.asmLines) && state.asmLines.length > 0) {
      renderStructuredAsm(state);
    } else {
      asmMappingState.sourceToAsm = new Map();
      asmMappingState.asmToSource = new Map();
      clearAsmHoverDecorations();

      const nextOutput = state.output || config.defaultOutput;
      if (asmEditor.getValue() !== nextOutput) {
        asmEditor.setValue(nextOutput);
      }
    }
  }

  if (action === 'exec' && outEditor) {
    const nextOutput = state.output || config.defaultOutput;
    if (outEditor.getValue() !== nextOutput) {
      outEditor.setValue(nextOutput);
    }
    monaco.editor.setModelLanguage(outEditor.getModel(), 'plaintext');
  }

  renderMobileBadges();
  queueEditorLayout();
}

function renderAllActions() {
  renderAction('asm');
  renderAction('exec');
}

function resetActionState(action) {
  const config = ACTIONS[action];
  const state = actionState[action];
  state.status = LifecycleState.IDLE;
  state.cached = false;
  state.durationMs = null;
  state.output = config.defaultOutput;
  state.asmLines = null;
  state.stderrText = '';
  if (action === 'asm') {
    clearAsmHoverDecorations();
    if (srcEditor) colorMappingState.sourceDecorationIDs = srcEditor.deltaDecorations(colorMappingState.sourceDecorationIDs, []);
    if (asmEditor) colorMappingState.asmDecorationIDs = asmEditor.deltaDecorations(colorMappingState.asmDecorationIDs, []);
  }
  renderAction(action);
}

function abortAllInFlight() {
  for (const action of ['asm', 'exec']) {
    const state = actionState[action];
    if (state.controller) {
      state.requestId += 1;
      state.controller.abort();
      state.controller = null;
    }
  }
}

function isLatestRequest(action, requestId) {
  return actionState[action].requestId === requestId;
}

function formatAsmOutput(data) {
  const parts = [];
  if (typeof data.asm === 'string' && data.asm.trim() !== '') {
    parts.push(data.asm.trimEnd());
  }
  if (typeof data.stderr === 'string' && data.stderr.trim() !== '') {
    if (parts.length > 0) parts.push('--- stderr ---');
    parts.push(data.stderr.trimEnd());
  }
  return parts.join('\n').trim();
}

function formatExecOutput(data) {
  const parts = [];
  if (typeof data.stdout === 'string' && data.stdout.trim() !== '') {
    parts.push(data.stdout.trimEnd());
  }
  if (typeof data.stderr === 'string' && data.stderr.trim() !== '') {
    if (parts.length > 0) parts.push('--- stderr ---');
    parts.push(data.stderr.trimEnd());
  }
  return parts.join('\n').trim();
}

function appendNotice(output, notice) {
  if (!output) return notice;
  return `${output}\n\n${notice}`;
}

function httpFailureBody(status, data) {
  if (data && typeof data.error === 'string' && data.error.trim() !== '') {
    return `Request failed (${status})\n${data.error}`;
  }
  return `Request failed (${status}).`;
}

function setStateFromResponse(action, response, data) {
  const state = actionState[action];
  const config = ACTIONS[action];

  state.cached = Boolean(data && data.cached);
  state.durationMs = Number.isFinite(Number(data && data.durationMs)) ? Number(data.durationMs) : null;
  state.asmLines = action === 'asm' && Array.isArray(data && data.asmLines) ? data.asmLines : null;
  state.stderrText = action === 'asm' && typeof data?.stderr === 'string' ? data.stderr : '';

  if (!response.ok) {
    state.status = LifecycleState.FAILURE;
    state.cached = false;
    state.asmLines = null;
    state.stderrText = '';
    state.output = httpFailureBody(response.status, data);
    return;
  }

  const wasSuccess = data && data.success === true;
  const exitCode = Number(data && data.exitCode);
  const formattedOutput = action === 'asm' ? formatAsmOutput(data || {}) : formatExecOutput(data || {});

  if (wasSuccess) {
    state.status = LifecycleState.SUCCESS;
    state.output = formattedOutput || '(no output)';
    return;
  }

  if (exitCode === 124) {
    state.status = LifecycleState.TIMEOUT;
    state.output = appendNotice(formattedOutput, config.timeoutOutput);
    return;
  }

  state.status = LifecycleState.FAILURE;
  state.asmLines = null;
  state.output = formattedOutput || config.failureFallback;
}

async function readJsonSafe(response) {
  try {
    return await response.json();
  } catch {
    return {};
  }
}

async function doRequest(action) {
  if (!srcEditor) return;
  const compiler = getSelectedCompiler();
  if (!compiler || !compiler.modes.includes(action)) return;
  const config = ACTIONS[action];
  const state = actionState[action];

  const requestId = state.requestId + 1;
  state.requestId = requestId;

  if (state.controller) {
    state.controller.abort();
  }

  const controller = new AbortController();
  state.controller = controller;
  state.status = config.workingState;
  state.cached = false;
  state.durationMs = null;
  state.asmLines = null;
  state.stderrText = '';
  state.output = config.workingOutput;
  renderAction(action);

  const payload = {
    language: dom.langSelect.value,
    code: srcEditor.getValue(),
    options: parseOptions(),
    mode: action
  };

  try {
    const response = await fetch(`${API_BASE}/compile`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      signal: controller.signal
    });

    const data = await readJsonSafe(response);

    if (!isLatestRequest(action, requestId)) return;
    state.controller = null;
    setStateFromResponse(action, response, data);
    renderAction(action);
  } catch (error) {
    if (!isLatestRequest(action, requestId)) return;

    state.controller = null;
    state.cached = false;
    state.durationMs = null;
    state.asmLines = null;
    state.stderrText = '';

    if (error && error.name === 'AbortError') {
      state.status = LifecycleState.CANCELED;
      state.output = `${config.idleButtonLabel} canceled.`;
    } else {
      const message = error && error.message ? error.message : 'Unknown network error';
      state.status = LifecycleState.FAILURE;
      state.output = `Failed to reach API: ${message}\n\nMake sure Docker Compose services are running.`;
    }

    renderAction(action);
  }
}

function handleLanguageChange() {
  abortAllInFlight();

  if (!srcEditor) return;
  const compiler = getSelectedCompiler();
  if (!compiler) return;

  monaco.editor.setModelLanguage(srcEditor.getModel(), compiler.editorLanguage || 'plaintext');
  srcEditor.setValue(compiler.example || '');
  if (dom.sourceTabLabel) dom.sourceTabLabel.textContent = compiler.label + ' source';
  if (dom.asmTabLabel) dom.asmTabLabel.textContent = compiler.label + ' asm';

  resetActionState('asm');
  resetActionState('exec');
  scheduleShareHashSync();
}

function resetWorkspace() {
  abortAllInFlight();

  layoutState = { ...DEFAULT_LAYOUT };
  clearStoredState(LAYOUT_STORAGE_KEY);
  applyLayoutState();

  asmFilters = { ...DEFAULT_ASM_FILTERS };
  clearStoredState(ASM_FILTER_STORAGE_KEY);
  syncAsmFilterControls();

  mobilePane = 'source';
  clearStoredState(MOBILE_PANE_STORAGE_KEY);
  setActiveMobilePane('source');

  if (dom.optionsInput) {
    dom.optionsInput.value = '';
  }

  const defaultCompiler = compilers[0] || null;
  if (defaultCompiler && dom.langSelect) {
    dom.langSelect.value = defaultCompiler.id;
    if (dom.sourceTabLabel) dom.sourceTabLabel.textContent = `${defaultCompiler.label} source`;
    if (dom.asmTabLabel) dom.asmTabLabel.textContent = `${defaultCompiler.label} asm`;
  }

  if (srcEditor) {
    const compiler = defaultCompiler || getSelectedCompiler();
    if (compiler) {
      monaco.editor.setModelLanguage(srcEditor.getModel(), compiler.editorLanguage || 'plaintext');
      srcEditor.setValue(compiler.example || '');
    } else {
      srcEditor.setValue('');
    }
  }

  resetActionState('asm');
  resetActionState('exec');

  shareResolveMessage = '';
  history.replaceState(null, '', appBasePathname());
  if (srcEditor) {
    syncShareHash();
  }
}

function encodeShareState(state) {
  const json = JSON.stringify(state);
  const bytes = new TextEncoder().encode(json);
  let binary = '';
  const chunkSize = 0x8000;

  for (let i = 0; i < bytes.length; i += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
  }

  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function normalizeShareState(raw) {
  if (!raw || typeof raw !== 'object') return null;
  if (typeof raw.language !== 'string' || typeof raw.code !== 'string') return null;
  if (raw.options != null && typeof raw.options !== 'string') return null;
  if (raw.asmFilters != null && typeof raw.asmFilters !== 'object') return null;

  return {
    language: raw.language,
    code: raw.code,
    options: raw.options || '',
    asmFilters: normalizeAsmFilters(raw.asmFilters)
  };
}

function getShortLinkIdFromPath() {
  const pathname = window.location.pathname || '/';
  const markerIndex = pathname.lastIndexOf(SHORT_LINK_PATH_MARKER);
  if (markerIndex === -1) return '';

  const id = pathname.slice(markerIndex + SHORT_LINK_PATH_MARKER.length).replace(/\/+$/, '');
  return /^[0-9A-Za-z]+$/.test(id) ? id : '';
}

function appBasePathname() {
  const pathname = window.location.pathname || '/';
  const shortID = getShortLinkIdFromPath();
  if (!shortID) return pathname;

  const markerIndex = pathname.lastIndexOf(SHORT_LINK_PATH_MARKER);
  if (markerIndex === -1) return pathname;

  const base = pathname.slice(0, markerIndex);
  return base === '' ? '/' : base;
}

function buildShortURLFromID(id) {
  const basePath = appBasePathname();
  const cleanBase = basePath === '/' ? '' : basePath.replace(/\/+$/, '');
  return `${window.location.origin}${cleanBase}${SHORT_LINK_PATH_MARKER}${id}`;
}

function decodeShareState(encoded) {
  const base64 = encoded.replace(/-/g, '+').replace(/_/g, '/');
  const remainder = base64.length % 4;
  const padded = remainder === 0 ? base64 : `${base64}${'='.repeat(4 - remainder)}`;
  const binary = atob(padded);
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  const parsed = JSON.parse(new TextDecoder().decode(bytes));
  return normalizeShareState(parsed);
}

function getSharedStateFromHash() {
  const rawHash = window.location.hash.startsWith('#') ? window.location.hash.slice(1) : '';
  if (!rawHash.startsWith(SHARE_HASH_PREFIX)) return null;

  const payload = rawHash.slice(SHARE_HASH_PREFIX.length);
  if (!payload) {
    shareResolveMessage = 'Shared URL payload is missing.';
    return null;
  }

  try {
    const state = decodeShareState(payload);
    if (!state) {
      shareResolveMessage = 'Shared URL is invalid or corrupted.';
      return null;
    }
    shareResolveMessage = '';
    return state;
  } catch (err) {
    shareResolveMessage = 'Shared URL is invalid or corrupted.';
    console.warn('Invalid shared URL state:', err);
    return null;
  }
}

async function getSharedStateFromShortLink() {
  const shortID = getShortLinkIdFromPath();
  if (!shortID) return null;

  try {
    const response = await fetch(`${API_BASE}/shortlink/${encodeURIComponent(shortID)}`);
    if (!response.ok) {
      if (response.status === 404) {
        shareResolveMessage = 'Short URL not found or expired.';
      } else {
        shareResolveMessage = `Short URL lookup failed (${response.status}).`;
      }
      return null;
    }

    const payload = await readJsonSafe(response);
    const normalized = normalizeShareState(payload);
    if (!normalized) {
      shareResolveMessage = 'Short URL payload was invalid.';
      return null;
    }

    shareResolveMessage = '';
    return normalized;
  } catch (error) {
    shareResolveMessage = 'Could not load short URL state.';
    console.warn('Failed to resolve short url state:', error);
    return null;
  }
}

async function resolveInitialSharedState() {
  shareResolveMessage = '';

  const hashState = getSharedStateFromHash();
  if (hashState) {
    shareResolveMessage = '';
    return hashState;
  }

  return getSharedStateFromShortLink();
}

function currentShareState() {
  if (!srcEditor) return null;

  return {
    v: 1,
    language: dom.langSelect.value,
    options: dom.optionsInput.value.trim(),
    asmFilters,
    code: srcEditor.getValue()
  };
}

function buildShareURL() {
  const state = currentShareState();
  if (!state) return window.location.href;

  const encoded = encodeShareState(state);
  return `${window.location.origin}${appBasePathname()}#${SHARE_HASH_PREFIX}${encoded}`;
}

function syncShareHash() {
  if (getShortLinkIdFromPath()) return;

  const state = currentShareState();
  if (!state) return;

  const nextHash = `${SHARE_HASH_PREFIX}${encodeShareState(state)}`;
  if (window.location.hash.slice(1) === nextHash) return;
  history.replaceState(null, '', `#${nextHash}`);
}

function scheduleShareHashSync() {
  if (!srcEditor || getShortLinkIdFromPath()) return;
  window.clearTimeout(shareSyncTimer);
  shareSyncTimer = window.setTimeout(syncShareHash, 350);
}

function setupShareModal() {
  const shareBtn = document.getElementById('link-btn');
  const shareModal = document.getElementById('link-modal');
  const closeBtn = document.getElementById('link-close-btn');
  const fullCopyBtn = document.getElementById('link-copy-btn');
  const fullUrlInput = document.getElementById('link-full-url');
  const shortUrlInput = document.getElementById('link-short-url');
  const shortCreateBtn = document.getElementById('link-create-btn');
  const shortCopyBtn = document.getElementById('link-copy-short-btn');
  const feedback = document.getElementById('link-feedback');

  let shortCreateInFlight = false;

  function setFeedback(message, isError) {
    feedback.textContent = message;
    feedback.classList.toggle('error', isError);
  }

  function setShortURLValue(url) {
    shortUrlInput.value = url || '';
    shortCopyBtn.disabled = !url;
  }

  function setShortCreateBusy(isBusy) {
    shortCreateBtn.disabled = isBusy;
    shortCreateBtn.classList.toggle('is-loading', isBusy);
    shortCreateBtn.textContent = isBusy ? 'Creating...' : 'Create';
  }

  function openModal() {
    if (!srcEditor) return;

    syncShareHash();
    fullUrlInput.value = buildShareURL();

    const shortID = getShortLinkIdFromPath();
    if (shortID) {
      setShortURLValue(buildShortURLFromID(shortID));
    } else {
      setShortURLValue('');
    }

    setShortCreateBusy(false);
    setFeedback('', false);

    shareModal.classList.remove('is-hidden');
    shareModal.setAttribute('aria-hidden', 'false');
    fullUrlInput.focus();
    fullUrlInput.select();
  }

  function closeModal() {
    shareModal.classList.add('is-hidden');
    shareModal.setAttribute('aria-hidden', 'true');
  }

  async function copyFromInput(inputEl, successMessage) {
    if (!inputEl.value) return;

    try {
      await navigator.clipboard.writeText(inputEl.value);
      setFeedback(successMessage, false);
      return;
    } catch {
      inputEl.focus();
      inputEl.select();
      if (document.execCommand('copy')) {
        setFeedback(successMessage, false);
      } else {
        setFeedback('Copy blocked by browser. Select and copy manually.', true);
      }
    }
  }

  async function createShortURL() {
    if (shortCreateInFlight) return;
    if (!srcEditor) {
      setFeedback('Editor is still loading. Try again in a moment.', true);
      return;
    }

    shortCreateInFlight = true;
    setShortCreateBusy(true);
    setFeedback('Creating short URL...', false);

    const payload = currentShareState();
    if (!payload) {
      setFeedback('Cannot create short URL before editor is ready.', true);
      setShortCreateBusy(false);
      shortCreateInFlight = false;
      return;
    }

    try {
      const controller = new AbortController();
      const timeoutID = window.setTimeout(() => controller.abort(), 12000);

      const response = await fetch(`${API_BASE}/shortlink`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
        signal: controller.signal
      });
      window.clearTimeout(timeoutID);

      const data = await readJsonSafe(response);
      if (!response.ok) {
        let message = data && typeof data.error === 'string' && data.error.trim() !== ''
          ? data.error
          : 'Failed to create short URL.';

        if (response.status === 404) {
          message = 'Short URL API is unavailable. Rebuild backend with docker compose up --build.';
        }

        setFeedback(message, true);
        return;
      }

      const shortID = data && typeof data.id === 'string' ? data.id.trim() : '';
      const shortURL = shortID
        ? buildShortURLFromID(shortID)
        : ((data && typeof data.url === 'string' && data.url.trim() !== '') ? data.url : '');

      if (!shortURL) {
        setFeedback('Short URL response was incomplete.', true);
        return;
      }

      setShortURLValue(shortURL);
      shortUrlInput.focus();
      shortUrlInput.select();
      setFeedback('Short URL ready', false);
    } catch (error) {
      const isAbort = error && error.name === 'AbortError';
      const message = isAbort
        ? 'Short URL request timed out. Check backend and try again.'
        : (error && error.message ? error.message : 'Network error creating short URL.');
      setFeedback(message, true);
    } finally {
      setShortCreateBusy(false);
      shortCreateInFlight = false;
    }
  }

  function triggerCreateShortURL(event) {
    if (event && event.type === 'touchend') {
      event.preventDefault();
    }
    createShortURL();
  }

  shareBtn.addEventListener('click', openModal);
  closeBtn.addEventListener('click', closeModal);
  fullCopyBtn.addEventListener('click', () => copyFromInput(fullUrlInput, 'Copied full URL'));
  shortCreateBtn.addEventListener('click', triggerCreateShortURL);
  shortCreateBtn.addEventListener('touchend', triggerCreateShortURL, { passive: false });
  shortCopyBtn.addEventListener('click', () => copyFromInput(shortUrlInput, 'Copied short URL'));
  shortCopyBtn.addEventListener('touchend', (event) => {
    event.preventDefault();
    copyFromInput(shortUrlInput, 'Copied short URL');
  }, { passive: false });
  shareModal.addEventListener('click', (event) => {
    if (event.target === shareModal) closeModal();
  });

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && !shareModal.classList.contains('is-hidden')) {
      closeModal();
    }
  });
}

function bindUiEvents() {
  dom.langSelect.addEventListener('change', handleLanguageChange);
  dom.optionsInput.addEventListener('input', scheduleShareHashSync);
  dom.compileBtn.addEventListener('click', () => doRequest('asm'));
  dom.runBtn.addEventListener('click', () => doRequest('exec'));

  window.addEventListener('beforeunload', () => {
    abortAllInFlight();
  });
}

async function init() {
  const sharedState = await resolveInitialSharedState();

  try {
    const response = await fetch(`${API_BASE}/compilers`);
    if (!response.ok) throw new Error(`Failed to load compilers: ${response.status}`);

    compilers = await response.json();
    if (!Array.isArray(compilers) || compilers.length === 0) {
      throw new Error('No compilers available');
    }

    compilerById = Object.fromEntries(compilers.map((item) => [item.id, item]));
    dom.langSelect.innerHTML = '';

    for (const compiler of compilers) {
      const option = document.createElement('option');
      option.value = compiler.id;
      option.textContent = compiler.label;
      dom.langSelect.appendChild(option);
    }

    if (sharedState && compilerById[sharedState.language]) {
      dom.langSelect.value = sharedState.language;
    } else if (sharedState && !compilerById[sharedState.language]) {
      shareResolveMessage = 'Shared URL requested an unsupported language.';
    }

    if (sharedState && typeof sharedState.options === 'string') {
      dom.optionsInput.value = sharedState.options;
    }

    if (sharedState && sharedState.asmFilters) {
      asmFilters = normalizeAsmFilters(sharedState.asmFilters);
      syncAsmFilterControls();
      saveAsmFilters();
    }

    const selectedComp = compilerById[dom.langSelect.value] || compilers[0];
    if (dom.sourceTabLabel && selectedComp) dom.sourceTabLabel.textContent = selectedComp.label + ' source';
    if (dom.asmTabLabel && selectedComp) dom.asmTabLabel.textContent = selectedComp.label + ' asm';

    require(['vs/editor/editor.main'], () => {
      registerEditorLanguagesAndTheme();
      const selectedCompiler = getSelectedCompiler() || compilers[0];
      const initialCode = sharedState && typeof sharedState.code === 'string'
        ? sharedState.code
        : (selectedCompiler.example || '');

      srcEditor = monaco.editor.create(document.getElementById('editor-container'), {
        ...editorOpts,
        value: initialCode,
        language: selectedCompiler.editorLanguage || 'plaintext',
        theme: 'fake-godbolt-dark'
      });

      asmEditor = monaco.editor.create(document.getElementById('asm-container'), {
        ...readonlyOpts,
        value: ACTIONS.asm.defaultOutput,
        language: selectedCompiler.asmLanguage || 'plaintext',
        theme: 'fake-godbolt-dark'
      });

      outEditor = monaco.editor.create(document.getElementById('output-container'), {
        ...readonlyOpts,
        value: ACTIONS.exec.defaultOutput,
        language: 'plaintext',
        theme: 'fake-godbolt-dark'
      });

      srcEditor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter, () => doRequest('asm'));
      srcEditor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.Enter, () => doRequest('exec'));
      srcEditor.getModel().onDidChangeContent(scheduleShareHashSync);
      setupAsmMappingInteractions();

      renderAllActions();
      applyLayoutState();
      syncShareHash();
    });
  } catch (error) {
    if (dom.sourceTabLabel) dom.sourceTabLabel.textContent = 'Error';
    console.error('Failed to initialize frontend:', error);
  }
}

setupLayoutControls();
setupMobileTabs();
setupAsmFilterControls();
setupShareModal();
bindUiEvents();
renderAllActions();
init();
