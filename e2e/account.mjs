// Deleting an account from the profile page: the password is asked for, the
// only administrator is refused, and an ordinary account is gone — from the
// server and from this browser.
import { execFileSync } from "node:child_process";
import { open, tally, sleep, TMP, BASE } from "./lib.mjs";
const { check, print } = tally();
const b = await open({ port: 19297 });
const { js, shot, send } = b;

const EMAIL = "giden@example.com", PASSWORD = "kirmizi-bisiklet-uzun-77";
const until = async (expr, ms = 15000) => {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(150)) {
    const v = await js(expr).catch(() => null);
    if (v) return v;
  }
  return null;
};
const type = (form, name, value) => js(`(() => { const i = document.getElementById('${form}').elements['${name}']; i.value = ${JSON.stringify(value)}; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
const error = () => js(`(() => { const e = document.getElementById('del-error'); return e.hidden ? '' : e.textContent; })()`);
const confirm = async () => {
  await js(`document.getElementById('del-go').click()`);
  const asked = await until(`document.querySelector('.ask-dlg[open]')?.textContent`);
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`);
  return asked;
};
const profile = async () => {
  await send("Page.navigate", { url: BASE + "/profil" });
  await until(`document.getElementById('ss-list')?.children.length > 0`);
};
const signIn = (login, pw) => js(`fetch('/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ login: '${login}', password: '${pw}' }) }).then((r) => r.status)`);

try {
  // The suites' own account is the only administrator.
  await profile();
  await js(`document.getElementById('del-go').click()`); await sleep(200);
  const empty = await error();
  await type("del-form", "current", process.env.E2E_PASSWORD);
  await confirm();
  const last = await until(`document.getElementById('del-error').hidden ? '' : document.getElementById('del-error').textContent`);
  check("HS1 şifresiz istek gitmiyor; tek yönetici silinemiyor ve nedeni yazıyor",
    /Şifre gerekli/.test(empty) && /tek yönetici/.test(last || "") && await js(`fetch('/api/auth/me').then((r) => r.status)`) === 200, JSON.stringify({ empty, last }));

  execFileSync(`${TMP}/trader`, ["user", "add", "--email", EMAIL, "--username", "giden", "--socket", `${TMP}/db/admin.sock`],
    { input: `${PASSWORD}\n${PASSWORD}\n`, stdio: ["pipe", "ignore", "inherit"] });
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);
  const inside = await signIn(EMAIL, PASSWORD);
  await profile();
  await js(`localStorage.setItem('home.cache:user:2', '{"bakiye":1}')`);
  const note = await js(`document.getElementById('pf-delete').textContent`);
  const size = await js(`(() => { const p = document.getElementById('pf-delete'); p.scrollIntoView(); const r = p.getBoundingClientRect(); return { w: r.width, over: p.scrollWidth - p.clientWidth }; })()`);
  await shot("account-delete");
  await type("del-form", "current", "yanlis-sifre-uzun-12");
  const asked = await confirm();
  const wrong = await until(`document.getElementById('del-error').hidden ? '' : document.getElementById('del-error').textContent`);
  check("HS2 ne silineceği, geri alınamayacağı ve Journal'ı indirme yazıyor; yanlış şifre hesabı silmiyor",
    inside === 200 && /Geri alınamaz/.test(note) && /Excel olarak indir/.test(note) && /Geri alınamaz/.test(asked || "") && /Mevcut şifre yanlış/.test(wrong || "") &&
      size.over <= 0 && await js(`fetch('/api/auth/me').then((r) => r.status)`) === 200, JSON.stringify({ inside, asked, wrong, size }));

  await type("del-form", "current", PASSWORD);
  await confirm();
  const said = await until(`location.pathname === '/login' && !document.getElementById('login-note').hidden && document.getElementById('login-note').textContent`);
  await sleep(500);
  await shot("account-deleted");
  const left = await js(`Object.keys(localStorage)`);
  const me = await js(`fetch('/api/auth/me').then((r) => r.status)`);
  const again = await signIn(EMAIL, PASSWORD);
  check("HS3 silinince giriş sayfası söylüyor; oturum kapalı, tarayıcıda iz yok, hesapla girilemiyor",
    /silindi/.test(said || "") && left.length === 0 && me === 401 && again === 401, JSON.stringify({ said, left, me, again }));
  await js(`location.reload()`); await sleep(1200);
  const list = execFileSync(`${TMP}/trader`, ["user", "list", "--socket", `${TMP}/db/admin.sock`]).toString();
  check("HS4 not yenilemede kalmıyor; hesap listesinde yalnız yönetici var",
    await js(`document.getElementById('login-note').hidden`) && !list.includes(EMAIL) && list.includes(process.env.E2E_EMAIL), list.trim());
} finally {
  print(b.issues.filter((i) => !/401|400|409/.test(i)));
  b.close();
}
