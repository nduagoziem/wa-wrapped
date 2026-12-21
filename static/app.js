// Keep the player outside the HTMX target so audio continues between slides.
const music = document.getElementById('wrapped-music');
const musicButton = document.getElementById('music-toggle');
let musicStarted = false;
const resumeOnGesture = () => {
  if (!musicStarted) startMusic();
};
const stopRetrying = () => {
  document.removeEventListener('pointerdown', resumeOnGesture);
  document.removeEventListener('keydown', resumeOnGesture);
  document.removeEventListener('change', resumeOnGesture);
};
const startMusic = async () => {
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
  if (music.paused) {
    await startMusic();
  } else {
    music.pause();
    musicButton.textContent = 'Play music';
    musicButton.setAttribute('aria-pressed', 'false');
  }
});

music.addEventListener('pause', () => {
  musicStarted = false;
  musicButton.textContent = 'Play music';
  musicButton.setAttribute('aria-pressed', 'false');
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
    let file = input.files[0];
    if (window.CompressionStream && window.DataTransfer) {
      const zipped = file.stream().pipeThrough(new CompressionStream('gzip'));
      file = new File([await new Response(zipped).blob()], 'chat.gz');
      const list = new DataTransfer();
      list.items.add(file);
      input.files = list.files;
    }
    if (file.size > 8 * 1024 * 1024) {
      status.textContent = 'That file is too large. Export the chat without media.';
      return;
    }
    htmx.trigger(input.form, 'ready');
  } catch (_) {
    status.textContent = 'We could not read that file. Try the original .txt or .zip export.';
  }
});

// Privacy mode blurs names and chat snippets.
const privacyButton = document.getElementById('privacy-toggle');
const showPrivacyButton = () => {
  if (document.getElementById('card')) privacyButton.hidden = false;
};
document.body.addEventListener('htmx:afterSwap', showPrivacyButton);
showPrivacyButton();
privacyButton.addEventListener('click', () => {
  const on = document.body.classList.toggle('privacy');
  privacyButton.setAttribute('aria-pressed', String(on));
  privacyButton.textContent = on ? 'Privacy on' : 'Privacy mode';
});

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
document.body.addEventListener('htmx:afterSwap', watchCounters);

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
