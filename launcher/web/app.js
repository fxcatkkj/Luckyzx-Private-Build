'use strict';

const $ = (selector) => document.querySelector(selector);
const all = (selector) => [...document.querySelectorAll(selector)];
const pages = {library: 'Biblioteca', setup: 'Instalação', health: 'Diagnóstico', activity: 'Atividade', preferences: 'Preferências'};
const fragment = new URLSearchParams(location.hash.slice(1));
let token = sessionStorage.getItem('luckyzx-session') || '';
async function openPanel() {
  if (!fragment.has('open')) return;
  const ticket = fragment.get('open');
  fragment.delete('open');
  history.replaceState(null, '', location.pathname);
  const response = await fetch('/api/open-panel', {
    method: 'POST', headers: {'X-Panel-Ticket': ticket}, credentials: 'omit',
    signal: AbortSignal.timeout(10000)
  });
  if (!response.ok) throw new Error('Abra o Luckyzx Launcher.exe novamente.');
  token = (await response.json()).token;
  sessionStorage.setItem('luckyzx-session', token);
}
let state, activePage, step = 0, dirty = false, pending = false, stopped = false;
let theme = 'iris', toastTimer, checksStamp = '', stepStamp = '';
const videoDefaults = {quality: 'auto', console: 'auto', resolution: 'auto', texture: 'auto', fps: 30, display: 'borderless', window_size: 'auto'};
const videoKeys = Object.keys(videoDefaults);
const toggleKeys = ['motion', 'cursor', 'overlay', 'resume', 'repair'];
const text = (selector, value) => {
  const element = $(selector);
  const display = tr(value);
  if (element.textContent !== display) element.textContent = display;
};
const busy = () => state?.job.status === 'running' || state?.session.running;
const installed = () => Boolean(state?.settings.game && state.installed.luckyzx?.time && state.installed.luckyzx.version === state.runtime_versions.luckyzx);
const consoleName = (p) => p.console === 'series-x' ? 'Series X' : 'Series S';
const statusNames = {ok: 'Conferido', pending: 'Pendente', error: 'Resolver', warning: 'Atenção'};
const icon = (name) => '<svg aria-hidden="true"><use href="#i-' + name + '"/></svg>';

for (const prefix of ['setup', 'pref']) {
  const fields = $('#video-options').content.cloneNode(true);
  for (const select of fields.querySelectorAll('select')) {
    select.id = prefix + '-' + select.dataset.setting;
    select.addEventListener('change', () => {
      dirty = true;
      updateVideoFields(prefix);
    });
  }
  $('#' + prefix + '-video').append(fields);
}

function updateVideoFields(prefix) {
  const console = $('#' + prefix + '-console');
  const resolution = $('#' + prefix + '-resolution');
  for (const option of resolution.options) {
    option.disabled = (console.value === 'series-s' && ['1440', '4k'].includes(option.value)) ||
      (console.value === 'series-x' && option.value === '1080');
  }
  if (resolution.selectedOptions[0]?.disabled) resolution.value = 'auto';
  const size = $('#' + prefix + '-window_size');
  size.disabled = $('#' + prefix + '-display').value !== 'windowed';
}

function setVideo(prefix, settings) {
  for (const key of videoKeys) {
    const value = key === 'fps' ? (settings.fps ?? videoDefaults.fps) : (settings[key] || videoDefaults[key]);
    $('#' + prefix + '-' + key).value = String(value);
  }
  if (!settings.display && settings.windowed) $('#' + prefix + '-display').value = 'windowed';
  updateVideoFields(prefix);
}

function readVideo(prefix) {
  return Object.fromEntries(videoKeys.map(key => {
    const value = $('#' + prefix + '-' + key).value;
    return [key, key === 'fps' ? Number(value) : value];
  }));
}

function elapsed(seconds) {
  return [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2, '0')).join(':');
}

async function api(name, data) {
  const response = await fetch('/api/' + name, {
    method: data === undefined ? 'GET' : 'POST',
    headers: {'X-Launcher-Token': token, ...(data === undefined ? {} : {'Content-Type': 'application/json'})},
    body: data === undefined ? undefined : JSON.stringify(data),
    signal: AbortSignal.timeout(name === 'pick-game' ? 305000 : 15000)
  });
  if (!response.ok) {
    const raw = await response.text();
    let detail = raw;
    try { detail = JSON.parse(raw).error || raw; } catch {}
    throw new Error(detail.trim() || 'O serviço não respondeu.');
  }
  return response.json();
}

