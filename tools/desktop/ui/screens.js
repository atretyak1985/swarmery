// The app's own screens: first run, install progress, and every status the
// shell can be in before the dashboard shows (data-model.md, AppState). All
// text comes from strings/{en,uk}.json through the `ui_state` command and is
// set with textContent; stderr shown here is never parsed as HTML.
(function () {
  'use strict';
  const tauri = window.__TAURI__;
  const root = document.getElementById('screen');
  let busy = false;

  function el(tag, text, cls) {
    const e = document.createElement(tag);
    if (text !== undefined && text !== null) e.textContent = text;
    if (cls) e.className = cls;
    return e;
  }

  function fill(s, args) {
    return Object.keys(args || {}).reduce((acc, k) => acc.split('{' + k + '}').join(String(args[k])), s);
  }

  function button(text, cmd, args) {
    const b = el('button', text);
    b.type = 'button';
    b.addEventListener('click', () => {
      if (busy) return;
      busy = true;
      b.disabled = true;
      tauri.core.invoke(cmd, args || {}).finally(() => {
        busy = false;
      });
    });
    return b;
  }

  function render(ui) {
    if (!ui || !ui.screen) return;
    const t = (k, a) => fill(ui.strings[k] || k, a);
    const st = ui.state;
    document.documentElement.lang = ui.locale;
    root.replaceChildren();
    const add = (node) => root.appendChild(node);
    switch (ui.screen) {
      case 'starting':
        add(el('h1', t('screen.starting.title')));
        add(el('div', null, 'spinner'));
        break;
      case 'daemon_missing':
        add(el('h1', t('screen.daemon_missing.title')));
        add(el('p', t('screen.daemon_missing.body')));
        add(button(t('screen.daemon_missing.action'), 'ui_install'));
        break;
      case 'installing':
        add(el('h1', t('screen.installing.title')));
        add(el('p', t('screen.installing.body')));
        add(el('div', null, 'spinner'));
        add(el('pre', ui.log.join('\n')));
        break;
      case 'install_failed':
        add(el('h1', t('screen.install_failed.title')));
        add(el('p', t('cause.' + st.cause), 'cause'));
        if (st.detail) add(el('pre', st.detail));
        if (ui.log.length) {
          const d = el('details');
          d.appendChild(el('summary', t('common.details')));
          d.appendChild(el('pre', ui.log.join('\n')));
          add(d);
        }
        add(button(t('screen.install_failed.action'), 'ui_install'));
        break;
      case 'daemon_down':
        add(el('h1', t('screen.daemon_down.title')));
        add(el('p', t('screen.daemon_down.body', { origin: ui.origin })));
        if (st.reason && st.reason !== 'health' && st.reason !== 'unlock') add(el('pre', st.reason));
        add(button(t('screen.daemon_down.action'), 'ui_retry'));
        break;
      case 'daemon_outdated':
        add(el('h1', t('screen.daemon_outdated.title')));
        add(el('p', t('screen.daemon_outdated.body', { version: st.version || '?', build: st.build || '?' })));
        if (ui.updating) {
          add(el('div', null, 'spinner'));
          break;
        }
        if (ui.daemonUpdate) {
          add(button(t('screen.daemon_outdated.update', { version: ui.daemonUpdate }), 'ui_update_daemon'));
        }
        add(button(t('screen.daemon_outdated.action'), 'ui_retry'));
        break;
      case 'wsl_missing':
        add(el('h1', t('screen.wsl_missing.title')));
        add(el('p', t('screen.wsl_missing.body')));
        add(button(t('screen.wsl_missing.action'), 'ui_retry'));
        break;
      case 'distro_choice': {
        add(el('h1', t('screen.distro_choice.title')));
        add(el('p', t('screen.distro_choice.body')));
        const list = el('ul', null, 'distros');
        for (const name of st.distros) {
          const li = el('li');
          li.appendChild(button(name, 'ui_choose_distro', { name }));
          list.appendChild(li);
        }
        add(list);
        break;
      }
      default:
        add(el('div', null, 'spinner'));
    }
  }

  function refresh() {
    tauri.core.invoke('ui_state').then(render).catch(() => {});
  }

  if (!tauri) return; // opened outside the app: nothing to show
  tauri.event.listen('swarmery://ui-state', refresh);
  refresh();
})();
