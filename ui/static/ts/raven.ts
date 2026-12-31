// Wax seal stamp, parchment fold, and raven flight controller.
// Triggered automatically when Datastar patches $poemState === 'sealed' onto #raven-stage.

export function initRavenStage(): void {
  const stage = document.getElementById("raven-stage");
  if (!stage) return;

  let animated = false;
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  const revealConfirmation = () => {
    const slot = document.getElementById("poem-confirmation-slot");
    if (slot) {
      slot.classList.remove("poem-reveal-pending");
      const pending = slot.querySelectorAll(".poem-reveal-pending");
      for (const el of pending) {
        el.classList.remove("poem-reveal-pending");
      }
    }
    stage.setAttribute("data-poem-revealed", "true");
    const editor = stage.querySelector<HTMLElement>(".parchment-editor-wrap");
    if (editor) {
      editor.style.display = "none";
    }
  };

  const handleStateChange = () => {
    const state = stage.getAttribute("data-poem-state");
    if (state !== "sealed" || animated) return;
    animated = true;

    if (reducedMotion) {
      revealConfirmation();
      return;
    }

    // Allow scroll roll-up, wax stamp, and flapping raven soar (~2.15s) before opening confirmation scroll.
    window.setTimeout(() => {
      revealConfirmation();
    }, 2150);
  };

  const observer = new MutationObserver((mutations) => {
    for (const m of mutations) {
      if (m.type === "attributes" && m.attributeName === "data-poem-state") {
        handleStateChange();
      }
    }
  });

  observer.observe(stage, { attributes: true });
  handleStateChange();
}
