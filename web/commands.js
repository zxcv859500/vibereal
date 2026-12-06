// The offline planner edits a private scene copy. A failed instruction therefore
// cannot leave an earlier instruction from the same prompt partially applied.
(function (root) {
  'use strict';

  const kinds = {
    entity: {label:'엔티티',words:'엔티티|일반 객체|\\bentity\\b|\\bentities\\b'},
    player: { label: '플레이어', words: '플레이어|주인공|캐릭터|\\bplayer\\b|\\bcharacter\\b' },
    crystal: { label: '수정', words: '크리스탈|크리스털|보석|결정|수정(?!해|하|할|되)|\\bcrystals?\\b|\\bgems?\\b' },
    tree: { label: '나무', words: '나무|소나무|전나무|\\btrees?\\b|\\bpines?\\b' },
    rock: { label: '바위', words: '바위|바윗돌|돌멩이|돌덩이|\\brocks?\\b|\\bboulders?\\b' },
    gate: { label: '게이트', words: '게이트|포탈|포털|출구|관문|도착점|\\bgates?\\b|\\bportals?\\b|\\bexits?\\b' },
    platform: { label: '발판', words: '발판|플랫폼|디딤돌|\\bplatforms?\\b' },
    hazard: { label: '장애물', words: '장애물|위험물|가시|함정|\\bhazards?\\b|\\bspikes?\\b|\\btraps?\\b|\\bobstacles?\\b' },
    lamp: { label: '등불', words: '등불|램프|가로등|조명|랜턴|횃불|\\blamps?\\b|\\blanterns?\\b|\\blights?\\b' }
  };
  const legacyRoles={player:'controller',crystal:'collectible',hazard:'hazard',gate:'exit'};
  const objectHasRole=(object,role)=>root.VibeComponents?.objectHasRole?root.VibeComponents.objectHasRole(object,role):!!object&&(legacyRoles[object.type]===role||object.components?.gameplay?.role===role);
  const palettes = [
    ['#ef6a68', /빨강|빨간|빨갛|적색|붉은|\bred\b/i],
    ['#6195ed', /파랑|파란|파랗|청색|푸른|\bblue\b/i],
    ['#74b876', /초록|녹색|연두|그린|\bgreen\b/i],
    ['#f5ce58', /노랑|노란|노랗|황색|금색|\byellow\b|\bgold\b/i],
    ['#bd8fe8', /보라|자주색|\bpurple\b|\bviolet\b/i],
    ['#f1a0bd', /분홍|핑크|\bpink\b/i],
    ['#f79658', /주황|오렌지|\borange\b/i],
    ['#f7f8ef', /하양|하얀|하얗|흰색|화이트|\bwhite\b/i],
    ['#313740', /검은|검정|검게|검은색|블랙|\bblack\b/i],
    ['#63d7ce', /민트|청록|\bteal\b|\bcyan\b/i]
  ];
  const themes = [
    { id: 'frost', title: '눈 덮인 숲', words: /눈(?:\s*(?:덮|내리|오는|이\s*내|쌓|이\s*쌓))|설원|겨울|얼음|서리|스노우|\b(?:snow\w*|winter|ice|frost\w*)\b/i },
    { id: 'dusk', title: '노을 숲', words: /노을|석양|황혼|저녁|해질\s*녘|야간|밤(?:하늘|으로|풍경|\s|$)|\b(?:sunset|dusk|night|evening)\b/i },
    { id: 'grove', title: '초록 숲', words: /숲|초원|초록빛|맑은|한낮|아침|낮(?:으로|\s|$)|봄날|\b(?:grove|forest|meadow|daylight|morning|spring)\b/i }
  ];
  const numerals = {
    한: 1, 하나: 1, 두: 2, 둘: 2, 세: 3, 셋: 3, 네: 4, 넷: 4,
    다섯: 5, 여섯: 6, 일곱: 7, 여덟: 8, 아홉: 9, 열: 10,
    열한: 11, 열두: 12, 스무: 20,
    zero: 0, one: 1, two: 2, three: 3, four: 4, five: 5, six: 6,
    seven: 7, eight: 8, nine: 9, ten: 10, twelve: 12, twenty: 20
  };
  const numberToken = '[-+]?(?:\\d*\\.\\d+|\\d+)';
  const units = '(?:개|그루|기|채|덩이|칸|배|만큼|미터|단위|초|분|units?)';
  const creation = /추가|배치|생성|만들|만드|만든|만든다|만들어|놓아|놓고|놔|놓기|놓으|심어|심고|심기|설치|세워|넣어|깔아|\b(?:add|spawn|place|create|plant|scatter|arrange|build|put)\b/i;
  const deletion = /삭제|제거|지워|지우|없애|빼\s*줘|\b(?:delete|remove|erase)\b/i;
  const movement = /이동|옮겨|옮기|움직|위치|밀어|\b(?:move|shift|position)\b/i;
  const scaling = /크기|크게|작게|줄여|줄이|키워|키우|확대|축소|배로|\b(?:bigger|larger|smaller|scale|size|shrink|grow|enlarge|double|halve)\b/i;
  const renaming = /이름|명칭|\brename\b/i;
  const speedWords = /속도|속력|빠르|빠르게|느리|느려|천천히|\b(?:speed|faster|slower)\b/i;
  const goalWords = /목표|클리어\s*조건|승리\s*조건|모으|모아|수집|\b(?:goal|collect|gather)\b/i;
  const selectedWords = /선택|이\s*(?:오브젝트|물체)|\b(?:selected|selection|this|it)\b/i;
  const modes = [
    { id: 'survive', label: '생존', words: /생존|살아남|버티|\bsurviv(?:al|e)\b/i },
    { id: 'race', label: '레이스', words: /레이스|타임\s*어택|시간\s*경주|탈출\s*(?:모드|게임|경주)|\b(?:race|racing|time attack)\b|(?:초|분)\s*(?:안에|내에).*?(?:출구|게이트|관문|도착점)/i },
    { id: 'collect', label: '수집', words: /수집(?:형|\s*(?:모드|게임))|\bcollect(?:ion)?\s+(?:game|mode)\b/i }
  ];
  const timeWords = /제한\s*시간|타이머|시간\s*제한|(?:레이스|생존)\s*시간|\b(?:time limit|timer|duration|deadline)\b/i;
  const bodyTypes = new Set(['tree', 'rock', 'platform', 'lamp']);
  const physicsFields = [
    { key: 'mass', label: '질량', words: /질량|무게|\bmass\b|\bweight\b/i, min: 0.1, max: 100 },
    { key: 'friction', label: '마찰', words: /마찰(?:\s*(?:계수|력))?|\bfriction\b/i, min: 0, max: 1 },
    { key: 'bounce', label: '반발', words: /반발(?:\s*(?:계수|력))?|탄성(?:\s*계수)?|\b(?:bounce|bounciness|restitution)\b/i, min: 0, max: 1 }
  ];
  const directions = [
    ['x', 1, /오른쪽|오른편|우측|동쪽|\bright\b|\beast\b/i],
    ['x', -1, /왼쪽|왼편|좌측|서쪽|\bleft\b|\bwest\b/i],
    ['z', -1, /앞(?:쪽|으로|에|편)?|북쪽|\b(?:front|forward|north)\b/i],
    ['z', 1, /뒤(?:쪽|로|에|편)?|남쪽|\b(?:behind|back|backward|south)\b/i],
    ['y', 1, /위(?:쪽|로|에)|높게|공중|\b(?:above|up|upward)\b/i],
    ['y', -1, /아래|밑으로|\b(?:below|down|downward)\b/i]
  ];

  function error(message) { throw new Error(message); }
  function round(value) { return Math.round(value * 100) / 100; }
  function escapeRegex(value) { return String(value).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }
  function copy(value) { return JSON.parse(JSON.stringify(value)); }

  function normalizeNumbers(value) {
    const words = Object.keys(numerals).sort((a, b) => b.length - a.length);
    const korean = words.filter(key => /[가-힣]/.test(key)).join('|');
    const english = words.filter(key => /[a-z]/.test(key)).join('|');
    return value.normalize('NFC').replace(new RegExp('(' + korean + ')(?=\\s*' + units + ')', 'g'), match => numerals[match])
      .replace(new RegExp('\\b(' + english + ')\\b', 'gi'), match => numerals[match.toLowerCase()]);
  }

  function splitInstructions(prompt) {
    // A comma may separate coordinates or a list of asset types. Split only
    // when it follows a completed action or introduces the next English verb.
    return prompt
      .replace(/(추가|배치|생성|설치|이동|삭제|제거|수집|설정|변경)(?:하고|한\s*(?:후|뒤|다음))\s*[,，]?\s*/g, '$1;')
      .replace(/(바꾸|키우|줄이|옮기|만들|심|놓|넣|주)고\s*[,，]?\s*/g, '$1;')
      .replace(/(?:그리고|그\s*다음(?:에)?|이어서)|\b(?:and\s+then|then)\b/gi, ';')
      .replace(/(?:\band|,)\s+(?=(?:add|set|create|place|move|rename|delete|remove|make|change|collect|turn|scale|plant)\b)/gi, ';')
      .replace(/(줘|주세요|해줘|합니다|한다)\s*[,，]\s*/g, '$1;')
      .split(/[;\n!?。]|\.(?=\s|$)/)
      .map(part => part.trim().replace(/^[,，]\s*/, ''))
      .filter(Boolean);
  }

  function kindMatches(text) {
    const found = [];
    for (const [type, spec] of Object.entries(kinds)) {
      for (const match of text.matchAll(new RegExp(spec.words, 'giu'))) {
        found.push({ type, index: match.index, end: match.index + match[0].length });
      }
    }
    return found.sort((a, b) => a.index - b.index);
  }

  function placementMatches(text, assets) {
    const builtin = kindMatches(text);
    if (!assets?.length) return builtin;
    const names = new Map();
    for (const asset of assets) {
      const key = normalizeNumbers(asset.name).toLowerCase();
      if (!names.has(key)) names.set(key, []);
      names.get(key).push(asset);
    }
    const labels = [...names.keys()].sort((a,b) => b.length-a.length).map(escapeRegex);
    const pattern = new RegExp('(^|[^a-z0-9가-힣_-])(' + labels.join('|') + ')(?=$|[^a-z0-9가-힣_-]|[을를은는와과](?=\\s|$))','gi');
    const custom = [];
    for (const match of text.matchAll(pattern)) {
      const entries = names.get(match[2].toLowerCase());
      if (entries.length !== 1) error('같은 이름의 에셋이 여러 개입니다. 프로젝트 에셋에서 이름을 구분해 주세요.');
      const index = match.index + match[1].length;
      custom.push({index, end:index + match[2].length, type:'rock', asset:entries[0]});
    }
    return [...custom, ...builtin.filter(b => !custom.some(a => a.index < b.end && b.index < a.end))]
      .sort((a,b) => a.index - b.index);
  }

  function colorOf(text) {
    return text.match(/#[0-9a-f]{6}(?![0-9a-f])/i)?.[0]
      || palettes.find(([, pattern]) => pattern.test(text))?.[0];
  }

  function placementColor(text, match, matches, index) {
    if (matches.length === 1 || /모두|전부|\bboth\b/i.test(text)) return colorOf(text);
    const separator = /(?:와|과)\s*|\s*[,，]\s*|\band\b/i;
    const before = text.slice(index > 0 ? matches[index - 1].end : 0, match.index);
    const after = text.slice(match.end, matches[index + 1]?.index);
    return colorOf(before.split(separator).pop()) || colorOf(after.split(separator)[0]);
  }

  function declaration(text, type, fallback = 1) {
    const match = kindMatches(text).find(item => item.type === type);
    if (!match) return fallback;
    return placementCount(text.slice(0,match.index),text.slice(match.end),fallback);
  }
  function placementCount(before, after, fallback = 1) {
    before = before.replace(/["'“‘「]\s*$/, '');
    after = after.replace(/^\s*["'”’」]/, '');
    const suffix = after.match(new RegExp('^\\s*(?:를|을|은|는)?\\s*(' + numberToken + ')\\s*(?:' + units + ')?'));
    const adjectives = '(?:(?:red|blue|green|yellow|purple|white|pink|orange|dynamic|static|fixed|spherical|rigid)\\s+)*';
    const prefix = before.match(new RegExp('(' + numberToken + ')\\s*(?:(?:개|그루|기)(?:의)?\\s*)?' + adjectives + '$','i'));
    const amount = suffix?.[1] ?? prefix?.[1];
    return amount === undefined ? fallback : Number(amount);
  }

  function namedObjects(scene, text) {
    // Longest matching name first: '등불 12' must not also target '등불 1'.
    const matches = scene.objects.flatMap(object => {
      const basicName = new RegExp('^(?:' + kinds[object.type].words + ')$', 'i');
      const key = [object.id, basicName.test(object.name) ? null : object.name].filter(Boolean).find(value =>
        new RegExp('(?:^|[^a-z0-9_-])' + escapeRegex(value) + '(?![\\da-z_-])', 'i').test(text));
      return key ? [{ object, length: key.length }] : [];
    });
    const longest = Math.max(0, ...matches.map(match => match.length));
    return matches.filter(match => match.length === longest).map(match => match.object);
  }

  function targets(scene, text, selectedId) {
    const selected = scene.objects.find(object => object.id === selectedId);
    const types = [...new Set(kindMatches(text).map(match => match.type))];
    const includeAll = /모든|전부|모두|전체|\ball\b|\bevery\b/i.test(text);
    const named = namedObjects(scene, text);
    if (includeAll) {
      if (!types.length) error('종류를 함께 지정해 주세요. 예: 모든 나무를 초록색으로 바꿔 줘.');
      const matches = scene.objects.filter(object => types.includes(object.type));
      if (!matches.length) error('조건에 맞는 오브젝트가 없습니다.');
      return matches;
    }
    if (selectedWords.test(text)) {
      if (!selected) error('먼저 장면에서 편집할 오브젝트를 선택해 주세요.');
      if (types.length && !types.includes(selected.type)) error('선택한 오브젝트의 종류가 요청과 다릅니다.');
      return [selected];
    }
    if (named.length === 1) return named;
    if (!types.length && selected) return [selected];
    const matches = scene.objects.filter(object => types.includes(object.type));
    if (matches.length === 1) return matches;
    if (selected && matches.includes(selected)) return [selected];
    if (matches.length > 1) error('같은 종류가 여러 개입니다. 하나를 선택하거나 “모든 ' + kinds[matches[0].type].label + '”로 지정해 주세요.');
    error('편집할 오브젝트를 선택하거나 장면에 있는 이름을 사용해 주세요.');
  }

  function bounded(value, min, max, label) {
    if (!Number.isFinite(value) || value < min || value > max) error(label + ' 범위는 ' + min + ' ~ ' + max + '입니다.');
    return round(value);
  }

  function integer(value, min, max, label) {
    if (!Number.isInteger(value)) error(label + '에는 정수를 입력해 주세요.');
    return bounded(value, min, max, label);
  }

  function physicsValue(text, match, label, min, max) {
    const tail = text.slice(match.index + match[0].length);
    const direct = tail.match(new RegExp('^\\s*(?:값)?(?:을|를|은|는|이|가)?\\s*(?:to|at|=|:|값을)?\\s*(' + numberToken + ')', 'i'));
    const indirect = tail.match(new RegExp('^\\s+of\\b[^,;]*?\\bto\\s+(' + numberToken + ')', 'i'));
    if (!direct && !indirect) error(label + ' 값을 ' + min + '~' + max + ' 사이의 숫자로 적어 주세요.');
    const value = Number((direct || indirect)[1]);
    if (!Number.isFinite(value) || value < min || value > max) error(label + ' 범위는 ' + min + ' ~ ' + max + '입니다.');
    return value;
  }

  function physicsInstruction(scene, text) {
    // Names such as “낙하 상자” identify the target. Do not interpret their
    // words as a drop, gravity or material instruction.
    const reserved = /낙하|강체|중력|구형|구체|상자형|박스형|질량|무게|마찰|반발|탄성|\b(?:drop|body|gravity|spherical|sphere|dynamic|fixed|static|friction|mass|weight|bounce|restitution)\b/i;
    const labels = [...new Set([...scene.objects.flatMap(object => [object.name, object.id]),
      ...(scene.assets || []).map(asset => asset.name.normalize('NFC'))])]
      .filter(label => label && reserved.test(label)).sort((a, b) => b.length - a.length);
    if (!labels.length) return text;
    const pattern = new RegExp('(^|[^a-z0-9_-])(?:' + labels.map(escapeRegex).join('|') + ')(?![a-z0-9_-])', 'gi');
    return text.replace(pattern, '$1 ');
  }

  function gravityChange(scene, text, summary) {
    const match = text.match(/중력(?:\s*가속도)?|\bgravity\b/i);
    if (!match) return false;
    const zero = /무중력|\bzero[- ]gravity\b/i.test(text);
    const gravity = zero ? 0 : physicsValue(text, match, '중력', 0, 30);
    scene.physics = { ...scene.physics, gravity };
    summary.push('중력 ' + gravity + ' 적용');
    return true;
  }

  function bodyOptions(text) {
    const drop = /떨어뜨|떨어트|낙하\s*(?:해|시켜|시키|하)|\bdrop\b/i.test(text);
    const fixed = /정적(?:으로|\s*(?:강체|물체))|고정\s*(?:강체|물체|해|시켜|으로)|\b(?:static|fixed)\b/i.test(text);
    const dynamic = /동적(?:으로|\s*(?:강체|물체))|다이내믹|\bdynamic\b/i.test(text);
    const remove = /기본\s*동작|강체\s*(?:설정)?(?:을|를)?\s*(?:삭제|제거|해제)|\bremove (?:the )?(?:rigid )?body\b/i.test(text);
    const sphere = /구형|구체형?|(?:구|공)\s*(?:모양|충돌체|콜라이더)|(?:형태|충돌체|콜라이더)(?:를|는)?\s*구(?:로|$)|공으로|\b(?:sphere|spherical)\b/i.test(text);
    const box = /상자형|직육면체|박스형|(?:상자|박스)(?:\s*모양|로|\s*(?:충돌체|콜라이더))|\bbox\s*(?:shape|collider)\b|\b(?:shape|collider)\s+(?:to\s+)?(?:a\s+)?box\b/i.test(text);
    if (fixed && (dynamic || drop)) error('강체 유형은 고정 또는 동적 중 하나를 선택해 주세요.');
    if (sphere && box) error('충돌 형태는 구형 또는 상자형 중 하나를 선택해 주세요.');
    const patch = {};
    if (dynamic || drop) patch.kind = 'dynamic';
    if (fixed) patch.kind = 'static';
    if (box || sphere) patch.shape = sphere ? 'sphere' : 'box';
    for (const { key, label, words, min, max } of physicsFields) {
      const match = text.match(words);
      if (match) patch[key] = physicsValue(text, match, label, min, max);
    }
    if (drop) {
      const height = text.match(new RegExp('(?:높이(?:를|는)?|\\bheight(?: of)?|\\bfrom)\\s*(' + numberToken + ')', 'i'))
        || text.match(new RegExp('(' + numberToken + ')\\s*(?:미터|단위|칸|m|units?)\\s*(?:높이|위에서|에서|high)', 'i'));
      if (height) patch.height = bounded(Number(height[1]), 0, 12, '낙하 높이');
      else if (/높이|에서|\bfrom\b/i.test(text)) error('낙하 높이를 0~12 사이의 숫자로 적어 주세요.');
      else patch.height = null;
    }
    if (remove && Object.keys(patch).length) error('강체 해제와 속성 변경은 따로 요청해 주세요.');
    return remove || Object.keys(patch).length ? { remove, patch } : null;
  }

  function applyBodies(objects, options, summary) {
    if (objects.some(object => !bodyTypes.has(object.type))) error('강체는 나무, 바위, 발판, 등불에 설정할 수 있습니다.');
    const { height, ...patch } = options.patch;
    for (const object of objects) {
      if (options.remove) { delete object.body; continue; }
      object.body = { kind: 'dynamic', shape: object.type === 'rock' ? 'sphere' : 'box',
        mass: 1, friction: 0.5, bounce: 0.2, ...object.body, ...patch };
      if (height !== undefined) object.y = height ?? (object.y > 0 ? object.y : 4);
    }
    const labels = [];
    if (patch.kind) labels.push(patch.kind === 'dynamic' ? '동적 강체' : '고정 강체');
    if (patch.shape) labels.push(patch.shape === 'box' ? '상자형' : '구형');
    for (const { key, label } of physicsFields) if (key in patch) labels.push(label + ' ' + patch[key]);
    if (height !== undefined) labels.push(height == null ? '낙하 위치' : '낙하 높이 ' + height);
    summary.push(objects.length + '개 ' + (options.remove ? '강체 해제' : labels.join(' · ') + ' 적용'));
  }

  function nextObject(scene, type, point, color, asset) {
    let serial = 1;
    const existing = new Set(scene.objects.flatMap(object => [object.id, object.name]));
    while (existing.has(type + '-' + serial) || existing.has(kinds[type].label + ' ' + serial)) serial++;
    const object = { id: type + '-' + serial, type, name: kinds[type].label + ' ' + serial,
      x: round(point.x), y: round(point.y || 0), z: round(point.z), scale: 1 };
    if(type==='entity')object.components={render:{shape:'box'}};
    if (color) object.color = color;
    if (asset) {
      object.assetId = asset.id;
      const base = asset.name.normalize('NFC');
      const used = new Set(scene.objects.map(o => o.name.normalize('NFC').toLowerCase()));
      object.name = base;
      for (let n=2; used.has(object.name.toLowerCase()); n++) {
        const suffix = ' ' + n;
        object.name = [...base].slice(0,80-suffix.length).join('') + suffix;
      }
    }
    scene.objects.push(object);
  }

  const footprint = { player: 0.42, crystal: 0.48, tree: 0.86, rock: 0.85, gate: 1.14, platform: 1.3, hazard: 0.85, lamp: 0.48,entity:.65 };
  function freeGround(scene, point, type) {
    return scene.objects.every(object => {
      const gap = (footprint[object.type] || 0.65) * object.scale + footprint[type] + 0.28;
      return Math.abs(object.y - point.y) > 2 || Math.hypot(object.x - point.x, object.z - point.z) >= gap;
    });
  }

  function freePoint(scene, desired, type) {
    for (let step = 0; step < 1800; step++) {
      const angle = step * Math.PI * (3 - Math.sqrt(5));
      const radius = Math.sqrt(step) * 0.48;
      const point = { x: desired.x + Math.cos(angle) * radius, y: desired.y, z: desired.z + Math.sin(angle) * radius };
      if (Math.abs(point.x) <= 64 && Math.abs(point.z) <= 64 && freeGround(scene, point, type)) return point;
    }
    error('배치할 공간이 부족합니다. 다른 위치를 지정해 주세요.');
  }

  function positionFields(text, child=false) {
    const values = {};
    for (const match of text.matchAll(new RegExp('(?:^|[^a-z])([xyz])\\s*(?:축|좌표)?\\s*(?:=|:|을|를|은|는|to)?\\s*(' + numberToken + ')', 'gi'))) {
      values[match[1].toLowerCase()] = Number(match[2]);
    }
    const tuple = text.match(new RegExp('\\(\\s*(' + numberToken + ')\\s*,\\s*(' + numberToken + ')\\s*,\\s*(' + numberToken + ')\\s*\\)'));
    if (tuple) { values.x = Number(tuple[1]); values.y = Number(tuple[2]); values.z = Number(tuple[3]); }
    for (const [axis, value] of Object.entries(values)) bounded(value, axis === 'y' && !child ? 0 : -64, axis === 'y' && !child ? 12 : 64, axis + ' 좌표');
    return values;
  }

  function anchorOf(scene, text, selectedId) {
    const refs = [
      ...scene.objects.flatMap(object => [object.name, object.id].filter(Boolean).map(value => ({ word: escapeRegex(value), object }))),
      ...Object.entries(kinds).map(([, spec]) => ({ word: spec.words })),
      { word: '선택(?:한|된)?\\s*(?:대상|오브젝트|물체)?|\\bselection\\b|\\bselected(?: object)?\\b' }
    ];
    refs.sort((a, b) => (b.object ? 1 : 0) - (a.object ? 1 : 0));
    const koLocation = '(?:주위|주변|근처|옆|오른쪽|왼쪽|앞쪽|뒤쪽|뒤|앞|위쪽|아래쪽|기준)(?:으?로|에|에서)?';
    const enLocation = '(?:near|beside|around|next to|in front of|behind|to the (?:right|left) of)';
    for (const ref of refs) {
      const pattern = new RegExp('(?:선택(?:한|된)\\s*)?(?:' + ref.word + ')(?:의|을|를)?\\s*' + koLocation + '|' + enLocation + '\\s+(?:the\\s+)?(?:selected\\s+)?(?:' + ref.word + ')', 'i');
      const match = text.match(pattern);
      if (match) {
        const object = ref.object || targets(scene, match[0], selectedId)[0];
        return { center: object, remaining: text.slice(0, match.index) + ' ' + text.slice(match.index + match[0].length) };
      }
    }
    return { center: { x: 0, y: 0, z: 0 }, remaining: text };
  }

  function add(scene, type, count, text, center, color, asset) {
    integer(count, 1, 256, '추가 수량');
    if (scene.objects.length + count > 256) error('한 장면에 오브젝트를 최대 256개까지 둘 수 있습니다.');
    if (type === 'player') error('장면에는 플레이어를 한 명만 둘 수 있습니다. 플레이어를 선택해 이동해 주세요.');
    const origin = { x: center.x, y: 0, z: center.z, ...positionFields(text) };
    const offset = directions.find(([, , pattern]) => pattern.test(text));
    const distance = Number(text.match(new RegExp('(' + numberToken + ')\\s*(?:칸|미터|단위|units?)', 'i'))?.[1] || 2.5);
    if (offset) {
      const [axis, sign] = offset;
      origin[axis] = bounded(origin[axis] + sign * distance, axis === 'y' ? 0 : -64, axis === 'y' ? 12 : 64, axis + ' 좌표');
    }
    const ring = /원형|원\s*모양|둥글|둘러|주위|around|circle|ring/i.test(text);
    const line = /일렬|한\s*줄|나란히|직선|\b(?:line|row)\b/i.test(text);
    const columns = Math.ceil(Math.sqrt(count));
    const spacing = Math.max(2.15, 2 * footprint[type] + 0.35);
    if (line && offset?.[0] === 'x') origin.x += offset[1] * (count - 1) * spacing / 2;
    for (let index = 0; index < count; index++) {
      const point = { ...origin };
      if (ring) {
        const angle = -Math.PI / 2 + Math.PI * 2 * index / count;
        const radius = Math.max(2.3, count * spacing / (2 * Math.PI) + 0.2);
        point.x += Math.cos(angle) * radius; point.z += Math.sin(angle) * radius;
      } else if (line) {
        point.x += (index - (count - 1) / 2) * spacing;
      } else {
        point.x += (index % columns - (columns - 1) / 2) * spacing;
        point.z += (Math.floor(index / columns) - (Math.ceil(count / columns) - 1) / 2) * spacing;
      }
      nextObject(scene, type, freePoint(scene, point, type), color, asset);
    }
  }

  function changeGoal(scene, value, summary) {
    integer(value, 0, 255, '수집 목표');
    const missing = value - scene.objects.filter(object => objectHasRole(object,'collectible')).length;
    if (missing > 0) { add(scene, 'crystal', missing, '', { x: 0, z: 0 }); summary.push('수정 ' + missing + '개 추가'); }
    scene.goal = value;
    summary.push('수집 목표 ' + value + '개');
  }

  function changeRules(scene, text, mode, summary) {
    const rules = { mode: 'collect', seconds: 60, ...scene.rules };
    if (!scene.rules) rules.presetVersion = 1;
    const minutes = text.match(/(-?\d+(?:\.\d+)?)\s*(?:분|minutes?\b|mins?\b)/i);
    const seconds = text.match(/(-?\d+(?:\.\d+)?)\s*(?:초|seconds?\b|secs?\b)/i);
    const bare = timeWords.test(text) && !(minutes || seconds) ? text.match(new RegExp(numberToken)) : null;
    if (minutes || seconds || bare) {
      rules.seconds = integer(Number(minutes?.[1] || 0) * 60 + Number(seconds?.[1] || bare?.[0] || 0), 5, 600, '제한 시간(초)');
    } else if (!mode) error('제한 시간을 초 단위로 입력해 주세요. 예: 제한 시간을 45초로 바꿔 줘.');
    if (mode) {
      rules.mode = mode.id;
      if (mode.id === 'custom') delete rules.presetVersion;
      else rules.presetVersion = 1;
      summary.push(mode.label + ' 모드 적용');
      if (mode.id === 'survive' && !scene.objects.some(object => objectHasRole(object,'hazard'))) {
        const gate = scene.objects.find(object => objectHasRole(object,'exit'));
        add(scene, 'hazard', 3, '원형', gate);
        summary.push('장애물 3개 추가');
      }
    }
    scene.rules = rules;
    if (rules.mode !== 'collect' || minutes || seconds || bare) summary.push('제한 시간 ' + rules.seconds + '초' + (rules.mode === 'collect' ? ' (레이스·생존용)' : ''));
  }

  function isNewGame(text) {
    return /(?:게임|레벨|맵|월드|장면|스테이지)(?:을|를)?\s*(?:(?:하나|새로|새롭게|새로이)\s*)?(?:만들|만드|제작|생성|시작)/.test(text)
      || /\b(?:create|build|make|generate|start)\s+(?:(?:me|a|an|the|new|snowy|forest|winter|frost|dusk|grove|survival|racing|race|collect|collection|crystal|maze|adventure)\s+)*(?:game|level|scene|world)\b/i.test(text);
  }

  function createGame(text, theme, mode, summary) {
    if (typeof root.VibeEngine?.starter !== 'function') error('기본 장면을 불러오지 못했습니다.');
    const game = copy(root.VibeEngine.starter(theme?.id || 'grove'));
    game.theme = theme?.id || 'grove';
    game.name = (theme?.title || '수정 숲') + ' ' + (mode && mode.id !== 'collect' ? mode.label : '탐험');
    const types = [...new Set(kindMatches(text).map(match => match.type))];
    for (const type of types.filter(key => key !== 'player' && key !== 'gate')) {
      const count = declaration(text, type, type === 'hazard' ? 3 : null);
      if (count === null) continue;
      integer(count, 0, 255, '배치 수량');
      const existing = game.objects.filter(object => object.type === type);
      if (existing.length < count) add(game, type, count - existing.length, '', { x: 0, z: 0 });
      if (existing.length > count) {
        const discarded = new Set(existing.slice(count).map(object => object.id));
        game.objects = game.objects.filter(object => !discarded.has(object.id));
      }
    }
    game.goal = Math.min(game.goal, game.objects.filter(object => objectHasRole(object,'collectible')).length);
    const collect = declaration(text, 'crystal', null);
    if (goalWords.test(text) && collect !== null) changeGoal(game, collect, []);
    summary.push('새 게임 “' + game.name + '” 생성');
    if (!mode || mode.id === 'collect') summary.push('수집 목표 ' + game.goal + '개');
    return game;
  }

  function newName(text) {
    const quoted = text.match(/["“‘'「]([^"”’'」]+)["”’'」]/);
    const english = text.match(/\brename\s+.+?\s+to\s+(.+)$/i);
    const korean = text.match(/(?:이름|명칭)(?:을|를|은|는)?\s+(.+?)(?:으?로\s*(?:바꾸|바꿔|변경|설정|지어|해|하|짓|$)|(?:으)?로$|$)/);
    const name = (quoted?.[1] || english?.[1] || korean?.[1] || '').trim().replace(/[.!?]+$/, '');
    if (!name || [...name].length > 80) error('새 이름을 1~80자로 입력해 주세요. 예: 이름을 “별빛”으로 바꿔 줘.');
    return name;
  }

  function edit(scene, text, rawText, selectedId, summary) {
    if (renaming.test(text)) {
      const name = newName(rawText);
      if (/장면\s*이름|프로젝트\s*이름|게임\s*이름|\brename (?:the )?(?:scene|game|project)\b/i.test(text)) scene.name = name;
      else {
        const matched = targets(scene, text.split(/이름|명칭|\bto\b/i)[0], selectedId);
        if (matched.length !== 1) error('이름을 바꿀 오브젝트를 하나 선택해 주세요.');
        matched[0].name = name;
      }
      summary.push('새 이름 “' + name + '” 적용'); return true;
    }
    if (deletion.test(text)) {
      const matched = targets(scene, text, selectedId);
      if (matched.some(object => object.type === 'player')) error('플레이어는 장면에 한 명이 필요합니다.');
      const remove = new Set(matched.map(object => object.id));
      const remaining = scene.objects.filter(object => !remove.has(object.id));
      if (!remaining.some(object => objectHasRole(object,'exit'))) error('도착 게이트는 장면에 하나 이상 필요합니다.');
      scene.objects = remaining;
      summary.push(matched.length + '개 삭제');
      const crystalCount = remaining.filter(object => objectHasRole(object,'collectible')).length;
      if (scene.goal > crystalCount) changeGoal(scene, crystalCount, summary);
      return true;
    }
    if (movement.test(text)) {
      const matched = targets(scene, text, selectedId);
      const fields = positionFields(text,matched.every(o=>o.parentId));
      const vectors = directions.filter(([, , pattern]) => pattern.test(text));
      if (!Object.keys(fields).length && !vectors.length) error('이동할 방향이나 좌표를 지정해 주세요. 예: 오른쪽으로 2칸 이동.');
      const amount = Number(text.match(new RegExp('(' + numberToken + ')\\s*(?:칸|미터|단위|units?)', 'i'))?.[1]
        ?? text.match(/(?:left|right|forward|back|up|down)\s+(-?\d+(?:\.\d+)?)/i)?.[1] ?? 1);
      for (const object of matched) {
        for (const [axis, sign] of vectors) {
          if (!(axis in fields)) object[axis] = bounded(object[axis] + amount * sign, axis === 'y' && !object.parentId ? 0 : -64, axis === 'y' && !object.parentId ? 12 : 64, axis + ' 좌표');
        }
        Object.assign(object, fields);
      }
      summary.push(matched.length + '개 이동'); return true;
    }
    if (scaling.test(text) && !speedWords.test(text)) {
      const matched = targets(scene, text, selectedId);
      const factor = text.match(new RegExp('(' + numberToken + ')\\s*(?:배|x\\b|times\\b)', 'i'));
      const explicit = text.match(new RegExp('(?:크기|scale|size)(?:를|을|는|은)?\\s*(?:to|=)?\\s*(' + numberToken + ')', 'i'));
      let ratio = /작게|줄여|줄이|축소|smaller|shrink/i.test(text) ? 0.8 : 1.25;
      if (/반으로|절반|halve/i.test(text)) ratio = 0.5;
      if (/double/i.test(text)) ratio = 2;
      if (factor) ratio = Number(factor[1]);
      for (const object of matched) object.scale = bounded(explicit && !factor ? Number(explicit[1]) : object.scale * ratio, 0.2, 4, '크기');
      summary.push(matched.length + '개 크기 변경'); return true;
    }
    const color = colorOf(text);
    if (color) {
      const matched = targets(scene, text, selectedId);
      for (const object of matched) object.color = color;
      summary.push(matched.length + '개 색상 변경'); return true;
    }
    return false;
  }

  function transformInstruction(scene,text,selectedId,summary) {
    let instruction=text;
    for(const label of [...new Set(scene.objects.flatMap(o=>[o.name,o.id]))].filter(Boolean).sort((a,b)=>b.length-a.length)) {
      if(!/회전|돌려|부모|\b(?:parent|rotation|rotate)\b/i.test(label)) continue;
      instruction=instruction.replace(new RegExp('(^|[^a-z0-9_-])'+escapeRegex(label)+'(?![a-z0-9_-])','gi'),m=>' '.repeat(m.length));
    }
    const parentWord=instruction.match(/부모|\bparent\b/i);
    if(parentWord) {
      const selected=targets(scene,text.slice(0,parentWord.index),selectedId);
      if(selected.length!==1) error('부모를 바꿀 오브젝트를 하나 선택하세요.');
      const child=selected[0];
      if(/해제|없애|제거|분리|\b(?:clear|detach|remove|none)\b/i.test(text)) {
        delete child.parentId;
        summary.push('부모 연결 해제 · 로컬 좌표 유지');
      } else {
        const rest=text.slice(parentWord.index);
        const match=rest.match(/^(?:부모|parent)(?:를|을|는|은)?\s*(?:to\s+)?["“']?(.+?)["”']?\s*(?:으?로\s*(?:설정|변경|바꿔)|$)/i);
        const name=match?.[1]?.trim();
        const parents=scene.objects.filter(o=>o.id===name || o.name===name);
        if(parents.length!==1) error('부모의 정확한 이름 또는 ID를 입력하세요. 예: 부모를 나무-1로 설정해 줘.');
        if(parents[0].id===child.id) error('자기 자신을 부모로 지정할 수 없습니다.');
        child.parentId=parents[0].id;
        summary.push('부모를 '+parents[0].name+'로 설정 · 로컬 좌표 유지');
      }
      scene.version=Math.max(scene.version,4);
      return true;
    }
    const rotating=/회전|돌려|\b(?:rotate|rotation)\b/i.test(instruction);
    const axis=instruction.match(/\b([xyz])\s*(?:축)?/i);
    if(!rotating && !(axis && scaling.test(text))) return false;
    const selected=targets(scene,text,selectedId), kind=rotating?'rotation':'scale3';
    const label=rotating?'회전':'축 크기', min=rotating?-360:.05, max=rotating?360:20;
    const pair=instruction.match(new RegExp('\\b([xyz])(?![a-z0-9_])\\s*(?:축)?[^\\d+\\-]*('+numberToken+')','i'));
    if(!pair) error(label+' 축과 숫자를 입력하세요. 예: Y축 회전을 90도로 설정해 줘.');
    const index='xyz'.indexOf(pair[1].toLowerCase()), value=bounded(Number(pair[2]),min,max,label);
    for(const object of selected) {
      object[kind]=[...(object[kind] || (rotating?[0,0,0]:[1,1,1]))];
      object[kind][index]=value;
    }
    scene.version=Math.max(scene.version,4);
    summary.push(selected.length+'개 '+pair[1].toUpperCase()+'축 '+label+' '+value+' 적용');
    return true;
  }

  function behaviorInstruction(scene,text,selectedId,summary) {
    const unique=(base,items)=>{let id=base,n=2;while(items.some(x=>x.id===id))id=base+'_'+n++;return id;};
    const ensure=()=>{scene.version=Math.max(scene.version,5);return scene.logic ||= {version:1,variables:[],rules:[]};};
    const literal=s=>{s=s.trim();if(/^(true|참)$/i.test(s))return true;if(/^(false|거짓)$/i.test(s))return false;if(new RegExp('^'+numberToken+'$').test(s))return Number(s);return s.replace(/^["“']|["”']$/g,'');};
    const variable=label=>{const list=(scene.logic?.variables||[]).filter(v=>v.id===label||v.name===label||root.VibeComponents.ref(v)===label);if(list.length!==1)error('변수의 정확한 ID 또는 고유한 이름을 입력하세요.');return list[0];};
    const selected=()=>{const list=targets(scene,text,selectedId);if(list.length!==1)error('엔티티 하나를 선택하세요.');return list[0];};
    if(/^(?:일반\s*)?엔티티(?:를|을)?\s*(?:하나|1개)?\s*(?:추가|생성|만들)/.test(text)){
      const id=unique('entity',scene.objects);scene.objects.push({id,type:'entity',name:'엔티티',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}});ensure();summary.push('일반 엔티티 추가');return true;
    }
    if(/열쇠\s*(?:와|와 함께|하고)\s*문/.test(text)&&creation.test(text)){
      const logic=ensure(),actor=scene.objects.find(o=>objectHasRole(o,'controller')||o.components?.controller);
      if(!actor)error('플레이어 또는 컨트롤러가 필요합니다.');
      const keyID=unique('key',scene.objects),doorID=unique('door',scene.objects),variableID=unique('has_key',logic.variables);
      const base=root.VibeTransforms.position(root.VibeTransforms.world(scene.objects).get(actor.id));
      const trigger=size=>({shape:'box',size,offset:[0,1,0]});
      scene.objects.push({id:keyID,type:'entity',name:'열쇠',x:Math.min(58,base[0]+2),y:0,z:base[2],scale:.5,color:'#f5ce58',components:{render:{shape:'sphere'},trigger:trigger([2.5,4,2.5])}},
        {id:doorID,type:'entity',name:'문',x:Math.min(62,base[0]+5),y:0,z:base[2],scale:1,scale3:[.35,2,1.8],color:'#a87845',components:{render:{shape:'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]},trigger:trigger([8,2,3])}});
      logic.variables.push({id:variableID,name:'열쇠 보유',scope:'level',type:'boolean',initial:false},{id:'door_state_'+doorID,name:'문 상태',scope:'entity',owner:doorID,type:'string',initial:'closed',options:['closed','open']});
      const keyRef='level:'+variableID,stateRef='entity:'+doorID+':door_state_'+doorID;
      const addRule=(id,name,event,conditions,actions,once)=>logic.rules.push({id:unique(id,logic.rules),name,event,conditions,actions,once});
      addRule('take_'+keyID,'열쇠 획득',{type:'enter',source:keyID},[],[{type:'set',variable:keyRef,value:true},{type:'visible',target:keyID,enabled:false},{type:'message',text:'열쇠를 얻었습니다. 문 앞에서 E키를 누르세요.'}],true);
      addRule('locked_'+doorID,'잠긴 문',{type:'interact',source:doorID},[{variable:keyRef,op:'eq',value:false}],[{type:'message',text:'문이 잠겼습니다. 열쇠가 필요합니다.'}],false);
      addRule('open_'+doorID,'문 열기',{type:'interact',source:doorID},[{variable:keyRef,op:'eq',value:true},{variable:stateRef,op:'eq',value:'closed'}],[{type:'set',variable:stateRef,value:'open'},{type:'collision',target:doorID,enabled:false},{type:'rotate',target:doorID,value:[0,90,0]},{type:'message',text:'열쇠로 문을 열었습니다.'}],true);
      scene.rules={mode:'custom',seconds:60};scene.goal=0;summary.push('열쇠·문·상태 변수·진입/상호작용 규칙 추가 · E키로 문 열기');return true;
    }
    let match=text.match(/^(?:(게임|레벨|엔티티)\s*)?(숫자|불리언|문자열)\s*변수\s+([A-Za-z0-9_-]+)(?:를|을)?\s+(.+?)(?:으)?로\s*(?:추가|생성|만들)/);
    if(match){const logic=ensure(),scope={게임:'game',레벨:'level',엔티티:'entity'}[match[1]]||'level',v={id:match[3],name:match[3],scope,type:{숫자:'number',불리언:'boolean',문자열:'string'}[match[2]],initial:literal(match[4])};if(scope==='entity')v.owner=selected().id;logic.variables.push(v);summary.push('변수 '+v.name+' 추가');return true;}
    match=text.match(/^변수\s+([^\s]+?)(?:의)?\s*초기값(?:을|를)?\s+(.+?)(?:으)?로\s*(?:설정|변경)/);
    if(match){const v=variable(match[1]);v.initial=literal(match[2]);summary.push('변수 '+v.name+' 초기값 변경');return true;}
    match=text.match(/^변수\s+([^\s]+?)(?:를|을)?\s*(?:삭제|제거)/);
    if(match){const v=variable(match[1]);scene.logic.variables=scene.logic.variables.filter(x=>x!==v);summary.push('변수 삭제');return true;}
    match=text.match(/^규칙\s+([^\s]+?)(?:를|을)?\s*(삭제|제거|한 번|반복)/);
    if(match){const found=(scene.logic?.rules||[]).filter(r=>r.id===match[1]||r.name===match[1]);if(found.length!==1)error('규칙의 정확한 ID 또는 고유한 이름을 입력하세요.');if(/삭제|제거/.test(match[2]))scene.logic.rules=scene.logic.rules.filter(r=>r!==found[0]);else found[0].once=match[2]==='한 번';summary.push('규칙 '+found[0].name+' 변경');return true;}
    if(/컴포넌트/.test(text)&&/(추가|제거|삭제|설정|변경)/.test(text)){
      const selectedObject=scene.objects.find(object=>object.id===selectedId);
      const targetText=text.replace(/게임\s*역할|수집\s*(?:대상|역할)|위험\s*(?:요소|역할)|출구\s*역할|collectible|hazard|exit/gi,'');
      const targetsForComponents=selectedObject?[selectedObject]:targets(scene,targetText,'');
      if(targetsForComponents.length!==1)error('컴포넌트를 편집할 일반 엔티티를 하나 선택하세요.');
      const o=targetsForComponents[0];if(o.type!=='entity')error('일반 엔티티를 선택하세요. 기존 플레이어는 컨트롤러로 변환할 수 있습니다.');
      const types=[['render',/표시|렌더/],['collider',/충돌/],['trigger',/트리거|감지/],['controller',/컨트롤러|이동/],['gameplay',/게임 역할|수집 대상|수집 역할|위험 요소|위험 역할|출구 역할/]],kind=types.find(([,re])=>re.test(text))?.[0];if(!kind)error('표시·충돌·감지·컨트롤러·게임 역할 중 컴포넌트를 지정하세요.');
      o.components ||= {};if(/제거|삭제/.test(text))delete o.components[kind];else {
        const defaults={render:{shape:/구(?:체|형)|sphere/.test(text)?'sphere':'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]},trigger:{shape:'box',size:[2,2,2],offset:[0,1,0]},controller:{speed:4,jump:7.35},gameplay:{role:/위험/.test(text)?'hazard':/출구/.test(text)?'exit':'collectible'}};
        o.components[kind] ||= defaults[kind];if(/구(?:체|형)|sphere/.test(text)&&kind!=='controller')o.components[kind].shape='sphere';if(/상자|box/.test(text)&&kind!=='controller')o.components[kind].shape='box';
        const speed=text.match(new RegExp('속도(?:를|는|을)?\\s*('+numberToken+')'));if(speed&&kind==='controller')o.components[kind].speed=Number(speed[1]);
        if(kind==='controller')scene.speed=o.components[kind].speed;
      }
      ensure();summary.push(o.name+' '+kind+' 컴포넌트 변경');return true;
    }
    // Explicit event/action sentences are deliberately small and predictable;
    // the native rule forms expose every condition and action in the schema.
    if(/하면|할 때|마다/.test(text)&&/변수|안내|승리|실패/.test(text)){
      const logic=ensure();let event;
      if(/시작하면|시작할 때/.test(text))event={type:'start'};
      else {const timer=text.match(new RegExp('('+numberToken+')\\s*초마다'));if(timer)event={type:'timer',seconds:Number(timer[1])};
        else if(/진입하면|들어오면|나가면|상호작용하면|접촉하면/.test(text)){const o=selected();event={type:/나가면/.test(text)?'exit':/상호작용/.test(text)?'interact':/접촉/.test(text)?'contactBegin':'enter',source:o.id};}}
      if(!event)return false;const actions=[];
      match=text.match(/변수\s+([^\s]+?)(?:를|을)?\s+(.+?)(?:으)?로\s*(?:설정|변경)/);
      if(match)actions.push({type:'set',variable:root.VibeComponents.ref(variable(match[1])),value:literal(match[2])});
      else {match=text.match(new RegExp('변수\\s+([^\\s]+?)(?:를|을)?\\s+('+numberToken+')\\s*(?:증가|더해)'));if(match)actions.push({type:'add',variable:root.VibeComponents.ref(variable(match[1])),value:Number(match[2])});}
      const quoted=text.match(/["“]([^"”]+)["”]/);if(quoted&&/안내/.test(text))actions.push({type:'message',text:quoted[1]});
      if(/승리/.test(text))actions.push({type:'win',text:quoted?.[1]||'목표를 달성했습니다.'});else if(/실패/.test(text))actions.push({type:'lose',text:quoted?.[1]||'목표를 달성하지 못했습니다.'});
      if(!actions.length)error('행동을 지정하세요. 예: 시작하면 변수 score를 1 증가시켜 줘.');
      logic.rules.push({id:unique('rule',logic.rules),name:text.slice(0,80),event,conditions:[],actions,once:/한 번/.test(text)});summary.push('행동 규칙 추가');return true;
    }
    return false;
  }

  function execute(scene, rawText, selectedId, summary) {
    const text = normalizeNumbers(rawText);
    const theme = themes.find(option => option.words.test(text));
    if (/(?:하지|하지는|주지|시키지|말아|말고)\s*(?:마|말|않)|말아\s*줘|\b(?:don't|do not|without|except)\b/i.test(text)) {
      error('오프라인 명령은 적용할 변경을 직접 적어 주세요. 예: 나무 두 그루를 추가해 줘.');
    }
    if(behaviorInstruction(scene,text,selectedId,summary))return scene;
    const mode = modes.find(option => option.words.test(text));
    const physicsStarter = /물리\s*(?:실험(?:실|\s*장면)?|놀이터)(?:을|를)?\s*(?:새로\s*)?(?:만들|생성|열어|불러|시작)/.test(text)
      || /\b(?:create|start|load|make|build|open)\s+(?:(?:a|the|new)\s+)*physics (?:lab|playground|scene|sandbox)\b/i.test(text);
    if (physicsStarter && !renaming.test(text)) {
      if (typeof root.VibeEngine?.starter !== 'function') error('기본 장면을 불러오지 못했습니다.');
      const physics = copy(root.VibeEngine.starter('physics'));
      if (scene.assets) physics.assets = scene.assets;
      summary.push('물리 실험 장면 생성');
      gravityChange(physics, text, summary);
      return physics;
    }
    if (isNewGame(text) && !renaming.test(text)) {
      const game = createGame(text, theme, mode, summary);
      if (scene.assets) game.assets = scene.assets;
      if (mode || timeWords.test(text)) changeRules(game, text, mode, summary);
      gravityChange(game, text, summary);
      return game;
    }

    if (renaming.test(text)) { edit(scene, text, rawText, selectedId, summary); return scene; }
    if(transformInstruction(scene,text,selectedId,summary)) return scene;

    const instruction = physicsInstruction(scene, text);
    const gravity = gravityChange(scene, instruction, summary);
    const body = bodyOptions(instruction);
    const anchored = anchorOf(scene, text, selectedId);
    const editingBody = body && (selectedWords.test(anchored.remaining) || /(?:강체|충돌체)(?:으)?로\s*(?:만들|바꾸)/.test(anchored.remaining));
    const placing = creation.test(text) && !deletion.test(text) && !goalWords.test(text) && !editingBody;
    const matches = placing ? placementMatches(anchored.remaining, scene.assets) : [];
    if (matches.length) {
      const firstNew = scene.objects.length;
      matches.forEach((match, index) => {
        // Each mention owns its count, including repeated assets with different colors.
        const left = anchored.remaining.slice(index > 0 ? matches[index - 1].end : 0, match.index).split(/(?:와|과)\s*|[,，]|\band\b/i).pop();
        const right = anchored.remaining.slice(match.end, matches[index + 1]?.index);
        const count = placementCount(left,right);
        add(scene, match.type, count, text, anchored.center, placementColor(anchored.remaining, match, matches, index), match.asset);
        summary.push((match.asset?.name || kinds[match.type].label) + ' ' + count + '개 추가');
      });
      if (theme && theme.id !== scene.theme && /숲에|장면에|섬에|테마로|환경으로/i.test(text)) {
        scene.theme = theme.id; summary.push(theme.title + ' 환경 적용');
      }
      if (body) applyBodies(scene.objects.slice(firstNew), body, summary);
      return scene;
    }
    if (body) { applyBodies(targets(scene, text, selectedId), body, summary); return scene; }
    if (gravity) return scene;
    if (mode || timeWords.test(text)) {
      changeRules(scene, text, mode, summary);
      return scene;
    }
    if (goalWords.test(text)) {
      const amount = declaration(text, 'crystal', null) ?? Number(text.match(new RegExp(numberToken))?.[0]);
      const delta = /늘려|늘리|높여|올려|증가|줄여|줄이|낮춰|감소|\b(?:increase|reduce|decrease|lower|raise)\b/i.test(text)
        && !/\d\s*(?:개)?\s*(?:으)?로|\bto\s+\d/i.test(text);
      let count = amount;
      if (delta) {
        const direction = /줄여|줄이|낮춰|감소|\b(?:reduce|decrease|lower)\b/i.test(text) ? -1 : 1;
        count = scene.goal + direction * (Number.isFinite(amount) ? amount : 1);
      }
      if (!Number.isFinite(count)) error('목표로 할 수정 개수를 입력해 주세요. 예: 수집 목표를 4개로 설정해 줘.');
      changeGoal(scene, count, summary); return scene;
    }
    if (speedWords.test(text)) {
      const factor = text.match(new RegExp('(' + numberToken + ')\\s*(?:배|x\\b|times\\b)', 'i'));
      const value = text.match(new RegExp(numberToken));
      let speed = value ? Number(value[0]) : scene.speed * (/느리|느려|천천히|slower/i.test(text) ? 0.8 : 1.25);
      if (factor) speed = scene.speed * Number(factor[1]);
      scene.speed = bounded(speed, 1, 15, '이동 속도');
      for(const object of scene.objects)if(object.components?.controller)object.components.controller.speed=scene.speed;
      summary.push('이동 속도 ' + scene.speed); return scene;
    }
    if ((movement.test(text) || deletion.test(text) || scaling.test(text) || colorOf(text))
        && !(theme && /분위기|테마|풍경|날씨|theme|weather|palette/i.test(text))
        && edit(scene, text, rawText, selectedId, summary)) return scene;
    if (theme) {
      scene.theme = theme.id;
      summary.push(theme.title + ' 환경 적용'); return scene;
    }
    error('이 문장을 해석할 수 없습니다. “나무 3그루를 추가해 줘” 또는 “수집 목표를 4개로 설정해 줘”처럼 적어 주세요.');
  }

  function plan(prompt, scene, selectedId, projectFunctions=[],authoring={}) {
    if (typeof prompt !== 'string' || !prompt.trim()) error('만들고 싶은 장면이나 변경할 내용을 입력해 주세요.');
    if (prompt.length > 4000) error('명령은 4,000자 이내로 입력해 주세요.');
    if (!scene || !Array.isArray(scene.objects)) error('편집할 장면을 먼저 열어 주세요.');
    let result = copy(scene);
    const summary = [];
    const instructions = splitInstructions(prompt);
    if (!instructions.length) error('명령을 한 문장 이상 입력해 주세요.');
    for (const instruction of instructions) result = execute(result, instruction, selectedId, summary);
    if (typeof root.VibeEngine?.validate === 'function') result = root.VibeEngine.validate(result,projectFunctions,authoring);
    return { scene: result, summary: summary.join(' · ') };
  }

  const api = { plan };
  root.VibeCommands = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})(globalThis);