function toast(message, error = false) {
  const box = $('#toast');
  box.textContent = tr(message);
  box.classList.toggle('error', error);
  box.classList.add('shown');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => box.classList.remove('shown'), error ? 6700 : 3300);
}

function route(page, focus = false) {
  if (!Object.hasOwn(pages, page)) page = 'library';
  if (activePage === page) return;
  activePage = page;
  all('.page').forEach((element) => { element.hidden = element.id !== 'page-' + page; });
  all('nav [data-page]').forEach((button) => {
    if (button.dataset.page === page) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  });
  text('#page-name', pages[page]);
  document.title = 'Luckyzx Private Build | ' + tr(pages[page]);
  history.replaceState(null, '', '#' + page);
  window.scrollTo(0, 0);
  renderLogs();
  updateDock();
  if (focus) $('#content').focus({preventScroll: true});
}

function stage(index) {
  step = index;
  all('[data-stage]').forEach((element) => { element.hidden = Number(element.dataset.stage) !== index; });
  all('[data-step]').forEach((element) => {
    const position = Number(element.dataset.step);
    element.classList.toggle('complete', position < index);
    if (position === index) element.setAttribute('aria-current', 'step');
    else element.removeAttribute('aria-current');
  });
  renderLogs();
}

function themeTo(id) {
  theme = id;
  document.documentElement.dataset.theme = id;
  all('.theme').forEach((button) => button.setAttribute('aria-pressed', String(id === button.dataset.theme)));
}

function hydrate(settings) {
  $('#game-path').value = settings.game || '';
  $('#setup-precompile').checked = settings.precompile;
  const picker = $('#pref-adapter');
  picker.replaceChildren(new Option(tr('Automática'), '-1'));
  for (const adapter of state.hardware.adapters || []) picker.add(new Option(adapter.name, adapter.index));
  if (settings.adapter >= 0 && ![...picker.options].some(option => option.value === String(settings.adapter))) {
    picker.add(new Option('Adaptador indisponível · ' + settings.adapter, settings.adapter));
  }
  $('#pref-adapter').value = String(settings.adapter);
  setVideo('pref', settings);
  setVideo('setup', settings);
  for (const key of toggleKeys) $('#pref-' + key).checked = settings[key];
  themeTo(settings.theme);
  document.documentElement.classList.toggle('no-motion', !settings.motion);
  document.documentElement.classList.remove('custom-cursor');
}

function row(parent, name, content) {
  const div = document.createElement('div');
  div.className = name;
  for (const [tag, value] of content) {
    const node = document.createElement(tag);
    node.textContent = parent === document.getElementById("full-log") || name.startsWith("log-line") ? value : tr(value);
    div.append(node);
  }
  parent.append(div);
  return div;
}

