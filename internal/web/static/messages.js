"use strict";

const notesText = (() => {
  const messages = JSON.parse(document.body.dataset.messages);
  return (key, values = {}) => messages[key].replace(/\{([a-z]+)\}/g, (placeholder, name) => values[name] ?? placeholder);
})();
