// Keep the player outside the HTMX target so audio continues between slides.
const music = document.getElementById('wrapped-music');
const musicButton = document.getElementById('music-toggle');
const musicChange = document.getElementById('music-change');
const tracks = [
  '/static/audio/memories.mp3',
  '/static/audio/another-love.mp3',
  '/static/audio/friends-forever.mp3',
];
let currentTrack = -1;
let musicStarted = false;
const pickTrack = () => {
  let next = Math.floor(Math.random() * tracks.length);
  if (tracks.length > 1 && next === currentTrack) {
    next = (next + 1 + Math.floor(Math.random() * (tracks.length - 1))) % tracks.length;
  }
  currentTrack = next;
  music.src = tracks[next];
};
const resumeOnGesture = () => {
  if (!musicStarted) startMusic();
};
const stopRetrying = () => {
  document.removeEventListener('pointerdown', resumeOnGesture);
  document.removeEventListener('keydown', resumeOnGesture);
  document.removeEventListener('change', resumeOnGesture);
};
const startMusic = async () => {
  if (!music.getAttribute('src')) pickTrack();
  try {
    await music.play();
    musicStarted = true;
    musicButton.textContent = 'Pause music';
    musicButton.setAttribute('aria-pressed', 'true');
    stopRetrying();
  } catch (_) {
    musicButton.textContent = 'Tap for music';
  }
};

startMusic();
document.addEventListener('pointerdown', resumeOnGesture);
document.addEventListener('keydown', resumeOnGesture);
document.addEventListener('change', resumeOnGesture);

musicButton.addEventListener('click', async () => {
  if (music.paused || music.ended) {
    if (music.ended) pickTrack();
    await startMusic();
  } else {
    music.pause();
    musicButton.textContent = 'Play music';
    musicButton.setAttribute('aria-pressed', 'false');
  }
});

// Switch to a different song at random and play it.
musicChange.addEventListener('click', async () => {
  pickTrack();
  await startMusic();
});

music.addEventListener('pause', () => {
  musicStarted = false;
  musicButton.textContent = 'Play music';
  musicButton.setAttribute('aria-pressed', 'false');
});

// When one song ends, pick a different one at random and keep playing.
music.addEventListener('ended', () => {
  pickTrack();
  startMusic();
});

// Gzip the chosen file, then let HTMX upload it. Starting music here uses
// the file-selection interaction as an autoplay permission where supported.
document.addEventListener('change', async (e) => {
  const input = e.target;
  if (input.type !== 'file' || !input.files[0]) return;
  startMusic();
  const status = document.getElementById('status');
  status.textContent = 'Reading your chat…';
  try {
    const picked = input.files[0];
    // Check the real file size before gzip. A compressed copy is small, so
    // checking it after gzip would let a huge chat past the size limit.
    if (picked.size > 8 * 1024 * 1024) {
      status.textContent = 'That file is too large. Export the chat without media.';
      return;
    }
    let file = picked;
    if (window.CompressionStream && window.DataTransfer) {
      const zipped = file.stream().pipeThrough(new CompressionStream('gzip'));
      file = new File([await new Response(zipped).blob()], 'chat.gz');
      const list = new DataTransfer();
      list.items.add(file);
      input.files = list.files;
    }
    htmx.trigger(input.form, 'ready');
  } catch (_) {
    status.textContent = 'We could not read that file. Try the original .txt or .zip export.';
  }
});

// htmx 4 uses namespaced event names; listen to the old names too.
const onAfterSwap = (fn) => {
  document.body.addEventListener('htmx:after:swap', fn);
  document.body.addEventListener('htmx:afterSwap', fn);
};

// Animated number counters, started when a count scrolls into view.
const reduceMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
const runCounter = (el) => {
  const target = Number(String(el.textContent).replace(/[^\d]/g, ''));
  if (!Number.isFinite(target) || target <= 0) return;
  const start = performance.now();
  const duration = 900;
  const tick = (now) => {
    const p = Math.min((now - start) / duration, 1);
    const eased = 1 - Math.pow(1 - p, 3);
    el.textContent = Math.round(target * eased);
    if (p < 1) requestAnimationFrame(tick);
  };
  el.textContent = '0';
  requestAnimationFrame(tick);
};
const counterObserver = !reduceMotion && 'IntersectionObserver' in window
  ? new IntersectionObserver((entries, obs) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) return;
        obs.unobserve(entry.target);
        runCounter(entry.target);
      });
    }, { threshold: 0.4 })
  : null;
const watchCounters = () => {
  if (reduceMotion) return;
  document.querySelectorAll('#out strong').forEach((el) => {
    if (counterObserver) counterObserver.observe(el);
    else runCounter(el);
  });
};
onAfterSwap(watchCounters);

