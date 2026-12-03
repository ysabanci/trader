// Sign-up, forgot password, new password and activation pages. Standalone
// like login.js: these are served before there is a session.

try {
  const theme = localStorage.getItem("terminal-theme");
  if (theme) document.documentElement.dataset.theme = theme;
} catch { /* storage blocked: default theme */ }

// Every password box gets an eye: what was typed can be checked before it is
// sent, which matters most for a 12-character new password typed twice.
const EYE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/></svg>';
const EYE_OFF = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3l18 18M10.6 5.6A9.6 9.6 0 0112 5.5C18 5.5 21.5 12 21.5 12a17 17 0 01-3.1 3.9M6.6 6.6C4 8.3 2.5 12 2.5 12S6 18.5 12 18.5c1.6 0 3-.4 4.3-1.1M9.9 9.9a3 3 0 004.2 4.2"/></svg>';
for (const input of document.querySelectorAll('.login-field input[type="password"]')) {
  const wrap = document.createElement("span");
  wrap.className = "pw-wrap";
  input.replaceWith(wrap);
  const eye = document.createElement("button");
  eye.type = "button";
  eye.className = "pw-eye";
  eye.setAttribute("aria-label", "Şifreyi göster");
  eye.setAttribute("aria-pressed", "false");
  eye.innerHTML = EYE;
  eye.addEventListener("click", () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    eye.innerHTML = show ? EYE_OFF : EYE;
    eye.setAttribute("aria-label", show ? "Şifreyi gizle" : "Şifreyi göster");
    eye.setAttribute("aria-pressed", String(show));
    input.focus();
  });
  wrap.append(input, eye);
}

const page = document.body.dataset.page;
const form = document.getElementById("auth-form");
const error = document.getElementById("auth-error");
const submit = document.getElementById("auth-submit");
const done = document.getElementById("auth-done");
const label = submit.textContent;

// A reset or activation token arrives in the query string. Read it once and
// take it out of the address bar and history, so it is not left behind for
// the next person at this browser or copied along with the URL.
const token = new URLSearchParams(location.search).get("token") || "";
if (token) history.replaceState(null, "", location.pathname);

function showError(text, field) {
  error.textContent = text;
  error.hidden = !text;
  form.querySelectorAll("[aria-invalid]").forEach((el) => el.removeAttribute("aria-invalid"));
  if (field) {
    const input = form.elements[field];
    if (input) { input.setAttribute("aria-invalid", "true"); input.focus(); }
  }
}

function finish(text) {
  form.hidden = true;
  document.getElementById("auth-done-text").textContent = text;
  done.hidden = false;
}

async function send(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    credentials: "same-origin",
  });
  const data = await res.json().catch(() => ({}));
  return { res, data };
}

const value = (name) => (form.elements[name]?.value ?? "");

const pages = {
  register: {
    check() {
      if (!value("firstName").trim() || !value("lastName").trim()) return ["Ad ve soyad gerekli", "firstName"];
      if (!value("username").trim()) return ["Kullanıcı adı gerekli", "username"];
      if (!value("email").trim()) return ["E-posta gerekli", "email"];
      if (value("password").length < 12) return ["Şifre en az 12 karakter olmalı", "password"];
      if (value("password") !== value("password2")) return ["Şifreler eşleşmiyor", "password2"];
      return null;
    },
    async run() {
      const { res, data } = await send("/api/auth/register", {
        username: value("username").trim(), firstName: value("firstName"), lastName: value("lastName"),
        email: value("email").trim(), password: value("password"), website: value("website"),
      });
      if (res.status === 202) return finish(data.message);
      showError(data.error || "Başvuru gönderilemedi", data.field);
    },
  },
  forgot: {
    check() { return value("email").trim() ? null : ["E-posta gerekli", "email"]; },
    async run() {
      const { res, data } = await send("/api/auth/forgot", { email: value("email").trim() });
      if (res.ok) return finish(data.message);
      showError(data.error || "İstek gönderilemedi");
    },
  },
  reset: {
    check() {
      if (!token) return ["Bu bağlantı eksik. E-postadaki bağlantıyı yeniden aç ya da yeni bağlantı iste."];
      if (value("password").length < 12) return ["Şifre en az 12 karakter olmalı", "password"];
      if (value("password") !== value("password2")) return ["Şifreler eşleşmiyor", "password2"];
      return null;
    },
    async run() {
      const { res, data } = await send("/api/auth/reset", { token, password: value("password") });
      if (res.ok) return finish(data.message);
      showError(data.error || "Şifre değiştirilemedi", data.field);
    },
  },
  activate: {
    check() { return token ? null : ["Bu bağlantı eksik. E-postadaki bağlantıyı yeniden aç."]; },
    async run() {
      const { res, data } = await send("/api/auth/activate", { token });
      if (res.ok) { location.replace("/"); return; }
      showError(data.error || "Hesap etkinleştirilemedi");
    },
  },
};

const current = pages[page];
form.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const problem = current.check();
  if (problem) { showError(problem[0], problem[1]); return; }
  showError("");
  submit.disabled = true;
  submit.textContent = "Gönderiliyor…";
  try {
    await current.run();
  } catch {
    showError("Sunucuya ulaşılamadı, bağlantını kontrol et");
  }
  submit.disabled = false;
  submit.textContent = label;
});
