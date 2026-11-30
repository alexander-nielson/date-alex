// Native Web Share & clipboard copy helpers for Secret Scroll URLs.

export function initShareHelpers(): void {
  document.addEventListener("click", async (event) => {
    const target = event.target as HTMLElement | null;
    if (!target) return;

    const copyBtn = target.closest<HTMLElement>("[data-copy-scroll]");
    if (copyBtn) {
      const url = copyBtn.getAttribute("data-copy-scroll");
      if (!url) return;
      try {
        await navigator.clipboard.writeText(url);
        const orig = copyBtn.textContent ?? "Copy Link";
        copyBtn.textContent = "Scroll Link Copied";
        window.setTimeout(() => {
          copyBtn.textContent = orig;
        }, 2200);
      } catch {
        // Fallback if clipboard API is unavailable
        window.prompt("Copy your private Secret Scroll link:", url);
      }
      return;
    }

    const shareBtn = target.closest<HTMLElement>("[data-share-scroll]");
    if (shareBtn) {
      const url = shareBtn.getAttribute("data-share-scroll");
      if (!url) return;
      if (typeof navigator.share === "function") {
        try {
          await navigator.share({
            title: "Secret Scroll — datealex.love",
            url,
          });
          return;
        } catch {
          // Ignore user cancel or fallback to clipboard
        }
      }
      if (navigator.clipboard) {
        await navigator.clipboard.writeText(url);
      }
    }
  });
}
