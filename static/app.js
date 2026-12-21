// Gzip the chosen file in the browser, then let HTMX upload it.
document.addEventListener('change', async (e) => {
  const input = e.target;
  if (input.type !== 'file' || !input.files[0]) return;
  const status = document.getElementById('status');
  status.textContent = 'Reading your chat…';
  let file = input.files[0];
  if (window.CompressionStream) {
    const zipped = file.stream().pipeThrough(new CompressionStream('gzip'));
    file = new File([await new Response(zipped).blob()], 'chat.gz');
    const list = new DataTransfer();
    list.items.add(file);
    input.files = list.files;
  }
  if (file.size > 4e6) {
    status.textContent = 'That file is too large. Export the chat without media.';
    return;
  }
  htmx.trigger(input.form, 'ready');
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
    x.fillText(text, 90, y, 900);
  };
  line('Chat Wrapped', 240, 100, '#ffc234');
  line(d.names, 360, 60, '#fffaf0');
  line(d.messages, 800, 260, '#ff7aa2');
  line('messages', 900, 80, '#fffaf0');
  line(`${d.streak}-day longest streak`, 1200, 70, '#ffc234');
  line('Biggest day', 1420, 50, '#fffaf0');
  line(d.day, 1510, 80, '#fffaf0');
  Object.assign(document.createElement('a'), { href: c.toDataURL('image/png'), download: 'chat-wrapped.png' }).click();
});