// Add a down arrow button to every slide except the last one.
const addSlideArrows = () => {
  const out = document.getElementById('out');
  if (!out) return;
  const slides = Array.from(out.querySelectorAll('.slide'));
  slides.forEach((slide, i) => {
    if (i === slides.length - 1 || slide.querySelector('.slide-down')) return;
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'slide-down';
    button.setAttribute('aria-label', 'Next slide');
    const chevron = document.createElement('span');
    chevron.setAttribute('aria-hidden', 'true');
    button.appendChild(chevron);
    button.addEventListener('click', () => {
      const next = slide.nextElementSibling;
      if (!next) return;
      next.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' });
    });
    slide.appendChild(button);
  });
};
onAfterSwap(addSlideArrows);

// First-slide PowerPoint-style entrance and confetti when results open.
const pptTransitions = ['pp-fly', 'pp-zoom', 'pp-drop', 'pp-spin', 'pp-wipe', 'pp-split'];
const celebrate = () => {
  if (!document.getElementById('card')) return;
  const out = document.getElementById('out');
  const first = out && out.querySelector('.slide');
  if (!out || !first) return;
  out.scrollTop = 0;
  if (reduceMotion) return;
  first.classList.remove(...pptTransitions);
  first.classList.add(pptTransitions[Math.floor(Math.random() * pptTransitions.length)]);
  const wrap = document.createElement('div');
  wrap.className = 'confetti';
  wrap.setAttribute('aria-hidden', 'true');
  const colors = ['#a78bfa', '#f472b6', '#fbbf24', '#34d399', '#60a5fa', '#ffffff'];
  for (let i = 0; i < 70; i++) {
    const piece = document.createElement('i');
    piece.style.left = `${Math.random() * 100}vw`;
    piece.style.background = colors[i % colors.length];
    piece.style.width = `${5 + Math.random() * 6}px`;
    piece.style.height = `${9 + Math.random() * 10}px`;
    piece.style.animationDelay = `${Math.random() * 0.6}s`;
    piece.style.animationDuration = `${1.9 + Math.random() * 1.3}s`;
    piece.style.setProperty('--drift', `${Math.random() * 180 - 90}px`);
    piece.style.setProperty('--spin', `${Math.random() * 720 - 360}deg`);
    wrap.appendChild(piece);
  }
  document.body.appendChild(wrap);
  setTimeout(() => wrap.remove(), 4300);
};
onAfterSwap(celebrate);

// Draw the share image on a canvas and download it.
document.addEventListener('click', (e) => {
  if (!e.target.closest('#card button')) return;
  const d = document.getElementById('card').dataset;
  const c = Object.assign(document.createElement('canvas'), { width: 1080, height: 1920 });
  const x = c.getContext('2d');
  x.fillStyle = '#000';
  x.fillRect(0, 0, 1080, 1920);
  const glow = (gx, gy, r, rgba) => {
    const g = x.createRadialGradient(gx, gy, 0, gx, gy, r);
    g.addColorStop(0, rgba);
    g.addColorStop(1, 'rgba(0,0,0,0)');
    x.fillStyle = g;
    x.fillRect(0, 0, 1080, 1920);
  };
  glow(900, 0, 1100, 'rgba(167,139,250,.45)');
  glow(0, 1920, 1000, 'rgba(244,114,182,.3)');
  x.strokeStyle = 'rgba(255,255,255,.14)';
  x.lineWidth = 2;
  x.beginPath();
  if (x.roundRect) x.roundRect(48, 48, 984, 1824, 56);
  else x.rect(48, 48, 984, 1824);
  x.stroke();
  const line = (text, y, size, color) => {
    x.fillStyle = color;
    x.font = `bold ${size}px -apple-system, "SF Pro Display", "Segoe UI", sans-serif`;
    const words = String(text).split(/\s+/);
    let row = '';
    for (const word of words) {
      const next = row ? `${row} ${word}` : word;
      if (row && x.measureText(next).width > 900) {
        x.fillText(row, 90, y, 900);
        y += size * 1.2;
        row = word;
      } else {
        row = next;
      }
    }
    if (row) x.fillText(row, 90, y, 900);
    return y;
  };
  line('CHAT WRAPPED', 230, 38, '#98989f');
  line(d.names, 350, 68, '#f5f5f7');
  const num = x.createLinearGradient(90, 560, 990, 900);
  num.addColorStop(0, '#ffffff');
  num.addColorStop(.55, '#c4b5fd');
  num.addColorStop(1, '#f472b6');
  line(d.messages, 836, 280, num);
  line('messages', 930, 72, '#f5f5f7');
  x.fillStyle = 'rgba(255,255,255,.12)';
  x.fillRect(90, 1320, 900, 2);
  line('Biggest day', 1430, 42, '#98989f');
  line(d.day, 1510, 68, '#f5f5f7');
  line('Chat anniversary', 1660, 42, '#98989f');
  line(d.anniversary, 1740, 68, '#fbbf24');
  c.toBlob((blob) => {
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    Object.assign(document.createElement('a'), { href: url, download: 'chat-wrapped.png' }).click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }, 'image/png');
});
