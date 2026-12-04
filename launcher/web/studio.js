'use strict';

const entry = $('#entry');
const music = $('#music');
const musicButton = $('#music-play');
const volume = $('#music-volume');
const muteButton = $('#music-mute');
const seek = $('#music-seek');
let entered = false;
let audibleVolume = Number(volume.value) / 100;
music.volume = audibleVolume;
function fillRange(input) {
  input.style.setProperty('--played', input.value + '%');
}
function updateVolume() {
  const quiet = music.muted || music.volume === 0;
  const label = tr(quiet ? 'Ativar som' : 'Silenciar música');
  muteButton.setAttribute('aria-label', label);
  muteButton.title = label;
  muteButton.querySelector('use').setAttribute('href', quiet ? '#i-muted' : '#i-volume');
  volume.value = quiet ? 0 : Math.round(music.volume * 100);
  fillRange(volume);
}
muteButton.onclick = () => {
  if (music.volume === 0) {
    music.volume = audibleVolume;
    music.muted = false;
  } else {
    music.muted = !music.muted;
  }
  updateVolume();
};
volume.oninput = () => {
  music.volume = Number(volume.value) / 100;
  if (music.volume > 0) audibleVolume = music.volume;
  music.muted = false;
  updateVolume();
};
music.addEventListener('volumechange', updateVolume);
updateVolume();
function musicClock(time) {
  return Number.isFinite(time) ? Math.floor(time / 60) + ':' + String(Math.floor(time % 60)).padStart(2, '0') : '—';
}
function updateMusic() {
  const label = tr(music.error ? 'Faixa indisponível' : music.paused ? 'Reproduzir' : 'Pausar música');
  musicButton.setAttribute('aria-label', label);
  musicButton.title = label;
  musicButton.disabled = Boolean(music.error);
  musicButton.querySelector('use').setAttribute('href', music.paused ? '#i-play' : '#i-pause');
  $('.player').classList.toggle('playing', !music.paused);
  text('#music-time', musicClock(music.currentTime));
  text('#music-end', musicClock(music.duration));
  seek.disabled = !(music.duration > 0);
  if (!seek.disabled) seek.value = 100 * music.currentTime / music.duration;
  fillRange(seek);
  seek.setAttribute('aria-valuetext', musicClock(music.currentTime) + ' / ' + musicClock(music.duration));
}
for (const event of ['play','pause','timeupdate','loadedmetadata','error']) music.addEventListener(event, updateMusic);
musicButton.onclick = () => {
  if (music.paused) music.play().catch(() => toast(tr('Faixa indisponível'), true));
  else music.pause();
};
$('#music-seek').oninput = e => { if (music.duration > 0) music.currentTime = music.duration * Number(e.target.value) / 100; };

$('.now-playing img').onerror = e => { e.currentTarget.onerror = null; e.currentTarget.src = '/logo.svg'; };
function openEntry() {
  $('#app').inert = true;
  entry.showModal();
  entry.querySelector('[value="'+language+'"]').focus();
}
$('#language-open').onclick = openEntry;
entry.addEventListener('cancel', e => { if (!entered) e.preventDefault(); });
entry.addEventListener('close', () => { $('#app').inert = false; });
entry.querySelector('form').onsubmit = e => {
  e.preventDefault();
  language = e.submitter?.value === 'en' ? 'en' : 'pt-BR';
  document.documentElement.lang = language;
  labels.forEach(update => update());
  text('#language-open', language === 'en' ? 'EN' : 'PT');
  if (state) {
    stepStamp = checksStamp = '';
    $('#install-log').dataset.stamp = $('#full-log').dataset.stamp = '';
    render(state);
    document.title = 'Luckyzx Private Build | ' + tr(pages[activePage]);
    text('#page-name', pages[activePage]);
  }
  updateMusic();
  updateVolume();
  if (!entered) music.play().catch(updateMusic);
  entered = true;
  entry.close();
  $('#app').inert = false;
  if (!$('#app').hidden) $('#content').focus({preventScroll:true});
};

function updateDock() {
  if (!state) return;
  const dock = $('#job-dock'), job = state.job;
  const show = activePage !== 'setup' && job.status === 'running' && !state.session.running;
  dock.inert = !show;
  dock.classList.toggle('shown', show);
  if (!show) return;
  const index = job.steps?.findIndex(item => item.id === job.stage) ?? -1;
  text('#dock-stage', index >= 0 ? job.steps[index].label : 'Preparação');
  const percent = job.total > 0 ? Math.min(100, Math.max(0, Math.floor(job.done * 100 / job.total))) : null;
  text('#dock-count', percent === null ? (index >= 0 ? (index+1) + '/' + job.steps.length : '…') : percent + '%');
  const bar = $('#dock-bar');
  bar.classList.toggle('indeterminate', percent === null);
  bar.firstElementChild.style.width = (percent ?? 27) + '%';
}
$('#dock-open').onclick = () => { route('setup', true); stage(2); };
openEntry();