function render(s) {
  const previous = state;
  state = s;
  const {hardware: h, profile: p, job: j, settings: settings} = s;
  if (!previous || (!dirty && (JSON.stringify(previous.settings) !== JSON.stringify(settings) ||
      JSON.stringify(previous.hardware.adapters) !== JSON.stringify(h.adapters)))) hydrate(settings);
  if (!activePage) {
    const requested = location.hash.slice(1);
    const next = Object.hasOwn(pages, requested) ? requested : (installed() ? 'library' : 'setup');
    stage(j.kind && ['running', 'interrupted', 'paused', 'error'].includes(j.status) ? 2 : 0);
    route(next);
    $('#boot').hidden = true;
    $('#app').hidden = false;
  }
  $('#demo').hidden = !s.demo;
  const name = h.gpu?.name || (h.detected ? 'GPU não selecionada' : 'Detectando GPU…');
  const memory = h.ram_gb ? h.ram_gb.toFixed(1) + ' GB RAM' + (h.gpu ? ' · ' + (h.gpu.vram_mb/1024).toFixed(1) + ' GB VRAM' : '') : 'Consultando o computador';
  text('#device-name', name);
  text('#device-cpu', h.cpu || '—');
  text('#device-ram', h.ram_gb ? h.available_gb.toFixed(1) + ' / ' + h.ram_gb.toFixed(1) + ' GB' : '—');
  text('#device-vram', h.gpu ? (h.gpu.vram_mb / 1024).toFixed(1) + ' GB' : '—');
  text('#device-disk', h.free_disk_gb ? Math.floor(h.free_disk_gb) + ' GB' : '—');
  text('#rail-gpu', name);
  text('#rail-memory', memory);
  text('#lib-gpu', name);
  text('#lib-profile', consoleName(p) + ' · ' + (p.fps ? p.fps + ' FPS máx.' : 'Sem limitador'));
  text('#lib-memory', h.ram_gb ? h.available_gb.toFixed(1) + ' GB de ' + h.ram_gb.toFixed(1) + ' GB' : '—');
  text('#hero-status', s.session.running ? 'Em jogo' : installed() ? 'Build instalada' : 'Instalação pendente');
  const launchStatus = $('#library-launch-status');
  launchStatus.hidden = j.kind !== 'play' || s.session.running || !['running', 'error'].includes(j.status);
  launchStatus.classList.toggle('error', j.status === 'error');
  if (!launchStatus.hidden) text('#launch-message', j.detail || 'Iniciando…');
  const playButton = $('#play');
  const playLabel = s.session.running ? 'Encerrar sessão' : busy() ? (j.kind === 'play' ? 'Iniciando…' : 'Ver preparação') : installed() ? 'Iniciar jogo' : 'Preparar jogo';
  if (playButton.textContent !== tr(playLabel)) {
    playButton.innerHTML = icon(s.session.running ? 'stop' : 'play') + '<span>' + tr(playLabel) + '</span>';
  }
  text('#setup-gpu', name);
  text('#setup-profile-value', consoleName(p) + ' · ' + (p.resolution === '4k' ? '4K' : p.resolution + 'p'));
  text('#setup-workers', p.jobs + (p.jobs === 1 ? ' tarefa por vez' : ' tarefas em paralelo'));
  text('#setup-profile-note', p.reason);
  text('#version', 'Luckyzx ' + s.version);
  text('#footer-status', busy() ? 'Trabalho em andamento' : j.status === 'error' ? 'Uma etapa precisa de atenção' : 'Serviço local ativo');

  const index = j.steps?.findIndex(item => item.id === j.stage) ?? -1;
  const stageCount = j.steps?.length || 0;
  const complete = j.status === 'complete';
  const running = j.status === 'running' && !s.session.running;
  const known = complete || j.total > 0;
  const progress = complete ? 100 : known ? Math.floor(Math.max(0, Math.min(100, j.done / j.total * 100))) : 0;
  text('#job-percent', known ? progress + '%' : index >= 0 ? (index + 1) + '/' + stageCount : '—');
  text('#job-stage-label', complete ? 'Etapas concluídas' : index >= 0 ? tr(j.steps[index].label) + (known ? ' · ' + j.done + ' de ' + j.total : '') : 'Preparação');
  text('#job-elapsed', j.started ? elapsed(j.elapsed || 0) + ' decorrido' : '');
  $('#job-bar').style.width = progress + '%';
  const bar = $('.progress');
  bar.hidden = !known && !running;
  if (known) bar.setAttribute('aria-valuenow', progress);
  else bar.removeAttribute('aria-valuenow');
  bar.classList.toggle('indeterminate', running && !known);
  const jobLabels = {complete: ['Concluído', 'Instalação pronta'], error: ['Atenção', 'Uma etapa precisa de atenção'],
    paused: ['Pausado', 'Progresso preservado'], interrupted: ['Interrompido', 'Retome a preparação'],
    running: ['Em andamento', s.session.running ? 'Sessão em andamento' : 'Preparando sua build']};
  const [jobLabel, title] = jobLabels[j.status] || ['Preparação', 'Aguardando instalação'];
  text('#job-state', jobLabel);
  text('#job-title', title);
  text('#job-detail', j.detail || 'Escolha a pasta do jogo para começar.');
  text('#job-action', s.session.running ? 'Encerrar sessão' : j.status === 'running' ? 'Pausar' : j.status === 'complete' ? 'Iniciar jogo' : 'Retomar');
  text('#session-detail', s.session.message || 'O jogo ainda não foi iniciado.');
  $('#session-memory').hidden = !s.session.working_bytes;
  if (s.session.working_bytes) {
    text('#memory-status', s.session.running ? 'Em jogo · a cada 5 s' : 'Última amostra');
    for (const [id, bytes] of [['working', s.session.working_bytes], ['private', s.session.private_bytes], ['peak', s.session.peak_private_bytes]]) {
      text('#mem-' + id, memoryNumber.format(bytes / 2 ** 30) + ' GiB');
    }
  }
  const stepKey = JSON.stringify(j.steps || []);
  if (stepKey !== stepStamp) {
    const list = $('#job-steps');
    list.replaceChildren();
    for (const item of j.steps || []) {
      const li = document.createElement('li');
      const badge = document.createElement('i');
      badge.className = item.status;
      badge.innerHTML = item.status === 'done' ? icon('check') : '';
      li.className = item.status;
      if (item.status === 'running') li.setAttribute('aria-current', 'step');
      li.append(badge, document.createTextNode(tr(item.label)));
      list.append(li);
    }
    stepStamp = stepKey;
  }
  const key = JSON.stringify(s.checks);
  if (key !== checksStamp) {
    const list = $('#checks');
    list.replaceChildren();
    for (const check of s.checks) row(list, 'check ' + check.status, [['strong', check.name], ['p', check.detail], ['small', statusNames[check.status]]]);
    checksStamp = key;
  }
  renderLogs();
  updateDock();
  controls();
}

