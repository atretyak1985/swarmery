// Minimal standalone renderer for the mockup's .dc.html artboards (sc-for / sc-if / {{holes}}).
(function () {
  window.DCLogic = class { constructor(p) { this.props = p || {}; this.state = {}; } setState(s) { Object.assign(this.state, s); render(); } };
  var tpl, comp;
  function look(scope, expr) {
    expr = expr.trim();
    if (expr === 'true') return true; if (expr === 'false') return false;
    var parts = expr.split('.'), v = scope[parts[0]];
    for (var i = 1; i < parts.length && v != null; i++) v = v[parts[i]];
    return v;
  }
  function sub(str, scope) { return str.replace(/\{\{([^}]*)\}\}/g, function (_, e) { var v = look(scope, e); return v == null ? '' : String(v); }); }
  function walk(node, scope, out) {
    if (node.nodeType === 3) { out.appendChild(document.createTextNode(sub(node.nodeValue, scope))); return; }
    if (node.nodeType !== 1) return;
    var tag = node.tagName.toLowerCase();
    if (tag === 'sc-for') {
      var m = /\{\{([^}]*)\}\}/.exec(node.getAttribute('list') || ''), list = m ? look(scope, m[1]) : [], as = node.getAttribute('as');
      (list || []).forEach(function (it) { var s = Object.create(scope); s[as] = it; node.childNodes.forEach(function (c) { walk(c, s, out); }); });
      return;
    }
    if (tag === 'sc-if') {
      var mm = /\{\{([^}]*)\}\}/.exec(node.getAttribute('value') || '');
      if (mm && look(scope, mm[1])) node.childNodes.forEach(function (c) { walk(c, scope, out); });
      return;
    }
    if (tag === 'helmet' || tag === 'script') return;
    var el = document.createElement(tag);
    for (var i = 0; i < node.attributes.length; i++) {
      var a = node.attributes[i], mt = /^\{\{([^}]*)\}\}$/.exec(a.value.trim());
      if (/^on[a-z]+$/i.test(a.name) && mt) { var fn = look(scope, mt[1]); if (typeof fn === 'function') el.addEventListener(a.name.slice(2).toLowerCase(), fn); continue; }
      el.setAttribute(a.name, sub(a.value, scope));
    }
    node.childNodes.forEach(function (c) { walk(c, scope, el); });
    out.appendChild(el);
  }
  function render() {
    var root = document.getElementById('root'); root.innerHTML = '';
    var vals = comp.renderVals(); tpl.childNodes.forEach(function (c) { walk(c, vals, root); });
  }
  window.addEventListener('DOMContentLoaded', function () {
    var x = document.querySelector('template#dc'); tpl = x.content.querySelector('x-dc') || x.content;
    var helmet = tpl.querySelector('helmet'); if (helmet) document.head.insertAdjacentHTML('beforeend', helmet.innerHTML);
    var src = document.querySelector('script[type="text/x-dc"]').textContent;
    var Component = new Function(src + '\nreturn Component;')();
    comp = new Component({}); var q = new URLSearchParams(location.search); q.forEach(function (v, k) { comp.state[k] = v === "true" ? true : v === "false" ? false : isNaN(+v) ? v : +v; });
    render();
  });
})();
