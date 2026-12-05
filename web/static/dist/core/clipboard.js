// web/static/core/clipboard.ts
function copyToClipboard(text) {
  if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") {
    return Promise.reject(new Error("Portapapeles no disponible"));
  }
  return navigator.clipboard.writeText(text);
}
export {
  copyToClipboard
};
//# sourceMappingURL=clipboard.js.map