function controls() {
  for (const id of ['browse', 'check-path', 'prepare', 'change-path', 'save', 'repair', 'warm', 'detect']) {
    $('#' + id).disabled = Boolean(pending || busy());
  }
  $('#play').disabled = pending || (state?.job.status === 'running' && state.job.kind === 'play' && !state.session.running);
  $('#prepare').disabled ||= Boolean(state?.hardware.detected && !state.hardware.gpu);
  $('#job-action').disabled = pending;
}

const shaderResult = /^Shaders · (\d+) reutilizados · (\d+) traduzidos agora · (\d+) sem tradução\.$/;
const number = new Intl.NumberFormat('pt-BR');
const memoryNumber = new Intl.NumberFormat('pt-BR', {maximumFractionDigits: 2});
let resultId = 0;
function renderShaderSummary(logs) {
  const last = logs.findLast(item => shaderResult.test(item.text));
  if (!last || resultId === last.id) return;
  resultId = last.id;
  const counts = last.text.match(shaderResult).slice(1);
  for (const [i, id] of ['hits', 'new', 'failed'].entries()) text('#shader-' + id, number.format(counts[i]));
  text('#shader-time', last.time);
  $('#shader-summary').hidden = false;
}

function renderLogs() {
  const logs = state?.logs || [];
  renderShaderSummary(logs);
  const recent = activePage === 'setup' && step === 2;
  if (!recent && activePage !== 'activity') return;
  const target = $(recent ? '#install-log' : '#full-log');
  const search = recent ? '' : $('#log-filter').value.trim().toLowerCase();
  const level = recent ? 'all' : $('#log-level').value;
  const stamp = JSON.stringify([logs.at(0)?.id, logs.at(-1)?.id, search, level]);
  if (target.dataset.stamp === stamp) return;
  const bottom = !target.childElementCount || target.scrollHeight - target.scrollTop - target.clientHeight < 48;
  const items = (recent ? logs.slice(-45) : logs).filter(item => item.text.trim() &&
    item.text.toLowerCase().includes(search) && (level === 'all' || level === item.level));
  const keep = new Set(items.map(item => String(item.id)));
  for (const node of Array.from(target.children)) {
    if (!keep.has(node.dataset.id)) node.remove();
  }
  // The backend supplies an ordered window. Reuse existing rows on append
  // and rebuild on filter changes that can reintroduce older rows.
  const filter = JSON.stringify([search, level]);
  if (target.dataset.filter !== filter) target.replaceChildren();
  const lastId = Number(target.lastElementChild?.dataset.id || 0);
  const added = document.createDocumentFragment();
  for (const item of items) {
    if (item.id <= lastId) continue;
    const message = recent ? compactLog(item.text) : item.text;
    const line = row(added, 'log-line ' + item.level, [['time', item.time], ['span', message]]);
    line.dataset.id = item.id;
  }
  if (!items.length) row(added, 'empty', [['p', logs.length ? 'Nenhum evento corresponde ao filtro.' : 'Aguardando o primeiro evento.']]);
  target.append(added);
  target.dataset.stamp = stamp;
  target.dataset.filter = filter;
  if (bottom) target.scrollTop = target.scrollHeight;
}

function compactLog(message) {
  const compiling = message.match(/^\s*Compiling\s+(\S+)\s+(v\S+)/);
  if (compiling) return 'Compilando ' + compiling[1].replace(/^darner(?:-|$)/, 'Luckyzx ') + ' ' + compiling[2];
  const shaders = message.match(/^(\d+) shaders in the cache/);
  if (shaders) return Number(shaders[1]).toLocaleString('pt-BR') + ' shaders no cache';
  return message;
}

