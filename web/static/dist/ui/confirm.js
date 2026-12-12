// web/static/lib/escape.js
function escapeText(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function escapeAttr(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}
function escapeHtml(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// web/static/ui/modal.js
var openModals = [];
function createModalElement(options) {
  const modal = document.createElement("dialog");
  const modalId = "modal-" + Date.now() + "-" + Math.random().toString(36).slice(2);
  const titleId = `${modalId}-title`;
  modal.className = "modal";
  modal.setAttribute("aria-labelledby", titleId);
  const sizeClass = options.size ? `modal-${options.size}` : "modal-md";
  modal.innerHTML = `
		<div class="modal-content ${sizeClass}" role="document">
			<div class="modal-header">
				<h3 id="${titleId}" class="modal-title">${escapeHtml(options.title)}</h3>
				<button type="button" class="modal-close" aria-label="Cerrar">\u2715</button>
			</div>
			<div class="modal-body"></div>
			<div class="modal-footer"></div>
		</div>
	`;
  const body = modal.querySelector(".modal-body");
  if (typeof options.content === "string") {
    body.innerHTML = options.content;
  } else {
    body.appendChild(options.content);
  }
  const footer = modal.querySelector(".modal-footer");
  if (options.actions && options.actions.length > 0) {
    for (const action of options.actions) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `btn btn-${action.variant}`;
      btn.textContent = action.label;
      btn.addEventListener("click", () => {
        action.onClick();
      });
      footer.appendChild(btn);
    }
  }
  if ("closedby" in modal) modal.setAttribute("closedby", "any");
  modal.addEventListener("click", (e) => {
    if (e.target === modal) removeModal(modal, true);
  });
  modal.querySelector(".modal-close")?.addEventListener("click", () => removeModal(modal, true));
  const handle = {
    userOnClose: options.onClose,
    notifyClose: true,
    cleaned: false,
    // Escape fires `cancel` before `close`. Keep the user-close default in
    // case a platform closes without emitting `close` only after `cancel`.
    cancel: () => {
      handle.notifyClose = true;
    },
    closeEvent: () => finalizeModal(modal)
  };
  modal.__handle = handle;
  modal.addEventListener("cancel", handle.cancel);
  modal.addEventListener("close", handle.closeEvent);
  openModals.push({ id: modalId, close: () => removeModal(modal, true), modal });
  return modal;
}
function finalizeModal(modal) {
  const handle = modal.__handle;
  if (!handle || handle.cleaned) return;
  handle.cleaned = true;
  modal.removeEventListener("cancel", handle.cancel);
  modal.removeEventListener("close", handle.closeEvent);
  if (modal.parentNode) modal.remove();
  const idx = openModals.findIndex((m) => m.modal === modal);
  if (idx >= 0) openModals.splice(idx, 1);
  if (handle.notifyClose && typeof handle.userOnClose === "function") handle.userOnClose();
}
function removeModal(modal, notifyClose) {
  const handle = modal.__handle;
  if (handle) handle.notifyClose = notifyClose;
  if (modal.open) {
    modal.close();
  } else {
    finalizeModal(modal);
  }
}
var closeModal = (modal) => {
  const target = modal || openModals[openModals.length - 1]?.modal;
  if (target) removeModal(target, false);
};
function openModal(options) {
  const modal = createModalElement(options);
  document.body.appendChild(modal);
  modal.showModal();
  const firstFocusable = modal.querySelector(
    '.modal-content button, .modal-content [href], .modal-content input, .modal-content select, .modal-content textarea, .modal-content [tabindex]:not([tabindex="-1"])'
  );
  (firstFocusable || modal).focus();
  return {
    close: () => removeModal(modal, true)
  };
}
function closeAllModals() {
  for (const { close } of [...openModals]) close();
}
function isModalOpen() {
  return openModals.length > 0;
}
function alertModal(title, message) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [{ label: "OK", variant: "primary", onClick: resolve }]
    });
  });
}
function confirmModal(title, message, options = {}) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [
        { label: options.cancelLabel || "Cancelar", variant: "secondary", onClick: () => resolve(false) },
        { label: options.confirmLabel || "Confirmar", variant: "primary", onClick: () => resolve(true) }
      ]
    });
  });
}

// web/static/ui/confirm.ts
function confirm(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: options.confirmLabel || "Confirmar",
          variant: options.variant === "danger" ? "danger" : "primary",
          onClick: () => {
            closeModal();
            resolve(true);
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}
function confirmDangerous(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: "Continuar",
          variant: "danger",
          onClick: () => {
            closeModal();
            openModal({
              title: options.step2Title || "\xBFEst\xE1s completamente seguro?",
              content: options.step2Message,
              actions: [
                {
                  label: options.cancelLabel || "Cancelar",
                  variant: "secondary",
                  onClick: () => {
                    closeModal();
                    resolve(false);
                  }
                },
                {
                  label: options.confirmLabel || "S\xED, confirmar",
                  variant: "danger",
                  onClick: () => {
                    closeModal();
                    resolve(true);
                  }
                }
              ],
              onClose: () => resolve(false)
            });
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}
export {
  confirm,
  confirmDangerous
};
//# sourceMappingURL=confirm.js.map
