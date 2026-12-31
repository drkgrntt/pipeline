// Tells the server which timezone "today" and timestamps are in. The server
// reads the value as sent, so it isn't URL-encoded.
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
if (zone) {
  const secure = location.protocol === "https:" ? "; Secure" : "";
  document.cookie = `tz=${zone}; path=/; SameSite=Lax; max-age=31536000${secure}`;
}

// The worker makes the app installable and shows a page when offline.
if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/static/sw.js", { scope: "/" });
}

// A select marked data-autosubmit submits its form when changed. The CSP blocks
// inline handlers, so this lives here.
document.addEventListener("change", (event) => {
  const el = event.target;
  if (el instanceof HTMLSelectElement && el.hasAttribute("data-autosubmit")) {
    el.form?.submit();
  }
});
