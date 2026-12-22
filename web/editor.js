(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const types = {
    player: "플레이어", crystal: "수정", tree: "나무", rock: "바위",
    gate: "관문", platform: "발판", hazard: "위험 지대", lamp: "등불", entity: "엔티티",
  };
  const bodyTypes = new Set(window.VibeComponents.actorProfiles.filter(profile=>profile.rigidBody).map(profile=>profile.type));
  const ruleNames = {collect:"수정 수집", race:"시간제 레이스", survive:"생존"};
  const themeNames = {grove: "숲", dusk: "황혼", frost: "설원"};
  const iconPaths = {
    monitor: '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8m-4-4v4"/>',
    folder: '<path d="M3 7V5h6l2 2h10v12H3z"/>',
    grid: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
    "file-plus": '<path d="M5 3h9l5 5v13H5zM14 3v6h5M9 15h6m-3-3v6"/>',
    save: '<path d="M3 4h15l3 3v13H3zM7 4v6h10V4M7 20v-6h10v6"/>',
    "chevron-down": '<path d="m6 9 6 6 6-6"/>',
    undo: '<path d="m8 4-5 5 5 5M3 9h9a7 7 0 0 1 7 7v3"/>',
    redo: '<path d="m16 4 5 5-5 5m5-5h-9a7 7 0 0 0-7 7v3"/>',
    settings: '<path d="m9 3 .6 2.5-1.9 1.1-2.1-.8-2.4 4 1.8 1.6v2.1l-1.8 1.6 2.4 4 2.2-.8 1.8 1 .6 2.3h4l.6-2.4 1.8-1 2.2.8 2.3-4-1.8-1.6v-2.1l1.8-1.6-2.3-4-2.2.8-1.9-1.1L14 3z"/><circle cx="12" cy="12" r="3"/>',
    help: '<circle cx="12" cy="12" r="9"/><path d="M9.7 9a2.5 2.5 0 1 1 4 2.2c-1.3.8-1.7 1.2-1.7 2.8m0 3h.01"/>',
    export: '<path d="M12 14V3m-4 4 4-4 4 4M4 14v6h16v-6"/>',
    "check-circle": '<circle cx="12" cy="12" r="9"/><path d="m7.5 12 3 3 6-6"/>',
    play: '<path fill="currentColor" stroke="none" d="M5 3.5a1 1 0 0 1 1.5-.8l14 8.5a1 1 0 0 1 0 1.6l-14 8.5a1 1 0 0 1-1.5-.8z"/>',
    stop: '<rect x="4" y="4" width="16" height="16" rx="1.5" fill="currentColor" stroke="none"/>',
    layers: '<path d="m12 3 10 5-10 5L2 8zm-9 9 9 4.5 9-4.5M3 16l9 4.5 9-4.5"/>',
    plus: '<path d="M12 5v14M5 12h14"/>', x: '<path d="m6 6 12 12M18 6 6 18"/>',
    scene: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m4 16 5-5 3 3 3-4 5 6"/>',
    search: '<circle cx="10" cy="10" r="6"/><path d="m15 15 5 5"/>',
    mouse: '<rect x="6" y="2" width="12" height="20" rx="6"/><path d="M12 5v5"/>',
    box: '<path d="m12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5m-9 5v10"/>',
    list: '<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>',
    logical: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2"/><path d="M12 3v7m0 4v7"/>',
    view: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    expand: '<path d="M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6"/>',
    shrink: '<path d="M9 3v6H3m12-6v6h6m0 6h-6v6m-6 0v-6H3"/>',
    crystal: '<path d="m12 2 7 8-7 12-7-12zm0 0 2 8-2 12-2-12zM5 10h14"/>',
    flag: '<path d="M5 21V3c5-3 8 3 14 0v11c-6 3-9-3-14 0"/>',
    sliders: '<path d="M3 7h6m4 0h8M3 17h10m4 0h4"/><circle cx="11" cy="7" r="2"/><circle cx="15" cy="17" r="2"/>',
    spark: '<path d="m10 3 2.4 6.6L19 12l-6.6 2.4L10 21l-2.4-6.6L1 12l6.6-2.4zM19 2l.9 2.1L22 5l-2.1.9L19 8l-.9-2.1L16 5l2.1-.9z"/>',
    link: '<path d="m10 14 4-4m-3-2 3-3a4 4 0 1 1 5 5l-3 3m-3 3-3 3a4 4 0 1 1-5-5l3-3"/>',
    "arrow-up": '<path d="M12 19V5m-6 6 6-6 6 6"/>',
    arrow: '<path d="M5 17 18 5M9 5h9v9"/>',
    player: '<circle cx="12" cy="7" r="3"/><path d="M5 21v-3a7 7 0 0 1 14 0v3z"/>',
    tree: '<path d="m12 2 6 8h-3l5 6H4l5-6H6zM12 16v6"/>',
    rock: '<path d="m3 15 5-9 8-2 5 11-5 5H7zM8 6l3 7 10 2m-10-2-4 7"/>',
    gate: '<path d="M3 21V9l9-7 9 7v12h-4V11l-5-4-5 4v10z"/>',
    platform: '<path d="m2 11 10-5 10 5-10 5zm0 0v4l10 5 10-5v-4"/>',
    hazard: '<path d="m12 3 10 17H2zM12 8v5m0 3h.01"/>',
    lamp: '<path d="M8 7h8l2 9-6 3-6-3zM8 7l4-4 4 4M12 19v3"/>',
    focus: '<circle cx="12" cy="12" r="5"/><path d="M12 2v4m0 12v4M2 12h4m12 0h4"/>',
    trash: '<path d="M3 6h18M8 6V3h8v3m-11 0 1 15h12l1-15M10 10v7m4-7v7"/>',
    user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
    music: '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>',
    screen: '<rect x="2.5" y="3.5" width="19" height="17" rx="2"/><path d="M7 8h10M7 12h6m-6 4h10"/>',
  };
  function el(tag, text, className) {
    const element = document.createElement(tag);
    if (text != null) element.textContent = text;
    if (className) element.className = className;
    return element;
  }
  function paintIcon(element, name) {
    element.dataset.icon = name;
    element.setAttribute("aria-hidden", "true");
    // SVG content comes exclusively from the static icon dictionary above.
    element.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">' + (iconPaths[name] || iconPaths.box) + '</svg>';
    return element;
  }
  const icon = (name) => paintIcon(el("i"), name);
  document.querySelectorAll("[data-icon]").forEach((i) => paintIcon(i, i.dataset.icon));
  let scene, engine, browserProject = null, selectedId = null, selectedIds = [], mode = "edit", revision = 0;
  let transformTool = "translate", transformSpace = "world", transformPivot = "shared", transformSnap = false;
  let settings = {provider: "local", model: "", endpoint: "", hasKey: false, hasKeys: {}};
  let creativeIntentState = {key: "", projectToken: "", text: "", history: []};
  let displayedProvider = null;
  let conversation = [], modelTarget = null, bodyTarget = null, componentTarget = null, objImportController = null;
  let componentCatalog = [], componentDraft = null, componentRawFields = {}, componentType = "";
  let graphics = null, graphicsRequest = 0, graphicsSaving = false, previewBusy = false;
  let settingsTab = "ai";
  let pending = false, playtestMode = false, planController = null, objImportCancel = null, exportController = null, toastTimer, saveTimer, saveActive = null, queuedScene = null;
  let needsSave = false, diskRevision = null, conflict = false, replaceProjectOnSave = false, questDataSaving = false, gameUISaving = false, levelManagementBusy = false;
  let audioImportTarget = null, audioPreviewURL = null, audioAIPreviewURL = null, audioSfxPreviewURL = null, audioAssetsSaving = false, audioGenerationAbort = null, audioAIGenerationInput = null, audioAIDraft = null, audioSfxGenerationInput = null, audioSfxDraft = null;
  let aiImageTarget = null, aiImageDraft = null, aiImageSaving = false, aiImageAbort = null;
  let aiAnimationTarget = null, aiAnimationDraft = null, aiAnimationSaving = false, aiAnimationAbort = null;
  let aiModelTarget = null, aiModelDraft = null, aiModelSaving = false, aiModelAbort = null;
  let projectImageImportTarget = null, projectImageSaving = false;
  let gameUIEditor = null;
  let draggedObjectId = null;
  let objectClipboard = null;
  const undoStack = [], redoStack = [];
  const maxEditHistoryCount = 80, maxProjectHistoryBytes = 64 * 1024 * 1024;
  const objectDragType = "application/x-vibereal-object-id";
  const copy = (value) => JSON.parse(JSON.stringify(value));
  const currentObject = () => scene?.objects.find((object) => object.id === selectedId);
  function projectLevel(project, levelId = project?.activeLevelId) {
    return project?.levels?.find((level) => level.id === levelId) || null;
  }
  function sceneFromProject(project, levelId = project?.activeLevelId) {
    const level = projectLevel(project, levelId);
    if (!level) throw new Error("편집할 레벨을 찾을 수 없습니다.");
    const value = copy(level.scene);
    if (project.assets?.length) value.assets = copy(project.assets);
    return value;
  }
  function projectAuthoring(project) {
    if (!project) return {};
    const authoring = {projectVersion:project.version};
    if (project.componentTypes) authoring.componentTypes = project.componentTypes;
    return authoring;
  }
  function setEngineScene(sceneValue) {
    const authoring = projectAuthoring(browserProject);
    if (!Number.isInteger(authoring.projectVersion)) authoring.projectVersion = sceneValue?.version >= 12 ? 12 : 10;
    engine?.setScene(sceneValue, authoring, browserProject?.projectFunctions || []);
  }
  function storeProjectScene(project, sceneValue, levelId = project?.activeLevelId) {
    const level = projectLevel(project, levelId);
    if (!level) throw new Error("저장할 레벨을 찾을 수 없습니다.");
    const value = copy(sceneValue);
    delete value.assets;
    level.scene = value;
  }
  function projectSnapshot(sceneValue = scene, sourceProject = browserProject) {
    if (!sourceProject) return null;
    const project = copy(sourceProject);
    if (Array.isArray(sceneValue.assets)) project.assets = copy(sceneValue.assets);
    storeProjectScene(project, sceneValue);
    if (project.assets?.some(asset => asset && (asset.roughness !== undefined || asset.metalness !== undefined)))
      project.version = Math.max(project.version || 1, 25);
    if (project.assets?.some(asset => asset?.skeletalGltf)) project.version = Math.max(project.version || 1, 29);
    if (project.assets?.some(asset => asset?.tags?.includes("ai-generated") || /^AI /.test(asset?.creationTool || "")))
      project.version = Math.max(project.version || 1, 36);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.animation))) project.version = Math.max(project.version || 1, 30);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.animation?.events?.length))) project.version = Math.max(project.version || 1, 31);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.animation?.upperBodyRoot))) project.version = Math.max(project.version || 1, 32);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.animation?.rootMotionNode))) project.version = Math.max(project.version || 1, 33);
    if (project.assets?.some(asset => asset && (asset.normalImageId !== undefined || asset.metalRoughnessImageId !== undefined)))
      project.version = Math.max(project.version || 1, 26);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.light)))
      project.version = Math.max(project.version || 1, 28);
    if (project.levels?.some(level => level.scene.objects?.some(object => object.components?.hinge)))
      project.version = Math.max(project.version || 1, 37);
    return project;
  }
  function creativeIntentIdentityHash(identity) {
    let first = 2166136261, second = 0x9e3779b9;
    for (let i = 0; i < identity.length; i++) {
      const code = identity.charCodeAt(i);
      first = Math.imul(first ^ code, 16777619) >>> 0;
      second = Math.imul(second ^ (code + i), 2246822519) >>> 0;
    }
    return `vibereal.ai-creative-intent.v1.${first.toString(16)}.${second.toString(16)}`;
  }
  function creativeIntentProjectIdentity(projectTokenOverride = "", projectOverride = null) {
    if (!scene && !projectOverride) return {key:"",projectToken:""};
    const project = projectOverride || (browserProject?.levels?.length ? projectSnapshot() : null);
    if (project?.levels?.length) {
      const identityProject = {...project};
      delete identityProject.startLevelId;
      delete identityProject.activeLevelId;
      const signature = JSON.stringify(identityProject);
      const alias = `vibereal.ai-creative-intent.project-map.v1.${creativeIntentIdentityHash(signature).split(".").slice(-2).join(".")}`;
      try {
        const savedToken = localStorage.getItem(alias);
        const projectToken = projectTokenOverride || (typeof savedToken === "string" && /^[a-z0-9-]{16,80}$/i.test(savedToken) ? savedToken : "") || (crypto.randomUUID?.() || `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`).replace(/[^a-z0-9-]/gi,"");
        localStorage.setItem(alias,projectToken);
        return {key:creativeIntentIdentityHash(JSON.stringify(["project",projectToken])),projectToken};
      } catch {
        return {key:creativeIntentIdentityHash(JSON.stringify(["project-fallback",signature])),projectToken:""};
      }
    }
    return {key:creativeIntentIdentityHash(JSON.stringify(["scene",scene.name || "",(scene.objects || []).map(object => object.id).sort()])),projectToken:""};
  }
  function normalizeCreativeIntentHistory(value) {
    if (!Array.isArray(value)) return [];
    return value.slice(-20).flatMap(entry => {
      if (!entry || typeof entry.text !== "string") return [];
      const text = Array.from(entry.text).slice(0,2000).join("").trim();
      const savedAt = typeof entry.savedAt === "string" && Number.isFinite(Date.parse(entry.savedAt)) ? entry.savedAt : "";
      return [{text,savedAt}];
    });
  }
  function loadCreativeIntentForProject(identity = creativeIntentProjectIdentity()) {
    const {key,projectToken} = identity;
    creativeIntentState = {key,projectToken,text:"",history:[]};
    if (key) {
      try {
        const saved = JSON.parse(localStorage.getItem(key) || "null");
        if (saved?.version === 1) {
          creativeIntentState.text = typeof saved.text === "string" ? Array.from(saved.text).slice(0,2000).join("").trim() : "";
          creativeIntentState.history = normalizeCreativeIntentHistory(saved.history);
        }
      } catch { /* Creator intent is optional when browser storage is unavailable. */ }
    }
    $("ai-intent-text").value = creativeIntentState.text;
    $("ai-intent-send").checked = false;
    setCreativeIntentStatus("");
    renderCreativeIntentHistory();
    renderAIRequestContext();
  }
  function renderCreativeIntentHistory() {
    const select = $("ai-intent-history");
    if (!select) return;
    const previous = select.value;
    select.replaceChildren(new Option("기록 선택", ""));
    creativeIntentState.history.forEach((entry,index) => {
      const timestamp = entry.savedAt ? new Date(entry.savedAt).toLocaleString() : `기록 ${index + 1}`;
      const excerpt = entry.text.replace(/\s+/g," ").slice(0,28) || "(빈 의도)";
      select.add(new Option(`${timestamp} · ${excerpt}`,String(index)));
    });
    if (previous && Number(previous) < creativeIntentState.history.length) select.value = previous;
    $("ai-intent-restore").disabled = !select.value;
  }
  function saveCreativeIntent() {
    const {key,projectToken} = creativeIntentProjectIdentity(creativeIntentState.projectToken);
    if (!key || key !== creativeIntentState.key) {
      loadCreativeIntentForProject();
      setCreativeIntentStatus("프로젝트 문맥이 바뀌었습니다. 내용을 확인한 뒤 다시 저장하세요.");
      return;
    }
    const text = Array.from($("ai-intent-text").value.trim()).slice(0,2000).join("");
    if (text === creativeIntentState.text) {
      setCreativeIntentStatus("저장된 내용에 변경이 없습니다.");
      return;
    }
    const history = [...creativeIntentState.history,{text,savedAt:new Date().toISOString()}].slice(-20);
    try {
      localStorage.setItem(key,JSON.stringify({version:1,text,history}));
      creativeIntentState = {key,projectToken,text,history};
      renderCreativeIntentHistory();
      setCreativeIntentStatus("이 브라우저의 현재 프로젝트에 저장했습니다.");
      renderAIRequestContext();
    } catch {
      setCreativeIntentStatus("브라우저 저장소에 쓸 수 없습니다. 새로고침하면 초안이 사라질 수 있습니다.");
    }
  }
  function setCreativeIntentStatus(message) {
    $("ai-intent-status").textContent = message;
  }
  function renderAIRequestContext() {
    const summary = $("ai-context-summary");
    if (!summary) return;
    const levelName = browserProject ? (projectLevel(browserProject)?.scene?.name || scene?.name) : scene?.name;
    const names = selectedIds.map(id => scene?.objects?.find(object => object.id === id)?.name || id);
    const selection = names.length ? `선택 ${names.length}개: ${names.join(", ")}` : "선택 없음";
    const uiSelection = gameUIEditor?.context?.();
    const uiContext = uiSelection ? `Game UI: ${uiSelection.screenName}${uiSelection.nodeName ? ` · ${uiSelection.nodeName}` : ""}` : "";
    summary.textContent = [browserProject?.name || scene?.name || "현재 장면",levelName,selection,uiContext].filter(Boolean).join(" · ");
    const wholeProject = settings.contextScope === "project" && Boolean(browserProject?.levels?.length);
    const levelCount = browserProject?.levels?.length || 1;
    $("ai-context-scope-label").textContent = settings.contextScope === "project" && !wholeProject
      ? "전체 프로젝트 선택됨 · 프로젝트를 열어야 전송 가능" : wholeProject ? `전체 프로젝트 ${levelCount}개 레벨` : "현재 레벨 중심";
    const remote = settings.provider !== "local";
    const hasIntent = Boolean(creativeIntentState.text);
    $("ai-intent-send").disabled = !remote || !hasIntent;
    $("ai-intent-send-field").title = !remote ? "원격 AI 연결을 설정하면 요청에 포함할 수 있습니다." : !hasIntent ? "먼저 제작 의도를 저장하세요." : "체크한 원격 요청에만 제작 의도를 추가합니다.";
    $("ai-intent-save").disabled = !browserProject?.levels?.length;
    $("ai-intent-text").disabled = !browserProject?.levels?.length;
    $("ai-intent-history").disabled = !browserProject?.levels?.length || !creativeIntentState.history.length;
    if (!browserProject?.levels?.length && !$("ai-intent-status").textContent) {
      $("ai-intent-status").textContent = "프로젝트를 열면 제작 의도를 프로젝트별로 저장할 수 있습니다.";
    }
  }
  function projectForAuthoredLights(sceneValue) {
    const levelScene=copy(sceneValue),assets=Array.isArray(levelScene.assets)?copy(levelScene.assets):[];
    delete levelScene.assets;
    return {version:28,name:sceneValue.name,startLevelId:"level-1",activeLevelId:"level-1",assets,
      levels:[{id:"level-1",scene:levelScene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
  }
  function currentProjectDocument(sceneValue = scene) {
    return projectSnapshot(sceneValue) || sceneValue;
  }
  function browserProjectSupported(project) {
    return Boolean(project && Array.isArray(project.levels) && project.levels.length > 0
      && (!project.assetSources || Object.keys(project.assetSources).length === 0)
      && (!project.prefabs || project.prefabs.length === 0)
      && (!project.prefabInstances || project.prefabInstances.length === 0)
      && (!project.prefabRuleOrders || Object.keys(project.prefabRuleOrders).length === 0)
      && (!project.componentTypes || project.componentTypes.length === 0)
      && !project.identity && !project.release);
  }
  const providerName = () => ({local: "로컬 명령", openai: "OpenAI", mistral: "Mistral", ollama: "Ollama"})[settings.provider] || "로컬 명령";
  const backend = async (path, method = "GET", body, signal, headers = {}) => {
    const options = {method, cache: "no-store", signal};
    if (body !== undefined) {
      options.headers = {"Content-Type": "application/json", ...headers};
      options.body = JSON.stringify(body);
    } else if (Object.keys(headers).length) {
      options.headers = headers;
    }
    const response = await fetch(path, options);
    const json = await response.json().catch(() => ({}));
    if (!response.ok) {
      const error = new Error(json.error || "프로그램 서버에 연결할 수 없습니다.");
      error.status = response.status;
      error.usage = json.usage;
      throw error;
    }
    return json;
  };
  async function trackedJobRequest(endpoint, body, signal, onStatus, failureMessage = "프로그램 서버에 연결할 수 없습니다.", readResponse = response => response.json()) {
    const id = crypto.randomUUID?.() || `job_${Math.random().toString(36).slice(2)}_${Date.now().toString(36)}`;
    let stopped = false, timer = null, polling = false, lastStatus = "";
    const poll = async () => {
      if (stopped || polling) return;
      polling = true;
      try {
        const status = await backend(`/api/runtime/job/status?id=${encodeURIComponent(id)}`, "GET", undefined, signal);
        if (!stopped && (status.phase === "queued" || status.phase === "running")) {
          const progress = status.progress || {};
          const key = `${status.phase}:${status.position}:${status.queued}:${status.active}:${status.capacity}:${progress.stage}:${progress.completed}:${progress.total}`;
          if (key !== lastStatus) {
            lastStatus = key;
            onStatus?.(status);
          }
        }
      } catch {
        // The job status can briefly be absent before admission or disappear
        // as its POST finishes. The POST response remains authoritative.
      } finally {
        polling = false;
        if (!stopped && !signal?.aborted) timer = setTimeout(poll, 300);
      }
    };
    const operation = fetch(endpoint, {
      method: "POST",
      cache: "no-store",
      signal,
      headers: {"Content-Type": "application/json", "X-Vibe-Job-ID": id},
      body: JSON.stringify(body),
    });
    void poll();
    try {
      const response = await operation;
      if (!response.ok) {
        const json = await response.json().catch(() => ({}));
        const error = new Error(json.error || failureMessage);
        error.status = response.status;
        error.usage = json.usage;
        throw error;
      }
      return await readResponse(response);
    } finally {
      stopped = true;
      clearTimeout(timer);
      onStatus?.(null);
    }
  }
  async function runtimeJob(body, signal, onStatus, endpoint = "/api/runtime/job") {
    return trackedJobRequest(endpoint, body, signal, onStatus, undefined, response => response.json());
  }
  function engineJobStatusText(status, operation) {
    if (status.phase === "running" && status.progress) {
      const stage = {parse:"OBJ 행 읽기",normalize:"정점 크기 정규화",mesh:"메시 삼각분할"}[status.progress.stage];
      if (stage) return `${stage} · ${status.progress.completed.toLocaleString()}/${status.progress.total.toLocaleString()} · ${status.active}/${status.capacity} 실행`;
    }
    return queuedWorkStatusText(status, "엔진 작업 대기 중", operation, "엔진 실행");
  }
  function queuedWorkStatusText(status, queuedLabel, runningLabel, activeLabel) {
    if (status.phase === "queued") {
      const position = status.position > 0 ? `${status.position}번째` : "대기 중";
      return `${queuedLabel} · ${position} / 대기 ${status.queued}개 · 실행 ${status.active}/${status.capacity}`;
    }
    const waiting = status.queued ? ` · 대기 ${status.queued}개` : "";
    return `${runningLabel} · ${activeLabel} ${status.active}/${status.capacity}${waiting}`;
  }
  function notice(text) {
    jobStatusNotice(text);
    toastTimer = setTimeout(() => jobStatusNotice(""), 4200);
  }
  function jobStatusNotice(text) {
    clearTimeout(toastTimer);
    toastTimer = null;
    $("toast-message").textContent = text;
    $("toast").hidden = !text;
  }
  function objImportStatusNotice(text, onCancel = null) {
    objImportCancel = typeof onCancel === "function" ? onCancel : null;
    $("obj-import-status-message").textContent = text;
    $("obj-import-cancel").hidden = !objImportCancel;
    $("obj-import-status").hidden = !text;
    document.body.classList.toggle("obj-import-active",Boolean(text));
  }
  function exportStatusNotice(text, onCancel = null) {
    $("export-status-message").textContent = text;
    $("export-cancel").hidden = typeof onCancel !== "function";
    $("export-cancel").disabled = typeof onCancel !== "function";
    $("export-status").hidden = !text;
    document.body.classList.toggle("export-active",Boolean(text));
  }
  function cancelExport() {
    if (!exportController || exportController.signal.aborted) return;
    exportStatusNotice("HTML 내보내기를 취소하는 중…");
    exportController.abort();
  }
  function showSave(text, error = false) {
    $("save-state").lastElementChild.textContent = text;
    $("save-state").dataset.error = String(error);
  }
  function queueSave() {
    const snapshot = {scene, game: projectSnapshot(), creativeIntentProjectToken:creativeIntentState.projectToken, replaceProject: replaceProjectOnSave, revision};
    queuedScene = snapshot;
    needsSave = true;
    try { localStorage.setItem("vibereal.project.v1", JSON.stringify(snapshot.game || scene)); } catch { /* Disk save remains available. */ }
    if (conflict) {
      queuedScene = null;
      showSave("다른 창에서 변경됨", true);
      return;
    }
    showSave("저장 중…");
    clearTimeout(saveTimer);
    saveTimer = setTimeout(flushSave, 150);
  }
  function flushSave() {
    clearTimeout(saveTimer);
    saveTimer = null;
    if (saveActive) return saveActive;
    if (!queuedScene) return Promise.resolve();
    saveActive = writeQueuedScenes().finally(() => {
      saveActive = null;
      if (queuedScene) flushSave();
    });
    return saveActive;
  }
  async function writeQueuedScenes() {
    while (queuedScene) {
      const snapshot = queuedScene;
      queuedScene = null;
      try {
        if (diskRevision === null) {
          const disk = await backend("/api/project");
          if ((disk.scene || disk.game) && !snapshot.replaceProject) {
            const error = new Error("앱 저장소에 다른 프로젝트가 있습니다. 현재 프로젝트를 파일로 저장한 뒤 편집기를 새로고침하세요.");
            error.status = 409;
            throw error;
          }
          diskRevision = disk.revision || "";
        }
        const body = snapshot.game ? {game: snapshot.game, baseRevision: diskRevision}
          : {scene: snapshot.scene, baseRevision: diskRevision, ...(snapshot.replaceProject ? {replaceProject:true} : {})};
        const saved = await backend("/api/project", "PUT", body);
        diskRevision = saved.revision || "";
        if (snapshot.game && snapshot.creativeIntentProjectToken)
          creativeIntentProjectIdentity(snapshot.creativeIntentProjectToken,snapshot.game);
        if (snapshot.revision === revision) {
          replaceProjectOnSave = false;
          needsSave = false;
          showSave("자동 저장됨");
        }
      } catch (error) {
        if (error.status === 409) {
          conflict = true;
          queuedScene = null;
          showSave("다른 창에서 변경됨", true);
          notice(error.message);
        } else if (snapshot.revision === revision) {
          showSave("자동 저장 실패", true);
          notice("자동 저장에 실패했습니다. 프로젝트 메뉴에서 파일로 저장하세요.");
        }
      }
    }
  }
  window.addEventListener("beforeunload", (event) => {
    if (needsSave) { event.preventDefault(); event.returnValue = ""; }
  });
  function options(field, choices) {
    for (const [value, label] of Object.entries(choices)) {
      const item = el("option", label);
      item.value = value;
      field.append(item);
    }
  }
  function download(blob, name) {
    const url = URL.createObjectURL(blob);
    const link = el("a");
    link.href = url;
    link.download = name;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 30000);
  }
  const fileName = () => (browserProject?.name || scene.name).replace(/[<>:"/\\|?*\x00-\x1f]/g, "_").trim().replace(/[. ]+$/, "") || "Vibereal";
  async function saveFile() {
    try {
      const response = await fetch("/api/project/bundle",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(currentProjectDocument())});
      if (!response.ok) throw new Error((await response.json().catch(() => ({}))).error || "휴대용 프로젝트를 저장하지 못했습니다.");
      download(await response.blob(), fileName() + ".vibereal");
      if ($("save-state").dataset.error === "true") needsSave = false;
      notice("레벨과 에셋을 분리한 휴대용 프로젝트를 저장했습니다.");
    } catch (error) { notice(error.message); }
  }
  async function exportGame() {
    if (exportController) return;
    const button = $("export");
    const controller = new AbortController();
    exportController = controller;
    button.disabled = true;
    exportStatusNotice("HTML 내보내기를 준비하고 있습니다…",cancelExport);
    try {
      const blob = await trackedJobRequest("/api/export", currentProjectDocument(), controller.signal, status => {
        if (!status) {
          exportStatusNotice("");
          return;
        }
        exportStatusNotice(queuedWorkStatusText(status,"내보내기 작업 대기 중","게임 HTML을 준비하고 있습니다…","내보내기"),cancelExport);
      }, "게임 내보내기에 실패했습니다.", response => response.blob());
      download(blob, fileName() + ".html");
      notice("내보낸 HTML 파일을 열면 게임을 플레이할 수 있습니다.");
    } catch (error) {
      notice(controller.signal.aborted ? "HTML 내보내기를 취소했습니다." : error.message);
    } finally {
      if (exportController === controller) exportController = null;
      exportStatusNotice("");
      button.disabled = false;
    }
  }
  function snapshot(projectGameData = null, projectUIState = null, projectState = null) {
    return {scene, selectedId, selectedIds: selectedIds.slice(), projectGameData, projectUIState, projectState, projectStateBytes: 0};
  }
  function pushHistory(stack, entry) {
    if (entry.projectState) entry.projectStateBytes = new Blob([JSON.stringify(entry.projectState)]).size;
    stack.push(entry);
    while (stack.length > maxEditHistoryCount) stack.shift();
    let projectBytes = stack.reduce((total, item) => total + (item.projectStateBytes || 0), 0);
    while (projectBytes > maxProjectHistoryBytes) {
      const oldestProjectState = stack.findIndex(item => item.projectState);
      if (oldestProjectState < 0) break;
      for (const item of stack.splice(0, oldestProjectState + 1)) projectBytes -= item.projectStateBytes || 0;
    }
  }
  function validateCandidate(next, sourceProject = browserProject) {
    // Format 12 custom scenes can run with zero controllers. Promote older
    // custom scenes when edited so deleting their controller can be saved.
    if (next.rules?.mode === "custom" && (next.version || 1) < 12) next.version = 12;
    const hasLights=next.objects?.some(object=>object.components?.light);
    const hasSkeletalAssets=next.assets?.some(asset=>asset?.skeletalGltf);
    const hasAnimations=next.objects?.some(object=>object.components?.animation);
    const hasAnimationEvents=next.objects?.some(object=>object.components?.animation?.events?.length);
    const hasUpperBodyAnimation=next.objects?.some(object=>object.components?.animation?.upperBodyRoot);
    const hasRootMotion=next.objects?.some(object=>object.components?.animation?.rootMotionNode);
    const hasNavigation=JSON.stringify(next.logic||{}).includes('"navigate"');
    let validationProject=sourceProject;
    if(sourceProject&&(hasLights&&sourceProject.version<28||hasSkeletalAssets&&sourceProject.version<29||hasAnimations&&sourceProject.version<30||hasAnimationEvents&&sourceProject.version<31||hasUpperBodyAnimation&&sourceProject.version<32||hasRootMotion&&sourceProject.version<33||hasNavigation&&sourceProject.version<34))
      validationProject={...sourceProject,version:Math.max(sourceProject.version||1,hasNavigation?34:hasRootMotion?33:hasUpperBodyAnimation?32:hasAnimationEvents?31:hasAnimations?30:hasSkeletalAssets?29:hasLights?28:1)};
    else if(!sourceProject&&hasLights)validationProject=projectForAuthoredLights(next);
    const checked = window.VibeEngine.validate(next,validationProject?.projectFunctions || [],projectAuthoring(validationProject));
    const document = validationProject ? projectSnapshot(checked, validationProject) : checked;
    const limit = validationProject ? 32 * 1024 * 1024 : 2 * 1024 * 1024;
    if (new Blob([JSON.stringify(validationProject ? {game:document,baseRevision:diskRevision || ""} : {scene:document,baseRevision:diskRevision || ""})]).size > limit)
      throw new Error(validationProject ? "프로젝트 저장 용량은 32MB입니다. 더 작은 모델을 사용하거나 사용하지 않는 에셋을 정리하세요." : "장면 저장 용량은 2MB입니다. 더 작은 모델을 사용하거나 기존 모델을 지워 주세요.");
    return checked;
  }
  function apply(next, selection = selectedId, record = true, selectionSet = selectedIds, persist = true, projectGameData = null, projectUIState = null) {
    const checked = validateCandidate(next);
    if (record) {
      pushHistory(undoStack,snapshot(projectGameData,projectUIState));
      redoStack.length = 0;
    }
    if (!browserProject && checked.objects.some(object=>object.components?.light)) browserProject=projectForAuthoredLights(checked);
    if (browserProject) {
      if (Array.isArray(checked.assets)) browserProject.assets = copy(checked.assets);
      storeProjectScene(browserProject, checked);
      if (browserProject.assets?.some(asset => asset && (asset.roughness !== undefined || asset.metalness !== undefined)))
        browserProject.version = Math.max(browserProject.version || 1, 25);
      if (browserProject.assets?.some(asset => asset && (asset.normalImageId !== undefined || asset.metalRoughnessImageId !== undefined)))
        browserProject.version = Math.max(browserProject.version || 1, 26);
      if (browserProject.assets?.some(asset => asset && (asset.alphaMode !== undefined || asset.alphaCutoff !== undefined)))
        browserProject.version = Math.max(browserProject.version || 1, 27);
      if (browserProject.assets?.some(asset => asset?.skeletalGltf))
        browserProject.version = Math.max(browserProject.version || 1, 29);
      if (checked.objects.some(object=>object.components?.light))
        browserProject.version = Math.max(browserProject.version || 1, 28);
      if (checked.objects.some(object=>object.components?.animation))
        browserProject.version = Math.max(browserProject.version || 1, 30);
      if (checked.objects.some(object=>object.components?.animation?.events?.length))
        browserProject.version = Math.max(browserProject.version || 1, 31);
      if (checked.objects.some(object=>object.components?.animation?.upperBodyRoot))
        browserProject.version = Math.max(browserProject.version || 1, 32);
    }
    scene = checked;
    selectedIds = [...new Set((Array.isArray(selectionSet) ? selectionSet : [selectionSet]).filter(id => scene.objects.some(item => item.id === id)))];
    selectedId = scene.objects.some((item) => item.id === selection) ? selection : selectedIds.at(-1) || null;
    if (selectedId) selectedIds = [...selectedIds.filter(id => id !== selectedId), selectedId];
    revision++;
    setEngineScene(scene);
    engine?.select(selectedIds);
    render();
    updatePromptState();
    if (persist) queueSave();
    else {
      try { localStorage.setItem("vibereal.project.v1", JSON.stringify(currentProjectDocument())); }
      catch { /* The saved project remains available from the app data folder. */ }
    }
  }
  function change(step, selection = selectedId, selectionSet = selectedIds) {
    try {
      const next = copy(scene);
      step(next);
      apply(next, selection, true, selectionSet);
      return true;
    } catch (error) { notice(error.message); renderInspector(); return false; }
  }
  function hasQuestDataProject() {
    return Boolean(browserProject?.version >= 13 && browserProject.ui && browserProject.levels?.length);
  }
  function updateQuestDataMenu() {
    const button = $("project-menu").querySelector('[data-action="quest-data"]');
    if (!button) return;
    button.hidden = !hasQuestDataProject();
    button.disabled = mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || conflict;
  }
  function updateAudioAssetMenu() {
    const button = $("project-menu").querySelector('[data-action="audio-assets"]');
    if (button) button.disabled = mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || audioAssetsSaving || conflict;
  }
  function supportsAIRealtime() {
    if (settings.provider !== "openai" || !(settings.hasKeys?.openai ?? settings.hasKey)) return false;
    try {
      const endpoint = new URL(settings.endpoint);
      return endpoint.protocol === "https:" && endpoint.hostname.toLowerCase() === "api.openai.com" && (!endpoint.port || endpoint.port === "443") && endpoint.pathname.replace(/\/+$/, "") === "/v1" && !endpoint.search && !endpoint.hash && !endpoint.username && !endpoint.password;
    } catch { return false; }
  }
  function supportsAISoundEffects() { return settings.hasKeys?.elevenlabs === true; }
  function updateAIImageMenu() {
    const button = $("project-menu").querySelector('[data-action="ai-image-assets"]');
    if (button) button.disabled = !browserProject || mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || audioAssetsSaving || aiImageSaving || conflict;
  }
  function selectedSkeletalAsset() {
    const objects=scene.objects||[],assets=Array.isArray(scene.assets)?scene.assets:browserProject?.assets;
    const resolve=object=>{const asset=assets?.find(item=>item.id===object?.assetId);return object&&asset?.skeletalGltf?{object,asset}:null;};
    return resolve(objects.find(item=>item.id===selectedId))||objects.map(resolve).find(Boolean)||null;
  }
  function updateAIAnimationMenu() {
    const button=$("project-menu").querySelector('[data-action="ai-animation"]');
    if(button)button.disabled=!browserProject||!selectedSkeletalAsset()||mode!=="edit"||pending||previewBusy||graphicsSaving||questDataSaving||audioAssetsSaving||aiAnimationSaving||conflict;
  }
  function showAIAnimationError(message="") {
    const node=$("ai-animation-error");node.textContent=message;node.hidden=!message;
  }
  function invalidateAIAnimationDraft() {
    if(!aiAnimationDraft)return;
    aiAnimationDraft=null;$("ai-animation-save").disabled=true;$("ai-animation-status").textContent="요청이 바뀌었습니다. 새 동작 설명으로 다시 생성하세요.";
  }
  function openAIAnimationDialog() {
    const target=selectedSkeletalAsset();
    if(!browserProject||!target||mode!=="edit"||pending||previewBusy||aiAnimationSaving||conflict)return;
    if(settings.provider==="local"){notice("AI 애니메이션 생성에는 설정에서 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.");return;}
    aiAnimationTarget={revision,levelID:browserProject.activeLevelId,objectID:target.object.id,assetID:target.asset.id};aiAnimationDraft=null;
    $("ai-animation-prompt").value="";$("ai-animation-name").value="AI 생성 동작";$("ai-animation-duration").value="2";$("ai-animation-license").value="";
    $("ai-animation-save").disabled=true;$("ai-animation-generate").disabled=false;$("ai-animation-status").textContent=`대상: ${target.object.name} · ${target.asset.name}`;$("ai-animation-status").hidden=false;showAIAnimationError();
    $("ai-animation-dialog").showModal();$("ai-animation-prompt").focus();
  }
  async function generateAIAnimation() {
    const target=aiAnimationTarget,prompt=$("ai-animation-prompt").value.trim(),name=$("ai-animation-name").value.trim(),duration=Number($("ai-animation-duration").value);
    if(!target||!prompt||[...prompt].length>2000||!name||[...name].length>80||!Number.isFinite(duration)||duration<.1||duration>30){showAIAnimationError("동작 설명, 고유한 클립 이름과 0.1~30초 길이를 확인하세요.");return;}
    const current=selectedSkeletalAsset();
    if(!current||revision!==target.revision||current.object.id!==target.objectID||current.asset.id!==target.assetID){showAIAnimationError("선택된 스켈레탈 에셋이 바뀌었습니다. 다시 열어 주세요.");return;}
    let joints;
    try{joints=window.VibeSkeletalAssets.animationRig(JSON.parse(current.asset.skeletalGltf));}
    catch(error){showAIAnimationError(error.message||"스켈레톤 정보를 읽지 못했습니다.");return;}
    if(current.asset.animationClips?.some(clip=>clip.name===name)){showAIAnimationError("같은 이름의 애니메이션 클립이 이미 있습니다.");return;}
    aiAnimationDraft=null;$("ai-animation-save").disabled=true;$("ai-animation-generate").disabled=true;$("ai-animation-prompt").disabled=true;$("ai-animation-name").disabled=true;$("ai-animation-duration").disabled=true;$("ai-animation-status").textContent="키프레임을 생성하는 중입니다. 공급자 요금이 발생할 수 있습니다.";$("ai-animation-status").hidden=false;showAIAnimationError();
    const controller=new AbortController();aiAnimationAbort=controller;
    try{
      const result=await backend("/api/assets/generate-animation","POST",{prompt,name,duration,joints},controller.signal);
      if(controller.signal.aborted||aiAnimationTarget!==target)return;
      if(!result||result.name!==name||!Array.isArray(result.tracks)||!result.tracks.length||!result.creator||!result.creationTool)throw new Error("공급자가 유효한 애니메이션 결과 또는 제공자 정보를 반환하지 않았습니다.");
      aiAnimationDraft=result;$("ai-animation-save").disabled=false;$("ai-animation-status").textContent=`${result.tracks.length}개 관절 track, ${duration}초 클립을 생성했습니다. 저장한 뒤 애니메이션 미리보기 목록에서 선택할 수 있습니다.`;
    }catch(error){showAIAnimationError(error.name==="AbortError"?"애니메이션 생성을 취소했습니다.":"애니메이션을 생성하지 못했습니다. "+(error.message||""));}
    finally{if(aiAnimationAbort===controller)aiAnimationAbort=null;if(aiAnimationTarget===target){$("ai-animation-generate").disabled=false;$("ai-animation-prompt").disabled=false;$("ai-animation-name").disabled=false;$("ai-animation-duration").disabled=false;}}
  }
  async function saveAIAnimation() {
    const target=aiAnimationTarget,result=aiAnimationDraft,license=$("ai-animation-license").value.trim();
    if(!target||!result||aiAnimationSaving)return;
    if(!license||[...license].length>128){showAIAnimationError("확인한 사용 조건을 1~128자로 입력하세요.");return;}
    aiAnimationSaving=true;$("ai-animation-save").disabled=true;$("ai-animation-save").textContent="추가 중…";updateAIAnimationMenu();
    try{
      if(mode!=="edit"||!browserProject||revision!==target.revision||browserProject.activeLevelId!==target.levelID)throw new Error("애니메이션 생성 중 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      const sourceAssets=Array.isArray(scene.assets)?scene.assets:browserProject.assets;
      const current=sourceAssets?.find(item=>item.id===target.assetID&&item.skeletalGltf),object=scene.objects?.find(item=>item.id===target.objectID&&item.assetId===target.assetID);
      if(!current||!object)throw new Error("선택된 스켈레탈 에셋을 찾지 못했습니다.");
      if(current.animationClips?.some(clip=>clip.name===result.name))throw new Error("같은 이름의 클립이 이미 있습니다. 다른 이름으로 생성하세요.");
      if((current.animationClips?.length||0)>=32)throw new Error("스켈레탈 에셋에는 애니메이션 클립을 32개까지 저장할 수 있습니다.");
      if(needsSave||queuedScene||saveActive)await flushSave();
      if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 먼저 해결하세요.");
      const updated=copy(scene);if(!Array.isArray(updated.assets))updated.assets=copy(browserProject.assets||[]);
      const asset=updated.assets.find(item=>item.id===target.assetID);
      const appended=window.VibeSkeletalAssets.appendGeneratedAnimation(asset.skeletalGltf,result);
      asset.skeletalGltf=appended.payload;asset.animationClips=[...(asset.animationClips||[]),appended.clip];
      asset.tags=[...new Set([...(asset.tags||[]),"ai-generated"])];asset.license=license;asset.creator=result.creator;asset.creationTool=result.creationTool;asset.sourceUrl=result.sourceUrl||"";
      const previousVersion=browserProject.version;browserProject.version=Math.max(browserProject.version||1,36);
      try{apply(updated,target.objectID);}catch(error){browserProject.version=previousVersion;throw error;}
      await flushSave();
      if(conflict||needsSave)throw new Error("생성한 클립을 앱 저장소에 저장하지 못했습니다. 프로젝트 메뉴에서 파일로 저장한 뒤 다시 확인하세요.");
      $("ai-animation-dialog").close();notice(`AI 애니메이션 ‘${appended.clip.name}’을 프로젝트에 추가했습니다. 속성의 미리보기 목록에서 재생을 선택할 수 있습니다.`);
    }catch(error){showAIAnimationError(error.message||"애니메이션 클립을 프로젝트에 추가하지 못했습니다.");}
    finally{aiAnimationSaving=false;$("ai-animation-save").textContent="프로젝트에 추가";$("ai-animation-save").disabled=!aiAnimationDraft;updateAIAnimationMenu();}
  }
  function closeAIAnimationDialog() {
    if(aiAnimationAbort&&!aiAnimationAbort.signal.aborted)aiAnimationAbort.abort();
    $("ai-animation-prompt").disabled=false;$("ai-animation-name").disabled=false;$("ai-animation-duration").disabled=false;$("ai-animation-generate").disabled=false;
    aiAnimationTarget=null;aiAnimationDraft=null;$("ai-animation-status").hidden=true;showAIAnimationError();
  }
  function showAIModelError(message="") {
    const node=$("ai-model-error");node.textContent=message;node.hidden=!message;
  }
  function clearAIModelPreview() {
    const canvas=$("ai-model-preview"),context=canvas.getContext("2d");
    context.clearRect(0,0,canvas.width,canvas.height);canvas.hidden=true;
  }
  function drawAIModelPreview(mesh) {
    const canvas=$("ai-model-preview"),context=canvas.getContext("2d"),ratio=Math.min(window.devicePixelRatio||1,2),width=520,height=300;
    canvas.width=Math.round(width*ratio);canvas.height=Math.round(height*ratio);canvas.style.width="100%";canvas.style.height="auto";canvas.hidden=false;
    context.setTransform(ratio,0,0,ratio,0,0);context.fillStyle="#111820";context.fillRect(0,0,width,height);
    const vertices=mesh.vertices,indices=mesh.indices,points=[];
    for(let i=0;i<vertices.length;i+=3){const x=vertices[i],y=vertices[i+1],z=vertices[i+2];points.push({x:(x-z)*.707,y:(x+z)*.34-y*.88,depth:x+z+y*.25});}
    const extent=Math.max(...points.map(point=>Math.abs(point.x)),...points.map(point=>Math.abs(point.y)),.1),scale=106/extent;
    const projected=points.map(point=>({x:width/2+point.x*scale,y:height/2+point.y*scale,depth:point.depth}));
    const triangles=[];
    for(let i=0;i<indices.length;i+=3){const a=indices[i],b=indices[i+1],c=indices[i+2],pa=vertices.slice(a*3,a*3+3),pb=vertices.slice(b*3,b*3+3),pc=vertices.slice(c*3,c*3+3),u=pb.map((value,k)=>value-pa[k]),v=pc.map((value,k)=>value-pa[k]),normal=[u[1]*v[2]-u[2]*v[1],u[2]*v[0]-u[0]*v[2],u[0]*v[1]-u[1]*v[0]],light=Math.max(.16,Math.abs((normal[0]*.35+normal[1]*.8+normal[2]*.4)/(Math.hypot(...normal)||1)));triangles.push({points:[projected[a],projected[b],projected[c]],depth:(projected[a].depth+projected[b].depth+projected[c].depth)/3,light});}
    triangles.sort((a,b)=>a.depth-b.depth);
    for(const triangle of triangles){context.beginPath();triangle.points.forEach((point,index)=>index?context.lineTo(point.x,point.y):context.moveTo(point.x,point.y));context.closePath();const shade=Math.round(62+triangle.light*118);context.fillStyle=`rgb(${Math.round(shade*.77)} ${shade} ${Math.round(shade*1.14)})`;context.fill();context.strokeStyle="rgba(225,241,246,.38)";context.lineWidth=.7;context.stroke();}
    context.fillStyle="#b7c2ca";context.font="12px system-ui";context.textAlign="center";context.fillText("저폴리 단색 메시 미리보기 · UV/텍스처 없음",width/2,height-14);
  }
  function openAIModelDialog(object=currentObject()) {
    if(!browserProject||!object||object.type==="player"||mode!=="edit"||pending||previewBusy||aiModelSaving||conflict)return;
    if(settings.provider==="local"){notice("AI 3D 모델 생성에는 설정에서 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.");return;}
    aiModelTarget={revision,levelID:browserProject.activeLevelId,objectID:object.id};aiModelDraft=null;
    $("ai-model-prompt").value="";$("ai-model-name").value="AI 생성 모델";$("ai-model-license").value="";
    $("ai-model-save").disabled=true;$("ai-model-generate").disabled=false;$("ai-model-status").textContent=`대상: ${object.name} · 생성 결과는 확인한 뒤 이 오브젝트에 새 메시 에셋으로 저장됩니다.`;$("ai-model-status").hidden=false;clearAIModelPreview();showAIModelError();
    $("ai-model-dialog").showModal();$("ai-model-prompt").focus();
  }
  function invalidateAIModelDraft() {
    if(!aiModelDraft)return;
    aiModelDraft=null;$("ai-model-save").disabled=true;clearAIModelPreview();$("ai-model-status").textContent="설명이 바뀌었습니다. 새 메시를 생성해 미리 본 뒤 저장하세요.";
  }
  async function generateAIModel() {
    const target=aiModelTarget,prompt=$("ai-model-prompt").value.trim();
    if(!target||!prompt||[...prompt].length>2000){showAIModelError("3D 모델 설명을 1~2,000자로 입력하세요.");return;}
    if(revision!==target.revision||browserProject?.activeLevelId!==target.levelID||!scene.objects?.some(item=>item.id===target.objectID)){showAIModelError("프로젝트나 대상 오브젝트가 바뀌었습니다. 다시 열어 주세요.");return;}
    aiModelDraft=null;$("ai-model-save").disabled=true;$("ai-model-generate").disabled=true;$("ai-model-prompt").disabled=true;$("ai-model-status").textContent="저폴리 메시를 생성하는 중입니다. 공급자 요금이 발생할 수 있습니다.";$("ai-model-status").hidden=false;showAIModelError();
    const controller=new AbortController();aiModelAbort=controller;
    try{
      const result=await backend("/api/assets/generate-model","POST",{prompt},controller.signal);
      if(controller.signal.aborted||aiModelTarget!==target)return;
      if(!result?.mesh||!Array.isArray(result.mesh.vertices)||!Array.isArray(result.mesh.indices)||result.mesh.vertices.length<12||result.mesh.indices.length<12||!result.creator||!result.creationTool)throw new Error("공급자가 유효한 메시 또는 제공자 정보를 반환하지 않았습니다.");
      aiModelDraft=result;drawAIModelPreview(result.mesh);$("ai-model-save").disabled=false;$("ai-model-status").textContent=`정점 ${result.mesh.vertices.length/3}개 · 삼각형 ${result.mesh.indices.length/3}개. 미리본 뒤 사용 조건을 기록해 저장하세요.`;
    }catch(error){if(aiModelTarget===target)showAIModelError(error.name==="AbortError"?"3D 모델 생성을 취소했습니다.":"3D 모델을 생성하지 못했습니다. "+(error.message||""));}
    finally{if(aiModelAbort===controller)aiModelAbort=null;if(aiModelTarget===target){$("ai-model-generate").disabled=false;$("ai-model-prompt").disabled=false;}}
  }
  async function saveAIModel() {
    const target=aiModelTarget,result=aiModelDraft,license=$("ai-model-license").value.trim(),name=$("ai-model-name").value.trim();
    if(!target||!result||aiModelSaving)return;
    if(!name||[...name].length>80||!license||[...license].length>128){showAIModelError("모델 이름은 1~80자, 확인한 사용 조건은 1~128자로 입력하세요.");return;}
    aiModelSaving=true;$("ai-model-save").disabled=true;$("ai-model-save").textContent="저장 중…";$("ai-model-dialog").querySelectorAll("[data-close]").forEach(button=>button.disabled=true);
    try{
      if(mode!=="edit"||!browserProject||revision!==target.revision||browserProject.activeLevelId!==target.levelID)throw new Error("모델 생성 중 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      if(needsSave||queuedScene||saveActive)await flushSave();
      if(aiModelTarget!==target||revision!==target.revision||browserProject?.activeLevelId!==target.levelID)throw new Error("대상 오브젝트나 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 먼저 해결하세요.");
      const updated=copy(browserProject),level=projectLevel(updated,target.levelID),object=level?.scene?.objects?.find(item=>item.id===target.objectID);
      if(!level||!object)throw new Error("모델을 연결할 대상 오브젝트가 프로젝트에 없습니다.");
      const assetID="mesh_"+crypto.randomUUID().replaceAll("-","");
      updated.assets||=[];
      if(updated.assets.some(asset=>asset.id===assetID))throw new Error("새 메시 에셋 ID가 이미 사용 중입니다. 다시 저장하세요.");
      const model={...result.mesh,name};
      updated.assets.push({id:assetID,name,kind:"mesh",model,tags:["ai-generated"],license,sourceUrl:result.sourceUrl||"",creator:result.creator,creationTool:result.creationTool});
      object.assetId=assetID;delete object.model;
      updated.version=Math.max(updated.version||1,36);
      const next=sceneFromProject(updated,target.levelID),checked=validateCandidate(next,updated),previousProject=browserProject;
      browserProject=updated;replaceProjectOnSave=true;
      try{apply(checked,target.objectID);}catch(error){browserProject=previousProject;throw error;}
      await flushSave();
      if(conflict||needsSave)throw new Error("생성한 모델을 앱 저장소에 저장하지 못했습니다. 프로젝트 메뉴에서 파일로 저장한 뒤 다시 확인하세요.");
      $("ai-model-dialog").close();notice(`AI 모델 ‘${name}’을 새 메시 에셋으로 저장해 ‘${object.name}’에 연결했습니다.`);
    }catch(error){showAIModelError(error.message||"3D 모델을 프로젝트에 저장하지 못했습니다.");}
    finally{aiModelSaving=false;$("ai-model-dialog").querySelectorAll("[data-close]").forEach(button=>button.disabled=false);$("ai-model-save").textContent="프로젝트에 저장";$("ai-model-save").disabled=!aiModelDraft;}
  }
  function closeAIModelDialog() {
    if(aiModelAbort&&!aiModelAbort.signal.aborted)aiModelAbort.abort();
    $("ai-model-prompt").disabled=false;$("ai-model-generate").disabled=false;aiModelTarget=null;aiModelDraft=null;$("ai-model-status").hidden=true;clearAIModelPreview();showAIModelError();
  }
  function updateProjectCameraMenu() {
    const button = $("project-menu").querySelector('[data-action="camera-settings"]');
    if (button) button.disabled = mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || conflict;
  }
  function projectForCameraMode() {
    if (browserProject) return browserProject;
    const levelScene = copy(scene), assets = Array.isArray(levelScene.assets) ? copy(levelScene.assets) : [];
    delete levelScene.assets;
    return {version:24,name:scene.name,startLevelId:"level-1",activeLevelId:"level-1",assets,
      levels:[{id:"level-1",scene:levelScene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
  }
  function projectUIState(project) {
    if(!project)return null;
    return {version:project.version,hasUI:Object.prototype.hasOwnProperty.call(project,"ui"),ui:project.ui};
  }
  function restoreProjectUIState(project,state) {
    if(!project||!state)return project;
    const next=copy(project);next.version=state.version;
    if(state.hasUI)next.ui=state.ui;else delete next.ui;
    return next;
  }
  function ensureProjectCameraFormat(project) {
    project.version = Math.max(project.version || 1,24);
    project.projectFunctions ||= [];
    project.prefabs ||= [];
    project.prefabInstances ||= [];
    project.prefabRuleOrders ||= {};
    project.componentTypes ||= [];
    return project;
  }
  function openProjectCameraDialog() {
    if (mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || conflict) return;
    $("project-camera-mode").value = browserProject?.defaultCameraMode || "follow";
    $("project-camera-dialog").showModal();
  }
  function saveProjectCameraMode() {
    const modeValue = $("project-camera-mode").value;
    if (!["follow","firstPerson","topDown","fixed"].includes(modeValue)) { notice("프로젝트 기본 카메라 시점을 확인하세요."); return; }
    const project = ensureProjectCameraFormat(browserProject || projectForCameraMode());
    project.defaultCameraMode = modeValue;
    browserProject = project;
    replaceProjectOnSave = true;
    revision++;
    queueSave();
    render();
    $("project-camera-dialog").close();
    notice("프로젝트 기본 카메라 시점을 저장했습니다.");
  }
  function updateGameUIMenu() {
    const button=$("project-menu").querySelector('[data-action="game-ui"]');
    if(button){button.hidden=!browserProject?.levels?.length;button.disabled=mode!=="edit"||pending||previewBusy||graphicsSaving||questDataSaving||audioAssetsSaving||gameUISaving||conflict;}
  }
  async function saveGameUIDraft(ui) {
    if(!browserProject?.levels?.length)throw new Error("레벨이 있는 프로젝트를 열어야 Game UI를 저장할 수 있습니다.");
    if(mode!=="edit"||pending||previewBusy||graphicsSaving||questDataSaving||audioAssetsSaving||gameUISaving||conflict)throw new Error("현재 작업이 끝난 뒤 Game UI를 저장하세요.");
    if(needsSave||queuedScene||saveActive)await flushSave();
    if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 먼저 해결하세요.");
    if(diskRevision===null)throw new Error("프로젝트 수정 번호를 확인할 수 없습니다. 앱 연결을 확인하고 새로고침하세요.");
    gameUISaving=true;updateGameUIMenu();
    const before=projectUIState(browserProject);
    const intentToken=creativeIntentState.projectToken;
    try {
      const updated=copy(browserProject);updated.version=Math.max(updated.version||1,13);updated.ui=copy(ui);
      const checked=validateCandidate(sceneFromProject(updated),updated);
      const document=projectSnapshot(checked,updated);
      const saved=await backend("/api/project","PUT",{game:document,baseRevision:diskRevision});
      diskRevision=saved.revision||diskRevision;
      browserProject=updated;replaceProjectOnSave=true;
      apply(checked,selectedId,true,selectedIds,false,null,before);
      if (intentToken) creativeIntentProjectIdentity(intentToken,document);
      showSave("자동 저장됨");
      notice("게임 화면을 프로젝트에 적용했습니다. 실행 취소로 되돌릴 수 있습니다.");
    } catch(error) {
      if(error.status===409){conflict=true;showSave("다른 창에서 변경됨",true);render();}
      throw error;
    } finally { gameUISaving=false;updateGameUIMenu(); }
  }
  function openGameUIDialog() { gameUIEditor?.open(); }
  function questDataField(labelText, control, className = "field") {
    const label = el("label", null, className);
    label.append(el("span", labelText), control);
    return label;
  }
  function appendQuestDataRow(container, value) {
    const row = el("section", null, "quest-data-row");
    row.dataset.questRow = "true";
    row.setAttribute("role","group");
    row.setAttribute("aria-label",value.name || "새 변수");
    const legend = el("strong", value.name || "새 변수");
    const remove = el("button", "행 삭제", "inline-action");
    remove.type = "button";
    remove.addEventListener("click", () => row.remove());
    const title = el("div", null, "quest-data-row-title");
    title.append(legend, remove);
    const id = el("input"); id.type = "text"; id.maxLength = 64; id.value = value.id || ""; id.dataset.questField = "id";
    id.setAttribute("aria-label", "변수 ID");
    const name = el("input"); name.type = "text"; name.maxLength = 80; name.value = value.name || ""; name.dataset.questField = "name";
    name.setAttribute("aria-label", "변수 이름");
    const type = el("select"); type.dataset.questField = "type"; type.dataset.previousType = value.type || "boolean";
    for (const [optionValue,labelText] of Object.entries({boolean:"참/거짓",number:"숫자",string:"문자열",stringList:"문자열 목록"})) {
      const option = el("option",labelText); option.value = optionValue; type.append(option);
    }
    type.value = value.type || "boolean";
    const initial = el("textarea"); initial.rows = 3; initial.spellcheck = false; initial.dataset.questField = "initial";
    initial.value = JSON.stringify(value.initial ?? false,null,2);
    initial.setAttribute("aria-label", "초기값 JSON");
    const options = el("textarea"); options.rows = 2; options.spellcheck = false; options.dataset.questField = "options";
    options.value = JSON.stringify(value.options || [],null,2); options.setAttribute("aria-label", "문자열 선택지 JSON");
    const optionsField = questDataField("문자열 선택지 JSON",options,"field quest-data-options");
    optionsField.hidden = type.value !== "string";
    type.addEventListener("change",() => {
      const defaults = {boolean:false,number:0,string:"",stringList:[]};
      if (type.value !== type.dataset.previousType) initial.value = JSON.stringify(defaults[type.value],null,2);
      if (type.value !== "string") options.value = "[]";
      type.dataset.previousType = type.value;
      optionsField.hidden = type.value !== "string";
    });
    name.addEventListener("input",() => { legend.textContent = name.value.trim() || "새 변수"; });
    row.append(title,
      questDataField("변수 ID",id),
      questDataField("변수 이름",name),
      questDataField("자료형",type),
      questDataField("초기값 JSON",initial,"field quest-data-initial"),
      optionsField);
    container.append(row);
    return row;
  }
  function openQuestDataDialog() {
    if (!hasQuestDataProject() || mode !== "edit" || pending || previewBusy || graphicsSaving || conflict) return;
    const variables = window.VibeQuestData.editableGameVariables(window.VibeQuestData.projectGameVariables(browserProject));
    const rows = $("quest-data-rows"); rows.replaceChildren();
    variables.forEach(value => appendQuestDataRow(rows,value));
    $("quest-data-error").hidden = true;
    $("quest-data-error").textContent = "";
    $("quest-data-dialog").showModal();
    rows.querySelector('[data-quest-field="id"]')?.focus();
  }
  function readQuestDataRows() {
    return [...$("quest-data-rows").querySelectorAll("[data-quest-row]")].map((row,index) => {
      const field = name => row.querySelector(`[data-quest-field="${name}"]`);
      const value = {id:field("id").value.trim(),name:field("name").value.trim(),type:field("type").value};
      try { value.initial = JSON.parse(field("initial").value); }
      catch { throw new Error(`변수 ${index+1}의 초기값 JSON을 확인하세요.`); }
      try { value.options = JSON.parse(field("options").value || "[]"); }
      catch { throw new Error(`변수 ${index+1}의 선택지 JSON을 확인하세요.`); }
      return value;
    });
  }
  function addQuestDataRow() {
    const rows = $("quest-data-rows"), used = new Set([...rows.querySelectorAll('[data-quest-field="id"]')].map(input=>input.value.trim()));
    let suffix = 1, id;
    do { id = `quest_${suffix++}`; } while (used.has(id));
    const row = appendQuestDataRow(rows,{id,name:`새 변수 ${suffix-1}`,type:"boolean",initial:false,options:[]});
    row.querySelector('[data-quest-field="id"]').focus();
  }
  async function saveQuestData() {
    if (!hasQuestDataProject() || mode !== "edit" || questDataSaving || conflict) return;
    const button = $("quest-data-apply"), errorNode = $("quest-data-error");
    const controls = [...$("quest-data-dialog").querySelectorAll("input,select,textarea,button")];
    errorNode.hidden = true; errorNode.textContent = ""; controls.forEach(control=>control.disabled=true); questDataSaving = true; updateQuestDataMenu();
    const intentToken = creativeIntentState.projectToken;
    try {
      if (needsSave || queuedScene || saveActive) await flushSave();
      if (conflict || needsSave) throw new Error("먼저 대기 중인 프로젝트 저장을 해결한 뒤 다시 적용하세요.");
      const entries = readQuestDataRows();
      const previousGameData = window.VibeQuestData.snapshotProjectGameData(browserProject);
      const updated = window.VibeQuestData.syncProject(browserProject,entries);
      if (JSON.stringify(updated) === JSON.stringify(browserProject)) {
        $("quest-data-dialog").close(); notice("퀘스트·보상 데이터 변경 사항이 없습니다."); return;
      }
      const checked = validateCandidate(sceneFromProject(updated),updated);
      if (diskRevision === null) throw new Error("프로젝트 수정 번호를 확인할 수 없습니다. 앱 연결을 확인하고 새로고침하세요.");
      const project = projectSnapshot(checked,updated);
      const saved = await backend("/api/project","PUT",{game:project,baseRevision:diskRevision});
      diskRevision = saved.revision || diskRevision;
      browserProject = updated;
      apply(checked,selectedId,true,selectedIds,false,previousGameData);
      if (intentToken) creativeIntentProjectIdentity(intentToken,project);
      showSave("자동 저장됨");
      $("quest-data-dialog").close();
      notice("퀘스트·보상 데이터를 모든 레벨에 적용했습니다.");
    } catch (error) {
      errorNode.textContent = error.message || "퀘스트·보상 데이터를 저장하지 못했습니다.";
      errorNode.hidden = false;
      if (error.status === 409) { conflict = true; showSave("다른 창에서 변경됨",true); render(); }
    } finally {
      questDataSaving = false; controls.forEach(control=>control.disabled=false); button.disabled = false; updateQuestDataMenu();
    }
  }
  function projectAudioAssets() {
    return browserProject ? (browserProject.assets || []) : (scene?.assets || []);
  }
  function projectPNGDimensions(encoded) {
    if (typeof encoded !== "string" || encoded.length < 32) throw new Error("프로젝트 PNG 헤더를 확인하세요.");
    let header;
    try { header = atob(encoded.slice(0,32)); } catch { throw new Error("프로젝트 PNG 헤더를 확인하세요."); }
    const bytes=Uint8Array.from(header,character=>character.charCodeAt(0));
    const signature=[137,80,78,71,13,10,26,10];
    if(bytes.length!==24||signature.some((value,index)=>bytes[index]!==value)||String.fromCharCode(...bytes.subarray(12,16))!=="IHDR")
      throw new Error("프로젝트 PNG 헤더를 확인하세요.");
    const view=new DataView(bytes.buffer),width=view.getUint32(16),height=view.getUint32(20);
    if(!width||!height||width>2048||height>2048)throw new Error("PNG 한 변은 1~2048픽셀이어야 합니다.");
    return {width,height};
  }
  const projectPNGCRC32Table=Uint32Array.from({length:256},(_,index)=>{
    let value=index;
    for(let bit=0;bit<8;bit++)value=value&1?0xedb88320^(value>>>1):value>>>1;
    return value>>>0;
  });
  const projectPNGCriticalChunks=new Set(["IHDR","PLTE","IDAT","IEND"]);
  function projectPNGCRC32(bytes,start,end) {
    let value=0xffffffff;
    for(let index=start;index<end;index++)value=projectPNGCRC32Table[(value^bytes[index])&0xff]^(value>>>8);
    return (value^0xffffffff)>>>0;
  }
  function inspectProjectPNG(bytes) {
    const signature=[137,80,78,71,13,10,26,10];
    if(bytes.length<8||signature.some((value,index)=>bytes[index]!==value))throw new Error("유효한 PNG 파일이 아닙니다.");
    const view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);
    let offset=8,width=0,height=0,paletteSeen=false,idatSeen=false,idatEnded=false,ended=false;
    while(offset<bytes.length) {
      if(bytes.length-offset<12)throw new Error("PNG 청크가 잘렸습니다.");
      const length=view.getUint32(offset,false);
      if(length>bytes.length-offset-12)throw new Error("PNG 청크 길이가 파일 범위를 벗어났습니다.");
      const dataEnd=offset+8+length,kind=String.fromCharCode(...bytes.subarray(offset+4,offset+8));
      if(!/^[A-Za-z]{4}$/.test(kind)||bytes[offset+6]>=97&&bytes[offset+6]<=122)throw new Error("PNG 청크 종류를 확인하세요.");
      if(bytes[offset+4]>=65&&bytes[offset+4]<=90&&!projectPNGCriticalChunks.has(kind))throw new Error("지원하지 않는 PNG 필수 청크 "+kind+"입니다.");
      if(projectPNGCRC32(bytes,offset+4,dataEnd)!==view.getUint32(dataEnd,false))throw new Error("PNG 청크 CRC가 일치하지 않습니다.");
      if(kind==="acTL"||kind==="fcTL"||kind==="fdAT")throw new Error("애니메이션 PNG는 텍스처 맵으로 지원하지 않습니다.");
      if(offset===8) {
        if(kind!=="IHDR"||length!==13)throw new Error("PNG 첫 청크는 IHDR이어야 합니다.");
        width=view.getUint32(offset+8,false);height=view.getUint32(offset+12,false);
        if(!width||!height||width>2048||height>2048)throw new Error("PNG 크기는 각 변 1~2048픽셀이어야 합니다.");
      }
      if(offset!==8&&kind==="IHDR"||kind==="PLTE"&&(paletteSeen||idatSeen)||kind==="IDAT"&&idatEnded)
        throw new Error("PNG 청크의 순서·중복을 확인하세요.");
      if(kind==="PLTE")paletteSeen=true;
      if(kind==="IDAT")idatSeen=true;else if(idatSeen)idatEnded=true;
      offset=dataEnd+4;
      if(kind==="IEND") {
        if(!idatSeen||length!==0||offset!==bytes.length)throw new Error("PNG IEND와 뒤붙인 데이터를 확인하세요.");
        ended=true;break;
      }
    }
    if(!ended)throw new Error("PNG 끝 청크가 없습니다.");
    return {width,height};
  }
  function projectPNGBase64(bytes) {
    let binary="";
    for(let start=0;start<bytes.length;start+=0x8000)binary+=String.fromCharCode(...bytes.subarray(start,Math.min(bytes.length,start+0x8000)));
    return btoa(binary);
  }
  function requestPBRTextureImport(assetID,field) {
    if(mode!=="edit"||!browserProject||projectImageSaving||pending||conflict)return;
    projectImageImportTarget={assetID,field,revision,levelID:browserProject.activeLevelId};
    $("project-image-file").click();
  }
  async function importPBRTexture(file) {
    const target=projectImageImportTarget;projectImageImportTarget=null;
    if(!file||!target)return;
    projectImageSaving=true;renderInspector();
    try {
      if(!browserProject||mode!=="edit")throw new Error("프로젝트 모드에서 PNG를 가져오세요.");
      if(file.type!=="image/png"&&!/\.png$/i.test(file.name))throw new Error("PNG 파일을 선택하세요.");
      if(file.size<24||file.size>4*1024*1024)throw new Error("프로젝트 PNG 원본은 24바이트~4 MiB여야 합니다.");
      const bytes=new Uint8Array(await file.arrayBuffer()),{width,height}=inspectProjectPNG(bytes);
      const decoded=await createImageBitmap(file);
      try { if(decoded.width!==width||decoded.height!==height||!width||!height||width>2048||height>2048)throw new Error("PNG 크기는 각 변 1~2048픽셀이어야 합니다."); }
      finally { decoded.close(); }
      if(revision!==target.revision||browserProject?.activeLevelId!==target.levelID)throw new Error("프로젝트가 변경되었습니다. 메시를 다시 선택하고 PNG를 가져오세요.");
      const current=projectAudioAssets(),images=current.filter(asset=>asset?.kind==="image");
      if(images.length>=64)throw new Error("프로젝트 PNG 이미지는 64개까지 저장할 수 있습니다.");
      const encoded=projectPNGBase64(bytes);
      let encodedTotal=encoded.length,rgbaTotal=width*height*4;
      for(const image of images){
        encodedTotal+=image.png.length;
        const dimensions=projectPNGDimensions(image.png);rgbaTotal+=dimensions.width*dimensions.height*4;
      }
      if(encodedTotal>16*1024*1024)throw new Error("프로젝트 PNG 에셋은 base64 합계 16 MiB까지 저장할 수 있습니다.");
      if(rgbaTotal>32*1024*1024)throw new Error("프로젝트 PNG의 디코딩한 픽셀 합계는 32 MiB까지 저장할 수 있습니다.");
      const meshIndex=browserProject.assets?.findIndex(asset=>asset.id===target.assetID&&(!asset.kind||asset.kind==="mesh"))??-1;
      if(meshIndex<0)throw new Error("PNG를 연결할 메시 에셋을 찾을 수 없습니다.");
      if(!browserProject.assets[meshIndex].model?.texcoords?.length)throw new Error("텍스처 맵을 연결하려면 메시 UV 좌표가 필요합니다.");
      const imageID="image_"+crypto.randomUUID().replaceAll("-","");
      const name=Array.from(file.name.replace(/\.png$/i,"").trim()).slice(0,80).join("")||"가져온 이미지";
      const updated=copy(browserProject);updated.assets=[...updated.assets,{id:imageID,name,kind:"image",png:encoded}];
      updated.assets.find(asset=>asset.id===target.assetID)[target.field]=imageID;
      updated.version=Math.max(updated.version||1,26);
      const checked=validateCandidate(sceneFromProject(updated),updated);
      browserProject=updated;replaceProjectOnSave=true;apply(checked,selectedId,true,selectedIds);
      const labels={baseColorImageId:"기본색",normalImageId:"법선",metalRoughnessImageId:"금속·거칠기"};
      notice((labels[target.field]||"PBR")+" PNG를 가져와 연결했습니다.");
    }catch(error){notice("PBR PNG를 가져오지 못했습니다. "+(error.message||""));}
    finally { projectImageSaving=false;$("project-image-file").value="";renderInspector(); }
  }
  function showAIImageError(message="") {
    const node=$("ai-image-error");node.textContent=message;node.hidden=!message;
  }
  function aiImageMapLabel(field) {
    return ({baseColorImageId:"기본색",normalImageId:"법선",metalRoughnessImageId:"금속·거칠기"})[field]||"PBR";
  }
  function openAIImageDialog(materialTarget = null) {
    if(!browserProject?.levels?.length||mode!=="edit"||pending||previewBusy||graphicsSaving||questDataSaving||audioAssetsSaving||aiImageSaving||aiImageAbort||conflict)return;
    if(settings.provider!=="openai"){notice("AI 이미지 생성을 사용하려면 설정에서 OpenAI 제공자를 선택하세요.");return;}
    const mapField=materialTarget?.mapField||"baseColorImageId",mapLabel=aiImageMapLabel(mapField);
    aiImageTarget={revision,levelID:browserProject.activeLevelId,...(materialTarget?{materialAssetID:materialTarget.assetID,mapField}:{})};aiImageDraft=null;
    $("ai-image-title-text").textContent=materialTarget?"AI "+mapLabel+" 텍스처":"AI 이미지 에셋";
    $("ai-image-prompt").value="";$("ai-image-prompt").placeholder=materialTarget?"예: 게임 재질에 쓸 무광 짙은 청록색 산화 구리 표면":"예: 2D 어드벤처 게임용, 투명 배경의 작은 푸른 수정 아이콘";
    $("ai-image-name").value=materialTarget?"AI "+mapLabel+" 텍스처":"AI 생성 이미지";$("ai-image-license").value="";
    $("ai-image-target").replaceChildren(new Option("새 이미지로 추가",""));
    for(const asset of projectAudioAssets().filter(value=>value?.kind==="image"))$("ai-image-target").add(new Option(asset.name,asset.id));
    $("ai-image-target").closest("label").hidden=Boolean(materialTarget);
    $("ai-image-material-note").hidden=!materialTarget;
    $("ai-image-generate").textContent=materialTarget?mapLabel+" 텍스처 생성":"이미지 생성";
    const preview=$("ai-image-preview");preview.removeAttribute("src");preview.hidden=true;
    $("ai-image-save").disabled=true;$("ai-image-save").textContent=materialTarget?"재질에 적용":"프로젝트에 추가";showAIImageError();
    $("ai-image-dialog").showModal();$("ai-image-prompt").focus();
  }
  async function generateAIImage() {
    const prompt=$("ai-image-prompt").value.trim();
    if(!aiImageTarget||!prompt||[...prompt].length>4000){showAIImageError("이미지 설명을 1~4,000자로 입력하세요.");return;}
    const requestTarget=aiImageTarget;
    aiImageDraft=null;$("ai-image-save").disabled=true;$("ai-image-generate").disabled=true;
    const mapLabel=requestTarget.materialAssetID?aiImageMapLabel(requestTarget.mapField):"";
    const textureMap=requestTarget.materialAssetID?({baseColorImageId:"baseColor",normalImageId:"normal",metalRoughnessImageId:"metalRoughness"})[requestTarget.mapField]:undefined;
    showAIImageError(requestTarget.materialAssetID?mapLabel+" 텍스처 생성 중입니다. 공급자 요금이 발생할 수 있습니다.":"이미지 생성 중입니다. 공급자 요금이 발생할 수 있습니다.");aiImageAbort=new AbortController();
    try{
      const result=await backend("/api/assets/generate-image","POST",{prompt,...(textureMap?{textureMap}:{})},aiImageAbort.signal);
      if(aiImageTarget!==requestTarget||$("ai-image-prompt").value.trim()!==prompt){
        aiImageDraft=null;const preview=$("ai-image-preview");preview.removeAttribute("src");preview.hidden=true;$("ai-image-save").disabled=true;
        showAIImageError("생성 중 설명이나 재질 대상이 바뀌어 이전 결과를 버렸습니다. 현재 설명으로 다시 생성하세요.");return;
      }
      aiImageDraft=result;const preview=$("ai-image-preview");preview.src="data:image/png;base64,"+result.png;preview.hidden=false;
      $("ai-image-save").disabled=false;showAIImageError(aiImageTarget.materialAssetID?"생성한 PNG는 반복 경계 처리를 거쳐 새 프로젝트 이미지로 저장하고 선택한 UV 메시의 "+mapLabel+" 맵에 연결합니다. 맵의 시각적·채널 품질을 미리보기에서 확인하고 사용 조건을 기록하세요.":"생성 결과를 확인한 뒤 새 PNG를 추가하거나 기존 이미지 ID를 유지해 바꾸세요. 사용 조건을 입력해야 저장할 수 있습니다.");
    }catch(error){showAIImageError(error.name==="AbortError"?"이미지 생성 요청을 취소했습니다.":"이미지를 생성하지 못했습니다. "+(error.message||""));}
    finally{aiImageAbort=null;$("ai-image-generate").disabled=false;}
  }
  function validateAIImageLibrary(project, targetID, image) {
    if(typeof image.png!=="string"||image.png.length>Math.ceil((4*1024*1024)/3)*4)throw new Error("프로젝트 PNG 원본은 4 MiB까지 저장할 수 있습니다.");
    const assets=Array.isArray(project.assets)?project.assets:[],images=assets.filter(asset=>asset?.kind==="image"), replacing=targetID!=="";
    if(replacing&&!images.some(asset=>asset.id===targetID))throw new Error("바꿀 프로젝트 이미지 에셋을 찾을 수 없습니다.");
    if(!replacing&&images.length>=64)throw new Error("프로젝트 PNG 이미지는 64개까지 저장할 수 있습니다.");
    let encodedTotal=0,rgbaTotal=0;
    for(const asset of images){
      const next=asset.id===targetID?image:asset;
      encodedTotal+=next.png.length;
      const dimensions=projectPNGDimensions(next.png);rgbaTotal+=dimensions.width*dimensions.height*4;
    }
    if(!replacing){encodedTotal+=image.png.length;const dimensions=projectPNGDimensions(image.png);rgbaTotal+=dimensions.width*dimensions.height*4;}
    if(encodedTotal>16*1024*1024)throw new Error("프로젝트 PNG 에셋은 base64 합계 16 MiB까지 저장할 수 있습니다.");
    if(rgbaTotal>32*1024*1024)throw new Error("프로젝트 PNG의 디코딩한 픽셀 합계는 32 MiB까지 저장할 수 있습니다.");
  }
  async function saveAIImage() {
    const target=aiImageTarget,image=aiImageDraft,license=$("ai-image-license").value.trim(),name=$("ai-image-name").value.trim(),targetID=$("ai-image-target").value;
    if(!target||!image||aiImageSaving)return;
    const isMaterialTexture=Boolean(target.materialAssetID);
    aiImageSaving=true;$("ai-image-save").disabled=true;$("ai-image-save").textContent="저장 중…";
    try{
      if(!license||[...license].length>128)throw new Error("확인한 사용 조건을 1~128자로 입력하세요.");
      if(!name||[...name].length>80)throw new Error("에셋 이름을 1~80자로 입력하세요.");
      if(mode!=="edit"||!browserProject||revision!==target.revision||browserProject.activeLevelId!==target.levelID)throw new Error("이미지를 생성하는 동안 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      if(needsSave||queuedScene||saveActive)await flushSave();
      if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 해결한 뒤 다시 추가하세요.");
      const updated=copy(browserProject);if(!Array.isArray(updated.assets))updated.assets=[];
      const material=target.materialAssetID?updated.assets.find(value=>value.id===target.materialAssetID&&(!value.kind||value.kind==="mesh")):null;
      if(target.materialAssetID&&(!material||!material.model?.texcoords?.length))throw new Error(aiImageMapLabel(target.mapField)+" 텍스처를 적용할 UV 메시를 찾을 수 없습니다. 프로젝트와 메시를 다시 확인하세요.");
      const existing=targetID?updated.assets.find(value=>value.id===targetID):null;
      if(target.materialAssetID&&targetID)throw new Error("재질 텍스처 생성은 새 이미지로 저장해야 합니다.");
      const tags=Array.isArray(existing?.tags)?[...existing.tags]:[];
      if(!tags.some(tag=>String(tag).toLowerCase()==="ai-generated"))tags.push("ai-generated");
      const imageID=targetID||"image_"+crypto.randomUUID().replaceAll("-","");
      const asset={...(existing||{}),id:imageID,name,kind:"image",png:image.png,
        tags,
        license,sourceUrl:image.sourceUrl,creator:image.creator,creationTool:image.creationTool};
      validateAIImageLibrary(updated,targetID,asset);
      if(targetID)updated.assets=updated.assets.map(value=>value.id===targetID?asset:value);else updated.assets=[...updated.assets,asset];
      if(material)material[target.mapField]=imageID;
      updated.version=Math.max(updated.version||1,36);
      const checked=validateCandidate(sceneFromProject(updated),updated);
      browserProject=updated;replaceProjectOnSave=true;apply(checked,selectedId,true,selectedIds);
      $("ai-image-dialog").close();notice(material?"AI "+aiImageMapLabel(target.mapField)+" 텍스처를 프로젝트 이미지로 저장해 선택한 메시 재질에 적용했습니다.":targetID?"PNG를 기존 이미지 에셋에 저장했습니다.":"PNG를 프로젝트 이미지 에셋에 추가했습니다.");
    }catch(error){showAIImageError(error.message||"이미지를 프로젝트에 추가하지 못했습니다.");$("ai-image-save").disabled=false;}
    finally{aiImageSaving=false;$("ai-image-save").textContent=isMaterialTexture?"재질에 적용":$("ai-image-target").value?"기존 이미지 바꾸기":"프로젝트에 추가";updateAIImageMenu();}
  }
  function closeAIImageDialog() {
    if(aiImageAbort&&!aiImageAbort.signal.aborted)aiImageAbort.abort();
    aiImageTarget=null;aiImageDraft=null;const preview=$("ai-image-preview");preview.removeAttribute("src");preview.hidden=true;showAIImageError();
  }
  function audioAssetReferenceCount(assetID) {
    const scenes = browserProject?.levels?.map(level=>level.scene) || [scene];
    let count = 0;
    const visit = value => {
      if (!value || typeof value !== "object") return;
      if (value.type === "playAudio" && value.audioAssetId === assetID) count++;
      for (const child of Array.isArray(value) ? value : Object.values(value)) visit(child);
    };
    for (const levelScene of scenes) visit(levelScene?.logic);
    visit(browserProject?.ui);
    return count;
  }
  function levelStartAudioRules() {
    return (scene?.logic?.rules || []).filter(rule => rule?.event?.type === "start" && Array.isArray(rule.conditions) && rule.conditions.length === 0 && Array.isArray(rule.actions) && rule.actions.length === 1 && rule.actions[0]?.type === "playAudio");
  }
  function renderAudioActions() {
    const selector = $("audio-action-asset"), list = $("audio-actions-list");
    const assets = projectAudioAssets().filter(asset => asset?.kind === "audio");
    const selected = selector.value;
    selector.replaceChildren();
    if (!assets.length) {
      const option = el("option", "먼저 WAV를 가져오세요."); option.value = ""; selector.append(option);
    } else {
      for (const asset of assets) {
        const option = el("option", asset.name); option.value = asset.id; selector.append(option);
      }
      if (assets.some(asset => asset.id === selected)) selector.value = selected;
    }
    const canEdit = mode === "edit" && !pending && !audioAssetsSaving && !conflict && assets.length > 0;
    const add = $("audio-action-add");
    add.disabled = !canEdit || levelStartAudioRules().some(rule => rule.actions[0].audioAssetId === selector.value);
    list.replaceChildren();
    const rules = levelStartAudioRules();
    if (!rules.length) list.append(el("p", "레벨 시작 오디오 행동이 없습니다.", "field-note audio-assets-empty"));
    for (const rule of rules) {
      const action = rule.actions[0], asset = assets.find(item => item.id === action.audioAssetId);
      const row = el("article", null, "audio-action-row"); row.dataset.audioRuleId = rule.id; row.setAttribute("role", "listitem");
      const description = el("div");
      const title = el("strong", asset?.name || "찾을 수 없는 WAV");
      const details = el("span", `${action.bus === "music" ? "음악" : "효과음"} · ${action.loop === true ? "반복" : "한 번"}`);
      description.append(title, details);
      const remove = el("button", "제거", "inline-action"); remove.type = "button"; remove.setAttribute("aria-label", `${title.textContent} 시작 행동 제거`); remove.disabled = !canEdit;
      remove.addEventListener("click", () => removeAudioStartAction(rule.id));
      row.append(description, remove); list.append(row);
    }
  }
  function addAudioStartAction() {
    const assetID = $("audio-action-asset").value, asset = projectAudioAssets().find(item => item?.id === assetID && item.kind === "audio");
    try {
      if (!browserProject || !asset) throw new Error("현재 레벨에 사용할 WAV 오디오 에셋을 선택하세요.");
      if (levelStartAudioRules().some(rule => rule.actions[0].audioAssetId === assetID)) throw new Error("선택한 WAV의 레벨 시작 행동이 이미 있습니다.");
      const bus = $("audio-action-bus").value;
      if (!['effects','music'].includes(bus)) throw new Error("플레이어 믹서 버스를 확인하세요.");
      const ruleIDs = new Set((scene.logic?.rules || []).map(rule => rule.id));
      const ruleID = makeCopyId("audio", ruleIDs);
      const ruleName = `레벨 시작: ${[...asset.name].slice(0,68).join("")}`;
      const action = {type:"playAudio", audioAssetId:assetID, loop:$("audio-action-loop").checked, bus};
      if (!change(next => {
        next.version = Math.max(next.version || 1, 12);
        const previous = next.logic || {};
        const version = Math.max(Number.isInteger(previous.version) ? previous.version : 1, 17);
        const rules = Array.isArray(previous.rules) ? previous.rules : [];
        if (rules.length >= 128) throw new Error("레벨 행동 규칙은 128개까지 저장할 수 있습니다.");
        next.logic = {
          ...previous,
          version,
          variables:Array.isArray(previous.variables) ? previous.variables : [],
          signals:Array.isArray(previous.signals) ? previous.signals : [],
          functions:Array.isArray(previous.functions) ? previous.functions : [],
          rules:[...rules,{id:ruleID,name:ruleName,event:{type:"start"},conditions:[],actions:[action],once:false}],
          ...(version >= 9 ? {stateMachines:Array.isArray(previous.stateMachines) ? previous.stateMachines : []} : {})
        };
      })) return;
      renderAudioAssets(); showAudioAssetError(); notice("레벨 시작 WAV 행동을 추가했습니다. 실행 취소로 되돌릴 수 있습니다.");
    } catch (error) { showAudioAssetError("레벨 시작 행동을 추가하지 못했습니다. " + (error.message || "")); }
  }
  function removeAudioStartAction(ruleID) {
    if (!levelStartAudioRules().some(rule => rule.id === ruleID)) return;
    if (!change(next => { next.logic.rules = next.logic.rules.filter(rule => rule.id !== ruleID); })) return;
    renderAudioAssets(); showAudioAssetError(); notice("레벨 시작 WAV 행동을 제거했습니다. 실행 취소로 되돌릴 수 있습니다.");
  }
  function audioDurationLabel(milliseconds) {
    return `${(milliseconds / 1000).toFixed(3).replace(/0+$/,'').replace(/\.$/,'')}초`;
  }
  function renderAudioAssets() {
    const list = $("audio-assets-list");
    list.replaceChildren();
    const assets = projectAudioAssets().filter(asset=>asset.kind === "audio");
    if (!assets.length) list.append(el("p","아직 WAV 오디오가 없습니다.","field-note audio-assets-empty"));
    for (const asset of assets) {
      const info = window.VibeAudioAssets.inspectBase64(asset.audioWav);
      const refs = audioAssetReferenceCount(asset.id);
      const row = el("article",null,"audio-asset-row");
      row.dataset.audioAssetId = asset.id;
      row.setAttribute("role","listitem");
      const heading = el("div",null,"audio-asset-heading");
      const title = el("strong",asset.name);
      title.title = asset.name;
      const stats = el("span",`${info.channels === 1 ? "모노" : "스테레오"} · ${info.sampleRate.toLocaleString("ko-KR")} Hz · ${info.bitsPerSample} bit · ${audioDurationLabel(info.durationMS)}`);
      heading.append(title,stats);
      const controls = el("div",null,"audio-asset-controls");
      const name = el("input"); name.type="text"; name.maxLength=80; name.value=asset.name; name.setAttribute("aria-label",`${asset.name} 이름`);
      const rename = el("button","이름 변경","inline-action"); rename.type="button";
      rename.addEventListener("click",()=>renameAudioAsset(asset.id,name.value));
      name.addEventListener("keydown",event=>{if(event.key==="Enter"){event.preventDefault();rename.click();}});
      const preview = el("button","미리 듣기","inline-action"); preview.type="button";
      preview.addEventListener("click",()=>previewAudioAsset(asset));
      const replace = el("button","WAV 다시 연결","inline-action"); replace.type="button";
      replace.addEventListener("click",()=>{audioImportTarget=asset.id;$("audio-file").click();});
      const remove = el("button",refs ? `사용 중 (${refs})` : "삭제","inline-action"); remove.type="button"; remove.disabled=refs>0;
      if(refs)remove.title="레벨 행동이나 Game UI 버튼에서 사용 중인 WAV는 먼저 행동에서 제거해야 합니다.";
      remove.addEventListener("click",()=>removeAudioAsset(asset.id));
      controls.append(name,rename,preview,replace,remove);
      row.append(heading,controls);
      list.append(row);
    }
    const importButton=$("audio-asset-import");
    importButton.disabled=assets.length>=window.VibeAudioAssets.MAX_ASSETS || mode!=="edit" || pending || audioAssetsSaving || conflict;
    const aiGenerate=$("audio-ai-generate");
    if(aiGenerate)aiGenerate.disabled=!supportsAIRealtime()||!browserProject?.levels?.length||assets.length>=window.VibeAudioAssets.MAX_ASSETS||mode!=="edit"||pending||audioAssetsSaving||conflict;
    const sfxGenerate=$("audio-sfx-generate");
    if(sfxGenerate)sfxGenerate.disabled=!supportsAISoundEffects()||!browserProject?.levels?.length||assets.length>=window.VibeAudioAssets.MAX_ASSETS||mode!=="edit"||pending||audioAssetsSaving||conflict;
    renderAudioActions();
  }
  function showAudioAssetError(message="") {
    const error=$("audio-assets-error");error.textContent=message;error.hidden=!message;
  }
  function openAudioAssetsDialog() {
    if(mode!=="edit"||pending||previewBusy||graphicsSaving||questDataSaving||audioAssetsSaving||conflict)return;
    showAudioAssetError();resetAIAudioDraft();resetAISoundEffectDraft();$("audio-ai-script").value="";$("audio-ai-license").value="";$("audio-ai-name").value="AI 생성 음성";$("audio-sfx-api-key").value="";$("audio-sfx-prompt").value="";$("audio-sfx-duration").value="5";$("audio-sfx-license").value="";$("audio-sfx-name").value="AI 생성 효과음";updateAISoundEffectKeyStatus();renderAudioAssets();$("audio-assets-dialog").showModal();
  }
  function stopAudioAssetPreview() {
    const preview=$("audio-asset-preview");
    preview.pause();preview.removeAttribute("src");preview.load();preview.hidden=true;
    if(audioPreviewURL){URL.revokeObjectURL(audioPreviewURL);audioPreviewURL=null;}
  }
  function setAIAudioStatus(message="") {
    const status=$("audio-ai-status");status.textContent=message;status.hidden=!message;
  }
  function resetAIAudioDraft(clearInputs=false) {
    if(audioGenerationAbort&&!audioGenerationAbort.signal.aborted)audioGenerationAbort.abort();
    audioGenerationAbort=null;audioAIGenerationInput=null;audioAIDraft=null;
    const preview=$("audio-ai-preview");preview.pause();preview.removeAttribute("src");preview.load();preview.hidden=true;
    if(audioAIPreviewURL){URL.revokeObjectURL(audioAIPreviewURL);audioAIPreviewURL=null;}
    $("audio-ai-save").disabled=true;$("audio-ai-generate").disabled=!supportsAIRealtime()||!browserProject?.levels?.length;
    if(clearInputs){$("audio-ai-script").value="";$("audio-ai-license").value="";$("audio-ai-name").value="AI 생성 음성";}
    setAIAudioStatus();
  }
  function invalidateAIAudioPreviewIfStale() {
    const expected=audioAIDraft||audioAIGenerationInput;
    if(!expected)return;
    const text=$("audio-ai-script").value.trim(),voice=$("audio-ai-voice").value;
    if(text===expected.text&&voice===expected.voice)return;
    resetAIAudioDraft();
    setAIAudioStatus("대본 또는 목소리가 변경되어 이전 미리 듣기를 지웠습니다. 다시 생성하세요.");
  }
  async function generateAIAudioAsset() {
    const text=$("audio-ai-script").value.trim(),voice=$("audio-ai-voice").value,name=$("audio-ai-name").value.trim(),license=$("audio-ai-license").value.trim();
    if(audioAssetsSaving)return;
    if(!supportsAIRealtime()){setAIAudioStatus("AI 음성 생성에는 공식 OpenAI 제공자와 API 키가 필요합니다.");return;}
    if(!browserProject?.levels?.length||mode!=="edit"||pending||conflict){setAIAudioStatus("저장 가능한 프로젝트를 연 뒤 음성을 생성하세요.");return;}
    if(!text||[...text].length>4000){setAIAudioStatus("음성 대본을 1~4,000자로 입력하세요.");return;}
    if(!name||[...name].length>80){setAIAudioStatus("에셋 이름을 1~80자로 입력하세요.");return;}
    if(!license||[...license].length>128){setAIAudioStatus("확인한 사용 조건을 1~128자로 입력하세요.");return;}
    if(projectAudioAssets().filter(asset=>asset?.kind==="audio").length>=window.VibeAudioAssets.MAX_ASSETS){setAIAudioStatus("프로젝트 WAV 오디오는 32개까지 저장할 수 있습니다.");return;}
    resetAIAudioDraft();resetAISoundEffectDraft();
    audioAIGenerationInput={text,voice};
    const target={revision,levelID:browserProject.activeLevelId};
    audioAssetsSaving=true;updateAudioAssetMenu();renderAudioAssets();
    $("audio-ai-generate").disabled=true;$("audio-ai-save").disabled=true;
    setAIAudioStatus("OpenAI Realtime에서 음성을 생성 중입니다. 요청 요금이 발생할 수 있습니다. 창을 닫으면 요청을 취소합니다.");
    audioGenerationAbort=new AbortController();
    try{
      const result=await backend("/api/assets/generate-audio","POST",{text,voice},audioGenerationAbort.signal);
      if(!result||typeof result.audioWav!=="string"||!result.audioWav)throw new Error("WAV 응답이 비어 있습니다.");
      if($("audio-ai-script").value.trim()!==text||$("audio-ai-voice").value!==voice)throw new Error("대본 또는 목소리가 바뀌었습니다. 현재 입력으로 다시 생성하세요.");
      const candidate={id:"audio_preview",name,kind:"audio",audioWav:result.audioWav,tags:["ai-generated"],license,sourceUrl:result.sourceUrl,creator:result.creator,creationTool:result.creationTool};
      window.VibeAudioAssets.validateLibrary([...projectAudioAssets(),candidate]);
      if(revision!==target.revision||browserProject?.activeLevelId!==target.levelID)throw new Error("음성을 생성하는 동안 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      audioAIDraft={...result,target,name,license,text,voice};audioAIGenerationInput=null;
      const bytes=window.VibeAudioAssets.bytesFromBase64(result.audioWav);
      audioAIPreviewURL=URL.createObjectURL(new Blob([bytes],{type:"audio/wav"}));
      const preview=$("audio-ai-preview");preview.src=audioAIPreviewURL;preview.hidden=false;
      $("audio-ai-save").disabled=false;
      setAIAudioStatus(`생성한 ${result.voice} 목소리 WAV를 미리 듣고 저장하세요. 대본은 프로젝트에 저장되지 않습니다.`);
    }catch(error){setAIAudioStatus(error.name==="AbortError"?"음성 생성 요청을 취소했습니다.":"음성을 생성하지 못했습니다. "+(error.message||""));}
    finally{audioGenerationAbort=null;audioAssetsSaving=false;updateAudioAssetMenu();renderAudioAssets();}
  }
  async function saveAIAudioAsset() {
    const draft=audioAIDraft,name=$("audio-ai-name").value.trim(),license=$("audio-ai-license").value.trim();
    if(!draft||audioAssetsSaving)return;
    if(!name||[...name].length>80){setAIAudioStatus("에셋 이름을 1~80자로 입력하세요.");return;}
    if(!license||[...license].length>128){setAIAudioStatus("확인한 사용 조건을 1~128자로 입력하세요.");return;}
    audioAssetsSaving=true;$("audio-ai-save").disabled=true;updateAudioAssetMenu();renderAudioAssets();
    try{
      if(mode!=="edit"||!browserProject||revision!==draft.target.revision||browserProject.activeLevelId!==draft.target.levelID)throw new Error("음성을 생성하는 동안 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      if(needsSave||queuedScene||saveActive)await flushSave();
      if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 해결한 뒤 다시 추가하세요.");
      const updated=copy(browserProject);if(!Array.isArray(updated.assets))updated.assets=[];
      const audioCount=updated.assets.filter(asset=>asset?.kind==="audio").length;
      if(audioCount>=window.VibeAudioAssets.MAX_ASSETS)throw new Error("프로젝트 WAV 오디오는 32개까지 저장할 수 있습니다.");
      const asset={id:"audio_"+crypto.randomUUID().replaceAll("-",""),name,kind:"audio",audioWav:draft.audioWav,tags:["ai-generated"],license,sourceUrl:draft.sourceUrl,creator:draft.creator,creationTool:draft.creationTool};
      window.VibeAudioAssets.validateLibrary([...updated.assets,asset]);
      updated.assets=[...updated.assets,asset];updated.version=Math.max(updated.version||1,36);
      const checked=validateCandidate(sceneFromProject(updated),updated);
      browserProject=updated;replaceProjectOnSave=true;apply(checked,selectedId,true,selectedIds);
      resetAIAudioDraft(true);renderAudioAssets();setAIAudioStatus("AI 생성 WAV를 프로젝트에 추가했습니다.");notice("AI 생성 WAV를 프로젝트 오디오 에셋으로 저장했습니다.");
    }catch(error){setAIAudioStatus("WAV를 프로젝트에 추가하지 못했습니다. "+(error.message||""));$("audio-ai-save").disabled=false;}
    finally{audioAssetsSaving=false;updateAudioAssetMenu();renderAudioAssets();}
  }
  function setAISoundEffectStatus(message="") {
    const status=$("audio-sfx-status");status.textContent=message;status.hidden=!message;
  }
  function updateAISoundEffectKeyStatus() {
    const hasKey=supportsAISoundEffects();
    $("audio-sfx-key-status").textContent=hasKey?"ElevenLabs 키가 운영체제 자격 증명 저장소에 있습니다.":"ElevenLabs 키가 저장되지 않았습니다.";
    $("audio-sfx-key-clear").hidden=!hasKey;
    $("audio-sfx-key-save").disabled=audioAssetsSaving;
  }
  async function saveAISoundEffectAPIKey(clear=false) {
    const input=$("audio-sfx-api-key"),key=input.value.trim();
    if(clear&&!supportsAISoundEffects())return;
    if(!clear&&!key){setAISoundEffectStatus("ElevenLabs API 키를 입력하세요.");return;}
    const save=$("audio-sfx-key-save"),remove=$("audio-sfx-key-clear");save.disabled=true;remove.disabled=true;
    try{
      const result=await backend("/api/settings/sound-effects","PUT",clear?{clearKey:true}:{apiKey:key});
      settings.hasKeys={...(settings.hasKeys||{}),elevenlabs:Boolean(result?.hasKey)};
      input.value="";updateAISoundEffectKeyStatus();renderAudioAssets();
      setAISoundEffectStatus(clear?"저장된 ElevenLabs 키를 삭제했습니다.":"ElevenLabs 키를 운영체제 자격 증명 저장소에 저장했습니다.");
    }catch(error){setAISoundEffectStatus("ElevenLabs 키를 저장하지 못했습니다. "+(error.message||""));}
    finally{save.disabled=false;remove.disabled=!supportsAISoundEffects();}
  }
  function resetAISoundEffectDraft(clearInputs=false) {
    if(audioGenerationAbort&&!audioGenerationAbort.signal.aborted)audioGenerationAbort.abort();
    audioGenerationAbort=null;audioSfxGenerationInput=null;audioSfxDraft=null;
    const preview=$("audio-sfx-preview");preview.pause();preview.removeAttribute("src");preview.load();preview.hidden=true;
    if(audioSfxPreviewURL){URL.revokeObjectURL(audioSfxPreviewURL);audioSfxPreviewURL=null;}
    $("audio-sfx-save").disabled=true;$("audio-sfx-generate").disabled=!supportsAISoundEffects()||!browserProject?.levels?.length;
    if(clearInputs){$("audio-sfx-api-key").value="";$("audio-sfx-prompt").value="";$("audio-sfx-duration").value="5";$("audio-sfx-license").value="";$("audio-sfx-name").value="AI 생성 효과음";}
    setAISoundEffectStatus();
  }
  function invalidateAISoundEffectPreviewIfStale() {
    const expected=audioSfxDraft||audioSfxGenerationInput;
    if(!expected)return;
    const description=$("audio-sfx-prompt").value.trim();
    const durationSeconds=Number($("audio-sfx-duration").value);
    if(description===expected.description&&durationSeconds===expected.durationSeconds)return;
    resetAISoundEffectDraft();
    setAISoundEffectStatus("효과음 설명이나 길이가 바뀌어 이전 미리 듣기를 지웠습니다. 다시 생성하세요.");
  }
  async function generateAISoundEffect() {
    const description=$("audio-sfx-prompt").value.trim(),durationSeconds=Number($("audio-sfx-duration").value),name=$("audio-sfx-name").value.trim(),license=$("audio-sfx-license").value.trim();
    if(audioAssetsSaving)return;
    if(!supportsAISoundEffects()){setAISoundEffectStatus("ElevenLabs API 키를 저장한 뒤 효과음을 생성하세요.");return;}
    if(!browserProject?.levels?.length||mode!=="edit"||pending||conflict){setAISoundEffectStatus("저장 가능한 프로젝트를 연 뒤 효과음을 생성하세요.");return;}
    if(!description||[...description].length>2000){setAISoundEffectStatus("효과음 설명을 1~2,000자로 입력하세요.");return;}
    if(!Number.isFinite(durationSeconds)||durationSeconds<0.5||durationSeconds>30){setAISoundEffectStatus("효과음 길이를 0.5~30초로 입력하세요.");return;}
    if(!name||[...name].length>80){setAISoundEffectStatus("에셋 이름을 1~80자로 입력하세요.");return;}
    if(!license||[...license].length>128){setAISoundEffectStatus("확인한 사용 조건을 1~128자로 입력하세요.");return;}
    if(projectAudioAssets().filter(asset=>asset?.kind==="audio").length>=window.VibeAudioAssets.MAX_ASSETS){setAISoundEffectStatus("프로젝트 WAV 오디오는 32개까지 저장할 수 있습니다.");return;}
    resetAIAudioDraft();resetAISoundEffectDraft();audioSfxGenerationInput={description,durationSeconds};
    const target={revision,levelID:browserProject.activeLevelId};
    audioAssetsSaving=true;updateAudioAssetMenu();renderAudioAssets();
    $("audio-sfx-generate").disabled=true;$("audio-sfx-save").disabled=true;
    setAISoundEffectStatus("ElevenLabs에서 효과음을 생성 중입니다. 요청 요금이 발생할 수 있습니다. 창을 닫으면 요청을 취소합니다.");
    audioGenerationAbort=new AbortController();
    try{
      const result=await backend("/api/assets/generate-sound-effect","POST",{description,durationSeconds},audioGenerationAbort.signal);
      if(!result||typeof result.audioWav!=="string"||!result.audioWav)throw new Error("WAV 응답이 비어 있습니다.");
      if($("audio-sfx-prompt").value.trim()!==description||Number($("audio-sfx-duration").value)!==durationSeconds)throw new Error("효과음 설명이나 길이가 바뀌었습니다. 현재 입력으로 다시 생성하세요.");
      const candidate={id:"audio_preview",name,kind:"audio",audioWav:result.audioWav,tags:["ai-generated"],license,sourceUrl:result.sourceUrl,creator:result.creator,creationTool:result.creationTool};
      window.VibeAudioAssets.validateLibrary([...projectAudioAssets(),candidate]);
      if(revision!==target.revision||browserProject?.activeLevelId!==target.levelID)throw new Error("효과음을 생성하는 동안 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      audioSfxDraft={...result,target,name,license,description,durationSeconds};audioSfxGenerationInput=null;
      const bytes=window.VibeAudioAssets.bytesFromBase64(result.audioWav);
      audioSfxPreviewURL=URL.createObjectURL(new Blob([bytes],{type:"audio/wav"}));
      const preview=$("audio-sfx-preview");preview.src=audioSfxPreviewURL;preview.hidden=false;
      $("audio-sfx-save").disabled=false;
      setAISoundEffectStatus("효과음을 미리 듣고 저장하세요. 설명은 프로젝트에 저장되지 않습니다.");
    }catch(error){setAISoundEffectStatus(error.name==="AbortError"?"효과음 생성 요청을 취소했습니다.":"효과음을 생성하지 못했습니다. "+(error.message||""));}
    finally{audioGenerationAbort=null;audioAssetsSaving=false;updateAudioAssetMenu();renderAudioAssets();}
  }
  async function saveAISoundEffect() {
    const draft=audioSfxDraft,name=$("audio-sfx-name").value.trim(),license=$("audio-sfx-license").value.trim();
    if(!draft||audioAssetsSaving)return;
    if(!name||[...name].length>80){setAISoundEffectStatus("에셋 이름을 1~80자로 입력하세요.");return;}
    if(!license||[...license].length>128){setAISoundEffectStatus("확인한 사용 조건을 1~128자로 입력하세요.");return;}
    audioAssetsSaving=true;$("audio-sfx-save").disabled=true;updateAudioAssetMenu();renderAudioAssets();
    try{
      if(mode!=="edit"||!browserProject||revision!==draft.target.revision||browserProject.activeLevelId!==draft.target.levelID)throw new Error("효과음을 생성하는 동안 프로젝트가 바뀌었습니다. 현재 프로젝트에서 다시 생성하세요.");
      if(needsSave||queuedScene||saveActive)await flushSave();
      if(conflict||needsSave)throw new Error("대기 중인 프로젝트 저장을 해결한 뒤 다시 추가하세요.");
      const updated=copy(browserProject);if(!Array.isArray(updated.assets))updated.assets=[];
      if(updated.assets.filter(asset=>asset?.kind==="audio").length>=window.VibeAudioAssets.MAX_ASSETS)throw new Error("프로젝트 WAV 오디오는 32개까지 저장할 수 있습니다.");
      const asset={id:"audio_"+crypto.randomUUID().replaceAll("-",""),name,kind:"audio",audioWav:draft.audioWav,tags:["ai-generated"],license,sourceUrl:draft.sourceUrl,creator:draft.creator,creationTool:draft.creationTool};
      window.VibeAudioAssets.validateLibrary([...updated.assets,asset]);
      updated.assets=[...updated.assets,asset];updated.version=Math.max(updated.version||1,36);
      const checked=validateCandidate(sceneFromProject(updated),updated);
      browserProject=updated;replaceProjectOnSave=true;apply(checked,selectedId,true,selectedIds);
      resetAISoundEffectDraft(true);renderAudioAssets();setAISoundEffectStatus("AI 생성 효과음을 프로젝트에 추가했습니다.");notice("AI 생성 효과음을 프로젝트 오디오 에셋으로 저장했습니다.");
    }catch(error){setAISoundEffectStatus("효과음을 프로젝트에 추가하지 못했습니다. "+(error.message||""));$("audio-sfx-save").disabled=false;}
    finally{audioAssetsSaving=false;updateAudioAssetMenu();renderAudioAssets();}
  }
  async function previewAudioAsset(asset) {
    try {
      stopAudioAssetPreview();
      const bytes=window.VibeAudioAssets.bytesFromBase64(asset.audioWav);
      audioPreviewURL=URL.createObjectURL(new Blob([bytes],{type:"audio/wav"}));
      const preview=$("audio-asset-preview");preview.src=audioPreviewURL;preview.hidden=false;
      await preview.play();
      showAudioAssetError();
    }catch(error){showAudioAssetError("WAV를 미리 들을 수 없습니다. "+(error.message||"브라우저 오디오 재생을 확인하세요."));}
  }
  function commitAudioAssetList(assets) {
    const updated=copy(browserProject || projectForCameraMode());
    updated.assets=copy(assets);
    const checked=validateCandidate(sceneFromProject(updated),updated);
    browserProject=updated;replaceProjectOnSave=true;
    apply(checked,selectedId,true,selectedIds);
    renderAudioAssets();
  }
  function renameAudioAsset(assetID,name) {
    try {
      const clean=name.trim();
      if(!clean||[...clean].length>80)throw new Error("에셋 이름은 1~80자로 입력하세요.");
      const assets=projectAudioAssets().map(asset=>asset.id===assetID?{...asset,name:clean}:asset);
      if(!assets.some(asset=>asset.id===assetID))throw new Error("이름을 바꿀 WAV 에셋을 찾을 수 없습니다.");
      commitAudioAssetList(assets);showAudioAssetError();notice("WAV 에셋 이름을 바꿨습니다.");
    }catch(error){showAudioAssetError(error.message);}
  }
  function removeAudioAsset(assetID) {
    try {
      const refs=audioAssetReferenceCount(assetID);
      if(refs)throw new Error("레벨 행동이나 Game UI 버튼에서 사용 중인 WAV는 먼저 참조에서 제거해야 합니다.");
      const assets=projectAudioAssets().filter(asset=>asset.id!==assetID);
      if(assets.length===projectAudioAssets().length)throw new Error("삭제할 WAV 에셋을 찾을 수 없습니다.");
      stopAudioAssetPreview();commitAudioAssetList(assets);showAudioAssetError();notice("WAV 에셋을 프로젝트에서 삭제했습니다.");
    }catch(error){showAudioAssetError(error.message);}
  }
  async function importAudioAsset(file) {
    if(!file)return;
    const targetID=audioImportTarget;audioImportTarget=null;
    const errorNode=$("audio-assets-error"),controls=[$("audio-asset-import"),...$("audio-assets-list").querySelectorAll("button,input")];
    controls.forEach(control=>control.disabled=true);audioAssetsSaving=true;updateAudioAssetMenu();
    try {
      if(!/\.wav$/i.test(file.name))throw new Error(".wav 파일을 선택하세요.");
      if(file.size>window.VibeAudioAssets.MAX_FILE_BYTES)throw new Error("WAV 파일은 8 MiB 이하로 선택하세요.");
      const current=projectAudioAssets(),existing=targetID?current.find(asset=>asset.id===targetID):null;
      if(targetID&&!existing)throw new Error("다시 연결할 WAV 에셋을 찾을 수 없습니다.");
      const fileName=[...file.name.replace(/\.wav$/i,"").trim()].slice(0,80).join("");
      const name=existing?.name || fileName || "가져온 WAV";
      const encoded=window.VibeAudioAssets.encodeFile(name,new Uint8Array(await file.arrayBuffer()));
      let next;
      if(existing) next=current.map(asset=>asset.id===targetID?{...asset,audioWav:encoded.audioWav}:asset);
      else {
        const audioCount=current.filter(asset=>asset.kind==="audio").length;
        if(audioCount>=window.VibeAudioAssets.MAX_ASSETS)throw new Error("프로젝트 WAV 오디오는 32개까지 저장할 수 있습니다.");
        const id="audio_"+crypto.randomUUID().replaceAll("-","");
        next=[...current,{id,name:encoded.name,kind:"audio",audioWav:encoded.audioWav}];
      }
      window.VibeAudioAssets.validateLibrary(next);
      stopAudioAssetPreview();commitAudioAssetList(next);showAudioAssetError();
      notice(existing?"WAV 파일을 다시 연결했습니다.":"WAV 파일을 프로젝트에 추가했습니다.");
    }catch(error){errorNode.textContent="WAV 파일을 추가하지 못했습니다. "+(error.message||"");errorNode.hidden=false;}
    finally{controls.forEach(control=>control.disabled=false);audioAssetsSaving=false;updateAudioAssetMenu();renderAudioAssets();$("audio-file").value="";}
  }
  function currentLevelKey() { return browserProject?.activeLevelId || "__standalone__"; }
  function makeCopyId(kind, used) {
    let id;
    do { id = `copy_${kind}_${crypto.randomUUID().replaceAll("-", "")}`; } while (used.has(id));
    return id;
  }
  function updateClipboardButtons() {
    const unavailable = mode !== "edit" || pending || conflict || graphicsSaving;
    $("copy-selection").disabled = unavailable || !selectedIds.length;
    $("duplicate-selection").disabled = unavailable || !selectedIds.length;
    $("paste-selection").disabled = unavailable || !objectClipboard || objectClipboard.levelKey !== currentLevelKey();
  }
  function copySelection() {
    if (mode !== "edit" || !selectedIds.length) return;
    objectClipboard = {scene:copy(scene), selectedIds:selectedIds.slice(), activeId:selectedId, levelKey:currentLevelKey()};
    updateClipboardButtons();
    notice(`${window.VibeClipboard.selectionRoots(scene.objects, selectedIds).length}개 계층을 편집기 복사본에 담았습니다.`);
  }
  function pasteSelection(duplicate = false) {
    if (mode !== "edit" || pending || conflict || graphicsSaving) return;
    const source = duplicate ? {scene, selectedIds, activeId:selectedId} : objectClipboard;
    if (!source || !source.selectedIds.length || (!duplicate && source.levelKey !== currentLevelKey())) return;
    try {
      const result = window.VibeClipboard.cloneSelection(source.scene, source.selectedIds,
        (kind, _originalId, used) => makeCopyId(kind, used), source.activeId, scene.logic);
      const applied = change(next => {
        if (result.rules.length) {
          if (!next.logic || next.logic.version !== source.scene.logic?.version)
            throw new Error("복사한 뒤 행동 형식이 변경되었습니다. 현재 오브젝트를 다시 복사하세요.");
          next.logic = {...next.logic, rules:[...(next.logic.rules || []), ...result.rules]};
        }
        const existing = new Set(next.objects.map(object => object.id));
        for (const object of result.objects) {
          if (object.parentId && !existing.has(object.parentId) && !result.selectedIds.includes(object.parentId)) delete object.parentId;
          next.objects.push(object);
          existing.add(object.id);
        }
      }, result.activeId, result.selectedIds);
      if (applied) notice(duplicate ? "선택한 오브젝트 계층을 복제했습니다." : "복사한 오브젝트 계층을 붙여넣었습니다.");
    } catch (error) { notice(error.message); }
  }
  function travel(from, to) {
    if (!from.length || mode !== "edit") return;
    const old = from.pop();
    const currentUIState=old.projectUIState?projectUIState(browserProject):null;
    pushHistory(to,snapshot(old.projectGameData ? window.VibeQuestData.snapshotProjectGameData(browserProject) : null,currentUIState,old.projectState ? projectSnapshot() : null));
    if (old.projectState) {
      browserProject = copy(old.projectState);
      const restoredScene = validateCandidate(sceneFromProject(browserProject),browserProject);
      apply(restoredScene,old.selectedId,false,old.selectedIds);
      return;
    }
    if (old.projectGameData) browserProject = window.VibeQuestData.restoreProjectGameData(browserProject,old.projectGameData);
    if (old.projectUIState) browserProject = restoreProjectUIState(browserProject,old.projectUIState);
    if (browserProject && Array.isArray(old.scene?.assets)) browserProject.assets = copy(old.scene.assets);
    apply(old.scene, old.selectedId, false, old.selectedIds);
  }
  function selectObject(id, focus = false, event = null) {
    if (mode !== "edit") return;
    const validId = scene.objects.some((item) => item.id === id) ? id : null;
    if (validId && (event?.ctrlKey || event?.metaKey)) {
      const ids = selectedIds.slice(), index = ids.indexOf(validId);
      if (index >= 0) ids.splice(index, 1); else ids.push(validId);
      selectedIds = ids;
      if (index < 0) selectedId = validId;
      else if (selectedId === validId) selectedId = ids.at(-1) || null;
    } else {
      selectedId = validId;
      selectedIds = validId ? [validId] : [];
    }
    engine?.select(selectedIds);
    if (focus && selectedId) engine?.focus(selectedId);
    updateViewportHint();
    renderSelection();
  }
  function updateTransformToolbar() {
    const toolbar = $("transform-tools"), object = scene?.objects.find(item => item.id === selectedId);
    let available = Boolean(mode === "edit" && engine && object && selectedIds.length);
    if (available) {
      try { available = !engine.graphicsInfo().unavailable; }
      catch { available = false; }
    }
    toolbar.hidden = !available;
    for (const button of toolbar.querySelectorAll("[data-transform-mode]")) {
      button.setAttribute("aria-pressed", String(button.dataset.transformMode === transformTool));
    }
    $("transform-space").value = transformSpace;
    $("transform-space").disabled = !available || transformTool === "scale";
    $("transform-pivot").value = transformPivot;
    $("transform-pivot").disabled = !available || selectedIds.length < 2;
    $("transform-snap").checked = transformSnap;
    $("transform-snap").disabled = !available;
    return available;
  }
  function updateViewportHint() {
    const object=scene?.objects.find(item=>item.id===selectedId);
    let handles=Boolean(mode==="edit"&&engine&&object?.type==="entity"&&(object.components?.collider||object.components?.trigger));
    if(handles){try{handles=!engine.graphicsInfo().unavailable;}catch{handles=false;}}
    const transformAvailable=updateTransformToolbar();
    updateClipboardButtons();
    $("stage-hint").textContent=mode!=="edit" ? "방향키 이동 · Space 점프 · Esc 종료" : selectedIds.length>1 ? `${selectedIds.length}개 선택 · ${transformPivot === "active" ? "활성 오브젝트" : "공유 중심"} 피벗 · Ctrl/⌘+클릭으로 선택 변경` : object ? !transformAvailable ? "WebGL이 필요합니다 · 속성에서 위치·회전을 편집하세요" : handles ? "변환 도구로 위치·회전·크기 조절 · 충돌·감지 핸들 드래그 · 빈 곳 회전" : "이동·회전·크기 핸들 드래그 · 빈 곳 회전 · 휠 확대" : "드래그 회전 · 휠 확대";
  }
  function setParent(childId, parentId) {
    if (mode !== "edit") return;
    const child = scene.objects.find((object) => object.id === childId);
    if (!child) return;
    if (!window.VibeHierarchy.canSetParent(scene.objects, childId, parentId)) {
      notice("자기 자신이나 하위 오브젝트는 부모로 지정할 수 없습니다.");
      return;
    }
    const nextParent = parentId || "";
    if ((child.parentId || "") === nextParent) return;
    draggedObjectId = null;
    change((next) => {
      const target = next.objects.find((object) => object.id === childId);
      if (nextParent) target.parentId = nextParent;
      else delete target.parentId;
    });
  }
  function clearDropHints() {
    document.querySelectorAll(".drop-target, .drop-forbidden, .drop-before, .drop-after").forEach((target) => target.classList.remove("drop-target", "drop-forbidden", "drop-before", "drop-after"));
  }
  function hierarchySearchActive() {
    return Boolean($("object-search").value.trim());
  }
  function siblingDropIntent(event, target, childId) {
    if (!target.matches(".object-row[data-id]") || !window.VibeHierarchy.canReorderSiblings(scene.objects, childId, target.dataset.id)) return null;
    const rect = target.getBoundingClientRect();
    if (rect.height <= 0) return null;
    const position = event.clientY <= rect.top + rect.height * 0.25 ? "before" : event.clientY >= rect.bottom - rect.height * 0.25 ? "after" : null;
    return position ? {position, allowed:!hierarchySearchActive()} : null;
  }
  function reorderSibling(childId, targetId, position, restoreFocus = false) {
    const filterQuery = $("object-search").value;
    if (filterQuery.trim()) {
      notice("형제 순서를 바꾸려면 먼저 계층 검색을 지우세요.");
      return false;
    }
    if (!window.VibeHierarchy.reorderSiblings(scene.objects, childId, targetId, position, filterQuery)) return false;
    draggedObjectId = null;
    change((next) => { next.objects = window.VibeHierarchy.reorderSiblings(next.objects, childId, targetId, position, filterQuery); });
    if (restoreFocus) {
      [...$("objects").querySelectorAll(".object-row[data-id]")].find(row => row.dataset.id === childId)?.focus();
    }
    return true;
  }
  function moveSiblingByKeyboard(objectId, direction) {
    if (mode !== "edit") return;
    if (hierarchySearchActive()) {
      notice("형제 순서를 바꾸려면 먼저 계층 검색을 지우세요.");
      return;
    }
    const targetId = window.VibeHierarchy.adjacentSibling(scene.objects, objectId, direction);
    if (!targetId) {
      notice(direction < 0 ? "이 오브젝트 위에 형제 행이 없습니다." : "이 오브젝트 아래에 형제 행이 없습니다.");
      return;
    }
    if (reorderSibling(objectId, targetId, direction < 0 ? "before" : "after", true)) {
      notice("형제 순서를 변경했습니다.");
    }
  }
  function bindParentDropTarget(target, parentId) {
    target.addEventListener("dragover", (event) => {
      const childId = event.dataTransfer?.getData(objectDragType) || draggedObjectId;
      if (!childId || mode !== "edit") return;
      event.preventDefault();
      const intent = siblingDropIntent(event, target, childId);
      const blockedReorder = Boolean(intent && !intent.allowed);
      const allowed = !blockedReorder && (Boolean(intent) || window.VibeHierarchy.canSetParent(scene.objects, childId, parentId));
      target.classList.toggle("drop-target", allowed && !intent);
      target.classList.toggle("drop-before", allowed && intent?.position === "before");
      target.classList.toggle("drop-after", allowed && intent?.position === "after");
      target.classList.toggle("drop-forbidden", !allowed);
      if (event.dataTransfer) event.dataTransfer.dropEffect = allowed ? "move" : "none";
    });
    target.addEventListener("dragleave", (event) => {
      if (!target.contains(event.relatedTarget)) target.classList.remove("drop-target", "drop-forbidden", "drop-before", "drop-after");
    });
    target.addEventListener("drop", (event) => {
      const childId = event.dataTransfer?.getData(objectDragType) || draggedObjectId;
      if (!childId || mode !== "edit") return;
      event.preventDefault();
      target.classList.remove("drop-target", "drop-forbidden", "drop-before", "drop-after");
      const intent = siblingDropIntent(event, target, childId);
      if (intent) {
        if (!intent.allowed) {
          notice("형제 순서를 바꾸려면 먼저 계층 검색을 지우세요.");
          return;
        }
        reorderSibling(childId, target.dataset.id, intent.position);
        return;
      }
      if (!window.VibeHierarchy.canSetParent(scene.objects, childId, parentId)) {
        notice("자기 자신이나 하위 오브젝트는 부모로 지정할 수 없습니다.");
        return;
      }
      setParent(childId, parentId);
    });
  }
  function renderTree() {
    const query = $("object-search").value.trim().toLocaleLowerCase();
    const tree = window.VibeHierarchy.build(scene.objects, query, types);
    const fragment = document.createDocumentFragment();
    const appendNodes = (nodes, container) => {
      for (const node of nodes) {
        const object = node.object;
        const logicalEntity = window.VibeHierarchy.isLogicalEntity(object);
        const wrapper = el("div", null, "scene-node");
        wrapper.setAttribute("role", "listitem");
        const row = el("button", null, "object-row");
        row.dataset.id = object.id;
        row.draggable = mode === "edit";
        row.title = object.name + " · " + (logicalEntity ? "표시 없는 논리 엔티티" : (types[object.type] || object.type));
        row.setAttribute("aria-label", object.name + " · " + (logicalEntity ? "표시 없는 논리 엔티티" : (types[object.type] || object.type)) + " · Ctrl 또는 ⌘+클릭으로 다중 선택 · Alt+위/아래 화살표로 형제 순서를 바꾸고, 행 위/아래로 끌어 순서를 바꿉니다. 검색 중에는 먼저 검색을 지우세요. 다른 행 가운데로 끌면 부모를 지정합니다.");
        row.setAttribute("aria-keyshortcuts", "Alt+ArrowUp Alt+ArrowDown");
        row.setAttribute("aria-pressed", String(selectedIds.includes(object.id)));
        row.append(icon(logicalEntity ? "logical" : object.type), el("span", object.name));
        if (logicalEntity) row.append(el("small", "논리", "logical-entity-badge"));
        row.addEventListener("click", event => selectObject(object.id, false, event));
        row.addEventListener("keydown", (event) => {
          const direction = event.key === "ArrowUp" ? -1 : event.key === "ArrowDown" ? 1 : 0;
          if (!event.altKey || !direction) return;
          event.preventDefault();
          moveSiblingByKeyboard(object.id, direction);
        });
        row.addEventListener("dblclick", () => { selectObject(object.id, true); $("hierarchy").classList.remove("revealed"); });
        row.addEventListener("dragstart", (event) => {
          if (mode !== "edit") { event.preventDefault(); return; }
          draggedObjectId = object.id;
          row.classList.add("dragging");
          if (event.dataTransfer) {
            event.dataTransfer.setData(objectDragType, object.id);
            event.dataTransfer.effectAllowed = "move";
          }
        });
        row.addEventListener("dragend", () => {
          draggedObjectId = null;
          row.classList.remove("dragging");
          clearDropHints();
        });
        bindParentDropTarget(row, object.id);
        wrapper.append(row);
        if (node.children.length) {
          const children = el("div", null, "scene-children");
          children.setAttribute("role", "list");
          appendNodes(node.children, children);
          wrapper.append(children);
        }
        container.append(wrapper);
      }
    };
    appendNodes(tree, fragment);
    if (!tree.length) fragment.append(el("p", "검색 결과가 없습니다.", "empty-tree"));
    $("objects").replaceChildren(fragment);
    $("object-count").textContent = String(scene.objects.length);
  }
  function renderSelection() {
    $("scene-root").setAttribute("aria-pressed", String(!selectedIds.length));
    for (const row of $("objects").querySelectorAll(".object-row[data-id]")) row.setAttribute("aria-pressed", String(selectedIds.includes(row.dataset.id)));
    $("context-label").lastElementChild.textContent = selectedIds.length > 1 ? `${selectedIds.length}개 선택 · 활성: ${currentObject()?.name || "없음"}` : currentObject() ? "선택 · " + currentObject().name : "현재 장면";
    renderInspector();
    updateClipboardButtons();
    renderAIRequestContext();
  }
  function field(label, key, value, config = {}) {
    const wrapper = el("label", null, "field" + (config.wide ? " span-two" : ""));
    wrapper.append(el("span", label));
    const input = el(config.searchable ? "input" : config.choices ? "select" : "input");
    let datalist = null;
    if (config.searchable) {
      input.type = "search";
      input.autocomplete = "off";
      input.placeholder = config.placeholder || "입력해 검색";
      input.setAttribute("list", config.listId);
      datalist = el("datalist");
      datalist.id = config.listId;
      for (const label of Object.values(config.choices)) {
        const option = el("option");
        option.value = label;
        datalist.append(option);
      }
    } else if (config.choices) options(input, config.choices);
    else {
      input.type = config.type || "text";
      for (const prop of ["min","max","step","maxLength"]) if (config[prop] != null) input[prop] = config[prop];
    }
    input.value = config.searchable ? (config.choices[value] ?? "") : String(value);
    input.required = config.required !== false;
    input.disabled = mode !== "edit";
    input.addEventListener("change", () => {
      let updated;
      if (config.searchable) {
        updated = window.VibeHierarchy.choiceKey(config.choices, input.value);
        if (updated === null) {
          input.value = config.choices[value] ?? "";
          notice(config.invalidChoiceMessage || "검색 결과에서 항목을 선택하세요.");
          return;
        }
      } else {
        if (!input.checkValidity()) { input.reportValidity(); input.value = String(value); return; }
        updated = input.type === "number" ? input.valueAsNumber : input.value.trim();
      }
      if (updated === value) return;
      if (config.onValue) { config.onValue(updated); return; }
      if (config.onChoice) { config.onChoice(updated); return; }
      change((next) => {
        const item = selectedId ? next.objects.find((object) => object.id === selectedId) : next;
        if (config.rule) {
          next.rules = {...{mode:"collect",seconds:60}, ...next.rules, [key]:updated};
          if (key === "mode") {
            if (updated === "custom") delete next.rules.presetVersion;
            else next.rules.presetVersion = 1;
          }
          if (key === "mode" && updated === "survive" && !next.objects.some(obj => window.VibeComponents.objectHasRole(obj,"hazard")))
            notice("위험 지대를 추가하면 생존 모드에서 플레이어를 추적합니다.");
        } else if (key === "gravity" && !selectedId) {
          next.physics = {gravity:updated};
        } else {
          item[key] = updated;
        }
      });
    });
    wrapper.append(input);
    if (datalist) wrapper.append(datalist);
    return wrapper;
  }
  function actionButton(name, glyph, handler) {
    const button = el("button", null, "inline-action");
    button.type = "button";
    button.append(icon(glyph), el("span", name));
    button.addEventListener("click", handler);
    return button;
  }
  function canDelete(item) {
    if (!item || scene.objects.length < 2) return false;
    const custom = scene.rules?.mode === "custom";
    const controller = window.VibeComponents.objectHasRole(item,"controller") || Boolean(item.components?.controller);
    const exitCount = scene.objects.filter((object) => window.VibeComponents.objectHasRole(object,"exit")).length;
    return (custom || !controller) && (custom || !window.VibeComponents.objectHasRole(item,"exit") || exitCount > 1);
  }
  function deleteBlockedReason(item) {
    if (scene.objects.length < 2) return "장면에는 오브젝트를 하나 이상 남겨야 합니다.";
    const custom = scene.rules?.mode === "custom";
    const controller = window.VibeComponents.objectHasRole(item,"controller") || Boolean(item.components?.controller);
    if (!custom && controller) return "기본 모드에는 플레이어 또는 controller가 하나 필요합니다.";
    if (!custom && window.VibeComponents.objectHasRole(item,"exit") && scene.objects.filter((object) => window.VibeComponents.objectHasRole(object,"exit")).length < 2)
      return "기본 모드에는 관문이 하나 필요합니다.";
    return "장면에는 오브젝트를 하나 이상 남겨야 합니다.";
  }
  function removeObject() {
    const item = currentObject();
    if (mode !== "edit" || !canDelete(item)) return;
    change((next) => {
      next.objects = next.objects.filter((object) => object.id !== item.id);
      next.goal = Math.min(next.goal, next.objects.filter((object) => window.VibeComponents.objectHasRole(object,"collectible")).length);
    }, null);
    notice(item.name + " 삭제됨");
  }
  function renderInspector() {
    if (!scene) return;
    const item = currentObject();
    const fields = [], actions = $("inspector-actions");
    actions.replaceChildren();
    if (!item) {
      const crystals = scene.objects.filter((object) => window.VibeComponents.objectHasRole(object,"collectible")).length;
      fields.push(field("장면 이름","name",scene.name,{wide:true,maxLength:80}), field("환경","theme",scene.theme,{choices:themeNames}),
        field("강체 중력 (m/s²)","gravity",scene.physics?.gravity ?? 9.81,{type:"number",min:0,max:30,step:"any"}),
        field("게임 규칙","mode",scene.rules?.mode || "collect",{rule:true,wide:true,choices:ruleNames}),
        (scene.rules?.mode || "collect") === "collect"
          ? field("수집 목표","goal",scene.goal,{type:"number",min:0,max:crystals,step:1})
          : field("제한 시간 (초)","seconds",scene.rules.seconds,{rule:true,type:"number",min:5,max:600,step:1}),
        field("이동 속도","speed",scene.speed,{type:"number",min:1,max:15,step:"any"}));
    } else {
      fields.push(field("이름 · " + types[item.type],"name",item.name,{wide:true,maxLength:80}),
        field("크기","scale",item.scale,{type:"number",min:0.2,max:4,step:"any"}));
      const parentField = field("부모", "parentId", item.parentId || "", {
        choices:window.VibeHierarchy.parentChoices(scene.objects, item.id, types),
        wide:true, required:false, searchable:true, listId:"parent-options", placeholder:"부모 이름·종류 검색 또는 ID 입력",
        invalidChoiceMessage:"검색 결과에서 부모를 선택하세요.", onChoice:parentId=>setParent(item.id,parentId),
      });
      parentField.append(el("small", "‘없음’을 선택하면 부모 연결을 해제합니다. 이름·종류로 검색하고 이름이 같거나 대소문자만 다른 항목은 ID로 구분합니다. ID를 알면 전체 ID를 입력할 수도 있습니다. 기존 로컬 좌표는 유지하며 자기 자신과 자손은 지정할 수 없습니다.", "parent-field-hint"));
      fields.push(parentField);
      const colorWrap = el("div",null,"field");
      const colorLabel = el("label",item.color ? "색상" : "색상 지정");
      const swatch = el("input");
      swatch.type = "color"; swatch.value = item.color || "#8da979"; swatch.id = "object-color"; colorLabel.htmlFor = swatch.id;
      swatch.disabled = mode !== "edit";
      swatch.addEventListener("change", () => change((next) => { next.objects.find((object) => object.id === item.id).color = swatch.value; }));
      colorWrap.append(colorLabel, swatch);
      fields.push(colorWrap);
      for (const axis of ["x","y","z"]) fields.push(field("위치 " + axis.toUpperCase(), axis, item[axis], {type:"number",min:axis === "y" ? 0 : -64,max:axis === "y" ? 12 : 64,step:"any"}));
      if (mode === "edit") {
        const modelActions = el("div",null,"model-actions");
        const modelLabel = item.model?.name || scene.assets?.find(asset => asset.id === item.assetId)?.name;
        if (modelLabel) {
          const filename = el("span",modelLabel,"model-name");
          filename.title = filename.textContent;
          modelActions.append(filename);
        }
        modelActions.append(actionButton(modelLabel ? "모델 교체" : "모델 가져오기","box",() => {
          modelTarget = {id:item.id, revision};
          $("model-file").click();
        }));
        if (browserProject && item.type !== "player") modelActions.append(actionButton("AI 3D 모델 생성","spark",() => openAIModelDialog(item)));
        if (modelLabel) modelActions.append(actionButton("기본 모델","undo",() => change((next) => {
          const target = next.objects.find(object => object.id === item.id);
          delete target.model;
          delete target.assetId;
        })));
        if (bodyTypes.has(item.type)) {
          const bodyButton = actionButton("강체 설정","sliders",() => openBodyDialog(item));
          bodyButton.classList.add("body-action");
          modelActions.append(bodyButton);
          if (item.body) modelActions.append(el("small",item.body.kind === "dynamic" ? "동적 강체" : "고정 강체","body-state"));
        }
        if (item.type === "entity" && componentCatalog.length) {
          modelActions.append(actionButton("컴포넌트 설정","sliders",() => openComponentDialog(item)));
          const installed = Object.keys(item.components || {}).filter(id => componentCatalog.some(component => component.id === id));
          modelActions.append(el("small",installed.length ? installed.map(id => componentCatalog.find(component => component.id === id).label).join(" · ") : "컴포넌트 없음","component-state"));
        }
        fields.push(modelActions);
      const skeletalAsset = item.assetId && scene.assets?.find(asset => asset.id === item.assetId && asset.skeletalGltf);
      if (browserProject && skeletalAsset?.animationClips?.length) {
        const clipChoices=Object.fromEntries(skeletalAsset.animationClips.map(clip=>[clip.name,clip.name+" · "+clip.duration.toFixed(2)+"초"]));
        fields.push(field("애니메이션 미리보기", "animationClip", skeletalAsset.animationClip || skeletalAsset.animationClips[0].name, {
          choices:clipChoices, onValue:value=>change(next=>{
            const asset=next.assets?.find(entry=>entry.id===skeletalAsset.id);
            if(!asset)throw new Error("애니메이션 미리보기를 바꿀 스켈레탈 에셋을 찾을 수 없습니다.");
            asset.animationClip=value;
          })
        }));
        const animationNote=el("small","선택한 클립은 Browser Studio 미리보기와 독립 HTML 게임에서 같은 원본 시간으로 반복 재생됩니다.","field-note");
        animationNote.classList.add("span-two");fields.push(animationNote);
      }
      const materialAsset = item.assetId && (item.type !== "entity" || item.components?.render?.shape === "model")
          && scene.assets?.find(asset => asset.id === item.assetId && (!asset.kind || asset.kind === "mesh"));
        if (materialAsset) {
          if (!browserProject) {
            const note = el("small", "단일 장면 편집에서는 PBR 재질 값을 저장할 수 없습니다. 프로젝트를 열면 스칼라와 텍스처 맵을 편집할 수 있습니다.", "field-note");
            note.classList.add("span-two");
            fields.push(note);
          } else {
            const editMaterial = (key, value) => change(next => {
              const asset = next.assets?.find(entry => entry.id === materialAsset.id);
              if (!asset) throw new Error("재질을 편집할 메시 에셋을 찾을 수 없습니다.");
              if(key==="alphaMode"){
                if(value==="OPAQUE")delete asset.alphaMode;else asset.alphaMode=value;
                if(value!=="MASK")delete asset.alphaCutoff;
                return;
              }
              if(key==="alphaCutoff"){
                if(value===0.5)delete asset.alphaCutoff;else asset.alphaCutoff=value;
                return;
              }
              const defaultValue = key === "roughness" ? 0.96 : 0;
              if (value === defaultValue) delete asset[key]; else asset[key] = value;
            });
            const roughness = field("표면 거칠기", "roughness", materialAsset.roughness ?? 0.96, {
              type:"number", min:0, max:1, step:0.01, onValue:value=>editMaterial("roughness",value)
            });
            const metalness = field("금속성", "metalness", materialAsset.metalness ?? 0, {
              type:"number", min:0, max:1, step:0.01, onValue:value=>editMaterial("metalness",value)
            });
            const note = el("small", "프로젝트의 이 메시 에셋을 사용하는 모든 레벨과 HTML 게임에 적용합니다. 네이티브 플레이어는 OPAQUE 재질과 기본색·법선·packed metal/roughness 맵을 적용합니다. Windows OpenGL 1.1 폴백은 법선·metal/roughness 맵을 지원하지 않습니다. 기본값은 거칠기 0.96, 금속성 0입니다.", "field-note");
            note.classList.add("span-two");
            fields.push(roughness, metalness, note);
            const imageChoices = Object.fromEntries([ ["", "사용 안 함"], ...scene.assets.filter(asset=>asset?.kind==="image").map(asset=>[asset.id,asset.name]) ]);
            const editTextureMap = (key, value) => change(next => {
              const asset = next.assets?.find(entry => entry.id === materialAsset.id);
              if (!asset) throw new Error("텍스처를 편집할 메시 에셋을 찾을 수 없습니다.");
              if (value) asset[key] = value; else delete asset[key];
              if(key==="baseColorImageId"&&!value){delete asset.alphaMode;delete asset.alphaCutoff;}
            });
            const baseColorMap = field("기본색 맵", "baseColorImageId", materialAsset.baseColorImageId || "", {
              choices:imageChoices, required:false, onValue:value=>editTextureMap("baseColorImageId",value)
            });
            const importBaseColor = el("button","기본색 PNG 가져오기","inline-action");importBaseColor.type="button";importBaseColor.disabled=projectImageSaving||pending||conflict;
            importBaseColor.addEventListener("click",()=>requestPBRTextureImport(materialAsset.id,"baseColorImageId"));
            const generateBaseColor = el("button","AI 기본색 텍스처 생성","inline-action");generateBaseColor.type="button";
            generateBaseColor.disabled=projectImageSaving||pending||conflict||!materialAsset.model?.texcoords?.length;
            if(!materialAsset.model?.texcoords?.length)generateBaseColor.title="기본색 텍스처를 적용하려면 메시 UV 좌표가 필요합니다.";
            generateBaseColor.addEventListener("click",()=>openAIImageDialog({assetID:materialAsset.id,mapField:"baseColorImageId"}));
            fields.push(baseColorMap,importBaseColor,generateBaseColor);
            const alphaModes={OPAQUE:"불투명",MASK:"컷아웃",BLEND:"혼합"};
            const alphaMode = field("기본색 알파", "alphaMode", materialAsset.alphaMode || "OPAQUE", {
              choices:alphaModes, onValue:value=>editMaterial("alphaMode",value)
            });
            alphaMode.querySelector("select").disabled=mode!=="edit"||!materialAsset.baseColorImageId;
            fields.push(alphaMode);
            if((materialAsset.alphaMode||"OPAQUE")==="MASK")fields.push(field("컷아웃 기준값", "alphaCutoff", materialAsset.alphaCutoff ?? 0.5, {
              type:"number", min:0, max:1, step:0.01, onValue:value=>editMaterial("alphaCutoff",value)
            }));
            const normalMap = field("법선 맵", "normalImageId", materialAsset.normalImageId || "", {
              choices:imageChoices, required:false, onValue:value=>editTextureMap("normalImageId",value)
            });
            const importNormal = el("button","법선 PNG 가져오기","inline-action");importNormal.type="button";importNormal.disabled=projectImageSaving||pending||conflict;
            importNormal.addEventListener("click",()=>requestPBRTextureImport(materialAsset.id,"normalImageId"));
            const generateNormal = el("button","AI 법선 텍스처 생성","inline-action");generateNormal.type="button";
            generateNormal.disabled=projectImageSaving||pending||conflict||!materialAsset.model?.texcoords?.length;
            if(!materialAsset.model?.texcoords?.length)generateNormal.title="법선 텍스처를 적용하려면 메시 UV 좌표가 필요합니다.";
            generateNormal.addEventListener("click",()=>openAIImageDialog({assetID:materialAsset.id,mapField:"normalImageId"}));
            const metalRoughnessMap = field("금속·거칠기 맵", "metalRoughnessImageId", materialAsset.metalRoughnessImageId || "", {
              choices:imageChoices, required:false, onValue:value=>editTextureMap("metalRoughnessImageId",value)
            });
            const importMetalRoughness = el("button","금속·거칠기 PNG 가져오기","inline-action");importMetalRoughness.type="button";importMetalRoughness.disabled=projectImageSaving||pending||conflict;
            importMetalRoughness.addEventListener("click",()=>requestPBRTextureImport(materialAsset.id,"metalRoughnessImageId"));
            const generateMetalRoughness = el("button","AI 금속·거칠기 텍스처 생성","inline-action");generateMetalRoughness.type="button";
            generateMetalRoughness.disabled=projectImageSaving||pending||conflict||!materialAsset.model?.texcoords?.length;
            if(!materialAsset.model?.texcoords?.length)generateMetalRoughness.title="금속·거칠기 텍스처를 적용하려면 메시 UV 좌표가 필요합니다.";
            generateMetalRoughness.addEventListener("click",()=>openAIImageDialog({assetID:materialAsset.id,mapField:"metalRoughnessImageId"}));
            const mapNote = el("small", "기본색 PNG는 sRGB로 읽습니다. 알파는 불투명·컷아웃·혼합 모드로 처리하며 컷아웃 기준값은 기본 0.5입니다. packed metal/roughness 맵의 G 채널은 거칠기, B 채널은 금속성입니다. 법선·metal/roughness 데이터는 선형으로 읽습니다. HTML 게임은 모든 맵을 지원하고, 네이티브 플레이어는 OPAQUE 재질만 지원합니다.", "field-note");
            mapNote.classList.add("span-two");
            fields.push(normalMap, importNormal, generateNormal, metalRoughnessMap, importMetalRoughness, generateMetalRoughness, mapNote);
          }
        }
        if (item.color) actions.append(actionButton("기본색","undo",() => change((next) => { delete next.objects.find((object) => object.id === item.id).color; })));
        actions.append(actionButton("초점","focus",() => engine?.focus(item.id)));
        const remove = actionButton("삭제","trash",removeObject);
        remove.disabled = !canDelete(item);
        if (remove.disabled) remove.title = deleteBlockedReason(item);
        actions.append(remove);
      }
    }
    $("inspector-content").replaceChildren(...fields);
  }
  function render() {
    const projectName = browserProject?.name || scene.name;
    document.title = browserProject ? projectName + " · " + scene.name + " · Vibereal Studio" : scene.name + " · Vibereal Studio";
    $("project-title").textContent = projectName;
    $("undo").disabled = !undoStack.length || mode !== "edit";
    $("redo").disabled = !redoStack.length || mode !== "edit";
    renderLevelControl();
    updateLevelManagementMenu();
    updateQuestDataMenu();
    updateAudioAssetMenu();
    updateAIImageMenu();
    updateAIAnimationMenu();
    updateProjectCameraMenu();
    updateGameUIMenu();
    renderTree();
    renderSelection();
    updateTransformToolbar();
  }
  function renderLevelControl() {
    const control = $("level-control"), select = $("level-select");
    const levels = browserProject?.levels || [];
    control.hidden = levels.length < 2;
    if (levels.length < 2) return;
    const signature = levels.map(level => level.id + "\u0000" + level.scene.name).join("\u0001");
    if (select.dataset.signature !== signature) {
      select.replaceChildren();
      for (const level of levels) {
        const option = el("option", level.scene.name);
        option.value = level.id;
        select.append(option);
      }
      select.dataset.signature = signature;
    }
    select.value = browserProject.activeLevelId;
    select.disabled = mode !== "edit" || pending || previewBusy || graphicsSaving || conflict;
  }
  function updateLevelManagementMenu() {
    const button = $("project-menu").querySelector('[data-action="manage-levels"]');
    if (!button) return;
    button.hidden = !browserProject?.levels?.length;
    button.disabled = mode !== "edit" || pending || previewBusy || graphicsSaving || questDataSaving || audioAssetsSaving || gameUISaving || levelManagementBusy || conflict;
  }
  function renderLevelManagement() {
    const list = $("project-levels-list");
    $("project-level-new-name").disabled = levelManagementBusy;
    $("project-level-duplicate").disabled = levelManagementBusy;
    list.replaceChildren();
    if (!browserProject?.levels?.length) {
      list.append(el("p", "휴대용 프로젝트를 먼저 여세요.", "project-recovery-empty"));
      return;
    }
    for (const level of browserProject.levels) {
      const item = el("div", null, "project-level-item");
      item.setAttribute("role", "listitem");
      const main = el("div", null, "project-level-item-main");
      const name = el("input");
      name.type = "text";
      name.maxLength = 80;
      name.value = level.scene.name;
      name.setAttribute("aria-label", level.scene.name + " 레벨 이름");
      const badges = [];
      if (level.id === browserProject.activeLevelId) badges.push("편집 중");
      if (level.id === browserProject.startLevelId) badges.push("게임 시작");
      main.append(name, el("small", badges.join(" · ") || "일반 레벨"));
      const actions = el("div", null, "project-level-item-actions");
      const button = (label, action, disabled, handler) => {
        const control = el("button", label, "button neutral");
        control.type = "button";
        control.dataset.action = action;
        control.disabled = disabled || levelManagementBusy;
        control.setAttribute("aria-label", level.scene.name + " 레벨 " + label);
        control.addEventListener("click", handler);
        actions.append(control);
        return control;
      };
      button("열기", "open", mode !== "edit" || pending || previewBusy || conflict, () => {
        $("project-levels-dialog").close();
        switchBrowserLevel(level.id).catch(error => notice("레벨을 열 수 없습니다. " + error.message));
      });
      const rename = button("이름 저장", "rename", name.value.trim() === level.scene.name, () => performProjectLevelOperation("levelRename", level.id, name.value));
      name.addEventListener("input", () => { rename.disabled = levelManagementBusy || name.value.trim() === level.scene.name; });
      button("시작 레벨", "start", level.id === browserProject.startLevelId, () => performProjectLevelOperation("levelStart", level.id));
      const duplicateName = [...level.scene.name].slice(0, 76).join("") + " 복사본";
      button("복제", "duplicate", false, () => performProjectLevelOperation("levelDuplicate", level.id, duplicateName));
      button("삭제", "delete", browserProject.levels.length <= 1, () => {
        if (window.confirm("‘" + level.scene.name + "’ 레벨을 삭제할까요? 해당 레벨로 향하는 관문 연결은 해제됩니다."))
          performProjectLevelOperation("levelDelete", level.id);
      });
      item.append(main, actions);
      list.append(item);
    }
  }
  function openProjectLevelManager() {
    if (!browserProject?.levels?.length || mode !== "edit" || pending || previewBusy || conflict || levelManagementBusy) return;
    const active = projectLevel(browserProject);
    $("project-level-new-name").value = [...(active?.scene.name || "새 레벨")].slice(0, 76).join("") + " 복사본";
    $("project-levels-status").textContent = "";
    renderLevelManagement();
    $("project-levels-dialog").showModal();
  }
  async function performProjectLevelOperation(type, levelId, name = "") {
    if (!browserProject || levelManagementBusy) return;
    if (type === "levelRename" && !name.trim()) {
      $("project-levels-status").textContent = "레벨 이름을 입력하세요.";
      return;
    }
    levelManagementBusy = true;
    updateLevelManagementMenu();
    renderLevelManagement();
    $("project-levels-status").textContent = "레벨 변경을 저장하고 있습니다…";
    try {
      clearTimeout(saveTimer);
      await flushSave();
      if (conflict || needsSave) throw new Error("대기 중인 프로젝트 저장을 먼저 해결하세요.");
      const baseRevision = revision;
      const result = await backend("/api/project/levels", "POST", {game: projectSnapshot(), type, levelId, name});
      if (revision !== baseRevision) throw new Error("프로젝트가 변경되었습니다. 다시 시도하세요.");
      const undoPoint = snapshot(null,null,projectSnapshot());
      pushHistory(undoStack,undoPoint);
      redoStack.length = 0;
      openBrowserProject(result.game,true,true);
      $("project-levels-status").textContent = result.message || "레벨을 변경했습니다.";
      renderLevelManagement();
      notice(result.message || "레벨을 변경했습니다.");
    } catch (error) {
      $("project-levels-status").textContent = error.message;
      notice("레벨을 변경하지 못했습니다. " + error.message);
    } finally {
      levelManagementBusy = false;
      updateLevelManagementMenu();
      renderLevelManagement();
    }
  }
  function openBrowserProject(project, persist = true, preserveHistory = false) {
    if (!browserProjectSupported(project)) throw new Error("이 프로젝트에는 브라우저에서 아직 편집할 수 없는 데이터가 있습니다. 데스크톱 앱에서 여세요.");
    const previousIntent = creativeIntentState;
    const nextProject = copy(project);
    const nextScene = validateCandidate(sceneFromProject(nextProject),nextProject);
    objectClipboard = null;
    browserProject = nextProject;
    replaceProjectOnSave = true;
    scene = nextScene;
    selectedId = null;
    selectedIds = [];
    if (!preserveHistory) {
      undoStack.length = 0;
      redoStack.length = 0;
    }
    conversation = [];
    revision++;
    const nextIntentIdentity = creativeIntentProjectIdentity(preserveHistory ? previousIntent.projectToken : "");
    if (previousIntent.key && previousIntent.key !== nextIntentIdentity.key) gameUIEditor?.resetContext();
    setEngineScene(scene);
    engine?.select(selectedIds);
    welcome();
    loadCreativeIntentForProject(nextIntentIdentity);
    render();
    updatePromptState();
    updateViewportHint();
    if (persist) queueSave();
  }
  async function switchBrowserLevel(levelId) {
    if (!browserProject || mode !== "edit" || pending || previewBusy || graphicsSaving) {
      renderLevelControl();
      return;
    }
    if (!projectLevel(browserProject, levelId) || levelId === browserProject.activeLevelId) return;
    clearTimeout(saveTimer);
    await flushSave();
    if (conflict) {
      renderLevelControl();
      return;
    }
    storeProjectScene(browserProject, scene);
    const nextScene = validateCandidate(sceneFromProject(browserProject, levelId),browserProject);
    objectClipboard = null;
    browserProject.activeLevelId = levelId;
    scene = nextScene;
    selectedId = null;
    selectedIds = [];
    undoStack.length = 0;
    redoStack.length = 0;
    conversation = [];
    revision++;
    setEngineScene(scene);
    engine?.select(selectedIds);
    engine?.setView("reset");
    $("object-search").value = "";
    welcome();
    render();
    updatePromptState();
    updateViewportHint();
    queueSave();
    notice("편집 레벨을 바꿨습니다.");
  }
  function onStatus(info) {
    if (!info?.mode) return;
    const oldMode = mode;
    mode = info.mode;
    const editing = mode === "edit";
    $("game-hud").hidden = editing;
    const result = mode === "won" || mode === "lost";
    $("win-card").hidden = !result;
    if (result) {
      $("win-card").querySelector("h2").textContent = mode === "won" ? "목표 달성!" : "다시 도전해 보세요";
      $("win-card").querySelector("p").textContent = info.message || "";
    }
    const timed = Number.isFinite(info.remaining);
    paintIcon($("game-hud").firstElementChild, timed ? "flag" : "crystal");
    $("game-count").textContent = timed ? info.remaining + "초" : info.collected + " / " + info.goal;
    $("game-message").textContent = info.message || "";
    $("mode-indicator").lastElementChild.textContent = editing ? "편집 모드" : "플레이 모드";
    updateViewportHint();
    paintIcon($("play").firstElementChild,editing ? "play" : "stop");
    $("play").lastElementChild.textContent = editing ? "플레이" : "플레이 종료";
    $("add-object").disabled = !editing;
    $("camera-view").disabled = !editing;
    updatePromptState();
    if (oldMode !== mode && scene) render();
  }
  function playGame() {
    if (!engine) return;
    if (mode === "edit") { engine.play(); $("stage").focus(); }
    else engine.stop();
  }
  const examples = [
    "수정 3개를 원형으로 배치해 줘",
    "노을빛으로 바꾸고 등불 2개를 추가해 줘",
    "눈 덮인 숲에서 수정 5개를 모으는 게임을 만들어 줘",
    "물리 실험 장면을 만들어 줘",
  ];
  function welcome() {
    $("chat-log").replaceChildren();
    const card = el("div",null,"welcome-card");
    card.append(el("h3","장면을 함께 만들어 보세요"), el("p","바꾸고 싶은 오브젝트나 게임 규칙을 문장으로 입력하세요."));
    const list = el("div",null,"suggestions");
    for (const example of examples) {
      const button = el("button",null,"suggestion");
      button.append(el("span",example),icon("arrow"));
      button.title = "예시를 입력창에 넣기";
      button.addEventListener("click", () => {
        $("prompt").value = example;
        updatePromptState();
        $("prompt").focus();
      });
      list.append(button);
    }
    card.append(list);
    $("chat-log").append(card);
  }
  function chatMessage(role, content, error = false) {
    const message = el("article",null,"message " + role + (error ? " error" : ""));
    const author = el("div",null,"message-author");
    author.append(icon(role === "user" ? "user" : "spark"), el("span",role === "user" ? "나" : "바이브 콘솔"));
    message.append(author, el("p",content,"message-body"));
    $("chat-log").append(message);
    $("chat-log").scrollTop = $("chat-log").scrollHeight;
    return message;
  }
  function updatePromptState() {
    updateClipboardButtons();
    renderLevelControl();
    renderAIRequestContext();
    const disabled = pending || mode !== "edit";
    const toggle = $("prompt-mode-toggle");
    toggle.disabled = disabled;
    toggle.setAttribute("aria-pressed",String(playtestMode));
    toggle.textContent = playtestMode ? "장면 변경" : "자동 플레이 검사";
    toggle.classList.toggle("active",playtestMode);
    $("context-label").lastElementChild.textContent = playtestMode ? "게임 조건 검사" : "현재 장면";
    $("prompt").setAttribute("aria-label",playtestMode ? "자동 플레이 검사 조건" : "장면 변경 요청");
    $("prompt-hint").textContent = playtestMode
      ? (browserProject?.ui ? "게임 UI 버튼을 실제 런타임에서 눌러 검사합니다" : "OpenAI, Mistral 또는 Ollama로 실제 입력을 검사합니다")
      : "Enter로 적용 · Shift+Enter 줄바꿈";
    const send = $("send-prompt");
    const cancellable = pending && Boolean(planController);
    send.disabled = !cancellable && (disabled || !$("prompt").value.trim());
    const nextIcon = cancellable ? "stop" : playtestMode ? "play" : "arrow-up";
    if (send.firstElementChild.dataset.icon !== nextIcon) paintIcon(send.firstElementChild,nextIcon);
    send.title = cancellable ? "진행 중인 요청 취소" : playtestMode ? "자동 플레이 검사 실행" : "명령 적용";
    send.setAttribute("aria-label",send.title);
    $("prompt").disabled = disabled;
    $("prompt").placeholder = mode !== "edit" ? "편집 모드에서 사용할 수 있어요." : playtestMode ? "예: 열쇠가 없으면 관문이 닫히고, 열쇠를 얻으면 열리는지 확인" : "만들고 싶은 장면을 설명하세요…";
    for (const example of document.querySelectorAll(".suggestion")) example.disabled = disabled;
    for (const button of document.querySelectorAll("[data-playtest-repair]"))
      button.disabled = disabled || conflict || Number(button.dataset.revision) !== revision;
  }
  function togglePromptMode() {
    if (pending || mode !== "edit") return;
    if (!playtestMode && settings.provider === "local") {
      notice("자동 플레이 검사 계획에는 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.");
      openSettings("ai");
      return;
    }
    playtestMode = !playtestMode;
    updatePromptState();
    $("prompt").focus();
  }
  async function requestPlaytest(context, prompt, signal) {
    const payload = context?.levels ? {project:context,prompt} : {scene:context,prompt};
    const response = await fetch("/api/playtest/run", {
      method:"POST", cache:"no-store", signal,
      headers:{"Content-Type":"application/json"},
      body:JSON.stringify(payload),
    });
    const report = await response.json().catch(() => ({}));
    if (!response.ok && !report.id) {
      const error = new Error(report.error || "자동 플레이 검사를 실행하지 못했습니다.");
      error.usage = report.usage;
      throw error;
    }
    if (!report.id || !report.status)
      throw new Error("자동 플레이 결과 형식이 올바르지 않습니다.");
    return report;
  }
  function aiUsageText(usage) {
    if (!usage) return "";
    const label = [usage.provider, usage.model].filter(Boolean).join(" · ");
    const lines = [`AI 사용량${label ? ` (${label})` : ""} · ${usage.calls || 0}회 요청`];
    if (usage.tokenStatus === "reported" || usage.tokenStatus === "partial") {
      const tokens = [];
      if (Number.isSafeInteger(usage.inputTokens)) tokens.push(`입력 ${usage.inputTokens}`);
      if (Number.isSafeInteger(usage.outputTokens)) tokens.push(`출력 ${usage.outputTokens}`);
      if (Number.isSafeInteger(usage.totalTokens)) tokens.push(`합계 ${usage.totalTokens}`);
      lines.push(`${usage.tokenStatus === "partial" ? "일부 응답의" : "공급자 보고"} 토큰${tokens.length ? ` · ${tokens.join(" / ")}` : " 수치 없음"}`);
    } else {
      lines.push("공급자가 토큰 수를 보고하지 않았습니다.");
    }
    if (usage.costStatus === "not_reported") lines.push("비용은 공급자 응답에 없어 표시하지 않습니다.");
    return lines.join("\n");
  }
  function playtestReportText(report, uiProject = false) {
    const labels = {passed:"자동 플레이 검사를 통과했습니다.",failed:"자동 플레이 검사에서 조건을 확인하지 못했습니다.",error:"자동 플레이 중 런타임 오류가 발생했습니다.",cancelled:"자동 플레이 검사가 취소되었습니다."};
    const lines = [labels[report.status] || "자동 플레이 검사가 끝났습니다."];
    if (uiProject && ["failed","error"].includes(report.status)) lines.push("Game UI는 읽기 전용 진단 문맥으로 사용합니다. 수정 후보는 현재 장면만 바꾸며 UI는 유지됩니다.");
    if (report.summary) lines.push(String(report.summary));
    if (report.steps?.length) lines.push(`실행 단계 ${report.steps.length}개`);
    for (const step of (report.steps || [])) {
      if (step.uiAction)
        lines.push(`단계 ${step.step} · UI 버튼 ${step.uiAction.screenId}/${step.uiAction.nodeId}`);
    }
    for (const diagnostic of (report.diagnostics || []).slice(0,8)) {
      const location = diagnostic.step ? `단계 ${diagnostic.step} · ${diagnostic.phase}` : `준비 · ${diagnostic.phase}`;
      lines.push(`${location}: ${diagnostic.message}`);
      for (const related of (diagnostic.related || []).slice(0,4))
        lines.push(`  출처: ${related.path}${related.name ? ` · ${related.name}` : ""}`);
    }
    if (report.error && !report.diagnostics?.length) lines.push(String(report.error));
    const usage = aiUsageText(report.usage);
    if (usage) lines.push(usage);
    return lines.join("\n").slice(0,4000);
  }
  function addPlaytestRepairAction(message, report, context, baseRevision) {
    if (!report.id || !["failed","error"].includes(report.status)) return;
    const actions = el("div",null,"message-actions");
    const button = el("button","원인 분석 후 수정 후보 만들기","inline-action");
    button.type = "button";
    button.dataset.playtestRepair = report.id;
    button.dataset.revision = String(baseRevision);
    button.prepend(icon("spark"));
    button.addEventListener("click",() => repairPlaytest(report.id,context,baseRevision,message));
    actions.append(button);
    message.append(actions);
    updatePromptState();
  }
  async function submitPlaytest(prompt) {
    if (settings.provider === "local") {
      notice("자동 플레이 검사 계획에는 OpenAI, Mistral 또는 Ollama 연결이 필요합니다.");
      openSettings("ai");
      return;
    }
    const baseRevision = revision;
    const sceneContext = copy(scene);
    const uiProject = Boolean(browserProject?.ui);
    const context = uiProject ? currentProjectDocument(sceneContext) : sceneContext;
    pending = true;
    planController = new AbortController();
    $("prompt").value = "";
    updatePromptState();
    chatMessage("user",prompt);
    const waiting = chatMessage("assistant","자동 플레이 계획을 만들고 격리된 게임에서 검사하고 있습니다…");
    try {
      const report = await requestPlaytest(context,prompt,planController.signal);
      assertPlanIsCurrent(baseRevision);
      waiting.querySelector(".message-body").textContent = playtestReportText(report,uiProject);
      waiting.classList.toggle("error",["failed","error"].includes(report.status));
      addPlaytestRepairAction(waiting,report,context,baseRevision);
    } catch (error) {
      waiting.classList.add("error");
      const message = error.name === "AbortError" ? "요청을 취소했습니다." : (error.message || "자동 플레이 검사를 실행할 수 없습니다.");
      const usage = aiUsageText(error.usage);
      waiting.querySelector(".message-body").textContent = usage ? `${message}\n${usage}` : message;
      if (revision === baseRevision && !$("prompt").value) $("prompt").value = prompt;
    } finally {
      pending = false;
      planController = null;
      updatePromptState();
      $("chat-log").scrollTop = $("chat-log").scrollHeight;
      if (!document.querySelector("dialog[open]") && mode === "edit") $("prompt").focus();
    }
  }
  async function repairPlaytest(reportId, context, baseRevision, message) {
    try { assertPlanIsCurrent(baseRevision); }
    catch (error) { notice(error.message); return; }
    pending = true;
    planController = new AbortController();
    updatePromptState();
    const actions = message.querySelector(".message-actions");
    if (actions) actions.hidden = true;
    const waiting = chatMessage("assistant","실패 원인을 연결하고 같은 계획으로 수정 후보를 다시 검사하고 있습니다…");
    try {
      const projectContext = context?.levels ? context : null;
      const sourceScene = projectContext ? sceneFromProject(projectContext,projectContext.activeLevelId) : context;
      const request = projectContext ? {project:projectContext,reportId} : {scene:context,reportId};
      const result = await backend("/api/playtest/repair","POST",request,planController.signal);
      assertPlanIsCurrent(baseRevision);
      if (!result?.proposal?.scene) throw new Error("재검증된 장면 변경안을 받지 못했습니다.");
      const candidate = validateCandidate(result.proposal.scene);
      const retest = result.retest?.status === "passed" ? "같은 검사 통과" : "같은 검사에서 아직 조건을 통과하지 못함";
      const summary = `${String(result.proposal.summary || "자동 수정 후보").slice(0,400)} · ${retest}`;
      const usage = aiUsageText(result.proposal.usage);
      const withUsage = text => usage ? `${text}\n${usage}` : text;
      const changes = window.VibeAIPlanPreview.diff(sourceScene,candidate);
      if (!changes.length) {
        waiting.querySelector(".message-body").textContent = withUsage(`${summary}\n장면 변경이 없어 적용할 후보가 없습니다.`);
        return;
      }
      planController = null;
      updatePromptState();
      const accepted = await reviewPlan(summary,changes);
      if (!accepted) {
        waiting.querySelector(".message-body").textContent = withUsage(`${summary}\n후보를 검토했지만 적용하지 않았습니다.`);
        return;
      }
      assertPlanIsCurrent(baseRevision);
      apply(candidate,selectedId);
      waiting.querySelector(".message-body").textContent = withUsage(`${summary}\n검토 후 장면에 적용했습니다.`);
    } catch (error) {
      waiting.classList.add("error");
      const message = error.name === "AbortError" ? "수정 검사를 취소했습니다." : (error.message || "수정 후보를 검증할 수 없습니다.");
      const usage = aiUsageText(error.usage);
      waiting.querySelector(".message-body").textContent = usage ? `${message}\n${usage}` : message;
      if (actions) actions.hidden = false;
    } finally {
      pending = false;
      planController = null;
      updatePromptState();
      $("chat-log").scrollTop = $("chat-log").scrollHeight;
    }
  }
  function reviewPlan(summary, changes) {
    const dialog = $("ai-preview-dialog");
    const list = $("ai-preview-list");
    list.replaceChildren();
    $("ai-preview-summary").textContent = summary || "제안된 장면 변경 내용을 확인하세요.";
    $("ai-preview-count").textContent = `${changes.length}개 변경`;
    for (const change of changes) {
      const row = el("article", null, "ai-change");
      row.append(el("span", change.group, "ai-change-group"), el("strong", change.name, "ai-change-name"));
      const values = el("dl", null, "ai-change-values");
      values.append(el("dt", "이전"), el("dd", change.before || "없음"), el("dt", "제안"), el("dd", change.after || "없음"));
      row.append(values);
      list.append(row);
    }
    return new Promise((resolve) => {
      const finish = () => resolve(dialog.returnValue === "apply");
      dialog.addEventListener("close", finish, {once:true});
      dialog.showModal();
    });
  }
  function assertPlanIsCurrent(baseRevision) {
    if (baseRevision !== revision || mode !== "edit")
      throw new Error("요청하는 동안 장면이 변경되었습니다. 현재 장면에서 다시 요청하세요.");
    if (conflict)
      throw new Error("다른 창에서 프로젝트가 변경되었습니다. 최신 프로젝트를 다시 연 뒤 요청하세요.");
  }
  async function submitPrompt(event) {
    event.preventDefault();
    if (pending) { planController?.abort(); return; }
    const prompt = $("prompt").value.trim();
    if (!prompt || mode !== "edit") return;
    if (playtestMode) { await submitPlaytest(prompt); return; }
    if (settings.provider !== "local" && settings.contextScope === "project" && !browserProject?.levels?.length) {
      notice("전체 프로젝트 문맥을 보내려면 프로젝트 파일을 열거나 AI 설정에서 현재 레벨 중심을 선택하세요.");
      return;
    }
    const baseRevision = revision;
    const context = copy(scene);
    const selection = selectedId;
    const selectionIDs = selectedIds.slice();
    const provider = settings.provider;
    const history = conversation.slice(-6);
    const creativeIntent = provider !== "local" && $("ai-intent-send").checked ? creativeIntentState.text : "";
    const uiSelection = provider !== "local" ? gameUIEditor?.context?.() : null;
    const projectContext = provider !== "local" && settings.contextScope === "project" && browserProject?.levels?.length
      ? projectSnapshot(context,browserProject) : null;
    $("ai-intent-send").checked = false;
    pending = true;
    planController = new AbortController();
    $("prompt").value = "";
    updatePromptState();
    chatMessage("user",prompt);
    const waiting = chatMessage("assistant","장면 변경을 준비하고 있습니다…");
    try {
      const request = {prompt, scene: context, selectedId: selection, selectedIds: selectionIDs, history};
      if (creativeIntent) request.creativeIntent = creativeIntent;
      if (uiSelection) request.uiSelection = uiSelection;
      if (projectContext) request.projectContext = projectContext;
      const result = provider === "local"
        ? await runtimeJob({kind:"plan",prompt,scene:context,selection},planController.signal,status=>{
          if (!status) {
            waiting.querySelector(".message-body").textContent = "장면 변경안을 검토하고 있습니다…";
            return;
          }
          waiting.querySelector(".message-body").textContent = engineJobStatusText(status,"로컬 엔진에서 장면 변경을 계산하고 있습니다…");
        })
        : await runtimeJob(request,planController.signal,status=>{
          if (!status) {
            waiting.querySelector(".message-body").textContent = "장면 변경안을 검토하고 있습니다…";
            return;
          }
          waiting.querySelector(".message-body").textContent = queuedWorkStatusText(status,"AI 작업 대기 중","AI 제공자에게 변경안을 요청하고 있습니다","요청 실행");
        },"/api/plan");
      assertPlanIsCurrent(baseRevision);
      if (!result || !result.scene) throw new Error("변경할 장면 데이터를 받지 못했습니다.");
      const candidate = validateCandidate(result.scene);
      const summary = String(result.summary || "변경을 적용했습니다.").slice(0, 500);
      const usage = aiUsageText(result.usage);
      const withUsage = text => usage ? `${text}\n${usage}` : text;
      const changes = window.VibeAIPlanPreview.diff(context,candidate);
      if (!changes.length) {
        waiting.querySelector(".message-body").textContent = withUsage("변경할 내용이 없습니다.");
        conversation.push({role:"user",content:prompt},{role:"assistant",content:"변경할 내용이 없습니다."});
        conversation = conversation.slice(-10);
        return;
      }
      planController = null;
      updatePromptState();
      const accepted = await reviewPlan(summary,changes);
      if (!accepted) {
        waiting.querySelector(".message-body").textContent = withUsage("변경안을 적용하지 않았습니다.");
        conversation.push({role:"user",content:prompt},{role:"assistant",content:"변경안을 검토했지만 적용하지 않았습니다."});
        conversation = conversation.slice(-10);
        return;
      }
      assertPlanIsCurrent(baseRevision);
      apply(candidate,selection);
      waiting.querySelector(".message-body").textContent = withUsage(summary);
      conversation.push({role:"user",content:prompt},{role:"assistant",content:summary});
      conversation = conversation.slice(-10);
    } catch (error) {
      waiting.classList.add("error");
      const message = error.name === "AbortError" ? "요청을 취소했습니다." : (error.message || "요청을 적용할 수 없습니다.");
      const usage = aiUsageText(error.usage);
      waiting.querySelector(".message-body").textContent = usage ? `${message}\n${usage}` : message;
      if (revision === baseRevision && !$("prompt").value) $("prompt").value = prompt;
    } finally {
      pending = false;
      planController = null;
      updatePromptState();
      $("chat-log").scrollTop = $("chat-log").scrollHeight;
      if (!document.querySelector("dialog[open]") && mode === "edit") $("prompt").focus();
    }
  }
  function updateBodyFields() {
    const kind = $("body-kind").value;
    const active = kind !== "none";
    $("body-fields").disabled = !active;
    $("body-fields").hidden = !active;
    $("body-mass-row").hidden = kind !== "dynamic";
    $("body-mass").disabled = kind !== "dynamic";
    $("body-hint").textContent = {
      none:"이 유형에 내장된 충돌과 이동 동작을 사용합니다.",
      static:"제자리에 고정되어 다른 강체와 충돌합니다.",
      dynamic:"중력과 충돌에 따라 움직입니다. 높이 Y를 올린 뒤 플레이하면 낙하를 확인할 수 있습니다.",
    }[kind];
  }
  function openBodyDialog(item) {
    if (mode !== "edit" || !bodyTypes.has(item.type)) return;
    bodyTarget = {id:item.id, revision};
    $("body-object").textContent = item.name + " · " + types[item.type];
    $("body-kind").value = item.body?.kind || "none";
    $("body-shape").value = item.body?.shape || window.VibeComponents.actorProfile(item.type)?.defaultBodyShape || "box";
    $("body-mass").value = item.body?.mass ?? 1;
    $("body-friction").value = item.body?.friction ?? .5;
    $("body-bounce").value = item.body?.bounce ?? .2;
    $("body-error").hidden = true;
    updateBodyFields();
    $("body-dialog").showModal();
  }
  function saveBody(event) {
    event.preventDefault();
    try {
      if (!bodyTarget || bodyTarget.id !== selectedId || bodyTarget.revision !== revision || mode !== "edit") {
        throw new Error("장면이 변경되었습니다. 강체 설정을 닫고 다시 선택하세요.");
      }
      const next = copy(scene);
      const item = next.objects.find(obj => obj.id === bodyTarget.id);
      const kind = $("body-kind").value;
      if (kind === "none") {
        delete item.body;
      } else {
        item.body = {
          kind,
          shape: $("body-shape").value,
          mass: kind === "dynamic" ? $("body-mass").valueAsNumber : (item.body?.mass ?? 1),
          friction: $("body-friction").valueAsNumber,
          bounce: $("body-bounce").valueAsNumber,
        };
      }
      if (JSON.stringify(item.body) !== JSON.stringify(currentObject().body)) apply(next,item.id);
      $("body-dialog").close();
    } catch (error) {
      $("body-error").textContent = error.message;
      $("body-error").hidden = false;
    }
  }
  function componentDefinition(id) { return componentCatalog.find(component => component.id === id); }
  function componentDefaults(definition) {
    return Object.fromEntries(definition.fields.filter(field=>field.optional!==true).map(field => [field.key, copy(field.default)]));
  }
  function rememberComponentField(owner, descriptor, controls) {
    componentRawFields[owner] ||= {};
    componentRawFields[owner][descriptor.key] = descriptor.type === "vector" ? controls.map(input => input.value) : descriptor.type === "boolean" ? controls[0].checked : controls[0].value;
  }
  function renderComponentFields() {
    const current = $("component-current"), add = $("component-add-select"), fields = $("component-fields");
    const installed = componentCatalog.filter(component => Object.hasOwn(componentDraft || {}, component.id));
    if (!installed.some(component => component.id === componentType)) componentType = installed[0]?.id || "";
    current.replaceChildren();
    if (!installed.length) {
      const empty = el("option", "설치된 컴포넌트 없음");
      empty.value = ""; current.append(empty);
    }
    for (const component of installed) {
      const option = el("option", component.label); option.value = component.id; current.append(option);
    }
    current.value = componentType;
    current.disabled = !installed.length;
    $("component-remove").disabled = !componentType;
    const available = componentCatalog.filter(component => !Object.hasOwn(componentDraft || {}, component.id));
    add.replaceChildren();
    if (!available.length) {
      const empty = el("option", "추가할 컴포넌트 없음"); empty.value = ""; add.append(empty);
    }
    for (const component of available) {
      const option = el("option", component.label); option.value = component.id; add.append(option);
    }
    add.value = available[0]?.id || "";
    $("component-add").disabled = !available.length;
    fields.replaceChildren();
    const definition = componentDefinition(componentType);
    if (!definition) {
      fields.append(el("p", "컴포넌트를 추가하면 외형·충돌·감지·조작 속성을 편집할 수 있습니다.", "field-note"));
      return;
    }
    const value = componentDraft[componentType];
    for (const descriptor of definition.fields) {
      const wrapper = el("label", null, "field" + (descriptor.type === "vector" || descriptor.type === "lines" ? " span-two" : ""));
      wrapper.append(el("span", descriptor.label));
      if (descriptor.type === "enum") {
        const select = el("select");
        for (const choice of descriptor.options || []) {
          const option = el("option", choice.label); option.value = choice.value; select.append(option);
        }
        select.value = componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default;
        select.dataset.componentKey = descriptor.key; wrapper.append(select);
      } else if (descriptor.type === "integerEnum") {
        const select = el("select");
        for (const choice of descriptor.options || []) {
          const option = el("option", choice.label); option.value = String(choice.value); select.append(option);
        }
        select.value = String(componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default);
        select.dataset.componentKey = descriptor.key; wrapper.append(select);
      } else if (descriptor.type === "number") {
        const input = el("input"); input.type = "number";
        if (descriptor.min != null) input.min = descriptor.min;
        if (descriptor.max != null) input.max = descriptor.max;
        input.step = descriptor.integer ? "1" : "any"; input.value = componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default;
        input.required = true; input.dataset.componentKey = descriptor.key; wrapper.append(input);
      } else if (descriptor.type === "color" || descriptor.type === "boolean") {
        const input = el("input"); input.type = descriptor.type === "boolean" ? "checkbox" : "color";
        if (descriptor.type === "boolean") input.checked = componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default;
        else input.value = componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default;
        input.dataset.componentKey = descriptor.key; wrapper.append(input);
      } else if (descriptor.type === "vector") {
        const vector = el("span", null, "component-vector"); vector.setAttribute("role", "group"); vector.setAttribute("aria-label", descriptor.label);
        const vectorValue = componentRawFields[componentType]?.[descriptor.key] ?? value[descriptor.key] ?? descriptor.default;
        for (const [index, axis] of ["X", "Y", "Z"].entries()) {
          const input = el("input"); input.type = "number"; input.step = "any";
          if (descriptor.min != null) input.min = descriptor.min;
          if (descriptor.max != null) input.max = descriptor.max;
          input.value = vectorValue[index]; input.required = true;
          input.dataset.componentKey = descriptor.key; input.dataset.componentAxis = String(index); input.setAttribute("aria-label", descriptor.label + " " + axis);
          vector.append(input);
        }
        wrapper.append(vector);
      } else if (descriptor.type === "lines") {
        const textarea = el("textarea"); textarea.rows = 5; textarea.maxLength = descriptor.maxLength || 12000;
        const raw = componentRawFields[componentType]?.[descriptor.key];
        textarea.value = typeof raw === "string" ? raw : JSON.stringify(value[descriptor.key] ?? descriptor.default ?? [], null, 2);
        textarea.setAttribute("aria-label", descriptor.label); wrapper.append(textarea);
        textarea.dataset.componentKey = descriptor.key;
      } else if (descriptor.type === "string" && componentType === "hinge" && descriptor.key === "connectedTo") {
        const select=el("select"),placeholder=el("option","연결 액터 선택");placeholder.value="";select.append(placeholder);
        const candidates=(scene.objects||[]).filter(object=>object.id!==componentTarget?.id&&(object.components?.collider||object.body)&&
          !object.components?.controller&&!globalThis.VibeComponents.objectHasRole(object,"controller"));
        for(const object of candidates){const option=el("option",object.name+" · "+object.id);option.value=object.id;select.append(option);}
        select.value=componentRawFields[componentType]?.[descriptor.key]??value[descriptor.key]??descriptor.default??"";
        select.dataset.componentKey=descriptor.key;select.required=true;wrapper.append(select);
      } else if (descriptor.type === "string") {
        const input=el("input");input.type="text";input.maxLength=descriptor.maxLength||80;
        input.value=componentRawFields[componentType]?.[descriptor.key]??value[descriptor.key]??descriptor.default;
        input.required=descriptor.optional!==true;input.dataset.componentKey=descriptor.key;
        if(componentType==="animation"&&componentTarget){
          const object=scene.objects.find(entry=>entry.id===componentTarget.id),asset=scene.assets?.find(entry=>entry.id===object?.assetId);
          if(asset?.animationClips?.length){
            const listID="animation-clips-"+componentTarget.id,datalist=el("datalist");datalist.id=listID;
            for(const clip of asset.animationClips){const option=el("option");option.value=clip.name;datalist.append(option);}
            input.setAttribute("list",listID);wrapper.append(input,datalist);
          }else wrapper.append(input);
        }else wrapper.append(input);
      }
      const owner = componentType, controls = [...wrapper.querySelectorAll("[data-component-key]")];
      for (const input of controls) for (const eventName of ["input", "change"])
        input.addEventListener(eventName, () => rememberComponentField(owner, descriptor, controls));
      fields.append(wrapper);
    }
  }
  function openComponentDialog(item) {
    if (mode !== "edit" || item.type !== "entity" || !componentCatalog.length) return;
    componentTarget = {id:item.id, revision};
    componentDraft = copy(item.components || {});
    componentRawFields = {};
    componentType = componentCatalog.find(component => Object.hasOwn(componentDraft, component.id))?.id || "";
    $("component-object").textContent = item.name + " · 엔티티";
    $("component-error").hidden = true;
    renderComponentFields();
    $("component-dialog").showModal();
  }
  function addComponent() {
    const definition = componentDefinition($("component-add-select").value);
    if (!definition || !componentDraft || Object.hasOwn(componentDraft, definition.id)) return;
    componentDraft[definition.id] = componentDefaults(definition);
    if(definition.id==="animation"){
      const object=scene.objects.find(entry=>entry.id===componentTarget?.id),asset=scene.assets?.find(entry=>entry.id===object?.assetId),names=(asset?.animationClips||[]).map(clip=>clip.name);
      const distinct=[...new Set(names)];
      if(distinct.length<3){
        delete componentDraft[definition.id];
        $("component-error").textContent="애니메이션 상태에는 서로 다른 대기·이동·공격 클립 세 개가 필요합니다.";
        $("component-error").hidden=false;
        return;
      }
      const take=(pattern,excluded)=>names.find(name=>pattern.test(name)&&!excluded.has(name));
      const idle=take(/idle|stand/i,new Set())||distinct[0],used=new Set([idle]);
      const move=take(/walk|run|move|locomotion/i,used)||distinct.find(name=>!used.has(name));used.add(move);
      const attack=take(/attack|hit|strike/i,used)||distinct.find(name=>!used.has(name));
      componentDraft.animation.idleClip=idle;
      componentDraft.animation.moveClip=move;
      componentDraft.animation.attackClip=attack;
    }
    componentType = definition.id;
    $("component-error").hidden = true;
    renderComponentFields();
  }
  function removeComponent() {
    if (!componentDraft || !componentType) return;
    delete componentDraft[componentType];
    delete componentRawFields[componentType];
    componentType = componentCatalog.find(component => Object.hasOwn(componentDraft, component.id))?.id || "";
    $("component-error").hidden = true;
    renderComponentFields();
  }
  function saveComponents(event) {
    event.preventDefault();
    try {
      if (!componentTarget || componentTarget.id !== selectedId || componentTarget.revision !== revision || mode !== "edit") {
        throw new Error("장면이 변경되었습니다. 컴포넌트 설정을 닫고 다시 선택하세요.");
      }
      for (const definition of componentCatalog) {
        if (!Object.hasOwn(componentDraft, definition.id) || !componentRawFields[definition.id]) continue;
        const edited = copy(componentDraft[definition.id]);
        for (const descriptor of definition.fields) {
          if (!Object.hasOwn(componentRawFields[definition.id], descriptor.key)) continue;
          const raw = componentRawFields[definition.id][descriptor.key];
          const numberValue = input => {
            if (String(input).trim() === "") throw new Error(descriptor.label + " 값을 확인하세요.");
            const value = Number(input);
            if (!Number.isFinite(value) || descriptor.min != null && value < descriptor.min || descriptor.max != null && value > descriptor.max || descriptor.integer && !Number.isInteger(value))
              throw new Error(descriptor.label + " 범위를 확인하세요.");
            return value;
          };
          let value;
          if (descriptor.type === "vector") {
            if (!Array.isArray(raw) || raw.length !== 3) throw new Error(descriptor.label + " 값을 확인하세요.");
            value = raw.map(numberValue);
          } else if (descriptor.type === "number") value = numberValue(raw);
          else if (descriptor.type === "boolean") {
            if (typeof raw !== "boolean") throw new Error(descriptor.label + " 값을 확인하세요.");
            value = raw;
          } else if (descriptor.type === "color") {
            if (typeof raw !== "string" || !/^#[a-fA-F0-9]{6}$/.test(raw)) throw new Error(descriptor.label + "은 #RRGGBB 색상이어야 합니다.");
            value = raw.toLowerCase();
          } else if (descriptor.type === "string") {
            if(descriptor.optional===true&&typeof raw==="string"&&!raw.trim()){delete edited[descriptor.key];continue;}
            if(typeof raw!=="string"||!raw.trim()||[...raw.trim()].length>(descriptor.maxLength||80))throw new Error(descriptor.label+" 값을 확인하세요.");
            value=raw.trim();
          }
          else if (descriptor.type === "lines") {
            try { value = JSON.parse(raw); } catch { throw new Error(descriptor.label + "은 JSON 배열이어야 합니다."); }
            if (!Array.isArray(value)) throw new Error(descriptor.label + "은 JSON 배열이어야 합니다.");
          } else if (descriptor.type === "enum") {
            value = raw;
            if (!(descriptor.options || []).some(option => option.value === value)) throw new Error(descriptor.label + "을 선택하세요.");
          } else if (descriptor.type === "integerEnum") {
            value = Number(raw);
            if (!Number.isInteger(value) || !(descriptor.options || []).some(option => option.value === value)) throw new Error(descriptor.label + "을 선택하세요.");
          } else continue;
          if (!Object.hasOwn(componentDraft[definition.id], descriptor.key) && JSON.stringify(descriptor.default) === JSON.stringify(value)) delete edited[descriptor.key];
          else edited[descriptor.key] = value;
        }
        componentDraft[definition.id] = edited;
      }
      const next = copy(scene);
      const item = next.objects.find(object => object.id === componentTarget.id);
      if (!item) throw new Error("선택한 엔티티를 찾을 수 없습니다.");
      item.components = copy(componentDraft);
      const previousProjectVersion=browserProject?.version;
      if(browserProject&&item.components?.hinge)browserProject.version=Math.max(browserProject.version||1,37);
      try {
        if (JSON.stringify(item.components || {}) !== JSON.stringify(currentObject().components || {})) apply(next, item.id);
      } catch(error) {
        if(browserProject&&previousProjectVersion!==undefined)browserProject.version=previousProjectVersion;
        throw error;
      }
      $("component-dialog").close();
    } catch (error) {
      $("component-error").textContent = error.message;
      $("component-error").hidden = false;
    }
  }
  function setSettingsTab(tab) {
    settingsTab = tab;
    for (const key of ["ai","graphics"]) {
      const button = $("tab-" + key);
      const active = tab === key;
      button.setAttribute("aria-selected",String(active));
      button.tabIndex = active ? 0 : -1;
      $(button.getAttribute("aria-controls")).hidden = !active;
    }
    if (tab === "graphics") loadGraphics();
  }
  function driverBackend(renderer) {
    const software = /swiftshader|llvmpipe|softpipe|software rasterizer|microsoft basic render driver|\bWARP\b/i.test(renderer);
    // Some macOS OpenGL driver versions contain "Metal" in the version suffix.
    const api = /direct3d\s*11|\bd3d11\b/i.test(renderer) ? "Direct3D 11" :
      /ANGLE Metal Renderer/i.test(renderer) ? "Metal" :
      /\bopengl(?:\s+es)?\b/i.test(renderer) ? "OpenGL" :
      /\bvulkan\b/i.test(renderer) ? "Vulkan" :
      /\bmetal\b/i.test(renderer) ? "Metal" : "";
    if (software) return api ? api + " · 소프트웨어" : "소프트웨어 렌더링";
    return api || "드라이버 정보로 판별할 수 없음";
  }
  function showDriverInfo() {
    let info;
    try { info = engine?.graphicsInfo?.(); } catch { /* A lost context may be recovering. */ }
    $("gpu-api").textContent = info?.unavailable ? "WebGL 사용 불가" : (info?.api || "확인할 수 없음");
    $("gpu-backend").textContent = info && !info.unavailable ? driverBackend(info.renderer || "") : "현재 창에서 확인할 수 없음";
    $("gpu-renderer").textContent = info?.renderer || "드라이버 정보가 제공되지 않았습니다.";
  }
  function graphicsStatus(text, error = false) {
    $("graphics-status").textContent = text || "";
    $("graphics-status").dataset.error = String(error);
  }
  function updateGraphicsButtons() {
    const value = $("graphics-backend").value;
    $("graphics-backend").disabled = graphicsSaving || !graphics?.available?.length;
    $("save-graphics").disabled = graphicsSaving || !value || value === graphics?.backend;
    $("settings-native-preview").disabled = previewBusy || !value || !engine?.nativeFrame;
    $("native-preview").disabled = previewBusy || !engine?.nativeFrame;
  }
  function showGraphics(result) {
    graphics = result;
    const field = $("graphics-backend");
    field.replaceChildren();
    for (const entry of result.available || []) {
      const option = el("option",entry.label);
      option.value = entry.id;
      field.append(option);
    }
    field.value = result.backend;
    const label = field.selectedOptions[0]?.textContent || result.backend;
    $("graphics-saved").textContent = "저장된 선택 · " + label;
    updateGraphicsButtons();
    graphicsStatus(result.message);
  }
  async function loadGraphics() {
    const request = ++graphicsRequest;
    showDriverInfo();
    graphics = null;
    $("graphics-saved").textContent = "";
    $("graphics-backend").replaceChildren();
    updateGraphicsButtons();
    graphicsStatus("이 기기의 그래픽 옵션을 불러오는 중…");
    try {
      const data = await backend("/api/graphics");
      if (request === graphicsRequest) showGraphics(data);
    } catch (error) {
      if (request === graphicsRequest) graphicsStatus(error.message,true);
    }
  }
  async function saveGraphics(event) {
    event.preventDefault();
    if (graphicsSaving || !graphics) return;
    const chosen = $("graphics-backend").value;
    if (chosen === graphics.backend) return;
    graphicsSaving = true;
    updateGraphicsButtons();
    graphicsStatus("그래픽 설정을 적용하고 있습니다…");
    try {
      clearTimeout(saveTimer);
      await flushSave();
      const fromDisk = needsSave || conflict;
      const result = await backend("/api/graphics","PUT",{backend:chosen});
      ++graphicsRequest;
      showGraphics(result);
      if (fromDisk) graphicsStatus((result.message || "") + " 새 창에서는 디스크에 저장된 장면을 엽니다. 이 창의 편집 내용은 프로젝트 메뉴에서 파일로 보관하세요.");
    } catch (error) {
      graphicsStatus(error.message,true);
    } finally {
      graphicsSaving = false;
      updateGraphicsButtons();
    }
  }
  async function openNativePreview(backendId) {
    if (previewBusy) return;
    previewBusy = true;
    updateGraphicsButtons();
    const inSettings = $("settings-dialog").open && settingsTab === "graphics";
    if (inSettings) graphicsStatus("현재 프레임의 네이티브 뷰포트를 여는 중…");
    try {
      if (!engine?.nativeFrame) throw new Error("3D 뷰포트를 초기화한 뒤 프레임을 열 수 있습니다.");
      // The caller may have changed the preference in a second editor window.
      const graphicsState=await backend("/api/graphics");
      const id = backendId || graphicsState.backend;
      const protocol=graphicsState.previewProtocolVersion===2?2:1;
      const frame = engine.nativeFrame(protocol);
      const {header,vertices,matrix,pivot} = frame;
      let packet;
      if(protocol===2){
        if(!(header instanceof Float32Array)||header.length!==33||header[32]!==2)
          throw new Error("네이티브 뷰포트 프레임 형식이 올바르지 않습니다.");
        packet=new Float32Array(header.length+vertices.length);
        packet.set(header,0);packet.set(vertices,header.length);
      }else{
        const offset=pivot?.length===3?19:16;
        packet=new Float32Array(offset+vertices.length);
        packet.set(matrix,0);
        if(offset===19)packet.set(pivot,16);
        packet.set(vertices,offset);
      }
      const response = await fetch("/api/preview?backend=" + encodeURIComponent(id),{
        method:"POST",
        headers:{"Content-Type":"application/octet-stream"},
        body:packet.buffer,
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || "네이티브 뷰포트를 열 수 없습니다.");
      const limitations=[];
      if(protocol===1&&frame.hasPBRMaterials)limitations.push("내장 렌더러는 이전 형식이라 PBR 조명은 새 패키지 빌드 후 적용됩니다.");
      if(frame.unsupportedTextureMaps)limitations.push("연결된 텍스처 맵은 표시하지 않습니다.");
      if(frame.unsupportedAlpha)limitations.push("투명·마스크 효과는 정확히 표시되지 않습니다.");
      if(frame.unsupportedAuthoredLights)limitations.push("이 네이티브 뷰포트는 추가 광원을 표시하지 않습니다. 브라우저 뷰포트와 HTML 게임에서 확인하세요.");
      const message = [data.message || "네이티브 뷰포트를 열었습니다.",...limitations].join(" ");
      if (inSettings) graphicsStatus(message);
      else notice(message);
    } catch (error) {
      if (inSettings) graphicsStatus(error.message,true);
      else notice(error.message);
    } finally {
      previewBusy = false;
      updateGraphicsButtons();
    }
  }
  const defaultModel = {local:"", openai:"gpt-4o-mini", mistral:"mistral-small-latest", ollama:"qwen2.5:7b"};
  const defaultEndpoint = {local:"", openai:"https://api.openai.com/v1", mistral:"https://api.mistral.ai/v1", ollama:"http://127.0.0.1:11434"};
  const defaultAPIProtocol = {openai:"responses"};
  const isDefaultOpenAIEndpoint = endpoint => /^https:\/\/api\.openai\.com(?::443)?\/v1\/?$/i.test(String(endpoint || "").trim());
  const isDefaultMistralEndpoint = endpoint => /^https:\/\/api\.mistral\.ai(?::443)?\/v1\/?$/i.test(String(endpoint || "").trim());
  const providerHasKey = provider => settings.hasKeys?.[provider] ?? (settings.provider === provider && !!settings.hasKey);
  function setEndpointTrust(trustedEndpoint = "") {
    const endpoint = $("endpoint").value.trim();
    const provider = $("provider").value;
    const hasKey = provider === "openai" || provider === "mistral";
    const official = provider === "openai" ? isDefaultOpenAIEndpoint(endpoint) : provider === "mistral" && isDefaultMistralEndpoint(endpoint);
    const needsTrust = hasKey && !official;
    $("endpoint-trust-field").hidden = !needsTrust;
    $("endpoint-trust").checked = needsTrust && trustedEndpoint === endpoint;
    $("endpoint").dataset.authorizedEndpoint = $("endpoint-trust").checked ? endpoint : "";
  }
  function showProvider() {
    const provider = $("provider").value;
    if (displayedProvider !== null && displayedProvider !== provider) {
      $("api-key").value = "";
      $("clear-key").checked = false;
    }
    displayedProvider = provider;
    const namedProfiles = settings.namedProfiles?.[provider] || {};
    const profileSelect = $("profile-select");
    profileSelect.replaceChildren(new Option("최근 설정", ""));
    Object.keys(namedProfiles).sort((a,b) => a.localeCompare(b)).forEach(name => profileSelect.add(new Option(name, name)));
    const activeProfile = settings.activeProfiles?.[provider];
    profileSelect.value = activeProfile && namedProfiles[activeProfile] ? activeProfile : "";
    const selectedNamed = namedProfiles[profileSelect.value];
    const recent = settings.profiles?.[provider];
    const current = settings.provider === provider && !selectedNamed;
    const profile = selectedNamed || recent;
    $("test-capabilities").hidden = provider === "local";
    $("capability-probe-help").hidden = provider === "local";
    $("model-field").hidden = provider === "local";
    $("model").required = provider !== "local";
    $("key-field").hidden = provider !== "openai" && provider !== "mistral";
    $("endpoint-field").hidden = provider === "local";
    $("api-protocol-field").hidden = provider !== "openai";
    $("agent-mode-field").hidden = provider === "local";
    $("agent-mode-help").hidden = provider === "local";
    $("provider-profile-fields").hidden = provider === "local";
    $("endpoint").readOnly = provider === "local";
    $("endpoint").required = provider !== "local";
    $("model").value = current && settings.model ? settings.model : profile?.model || defaultModel[provider];
    $("endpoint").value = current && settings.endpoint ? settings.endpoint : profile?.endpoint || defaultEndpoint[provider];
    $("api-protocol").value = current ? (settings.apiProtocol || defaultAPIProtocol[provider] || "") : (profile?.apiProtocol || defaultAPIProtocol[provider] || "");
    setEndpointTrust(current ? settings.trustedEndpoint : profile?.trustedEndpoint);
    $("agent-mode").value = current && settings.agentMode ? "agent" : "single";
    $("ai-context-scope").value = settings.contextScope || "current";
    $("ai-context-scope-help").textContent = browserProject?.levels?.length
      ? "현재 레벨 중심은 활성 장면, 선택한 오브젝트 ID, 최근 대화와 선택한 Game UI 화면·요소 이름을 보냅니다. 전체 프로젝트는 여기에 다른 레벨·에셋 사용 위치까지 읽기 전용 문맥으로 추가합니다. 메시 정점과 이미지 원본은 AI 제공자에게 보내지 않습니다. 설정은 AI 제공자 요청에만 적용됩니다."
      : "현재 장면 편집에서는 현재 레벨 중심을 사용할 수 있습니다. 전체 프로젝트 문맥을 선택하면 프로젝트를 열기 전까지 요청이 전송되지 않습니다. 설정은 AI 제공자 요청에만 적용됩니다.";
    $("profile-name").value = profileSelect.value;
    $("delete-profile").disabled = !profileSelect.value;
    $("provider-help").textContent = ({
      local:"기기에 내장된 명령으로 오브젝트 배치, 환경과 게임 규칙을 변경합니다.",
      openai:"OpenAI Responses 또는 Chat Completions API 호환 서버를 사용합니다. 요청 내용과 API 키는 표시된 주소로 전송됩니다. 공식 주소 외 사용자 지정 서버는 주소별 키 전송 허용을 선택해야 하며, 원격 서버는 HTTPS를 사용하세요. localhost HTTP는 개발용으로 허용합니다.",
      mistral:"Mistral의 Chat Completions API와 구조화 JSON Schema 출력을 사용합니다. 프로필별 모델·주소와 Mistral API 키를 설정하고, 공식 주소가 아닌 서버에는 주소별 키 전송 허용이 필요합니다. 원격 서버는 HTTPS를 사용하세요.",
      ollama:"이 기기에서 실행 중인 Ollama에 연결합니다. Ollama에 설치된 모델 이름과 서버 주소를 프로필로 저장할 수 있습니다.",
    })[provider];
    const hasProviderKey = providerHasKey(provider);
    $("api-key").placeholder = hasProviderKey ? "기존 키를 유지하려면 비워 두세요." : "API 키를 입력하세요.";
    $("key-status").textContent = hasProviderKey ? "이 공급자에 API 키가 저장되어 있습니다." : "이 공급자에 저장된 API 키가 없습니다.";
    $("clear-key-wrap").hidden = !hasProviderKey;
    $("settings-error").hidden = true;
  }
  function selectProviderProfile() {
    const provider = $("provider").value;
    const name = $("profile-select").value;
    const profile = settings.namedProfiles?.[provider]?.[name] || settings.profiles?.[provider];
    if (profile) {
      $("model").value = profile.model || defaultModel[provider];
      $("endpoint").value = profile.endpoint || defaultEndpoint[provider];
      $("api-protocol").value = profile.apiProtocol || defaultAPIProtocol[provider] || "";
    } else {
      $("model").value = defaultModel[provider];
      $("endpoint").value = defaultEndpoint[provider];
      $("api-protocol").value = defaultAPIProtocol[provider] || "";
    }
    setEndpointTrust(profile?.trustedEndpoint);
    $("profile-name").value = name;
    $("delete-profile").disabled = !name;
  }
  function showSettingsError(text) {
    $("settings-error").style.color = "";
    $("settings-error").textContent = text;
    $("settings-error").hidden = false;
  }
  function renderProviderBadge() {
    $("connection-badge").querySelector("span").textContent = providerName();
    $("connection-badge").title = "AI 연결 설정 · " + (settings.model || "내장 명령");
  }
  function openSettings(tab = settingsTab) {
    $("api-key").value = "";
    $("clear-key").checked = false;
    $("provider").value = settings.provider;
    showProvider();
    $("settings-dialog").showModal();
    setSettingsTab(tab);
  }
  async function saveSettings(event) {
    event.preventDefault();
    const provider = $("provider").value;
    const endpoint = $("endpoint").value.trim();
    const changes = {provider, model: $("model").value.trim(), endpoint, apiProtocol: provider === "openai" ? $("api-protocol").value : "", trustedEndpoint: $("endpoint-trust").checked ? endpoint : "", profileName: provider === "local" ? "" : $("profile-name").value.trim(), agentMode: provider !== "local" && $("agent-mode").value === "agent", contextScope: $("ai-context-scope").value};
    if (provider === "openai" || provider === "mistral") {
      if ($("api-key").value.trim()) changes.apiKey = $("api-key").value.trim();
      if ($("clear-key").checked) changes.clearKey = true;
      if (changes.apiKey && changes.clearKey) { showSettingsError("새 키 입력과 저장된 키 삭제 중 하나를 선택하세요."); return; }
    }
    $("save-settings").disabled = true;
    try {
      settings = await backend("/api/settings","PUT",changes);
      if (settings.provider === "local") playtestMode = false;
      renderProviderBadge();
      updatePromptState();
      $("settings-dialog").close();
      notice("AI 연결 설정을 저장했습니다.");
    } catch (error) { showSettingsError(error.message); }
    finally { $("save-settings").disabled = false; }
  }
  async function deleteProviderProfile() {
    const provider = $("provider").value;
    const name = $("profile-select").value;
    if (!name || !window.confirm(`'${name}' 프로필을 삭제할까요?`)) return;
    const button = $("delete-profile");
    button.disabled = true;
    try {
      settings = await backend("/api/settings/profile", "DELETE", {provider, name});
      showProvider();
      notice("저장된 AI 프로필을 삭제했습니다.");
    } catch (error) {
      showSettingsError(error.message);
      button.disabled = false;
    }
  }
  async function testConnection() {
    const button = $("test-connection");
    button.disabled = true;
    $("settings-error").hidden = true;
    const label = button.textContent;
    button.textContent = "연결 확인 중…";
    try {
      const result = await backend("/api/test","POST",{});
      $("settings-error").textContent = result.message || "저장된 연결을 확인했습니다.";
      $("settings-error").style.color = "#48663b";
      $("settings-error").hidden = false;
    } catch (error) { showSettingsError(error.message); }
    finally { button.textContent = label; button.disabled = false; }
  }
  async function testStructuredOutput() {
    const button = $("test-capabilities");
    button.disabled = true;
    $("settings-error").hidden = true;
    const label = button.textContent;
    button.textContent = "생성 지원 확인 중…";
    try {
      const result = await backend("/api/test-capabilities", "POST", {});
      $("settings-error").textContent = result.message || "구조화 출력 응답을 확인했습니다.";
      $("settings-error").style.color = "#48663b";
      $("settings-error").hidden = false;
    } catch (error) {
      const usage = aiUsageText(error.usage);
      showSettingsError([error.message,usage].filter(Boolean).join("\n"));
    }
    finally { button.textContent = label; button.disabled = false; }
  }
  function newObject(type) {
    if (scene.objects.length >= 256) { notice("장면당 오브젝트는 최대 256개입니다."); return; }
    const existing = scene.objects.filter((item) => item.type === type).length;
    const uid = (crypto.randomUUID?.() || Math.random().toString(36).slice(2)).replace(/-/g,"");
    const id = type + "_" + uid;
    // Keep new objects near the center but apart from occupied positions.
    let x = 1, z = 1;
    for (let step = 0; step < 64; step++) {
      const radius = .9 + Math.sqrt(step) * .65;
      x = Math.round(Math.cos(step * 2.4) * radius * 10) / 10;
      z = Math.round(Math.sin(step * 2.4) * radius * 10) / 10;
      if (scene.objects.every((item) => Math.hypot(item.x-x,item.z-z) > 1.1 * item.scale)) break;
    }
    change((next) => {
      const object = {id,type,name:(type === "entity" ? "논리 엔티티" : types[type]) + " " + (existing+1),x,y:0,z,scale:1};
      if (type === "entity") object.components = {};
      next.objects.push(object);
    }, id);
    $("add-dialog").close();
  }
  async function importModel(selectedFiles) {
    const target = modelTarget;
    modelTarget = null;
    const files=Array.from(selectedFiles||[]),file=files.find(entry=>/\.obj$/i.test(entry.name))||files.find(entry=>/\.(gltf|glb)$/i.test(entry.name));
    if (!file || !target) return;
    objImportController?.abort();
    const controller = new AbortController();
    objImportController = controller;
    const cancelImport = () => {
      if (controller.signal.aborted) return;
      controller.abort();
      if (objImportController === controller) {
        objImportCancel = null;
        $("obj-import-cancel").hidden = true;
        $("obj-import-status-message").textContent = "모델 가져오기를 취소하는 중…";
      }
    };
    const updateStatus = status => {
      if (objImportController !== controller || controller.signal.aborted || !status) return;
      objImportStatusNotice(engineJobStatusText(status,"OBJ 메시를 변환하고 있습니다…"),cancelImport);
    };
    try {
      if (/\.(gltf|glb)$/i.test(file.name)) {
        if(!browserProject)throw new Error("스켈레탈 메시를 저장하려면 .vibereal 프로젝트를 먼저 여세요.");
        objImportStatusNotice("스켈레탈 glTF와 연결 리소스를 확인하고 있습니다…",cancelImport);
        const imported=await window.VibeSkeletalAssets.importFiles(files,controller.signal);
        if(controller.signal.aborted)throw new DOMException("The operation was aborted.","AbortError");
        if(revision!==target.revision||selectedId!==target.id||mode!=="edit")throw new Error("장면이 바뀌었습니다. 오브젝트를 선택하고 다시 가져오세요.");
        const next=copy(scene),object=next.objects.find(entry=>entry.id===target.id);
        if(!object)throw new Error("스켈레탈 메시를 적용할 오브젝트를 찾을 수 없습니다.");
        const assets=Array.isArray(next.assets)?next.assets:[],id="skeletal_"+(crypto.randomUUID?.()||Math.random().toString(36).slice(2)+Date.now().toString(36));
        if(assets.some(asset=>asset.id===id))throw new Error("새 에셋 ID가 이미 사용 중입니다. 다시 가져오세요.");
        const name=[...file.name.trim()].slice(0,80).join("")||"스켈레탈 메시";
        assets.push({id,name,kind:"mesh",model:imported.model,uvOrigin:imported.model.texcoords?"top-left":undefined,
          skeletalGltf:imported.payload,skeletalCenter:imported.center,animationClips:imported.clips,animationClip:imported.clips[0].name});
        next.assets=assets;object.assetId=id;delete object.model;
        if(object.type==="entity")object.components={...(object.components||{}),render:{shape:"model"}};
        apply(next,target.id);
        notice("스켈레탈 메시와 애니메이션 클립을 가져왔습니다.");
        return;
      }
      if (file.size > 2 * 1024 * 1024) throw new Error("OBJ 파일은 2MB까지 가져올 수 있습니다.");
      const name = [...file.name.trim()].slice(0,80).join("") || "가져온 모델";
      objImportStatusNotice("OBJ 파일을 준비하고 있습니다…",cancelImport);
      const text = await file.text();
      if (controller.signal.aborted) throw new DOMException("The operation was aborted.","AbortError");
      const model = await runtimeJob({kind:"obj",text,name},controller.signal,updateStatus);
      // Browser single-scene files do not yet have the project-level format 19
      // envelope that protects optional per-vertex attributes from old readers.
      delete model.normals;
      delete model.texcoords;
      if (revision !== target.revision || selectedId !== target.id || mode !== "edit") throw new Error("장면이 바뀌었습니다. 오브젝트를 선택하고 다시 가져오세요.");
      const next = copy(scene);
      const object = next.objects.find(object => object.id === target.id);
      object.model = model;
      delete object.assetId;
      apply(next,target.id);
      notice("모델 외형을 교체했습니다.");
    } catch (error) {
      if (objImportController !== controller) return;
      notice(error.name === "AbortError" ? "모델 가져오기를 취소했습니다." : "모델을 가져올 수 없습니다. " + error.message);
    } finally {
      if (objImportController === controller) {
        objImportController = null;
        objImportStatusNotice("");
        $("model-file").value = "";
      }
    }
  }
  async function openProject(file) {
    if (!file) return;
    try {
      let data;
      if (file.name.toLowerCase().endsWith(".vibereal")) {
        if (file.size > 34 * 1024 * 1024) throw new Error("34MB 이하의 휴대용 프로젝트를 선택하세요.");
        const response = await fetch("/api/project/unbundle",{method:"POST",headers:{"Content-Type":"application/zip"},body:file});
        if (!response.ok) throw new Error((await response.json().catch(() => ({}))).error || "휴대용 프로젝트를 열지 못했습니다.");
        data = await response.json();
      } else {
        if (file.size > 2 * 1024 * 1024) throw new Error("2MB 이하의 기존 JSON 프로젝트 파일을 선택하세요.");
        data = JSON.parse(await file.text());
      }
      if (data && Array.isArray(data.levels)) {
        if (!file.name.toLowerCase().endsWith(".vibereal")) throw new Error("여러 레벨 JSON은 브라우저에서 직접 열 수 없습니다. 휴대용 .vibereal 파일을 사용하세요.");
        openBrowserProject(data);
      } else {
        const checked = validateCandidate(data, null);
        const previousIntentKey = creativeIntentState.key;
        browserProject = null;
        replaceProjectOnSave = true;
        objectClipboard = null;
        undoStack.length = 0;
        redoStack.length = 0;
        selectedId = null;
        selectedIds = [];
        apply(checked,null,false,[],false);
        const nextIntentIdentity = creativeIntentProjectIdentity();
        if (previousIntentKey && previousIntentKey !== nextIntentIdentity.key) gameUIEditor?.resetContext();
        loadCreativeIntentForProject(nextIntentIdentity);
        queueSave();
      }
      conversation = []; welcome();
      $("object-search").value = ""; renderTree();
      notice("프로젝트를 열었습니다.");
    } catch (error) { notice("프로젝트를 열 수 없습니다. " + error.message); }
    finally { $("project-file").value = ""; }
  }
  function projectRecoveryError(message = "") {
    const error = $("project-recovery-error");
    error.textContent = message;
    error.hidden = !message;
  }
  function projectRecoverySize(size) {
    if (size < 1024) return `${size} B`;
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
    return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
  }
  function renderProjectRecovery(state) {
    const list = $("project-recovery-list");
    list.replaceChildren();
    $("project-recovery-status").textContent = state.currentProjectAvailable
      ? "현재 프로젝트를 읽을 수 있습니다. 복구 전에 자동 세대로 보관합니다."
      : "현재 저장본을 읽을 수 없습니다. 아래 복구 지점에서 유효한 프로젝트를 선택해 복구할 수 있습니다.";
    const canCreate = state.currentProjectAvailable && !needsSave && !queuedScene && !saveActive && !conflict;
    $("project-checkpoint-name").disabled = !canCreate;
    $("project-checkpoint-create").disabled = !canCreate;
    const points = Array.isArray(state.points) ? state.points : [];
    if (!points.length) {
      list.append(el("div", "저장된 복구 지점이 없습니다.", "project-recovery-empty"));
      return;
    }
    for (const point of points) {
      const item = el("article", null, "project-recovery-item");
      item.setAttribute("role", "listitem");
      const main = el("div", null, "project-recovery-item-main");
      const label = point.kind === "checkpoint" ? (point.label || "이름 있는 복구 지점") : "자동 저장 세대";
      main.append(el("strong", label));
      const date = new Date(point.createdAt);
      const created = Number.isNaN(date.getTime()) ? "저장 시각을 확인할 수 없음" : date.toLocaleString("ko-KR");
      main.append(el("small", `${point.name || "프로젝트"} · ${created} · ${projectRecoverySize(point.sizeBytes || 0)}`));
      const actions = el("div", null, "project-recovery-item-actions");
      const restore = el("button", "복구", "button play-button");
      restore.type = "button";
      restore.addEventListener("click", () => restoreProjectRecovery(point, label));
      actions.append(restore);
      if (point.kind === "checkpoint") {
        const remove = el("button", "삭제", "button neutral");
        remove.type = "button";
        remove.addEventListener("click", () => deleteProjectCheckpoint(point));
        actions.append(remove);
      }
      item.append(main, actions);
      list.append(item);
    }
  }
  async function loadProjectRecovery() {
    const state = await backend("/api/project/recovery");
    state.revision = state.revision || "";
    renderProjectRecovery(state);
    return state;
  }
  async function openProjectRecoveryDialog() {
    projectRecoveryError("");
    $("project-recovery-status").textContent = "복구 지점을 불러오는 중…";
    $("project-recovery-list").replaceChildren();
    $("project-recovery-dialog").showModal();
    try {
      if (!conflict && (needsSave || queuedScene || saveActive)) await flushSave();
      await loadProjectRecovery();
      if (needsSave || queuedScene || saveActive || conflict)
        projectRecoveryError("브라우저 편집 내용이 앱 저장소에 저장되지 않았습니다. 프로젝트 파일로 먼저 백업한 뒤 복구 작업을 진행하세요.");
    } catch (error) {
      $("project-recovery-status").textContent = "복구 지점 목록을 불러오지 못했습니다.";
      projectRecoveryError(error.message);
    }
  }
  async function deleteProjectCheckpoint(point) {
    if (!window.confirm(`‘${point.label || "이름 있는 복구 지점"}’을(를) 삭제할까요? 자동 저장 세대는 삭제할 수 없습니다.`)) return;
    projectRecoveryError("");
    try {
      const state = await loadProjectRecovery();
      const result = await backend("/api/project/recovery/checkpoints", "DELETE", {id:point.id,baseRevision:state.revision});
      state.points = result.points || [];
      renderProjectRecovery(state);
    } catch (error) {
      projectRecoveryError(error.message);
      if (error.status === 409) await loadProjectRecovery().catch(() => {});
    }
  }
  async function restoreProjectRecovery(point, label) {
    if (!window.confirm(`‘${label}’을(를) 복구할까요? 읽을 수 있는 현재 저장본은 자동 세대로 보관한 뒤 교체합니다. 저장되지 않은 브라우저 편집 내용은 복구에 포함되지 않습니다.`)) return;
    projectRecoveryError("");
    try {
      const state = await loadProjectRecovery();
      const result = await backend("/api/project/recovery/restore", "POST", {id:point.id,kind:point.kind,baseRevision:state.revision});
      if (!result.restored) throw new Error("프로젝트 복구 결과를 확인할 수 없습니다.");
      location.reload();
    } catch (error) {
      projectRecoveryError(error.message);
      if (error.status === 409) await loadProjectRecovery().catch(() => {});
    }
  }
  async function createProjectCheckpoint(event) {
    event.preventDefault();
    projectRecoveryError("");
    try {
      if (needsSave || queuedScene || saveActive || conflict) throw new Error("현재 편집 내용이 먼저 저장되어야 복구 지점을 만들 수 있습니다.");
      const state = await loadProjectRecovery();
      const name = $("project-checkpoint-name").value;
      const result = await backend("/api/project/recovery/checkpoints", "POST", {name,baseRevision:state.revision});
      $("project-checkpoint-name").value = "";
      state.points = result.points || [];
      renderProjectRecovery(state);
      $("project-recovery-status").textContent = `‘${name.trim()}’ 복구 지점을 저장했습니다.`;
    } catch (error) {
      projectRecoveryError(error.message);
      if (error.status === 409) await loadProjectRecovery().catch(() => {});
    }
  }
  function toggleMenu(open) {
    $("project-menu").hidden = !open;
    $("project-menu-button").setAttribute("aria-expanded",String(open));
    if (open) [...$("project-menu").querySelectorAll("button")].find(button=>!button.hidden&&!button.disabled)?.focus();
  }
  function expandView() {
    const expanded = $("viewport-panel").classList.toggle("expanded");
    paintIcon($("expand").firstElementChild, expanded ? "shrink" : "expand");
    $("expand").setAttribute("aria-label",expanded ? "뷰포트 축소" : "뷰포트 확대");
    $("expand").title = $("expand").getAttribute("aria-label");
    $("expand").setAttribute("aria-pressed",String(expanded));
  }
  function bind() {
    gameUIEditor=window.VibeGameUIDialog.create({
      getProject:()=>browserProject,
      canEdit:()=>mode==="edit"&&!pending&&!previewBusy&&!graphicsSaving&&!questDataSaving&&!audioAssetsSaving&&!gameUISaving&&!conflict,
      save:saveGameUIDraft
    });
    $("game-ui-dialog").addEventListener("close",renderAIRequestContext);
    $("prompt-form").addEventListener("submit",submitPrompt);
    $("obj-import-cancel").addEventListener("click",() => objImportCancel?.());
    $("prompt-mode-toggle").addEventListener("click",togglePromptMode);
    $("prompt").addEventListener("input",updatePromptState);
    $("prompt").addEventListener("keydown",(event) => {
      if (event.key === "Enter" && !event.shiftKey && !event.isComposing && event.keyCode !== 229) {
        event.preventDefault();
        $("prompt-form").requestSubmit();
      }
    });
    $("settings-form").addEventListener("submit",saveSettings);
    $("ai-intent-save").addEventListener("click",saveCreativeIntent);
    $("ai-intent-history").addEventListener("change",() => { $("ai-intent-restore").disabled = !$("ai-intent-history").value; });
    $("ai-intent-restore").addEventListener("click",() => {
      const entry = creativeIntentState.history[Number($("ai-intent-history").value)];
      if (!entry) return;
      $("ai-intent-text").value = entry.text;
      setCreativeIntentStatus("저장 기록을 편집기에 불러왔습니다. 제작 의도 저장을 눌러 적용하세요.");
    });
    $("provider").addEventListener("change",showProvider);
    $("profile-select").addEventListener("change",selectProviderProfile);
    $("endpoint").addEventListener("input",() => {
      if ($("provider").value !== "openai" && $("provider").value !== "mistral") return;
      const endpoint = $("endpoint").value.trim();
      if ($("endpoint-trust").checked && endpoint !== $("endpoint").dataset.authorizedEndpoint) {
        $("endpoint-trust").checked = false;
        $("endpoint").dataset.authorizedEndpoint = "";
      }
      setEndpointTrust($("endpoint-trust").checked ? endpoint : "");
    });
    $("endpoint-trust").addEventListener("change",() => {
      $("endpoint").dataset.authorizedEndpoint = $("endpoint-trust").checked ? $("endpoint").value.trim() : "";
    });
    $("delete-profile").addEventListener("click",deleteProviderProfile);
    $("settings-dialog").addEventListener("close",() => { $("api-key").value = ""; });
    $("settings-button").addEventListener("click",() => openSettings());
    $("connection-badge").addEventListener("click",() => openSettings("ai"));
    $("tab-ai").addEventListener("click",() => setSettingsTab("ai"));
    $("tab-graphics").addEventListener("click",() => setSettingsTab("graphics"));
    $("settings-tabs").addEventListener("keydown",event => {
      if (!["ArrowLeft","ArrowRight","Home","End"].includes(event.key)) return;
      event.preventDefault();
      let next = settingsTab === "ai" ? "graphics" : "ai";
      if (event.key === "Home") next = "ai";
      if (event.key === "End") next = "graphics";
      setSettingsTab(next);
      $("tab-" + next).focus();
    });
    $("graphics-form").addEventListener("submit",saveGraphics);
    $("graphics-backend").addEventListener("change",updateGraphicsButtons);
    $("native-preview").addEventListener("click",() => openNativePreview());
    $("settings-native-preview").addEventListener("click",() => openNativePreview($("graphics-backend").value));
    $("body-kind").addEventListener("change",updateBodyFields);
    $("body-form").addEventListener("submit",saveBody);
    $("component-current").addEventListener("change",() => { componentType = $("component-current").value; renderComponentFields(); });
    $("component-add").addEventListener("click",addComponent);
    $("component-remove").addEventListener("click",removeComponent);
    $("component-form").addEventListener("submit",saveComponents);
    $("test-connection").addEventListener("click",testConnection);
    $("test-capabilities").addEventListener("click",testStructuredOutput);
    $("export").addEventListener("click",exportGame);
    $("export-cancel").addEventListener("click",cancelExport);
    $("help-button").addEventListener("click",() => $("help-dialog").showModal());
    const openHelpSection = sectionID => {
      const dialog = $("help-dialog"), section = $(sectionID);
      dialog.showModal();
      section.scrollIntoView({block:"nearest"});
      section.focus();
    };
    $("prompt-help").addEventListener("click",() => openHelpSection("help-game-ui-ai"));
    $("audio-assets-help").addEventListener("click",() => openHelpSection("help-audio-assets"));
    $("scene-root").addEventListener("click",() => selectObject(null));
    $("copy-selection").addEventListener("click",copySelection);
    $("paste-selection").addEventListener("click",() => pasteSelection(false));
    $("duplicate-selection").addEventListener("click",() => pasteSelection(true));
    bindParentDropTarget($("scene-root"), null);
    $("object-search").addEventListener("input",renderTree);
    $("undo").addEventListener("click",() => travel(undoStack,redoStack));
    $("redo").addEventListener("click",() => travel(redoStack,undoStack));
    $("play").addEventListener("click",playGame);
    $("replay").addEventListener("click",() => { engine?.play(); $("stage").focus(); });
    $("leave-game").addEventListener("click",() => engine?.stop());
    $("camera-view").addEventListener("change",() => engine?.setView($("camera-view").value));
    $("transform-tools").querySelectorAll("[data-transform-mode]").forEach(button => button.addEventListener("click",() => {
      transformTool = button.dataset.transformMode;
      engine?.setTransformTool(transformTool);
      updateTransformToolbar();
    }));
    $("transform-space").addEventListener("change",() => {
      transformSpace = $("transform-space").value;
      engine?.setTransformSpace(transformSpace);
    });
    $("transform-pivot").addEventListener("change",() => {
      transformPivot = $("transform-pivot").value;
      engine?.setTransformPivot(transformPivot);
      updateViewportHint();
    });
    $("transform-snap").addEventListener("change",() => {
      transformSnap = $("transform-snap").checked;
      engine?.setTransformSnap(transformSnap);
    });
    $("expand").addEventListener("click",expandView);
    $("hierarchy-toggle").addEventListener("click",() => $("hierarchy").classList.toggle("revealed"));
    $("model-file").addEventListener("change",() => importModel($("model-file").files));
    $("project-file").addEventListener("change",() => openProject($("project-file").files[0]));
    $("add-object").addEventListener("click",() => $("add-dialog").showModal());
    for (const [type,label] of Object.entries(types).filter(([type]) => type !== "player")) {
      const button = el("button",null,"add-option");
      button.append(icon(type === "entity" ? "logical" : type),el("span",type === "entity" ? "논리 엔티티" : label));
      button.addEventListener("click",() => newObject(type));
      $("object-types").append(button);
    }
    $("project-menu-button").addEventListener("click",() => toggleMenu($("project-menu").hidden));
    $("project-menu").addEventListener("click",(event) => {
      const button = event.target.closest("[data-action]");
      if (!button) return;
      toggleMenu(false);
      if (button.dataset.action === "new") $("new-dialog").showModal();
      if (button.dataset.action === "open") $("project-file").click();
      if (button.dataset.action === "manage-levels") openProjectLevelManager();
      if (button.dataset.action === "camera-settings") openProjectCameraDialog();
      if (button.dataset.action === "game-ui") openGameUIDialog();
      if (button.dataset.action === "quest-data") openQuestDataDialog();
      if (button.dataset.action === "audio-assets") openAudioAssetsDialog();
      if (button.dataset.action === "ai-animation") openAIAnimationDialog();
      if (button.dataset.action === "ai-image-assets") openAIImageDialog();
      if (button.dataset.action === "project-recovery") openProjectRecoveryDialog();
      if (button.dataset.action === "save") saveFile();
    });
    $("project-menu").addEventListener("keydown",(event) => {
      const buttons = [...$("project-menu").querySelectorAll("button")].filter(button=>!button.hidden&&!button.disabled);
      const direction = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
      if (direction) { event.preventDefault(); buttons[(buttons.indexOf(document.activeElement)+buttons.length+direction)%buttons.length].focus(); }
    });
    $("quest-data-add").addEventListener("click",addQuestDataRow);
    $("quest-data-apply").addEventListener("click",saveQuestData);
    $("audio-asset-import").addEventListener("click",()=>{audioImportTarget=null;$("audio-file").click();});
    $("audio-file").addEventListener("change",()=>importAudioAsset($("audio-file").files[0]));
    $("audio-action-asset").addEventListener("change",renderAudioActions);
    $("audio-action-add").addEventListener("click",addAudioStartAction);
    $("project-image-file").addEventListener("change",()=>importPBRTexture($("project-image-file").files[0]));
    $("audio-assets-dialog").addEventListener("close",()=>{stopAudioAssetPreview();resetAIAudioDraft(true);resetAISoundEffectDraft(true);});
    $("audio-ai-script").addEventListener("input",invalidateAIAudioPreviewIfStale);
    $("audio-ai-voice").addEventListener("change",invalidateAIAudioPreviewIfStale);
    $("audio-ai-generate").addEventListener("click",generateAIAudioAsset);
    $("audio-ai-save").addEventListener("click",saveAIAudioAsset);
    $("audio-sfx-prompt").addEventListener("input",invalidateAISoundEffectPreviewIfStale);
    $("audio-sfx-duration").addEventListener("input",invalidateAISoundEffectPreviewIfStale);
    $("audio-sfx-generate").addEventListener("click",generateAISoundEffect);
    $("audio-sfx-save").addEventListener("click",saveAISoundEffect);
    $("audio-sfx-key-save").addEventListener("click",()=>saveAISoundEffectAPIKey(false));
    $("audio-sfx-key-clear").addEventListener("click",()=>{if(window.confirm("저장된 ElevenLabs 키를 삭제할까요?"))saveAISoundEffectAPIKey(true);});
    $("ai-image-target").addEventListener("change",()=>{$("ai-image-save").textContent=$("ai-image-target").value?"기존 이미지 바꾸기":"프로젝트에 추가";});
      $("ai-image-generate").addEventListener("click",generateAIImage);
      $("ai-image-prompt").addEventListener("input",()=>{
        if(!aiImageDraft)return;
        aiImageDraft=null;const preview=$("ai-image-preview");preview.removeAttribute("src");preview.hidden=true;$("ai-image-save").disabled=true;
        showAIImageError("설명이 바뀌었습니다. 변경한 설명으로 다시 생성하세요.");
      });
    $("ai-image-save").addEventListener("click",saveAIImage);
    $("ai-image-dialog").addEventListener("close",closeAIImageDialog);
    $("ai-animation-generate").addEventListener("click",generateAIAnimation);
    $("ai-animation-save").addEventListener("click",saveAIAnimation);
    ["ai-animation-prompt","ai-animation-name","ai-animation-duration"].forEach(id=>$(id).addEventListener(id==="ai-animation-duration"?"change":"input",invalidateAIAnimationDraft));
    $("ai-animation-dialog").addEventListener("close",closeAIAnimationDialog);
    $("ai-model-generate").addEventListener("click",generateAIModel);
    $("ai-model-save").addEventListener("click",saveAIModel);
    $("ai-model-prompt").addEventListener("input",invalidateAIModelDraft);
    $("ai-model-dialog").addEventListener("cancel",event=>{if(aiModelSaving)event.preventDefault();});
    $("ai-model-dialog").addEventListener("close",closeAIModelDialog);
    $("project-checkpoint-form").addEventListener("submit",createProjectCheckpoint);
    $("project-level-duplicate-form").addEventListener("submit",event => {
      event.preventDefault();
      const active = projectLevel(browserProject);
      if (!active) return;
      const name = $("project-level-new-name").value;
      if (!name.trim()) { $("project-level-new-name").reportValidity(); return; }
      performProjectLevelOperation("levelDuplicate", active.id, name);
    });
    $("project-levels-close").addEventListener("click",() => $("project-levels-dialog").close());
    $("project-levels-done").addEventListener("click",() => $("project-levels-dialog").close());
    $("project-camera-apply").addEventListener("click",saveProjectCameraMode);
    $("level-select").addEventListener("change",() => {
      switchBrowserLevel($("level-select").value).catch(error => {
        renderLevelControl();
        notice("레벨을 열 수 없습니다. " + error.message);
      });
    });
    $("create-project").addEventListener("click",() => {
      try {
        objectClipboard = null;
        browserProject = null;
        gameUIEditor?.resetContext();
        replaceProjectOnSave = true;
        undoStack.length = 0;
        redoStack.length = 0;
        selectedId = null;
        selectedIds = [];
        apply(window.VibeEngine.starter($("template").value),null);
        loadCreativeIntentForProject();
        engine?.setView("reset"); $("camera-view").value = "iso";
        conversation = []; welcome();
        $("object-search").value = ""; renderTree();
        $("new-dialog").close(); notice("새 프로젝트를 만들었습니다.");
      } catch (error) { notice(error.message); }
    });
    document.addEventListener("click",(event) => {
      if (!event.target.closest(".project-menu-wrap")) toggleMenu(false);
      if (!event.target.closest("#hierarchy, #hierarchy-toggle, #add-dialog")) $("hierarchy").classList.remove("revealed");
      if (event.target.closest("[data-close]")) event.target.closest("dialog")?.close();
    });
    document.addEventListener("keydown",(event) => {
      if (event.isComposing || document.querySelector("dialog[open]")) return;
      const typing = event.target.matches("input, textarea, select, [contenteditable=true]");
      const key = event.key.toLowerCase();
      if (key === "escape") {
        if (!$("project-menu").hidden) { toggleMenu(false); $("project-menu-button").focus(); }
        else if (mode !== "edit") engine?.stop();
        else if ($("viewport-panel").classList.contains("expanded")) expandView();
        else $("hierarchy").classList.remove("revealed");
      }
      if ((event.ctrlKey || event.metaKey) && key === "s") { event.preventDefault(); saveFile(); }
      if (typing) return;
      if ((event.ctrlKey || event.metaKey) && key === "c") { event.preventDefault(); copySelection(); return; }
      if ((event.ctrlKey || event.metaKey) && key === "v") { event.preventDefault(); pasteSelection(false); return; }
      if ((event.ctrlKey || event.metaKey) && key === "d") { event.preventDefault(); pasteSelection(true); return; }
      if ((event.ctrlKey || event.metaKey) && (key === "z" || key === "y")) {
        event.preventDefault();
        const redo = event.shiftKey || key === "y";
        travel(redo ? redoStack : undoStack, redo ? undoStack : redoStack);
      }
      if (key === "delete" && mode === "edit") removeObject();
    });
  }
  async function start() {
    document.querySelector(".app-header").inert = true;
    document.querySelector(".studio").inert = true;
    try {
      const [projectResult, settingsResult, componentResult] = await Promise.allSettled([backend("/api/project"),backend("/api/settings"),backend("/api/components")]);
      if (settingsResult.status === "fulfilled") settings = settingsResult.value;
      if (componentResult.status === "fulfilled" && Array.isArray(componentResult.value.components))
        componentCatalog = componentResult.value.components.filter(component => ["render","collider","trigger","controller","light","animation","hinge"].includes(component.id));
      renderProviderBadge();
      const projectData = projectResult.status === "fulfilled" ? projectResult.value : null;
      const game = projectData?.game;
      if (game && (projectData.browserUnsupportedReason || !browserProjectSupported(game))) {
        scene = game;
        const panel = el("section", null, "diagnostic-project");
        panel.append(el("h1", game.name), el("p", projectData.browserUnsupportedReason || "이 프로젝트 형식은 브라우저에서 편집할 수 없습니다. Vibereal Studio 데스크톱 앱에서 여세요."));
        const list = el("ul");
        for (const level of game.levels) list.append(el("li", level.scene.name + (level.id === game.startLevelId ? " · 시작 레벨" : "")));
        panel.append(list);
        const save = el("button", "프로젝트 파일 저장");
        save.onclick = () => download(new Blob([JSON.stringify(game)], {type:"application/json"}), fileName() + ".vibereal.json");
        const recovery = el("button", "복구 지점 보기", "button neutral");
        recovery.type = "button";
        recovery.onclick = openProjectRecoveryDialog;
        panel.append(save, recovery);
        document.querySelector(".studio").replaceChildren(panel);
        document.querySelectorAll(".app-header button").forEach(button => { button.disabled = button.id !== "export"; });
        $("export").onclick = exportGame;
        $("project-recovery-close").addEventListener("click", () => $("project-recovery-dialog").close());
        $("project-recovery-dialog").addEventListener("click", event => {
          if (event.target.closest("[data-close]")) $("project-recovery-dialog").close();
        });
        $("project-checkpoint-form").addEventListener("submit", createProjectCheckpoint);
        return;
      }
      let saved = projectData?.scene || null;
      if (projectResult.status === "fulfilled") diskRevision = projectData.revision || "";
      if (projectResult.status === "rejected") {
        try { saved = JSON.parse(localStorage.getItem("vibereal.project.v1") || "null"); } catch { /* A fresh project is available. */ }
      }
      try {
        if (game) {
          browserProject = copy(game);
          scene = validateCandidate(sceneFromProject(browserProject),browserProject);
        } else if (saved?.levels && browserProjectSupported(saved)) {
          browserProject = copy(saved);
          scene = validateCandidate(sceneFromProject(browserProject),browserProject);
        } else {
          browserProject = null;
          scene = saved ? window.VibeEngine.validate(saved) : window.VibeEngine.starter("grove");
        }
      } catch {
        browserProject = null;
        scene = window.VibeEngine.starter("grove");
        notice("저장한 프로젝트를 읽을 수 없어 시작 장면을 열었습니다.");
      }
      loadCreativeIntentForProject();
      bind();
      welcome();
      render();
      updatePromptState();
      try {
        const authoring = projectAuthoring(browserProject);
        engine = window.VibeEngine.mount($("stage"),scene,{
          projectVersion:authoring.projectVersion || 10,
          projectFunctions:browserProject?.projectFunctions || [],
          ...(browserProject ? {authoring} : {}),
          onSelect:(id,event)=>selectObject(id,false,event),onStatus,onRuntimeError:notice,
          onTransformEdit:edit=>change(next=>{
            const edits=edit.transforms||[{id:edit.id,transform:edit.transform}];
            for(const update of edits){
              const object=next.objects.find(item=>item.id===update.id);
              if(!object)throw new Error("수정할 오브젝트를 찾을 수 없습니다.");
              for(const axis of ["x","y","z"])object[axis]=update.transform[axis];
              if(update.transform.hasRotation||update.transform.rotation.some(value=>Math.abs(value)>1e-9))object.rotation=update.transform.rotation.slice();
              else delete object.rotation;
              if(update.transform.hasScale3||update.transform.scale3.some(value=>Math.abs(value-1)>1e-9))object.scale3=update.transform.scale3.slice();
              else delete object.scale3;
            }
          },edit.id||selectedId),
          onGeometryEdit:edit=>change(next=>{
            const object=next.objects.find(item=>item.id===edit.id),component=object?.components?.[edit.role];
            const target=edit.partIndex===null ? component : component?.parts?.[edit.partIndex];
            if(!target)throw new Error("수정할 충돌체 또는 감지 영역을 찾을 수 없습니다.");
            target[edit.field]=edit.value.slice();
          })
        });
      }
      catch (error) {
        $("stage").replaceChildren(el("p","뷰포트를 열 수 없습니다. 브라우저의 그래픽 가속을 확인하세요. " + error.message,"stage-failure"));
        $("play").disabled = true;
      }
      updateViewportHint();
      updateGraphicsButtons();
      if (projectResult.status === "rejected") showSave("앱 저장소 연결 실패",true);
    } catch (error) {
      $("stage").replaceChildren(el("p","스튜디오를 시작할 수 없습니다. " + error.message,"stage-failure"));
    } finally {
      document.querySelector(".app-header").inert = false;
      document.querySelector(".studio").inert = false;
    }
  }
  start();
})();
