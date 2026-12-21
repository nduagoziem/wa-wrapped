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
    musicButton.textContent = 'Tap to start music';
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
    musicButton.textContent = 'Play background music';
    musicButton.setAttribute('aria-pressed', 'false');
  }
});

music.addEventListener('pause', () => {
  musicStarted = false;
  musicButton.textContent = 'Play background music';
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

// Draw the share image on a canvas and download it.
document.addEventListener('click', (e) => {
  if (!e.target.closest('#card button')) return;
  const d = document.getElementById('card').dataset;
  const c = Object.assign(document.createElement('canvas'), { width: 1080, height: 1920 });
  const x = c.getContext('2d');
  x.fillStyle = '#2b1238';
  x.fillRect(0, 0, 1080, 1920);
  const line = (text, y, size, color) => {
    x.fillStyle = color;
    x.font = `bold ${size}px "Trebuchet MS", sans-serif`;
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
  line('Chat Wrapped', 240, 100, '#ffc234');
  line(d.names, 360, 60, '#fffaf0');
  line(d.messages, 800, 260, '#ff7aa2');
  line('messages', 900, 80, '#fffaf0');
  line('Biggest day', 1420, 50, '#fffaf0');
  line(d.day, 1510, 80, '#fffaf0');
  line(`Chat anniversary: ${d.anniversary}`, 1660, 52, '#ffc234');
  c.toBlob((blob) => {
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    Object.assign(document.createElement('a'), { href: url, download: 'chat-wrapped.png' }).click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }, 'image/png');
});
