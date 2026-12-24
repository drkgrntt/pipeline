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