let polling = false;
async function poll() {
  if (polling || stopped) return;
  polling = true;
  try {
    render(await api('state'));
    $('#connection').hidden = true;
  } catch {
    if (!state) text('#boot-text', token ? 'Aguardando resposta do serviço local…' : 'Abra o painel pelo Luckyzx Launcher.exe.');
    else $('#connection').hidden = false;
  } finally { polling = false; }
}

async function task(action) {
  if (pending) return;
  pending = true;
  controls();
  try { await action(); }
  catch (error) { toast(error.message, true); }
  finally { pending = false; controls(); await poll(); }
}

async function confirmEnd(title, detail) {
  const dialog = $('#dialog');
  text('#dialog-title', title);
  text('#dialog-text', detail);
  dialog.returnValue = 'cancel';
  hideCursor();
  dialog.showModal();
  return new Promise((resolve) => dialog.addEventListener('close', () => resolve(dialog.returnValue === 'ok'), {once: true}));
}

async function act(action) { await api('action', {action}); }
async function prepare(kind) {
  await act(kind);
  route('setup');
  stage(2);
}
async function play() {
  if (state.session.running) {
    if (await confirmEnd('Encerrar sessão?', 'Salve o progresso no jogo antes de fechar.')) await act('stop');
  } else if (busy()) {
    if (state.job.kind === 'play') return;
    route('setup');
    stage(2);
  } else if (installed()) {
    await act('play');
  } else {
    route('setup', true);
    stage(0);
  }
}

document.addEventListener('click', (event) => {
  const nav = event.target.closest('[data-page]');
  if (nav) { event.preventDefault(); route(nav.dataset.page, true); }
});
window.addEventListener('hashchange', () => { if (state) route(location.hash.slice(1), true); });
$('#browse').onclick = () => task(async () => {
  const result = await api('pick-game', {});
  if (result.game) { $('#game-path').value = result.game; dirty = true; }
});
$('#game-path').oninput = () => { dirty = true; text('#path-feedback', ''); };
$('#check-path').onclick = () => task(async () => {
  try {
    const result = await api('validate-game', {game: $('#game-path').value});
    const settings = {...state.settings, game: result.game};
    await api('settings', settings);
    state.settings = settings;
    dirty = false;
    $('#game-path').value = result.game;
    text('#path-feedback', result.detail);
    stage(1);
  } catch (error) {
    text('#path-feedback', error.message);
    throw error;
  }
});
$('#setup-back').onclick = $('#change-path').onclick = () => stage(0);
$('#recommended').onclick = () => {
  setVideo('setup', videoDefaults);
  dirty = true;
  toast('Perfil recomendado selecionado.');
};
$('#prepare').onclick = () => task(async () => {
  const settings = {...state.settings, ...readVideo('setup'), install_tools: true, precompile: $('#setup-precompile').checked};
  await api('settings', settings);
  dirty = false;
  await prepare('install');
});
$('#play').onclick = () => task(play);
$('#job-action').onclick = () => task(async () => {
  if (state.session.running || state.job.status === 'complete') await play();
  else if (busy()) await act('pause');
  else if (state.job.kind === 'play') await prepare('repair');
  else await prepare(state.job.kind || 'install');
});
$('#warm').onclick = () => task(() => installed() ? prepare('warm') : play());
$('#repair').onclick = () => task(() => installed() ? prepare('repair') : play());
$('#detect').onclick = () => task(() => act('detect'));
$('#open-logs').onclick = () => task(() => act('open-logs'));
$('#open-data').onclick = () => task(() => act('open-data'));
$('#shutdown').onclick = () => task(async () => {
  if (await confirmEnd('Encerrar o launcher?', 'O serviço local será fechado. Abra o executável para voltar.')) {
    await act('shutdown');
    stopped = true;
    $('#connection').hidden = false;
    text('#connection', 'Serviço encerrado. Você pode fechar esta aba.');
  }
});
all('.export').forEach((button) => button.onclick = () => task(async () => {
  const response = await fetch('/api/report', {headers: {'X-Launcher-Token': token}});
  if (!response.ok) throw new Error('O diagnóstico não pôde ser exportado.');
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement('a');
  link.href = url;
  link.download = 'Luckyzx-diagnostico.zip';
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}));
$('#log-filter').oninput = renderLogs;
$('#log-level').onchange = renderLogs;
all('.theme').forEach((button) => button.onclick = () => { dirty = true; themeTo(button.dataset.theme); });
all('#page-preferences input, #page-preferences select').forEach((input) => input.oninput = () => { dirty = true; });
$('#pref-motion').oninput = (event) => { dirty = true; document.documentElement.classList.toggle('no-motion', !event.target.checked); };
$('#save').onclick = () => task(async () => {
  const settings = {...state.settings, ...readVideo('pref'), theme, adapter: Number($('#pref-adapter').value)};
  for (const key of toggleKeys) settings[key] = $('#pref-' + key).checked;
  await api('settings', settings);
  dirty = false;
  toast('Preferências salvas.');
});

