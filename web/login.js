// Sign-in page. Standalone on purpose: it is served before there is a session,
// and everything else the panel ships (core.js included) is not.

const theme = (() => {
  try { return localStorage.getItem("terminal-theme"); } catch { return null; }
})();
if (theme) document.documentElement.dataset.theme = theme;

// nextPage is where signing in goes: the address that sent here, if it is
// one of this site's own ("/journal/istatistik"), never another site's
// ("//evil.example", "https://…", "/\\evil").
function nextPage() {
  const n = new URLSearchParams(location.search).get("next") || "";
  return /^\/(?![\/\\])/.test(n) ? n : "/";
}

const form = document.getElementById("login-form");
const email = document.getElementById("login-email");
const password = document.getElementById("login-password");
const error = document.getElementById("login-error");
const submit = document.getElementById("login-submit");

let retryTimer = null;

function showError(text) {
  error.textContent = text;
  error.hidden = !text;
}

// A throttled attempt says how long to wait; the button counts it down rather
// than inviting clicks that would only be refused.
function holdFor(seconds) {
  clearInterval(retryTimer);
  let left = seconds;
  const tick = () => {
    if (left <= 0) {
      clearInterval(retryTimer);
      submit.disabled = false;
      submit.textContent = "Giriş yap";
      return;
    }
    submit.disabled = true;
    submit.textContent = `${left} sn bekleyin`;
    left--;
  };
  tick();
  retryTimer = setInterval(tick, 1000);
}

form.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  showError("");
  if (!email.value.trim() || !password.value) {
    showError("E-posta/kullanıcı adı ve şifre gerekli");
    return;
  }
  submit.disabled = true;
  submit.textContent = "Giriş yapılıyor…";
  try {
    const res = await fetch("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ login: email.value.trim(), password: password.value }),
      credentials: "same-origin",
    });
    if (res.ok) {
      // Replace rather than push: Back should not return to the form. The
      // page that sent here (next, and an old #address) is where it lands.
      location.replace(nextPage() + location.hash);
      return;
    }
    const data = await res.json().catch(() => ({}));
    password.value = "";
    password.focus();
    if (res.status === 429) {
      showError(data.error || "Çok fazla deneme, biraz bekleyin");
      holdFor(Number(res.headers.get("Retry-After")) || 5);
      return;
    }
    showError(data.error || "Giriş yapılamadı");
  } catch {
    showError("Sunucuya ulaşılamadı, bağlantınızı kontrol edin");
  }
  submit.disabled = false;
  submit.textContent = "Giriş yap";
});
