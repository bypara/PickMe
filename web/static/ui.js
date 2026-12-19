import { paths } from "./icons.js";

// Вложенные шаблоны сохраняют разметку. Данные API экранируются и в тексте,
// и в значениях атрибутов. Ссылки формируем только из внутренних маршрутов.
class Markup {
  constructor(value) { this.value = value; }
}

const entities = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
function escape(value) {
  if (value instanceof Markup) return value.value;
  if (Array.isArray(value)) return value.map(escape).join("");
  if (value == null || value === false) return "";
  return String(value).replace(/[&<>"']/g, char => entities[char]);
}

export function html(parts, ...values) {
  return new Markup(parts.reduce((result, part, i) => result + part + escape(values[i]), ""));
}

export function render(target, content) {
  target.innerHTML = escape(content);
}

export function icon(name, size = 20) {
  return html`<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name]}"/></svg>`;
}

export function initials(name) {
  return name.trim().split(/\s+/, 2).map(word => Array.from(word)[0]).join("").toLocaleUpperCase("ru");
}

export function link(url, label, symbol = "", style = "outline") {
  return html`<a href="${url}" class="button button-${style}" aria-label="${label}">
    ${symbol && icon(symbol)}<span>${label}</span></a>`;
}

export function button(action, label, symbol = "", style = "primary", id = "") {
  return html`<button type="button" class="button button-${style}" data-action="${action}" data-id="${id}" aria-label="${label}">
    ${symbol && icon(symbol)}<span>${label}</span></button>`;
}

export function row(url, symbol, text, note = "") {
  return html`<a class="row" href="${url}"><div class="inline"><div class="circle">${icon(symbol)}</div>
    <div><strong>${text}</strong>${note && html`<p>${note}</p>`}</div></div>${icon("right",18)}</a>`;
}

export function pill(text, tone = "") {
  return html`<span class="pill ${tone}">${text}</span>`;
}

export function info(text, symbol = "alert", tone = "", title = "") {
  return html`<div class="info ${tone}">${icon(symbol,19)}<div>${title && html`<strong>${title}</strong>`}${text}</div></div>`;
}

export function empty(title, text, symbol = "inbox", action = "") {
  return html`<div class="empty"><div class="empty-symbol">${icon(symbol,26)}</div>
    <h2>${title}</h2><p>${text}</p>${action}</div>`;
}

export function facts(items) {
  return html`<dl class="facts">${items.map(([name,value]) => html`<div><dt>${name}</dt><dd>${value || "—"}</dd></div>`)}</dl>`;
}

export function fact(label, text) {
  return html`<div class="fact"><b>${label}</b><p>${text}</p></div>`;
}

export function timeline(items) {
  return html`<div class="lineage">${items.map(([title, date]) =>
    html`<div class="step"><span>${title}</span><span class="subtle">${date}</span></div>`)}</div>`;
}

export function intro(title, text = "") {
  return html`<div class="intro"><h1>${title}</h1>${text && html`<p>${text}</p>`}</div>`;
}

export function photo(animal, cls = "") {
  const fallback = html`<span class="no-photo ${cls}" role="img" aria-label="Фото пока нет">
    <span class="brand-mark" aria-hidden="true"></span></span>`;
  if (!animal.photo_url) return fallback;
  return html`<img data-pet-image class="${cls}" src="/api/animals/${animal.id}/photo" alt="${animal.name}">`;
}

// Фото может стать недоступно между загрузкой карточки и запросом изображения.
document.addEventListener("error", event => {
  const image = event.target;
  if (!image.matches?.("img[data-pet-image]")) return;
  const placeholder = document.createElement("template");
  render(placeholder, photo({}, image.className));
  image.replaceWith(placeholder.content);
}, true);

export function petSummary(animal) {
  return html`<div class="drawer-pet">${photo(animal)}<div><strong>${animal.name}</strong>
    <div class="subtle">${animal.breed}</div></div></div>`;
}

export function dateLabel(iso, options = {day:"numeric", month:"long", year:"numeric"}) {
  if (!iso) return "—";
  // Календарная дата из медкнижки не должна смещаться на день западнее UTC.
  const date = new Date(/^\d{4}-\d{2}-\d{2}$/.test(iso) ? iso + "T12:00" : iso);
  return date.toLocaleDateString("ru-RU", options);
}

export function timeLabel(iso) {
  return new Date(iso).toLocaleTimeString("ru-RU", {hour:"2-digit", minute:"2-digit"});
}

export function stamp(iso) {
  return dateLabel(iso, {day:"numeric", month:"short"}) + ", " + timeLabel(iso);
}

export function localDay(date = new Date()) {
  const pad = n => String(n).padStart(2, "0");
  return [date.getFullYear(),pad(date.getMonth()+1),pad(date.getDate())].join("-");
}
