(() => {
  const form = document.querySelector('.df-search');
  if (form) {
    const input = form.querySelector('input[type="search"]');
    const status = form.querySelector('.df-search-status');
    const results = form.querySelector('.df-search-results');
    const fallback = document.querySelector('.df-search-fallback');
    if (input && status && results) {
      let entries = null;
      let loading = null;
      const normalize = (value) =>
        String(value || '').toLowerCase().replace(/ß/g, 'ss').normalize('NFD').replace(/[\u0300-\u036f]/g, '');
      const loadIndex = () => {
        if (entries) return Promise.resolve(entries);
        if (loading) return loading;
        loading = new Promise((resolve, reject) => {
          const script = document.createElement('script');
          script.src = 'assets/search-index.js';
          script.onload = () => {
            entries = window.__DF_SEARCH_INDEX || [];
            resolve(entries);
          };
          script.onerror = reject;
          document.head.appendChild(script);
        });
        return loading;
      };
      const score = (entry, term) => {
        const fields = [
          [normalize(entry.t), 10],
          [normalize((entry.l || []).join(' ')), 6],
          [normalize(entry.x), 5],
          [normalize((entry.h || []).join(' ')), 4],
          [normalize(entry.b), 1],
        ];
        let total = 0;
        for (const [value, weight] of fields) if (value && value.includes(term)) total += weight;
        return total;
      };
      const render = () => {
        const term = normalize(input.value.trim());
        results.textContent = '';
        if (!term) {
          status.textContent = '';
          return;
        }
        const matches = entries
          .map((entry) => ({ entry, score: score(entry, term) }))
          .filter((item) => item.score > 0)
          .sort((a, b) => b.score - a.score || a.entry.t.localeCompare(b.entry.t))
          .slice(0, 30);
        status.textContent = matches.length === 0 ? 'No matches.' : matches.length + ' result(s).';
        for (const { entry } of matches) {
          const li = document.createElement('li');
          const link = document.createElement('a');
          link.href = entry.u;
          link.textContent = entry.t;
          li.appendChild(link);
          const meta = document.createElement('span');
          meta.className = 'df-card-meta';
          meta.textContent = ' — ' + entry.s + ' · ' + entry.d;
          li.appendChild(meta);
          results.appendChild(li);
        }
      };
      loadIndex()
        .then(() => {
          form.hidden = false;
          if (fallback) fallback.hidden = true;
          input.addEventListener('input', render);
        })
        .catch(() => {});
      document.addEventListener('keydown', (event) => {
        if (event.key === '/' && !form.hidden && document.activeElement !== input) {
          const tag = (document.activeElement && document.activeElement.tagName) || '';
          if (tag !== 'INPUT' && tag !== 'TEXTAREA') {
            event.preventDefault();
            input.focus();
          }
        }
        if (event.key === 'Escape' && document.activeElement === input) {
          input.value = '';
          render();
          input.blur();
        }
      });
      input.addEventListener('keydown', (event) => {
        if (event.key === 'Enter') {
          const first = results.querySelector('a');
          if (first) {
            event.preventDefault();
            window.location.href = first.href;
          }
        }
      });
    }
  }

  for (const button of document.querySelectorAll('[data-df-copy]')) {
    button.hidden = false;
    button.addEventListener('click', async () => {
      const value = button.getAttribute('data-df-copy') || '';
      const url = new URL(value, window.location.href).href;
      const status = button.parentElement?.querySelector('.df-copy-status');
      try {
        await navigator.clipboard.writeText(url);
      } catch {
        const area = document.createElement('textarea');
        area.value = url;
        area.setAttribute('readonly', '');
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.appendChild(area);
        area.select();
        document.execCommand('copy');
        area.remove();
      }
      if (status) {
        status.textContent = button.getAttribute('data-df-copied') || 'Copied';
        window.setTimeout(() => {
          status.textContent = '';
        }, 2000);
      }
    });
  }
})();
