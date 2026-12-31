import { initRavenStage } from "./raven";
import { initScrollChat } from "./scroll";
import { initShareHelpers } from "./share";

document.documentElement.dataset.jsReady = "true";

function initPortraitFallback(): void {
  const imgs = document.querySelectorAll<HTMLImageElement>("img[data-portrait-img]");
  imgs.forEach((img) => {
    const showFallback = () => {
      img.style.display = "none";
      const fallback = img.nextElementSibling;
      if (fallback instanceof HTMLElement) {
        fallback.style.display = "flex";
      }
    };
    img.addEventListener("error", showFallback, { once: true });
    if (img.complete && img.naturalWidth === 0) {
      showFallback();
    }
  });
}

function initAll(): void {
  initPortraitFallback();
  initRavenStage();
  initScrollChat();
  initShareHelpers();
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", initAll);
} else {
  initAll();
}
