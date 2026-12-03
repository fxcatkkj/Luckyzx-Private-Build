'use strict';

const $ = (selector) => document.querySelector(selector);
const all = (selector) => [...document.querySelectorAll(selector)];
const pages = {library: 'Biblioteca', setup: 'Instalação', health: 'Diagnóstico', activity: 'Atividade', preferences: 'Preferências'};
const fragment = new URLSearchParams(location.hash.slice(1));
const token = fragment.get('session') || sessionStorage.getItem('luckyzx-session') || '';
if (fragment.has('session')) {
  sessionStorage.setItem('luckyzx-session', token);
  history.replaceState(null, '', location.pathname);
}
let state, activePage, step = 0, dirty = false, pending = false, stopped = false;
let theme = 'iris', toastTimer, logStamp = '', checksStamp = '', stepStamp = '';
const settingKeys = ['adapter', 'quality', 'console', 'fps'];
const toggleKeys = ['motion', 'cursor', 'windowed', 'overlay', 'resume', 'repair'];
const text = (selector, value) => {
  const element = $(selector);
  if (element.textContent !== String(value)) element.textContent = value;
};
const busy = () => state?.job.status === 'running' || state?.session.running;
const installed = () => state?.installed.luckyzx?.version === state?.version;
const consoleName = (p) => p.console === 'series-x' ? 'Series X' : 'Series S';
const statusNames = {ok: 'Conferido', pending: 'Pendente', error: 'Resolver', warning: 'Atenção'};
const icon = (name) => '<svg aria-hidden="true"><use href="#i-' + name + '"/></svg>';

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
  box.textContent = message;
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
  document.title = 'Luckyzx Private Build | ' + pages[page];
  history.replaceState(null, '', '#' + page);
  window.scrollTo(0, 0);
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
  picker.replaceChildren(new Option('Automática', '-1'));
  for (const adapter of state.hardware.adapters || []) picker.add(new Option(adapter.name, adapter.index));
  if (settings.adapter >= 0 && ![...picker.options].some(option => option.value === String(settings.adapter))) {
    picker.add(new Option('Adaptador indisponível · ' + settings.adapter, settings.adapter));
  }
  for (const key of settingKeys) $('#pref-' + key).value = String(settings[key]);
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
    node.textContent = value;
    div.append(node);
  }
  parent.append(div);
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
  text('#rail-gpu', name);
  text('#rail-memory', memory);
  text('#lib-gpu', name);
  text('#lib-profile', consoleName(p) + ' · ' + p.fps + ' FPS alvo');
  text('#lib-memory', h.ram_gb ? h.available_gb.toFixed(1) + ' GB de ' + h.ram_gb.toFixed(1) + ' GB' : '—');
  text('#hero-status', s.session.running ? 'Em jogo' : installed() ? 'Build instalada' : 'Instalação pendente');
  const playButton = $('#play');
  const playLabel = s.session.running ? 'Encerrar sessão' : busy() ? 'Ver preparação' : installed() ? 'Iniciar jogo' : 'Preparar jogo';
  if (playButton.textContent !== playLabel) {
    playButton.innerHTML = icon(s.session.running ? 'stop' : 'play') + '<span>' + playLabel + '</span>';
  }
  text('#setup-gpu', name);
  text('#setup-console', consoleName(p) + ' · RT desligado');
  text('#setup-workers', p.jobs + (p.jobs === 1 ? ' tarefa por vez' : ' tarefas em paralelo'));
  text('#setup-profile-note', p.reason);
  text('#version', 'Luckyzx ' + s.version);
  text('#footer-status', busy() ? 'Trabalho em andamento' : j.status === 'error' ? 'Uma etapa precisa de atenção' : 'Serviço local ativo');

  const progress = Math.round(Math.max(0, Math.min(100, j.progress || 0)));
  text('#job-percent', progress + '%');
  $('#job-bar').style.width = progress + '%';
  $('.progress').setAttribute('aria-valuenow', progress);
  $('.progress').classList.toggle('working', j.status === 'running');
  const jobLabels = {complete: ['Concluído', 'Instalação pronta'], error: ['Atenção', 'Uma etapa precisa de atenção'],
    paused: ['Pausado', 'Progresso preservado'], interrupted: ['Interrompido', 'Retome a preparação'],
    running: ['Em andamento', s.session.running ? 'Sessão em andamento' : 'Preparando sua build']};
  const [jobLabel, title] = jobLabels[j.status] || ['Preparação', 'Aguardando instalação'];
  text('#job-state', jobLabel);
  text('#job-title', title);
  text('#job-detail', j.detail || 'Escolha a pasta do jogo para começar.');
  text('#job-action', s.session.running ? 'Encerrar sessão' : j.status === 'running' ? 'Pausar' : j.status === 'complete' ? 'Iniciar jogo' : 'Retomar');
  text('#session-detail', s.session.message || 'O jogo ainda não foi iniciado.');
  const stepKey = JSON.stringify(j.steps || []);
  if (stepKey !== stepStamp) {
    const list = $('#job-steps');
    list.replaceChildren();
    for (const item of j.steps || []) {
      const li = document.createElement('li');
      const badge = document.createElement('i');
      badge.className = item.status;
      li.append(badge, document.createTextNode(item.label));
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
  controls();
}

function controls() {
  for (const id of ['browse', 'check-path', 'prepare', 'change-path', 'save', 'repair', 'warm', 'detect']) {
    $('#' + id).disabled = Boolean(pending || busy());
  }
  $('#prepare').disabled ||= Boolean(state?.hardware.detected && !state.hardware.gpu);
  $('#job-action').disabled = pending;
}

function renderLogs(force = false) {
  const logs = state?.logs || [];
  const search = $('#log-filter').value.toLowerCase();
  const stamp = (logs.at(-1)?.id || 0) + '|' + search;
  if (!force && stamp === logStamp) return;
  logStamp = stamp;
  for (const [id, items] of [['install-log', logs.slice(-45)], ['full-log', logs.filter(item => item.text.toLowerCase().includes(search))]]) {
    const target = $('#' + id);
    const bottom = target.scrollHeight - target.scrollTop - target.clientHeight < 48;
    target.replaceChildren();
    if (!items.length) row(target, 'empty', [['p', 'Sem mensagens nesta visualização.']]);
    for (const item of items) row(target, 'log-line ' + item.level, [['time', item.time], ['span', item.text]]);
    if (bottom) target.scrollTop = target.scrollHeight;
  }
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
    route('setup');
    stage(2);
  } else if (installed()) {
    await prepare('play');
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
$('#prepare').onclick = () => task(async () => {
  await api('settings', {...state.settings, install_tools: true, precompile: $('#setup-precompile').checked});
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
$('#log-filter').oninput = () => renderLogs(true);
all('.theme').forEach((button) => button.onclick = () => { dirty = true; themeTo(button.dataset.theme); });
all('#page-preferences input, #page-preferences select').forEach((input) => input.oninput = () => { dirty = true; });
$('#pref-motion').oninput = (event) => { dirty = true; document.documentElement.classList.toggle('no-motion', !event.target.checked); };
$('#save').onclick = () => task(async () => {
  const settings = {...state.settings, theme};
  for (const key of settingKeys) settings[key] = ['adapter', 'fps'].includes(key) ? Number($('#pref-' + key).value) : $('#pref-' + key).value;
  for (const key of toggleKeys) settings[key] = $('#pref-' + key).checked;
  await api('settings', settings);
  dirty = false;
  toast('Preferências salvas.');
});

const cursor = $('#cursor');
const root = document.documentElement;
const nativePointer = 'select, textarea, input:not([type="checkbox"]), dialog, [contenteditable="true"]';
function hideCursor() {
  root.classList.remove('custom-cursor');
  cursor.classList.remove('pressed');
}
$('#pref-cursor').addEventListener('change', hideCursor);
document.addEventListener('pointermove', (event) => {
  if (!state || !$('#pref-cursor').checked || event.pointerType !== 'mouse' ||
      event.target.closest(nativePointer) || $('#dialog').open) {
    hideCursor();
    return;
  }
  cursor.style.setProperty('--x', event.clientX + 'px');
  cursor.style.setProperty('--y', event.clientY + 'px');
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

poll();
setInterval(poll, 1500);