const cursor = $('#cursor');
const root = document.documentElement;
const nativePointer = 'select, textarea, input:not([type="checkbox"]), dialog, [contenteditable="true"]';
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
let pointerX = 0, pointerY = 0, cursorX = 0, cursorY = 0, cursorFrame = 0, lastFrame = 0, ringX = 0, ringY = 0;
function drawCursor() {
  cursor.style.setProperty('--rx', (ringX - cursorX) + 'px');
  cursor.style.setProperty('--ry', (ringY - cursorY) + 'px');
  cursor.style.setProperty('--x', cursorX + 'px');
  cursor.style.setProperty('--y', cursorY + 'px');
}
function followPointer(now) {
  cursorFrame = 0;
  const dt = Math.min(64, now - lastFrame);
  const factor = 1 - Math.exp(-dt / 38);
  const trail = 1 - Math.exp(-dt / 116);
  lastFrame = now;
  cursorX += (pointerX - cursorX) * factor;
  cursorY += (pointerY - cursorY) * factor;
  ringX += (cursorX - ringX) * trail;
  ringY += (cursorY - ringY) * trail;
  if (Math.max(Math.hypot(pointerX - cursorX, pointerY - cursorY), Math.hypot(pointerX - ringX, pointerY - ringY)) > .4) {
    cursorFrame = requestAnimationFrame(followPointer);
  } else {
    cursorX = ringX = pointerX;
    cursorY = ringY = pointerY;
  }
  drawCursor();
}
function hideCursor() {
  root.classList.remove('custom-cursor');
  cursor.classList.remove('pressed', 'over');
  cancelAnimationFrame(cursorFrame);
  cursorFrame = 0;
}
$('#pref-cursor').addEventListener('change', hideCursor);
document.addEventListener('pointermove', (event) => {
  if (!state || !$('#pref-cursor').checked || event.pointerType !== 'mouse' ||
      event.target.closest(nativePointer) || $('#dialog').open) {
    hideCursor();
    return;
  }
  pointerX = event.clientX;
  pointerY = event.clientY;
  if (!root.classList.contains('custom-cursor') || reducedMotion.matches || root.classList.contains('no-motion')) {
    cancelAnimationFrame(cursorFrame);
    cursorFrame = 0;
    cursorX = ringX = pointerX;
    cursorY = ringY = pointerY;
    drawCursor();
  } else if (!cursorFrame) {
    lastFrame = performance.now();
    cursorFrame = requestAnimationFrame(followPointer);
  }
  cursor.classList.toggle('over', !!event.target.closest('button:enabled, a[href], label:has(input:enabled), input:enabled'));
  root.classList.add('custom-cursor');
}, {passive: true});
document.addEventListener('pointerdown', (event) => {
  if (event.button === 0 && event.pointerType === 'mouse' && root.classList.contains('custom-cursor')) {
    cursor.classList.add('pressed');
  }
});
document.addEventListener('pointerup', () => cursor.classList.remove('pressed'));
for (const event of ['blur', 'keydown', 'pointercancel']) window.addEventListener(event, hideCursor);
root.addEventListener('pointerleave', hideCursor);

captureLabels(document.body);
let pollTimer;
function schedulePoll() {
  clearTimeout(pollTimer);
  if (document.hidden || stopped) return;
  pollTimer = setTimeout(async () => {
    await poll();
    schedulePoll();
  }, busy() ? 1500 : 4000);
}
document.addEventListener('visibilitychange', () => {
  if (document.hidden) hideCursor();
  else poll();
  schedulePoll();
});
window.addEventListener("DOMContentLoaded", async () => {
  try { await openPanel(); await poll(); schedulePoll(); }
  catch { text('#boot-text', 'Abra o Luckyzx Launcher.exe novamente.'); }
}, {once:true});
