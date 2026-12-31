// Realtime Secret Scroll chat ergonomics: local timestamps, auto-scroll,
// Ctrl/Cmd+Enter send shortcut, and Turnstile widget reset after replies.

declare global {
  interface Window {
    turnstile?: {
      reset?: (container?: HTMLElement | string) => void;
    };
  }
}

export function initScrollChat(): void {
  const list = document.getElementById("scroll-messages");
  const form = document.getElementById("scroll-reply-form") as HTMLFormElement | null;
  const textarea = document.getElementById("scroll-reply-body") as HTMLTextAreaElement | null;
  if (!list && !form) return;

  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const formatter = new Intl.DateTimeFormat(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });

  const formatTimestamps = (root: HTMLElement) => {
    const nodes = root.querySelectorAll<HTMLTimeElement>("time[data-local-time]");
    for (const node of nodes) {
      if (node.dataset.timeFormatted === "true") continue;
      const iso = node.getAttribute("datetime");
      if (!iso) continue;
      const dt = new Date(iso);
      if (Number.isNaN(dt.getTime())) continue;
      node.textContent = formatter.format(dt);
      node.dataset.timeFormatted = "true";
    }
  };

  if (list) {
    formatTimestamps(list);
    let lastCount = list.querySelectorAll("article").length;

    const observer = new MutationObserver(() => {
      formatTimestamps(list);
      const articles = list.querySelectorAll("article");
      if (articles.length > lastCount) {
        const newest = articles[articles.length - 1];
        newest.scrollIntoView({
          behavior: reducedMotion ? "auto" : "smooth",
          block: "nearest",
        });
      }
      lastCount = articles.length;
    });

    observer.observe(list, { childList: true, subtree: true });
  }

  if (form && textarea) {
    textarea.addEventListener("keydown", (event) => {
      if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
        event.preventDefault();
        form.requestSubmit();
      }
    });

    document.addEventListener("datastar-fetch", (event) => {
      const custom = event as CustomEvent<{ type?: string; el?: Element }>;
      if (custom.detail?.type !== "finished" || custom.detail?.el !== form) return;
      const widget = form.querySelector<HTMLElement>(".cf-turnstile");
      if (widget) {
        window.turnstile?.reset?.(widget);
      }
    });
  }
}
