import { html, render, icon } from "./ui.js";
import { showFieldErrors } from "./form-errors.js";

export function field(name, label, options = {}) {
  const {type = "text", value = "", choices, optional, max, min, limit, placeholder = ""} = options;
  const attrs = html`name="${name}" id="f-${name}" aria-describedby="err-${name}"
    ${optional ? "" : "required"} ${limit && html`maxlength="${limit}"`}`;
  let input;
  if (choices) {
    input = html`<select ${attrs}>${Object.entries(choices).map(([key,text]) =>
      html`<option value="${key}" ${key === value && "selected"}>${text}</option>`)}</select>`;
  } else if (type === "textarea") {
    input = html`<textarea ${attrs} placeholder="${placeholder}" rows="3">${value}</textarea>`;
  } else {
    input = html`<input type="${type}" ${attrs} value="${value}" placeholder="${placeholder}"
      ${max && html`max="${max}"`} ${min && html`min="${min}"`}>`;
  }
  return html`<div class="drawer-field"><label for="f-${name}">${label}</label>${input}
    <p id="err-${name}" class="drawer-field-error" data-error-for="${name}" hidden></p></div>`;
}

export const answer = (name,label) => field(name,label,{type:"textarea",limit:1000});
export const zoneTip = html`<div class="drawer-tip">${icon("globe",17)}
  Время указано для вашего часового пояса (${Intl.DateTimeFormat().resolvedOptions().timeZone}).</div>`;

export function localInstant(date, time) {
  const result = new Date(date + "T" + time);
  // При переводе часов браузер может молча перенести несуществующее время вперёд.
  if (!Number.isFinite(+result) || result.getHours() !== Number(time.slice(0,2)) ||
      result.getMinutes() !== Number(time.slice(3,5))) {
    throw new Error("Укажите допустимое местное время.");
  }
  return result.toISOString();
}

export function dialog({title, fields, submit, save, danger, compact, cancel = "Отмена", setup, symbol = "alert"}) {
  const modal = document.createElement("dialog");
  modal.className = compact ? "dialog" : "animal-drawer";
  modal.setAttribute("aria-labelledby","dialog-title");
  const close = html`<button type="button" class="button button-outline square" data-close aria-label="Закрыть">${icon("close")}</button>`;
  const heading = html`<h2 id="dialog-title">${title}</h2>`;
  const label = compact
    ? html`<div class="between"><div class="circle">${icon(symbol,22)}</div>${close}</div>${heading}`
    : html`<header class="drawer-header">${heading}${close}</header>`;
  render(modal, html`${label}
    <form class="${compact ? "" : "drawer-form"}">
      <div class="${compact ? "" : "drawer-fields"}">${fields}
        <p data-error class="form-error" role="alert" hidden></p>
      </div>
      <footer class="${compact ? "end" : "drawer-actions"}">
        <button type="button" data-close class="button button-outline">${cancel}</button>
        <button type="submit" class="button button-primary ${danger && "negative"}">${submit}</button>
      </footer>
    </form>`);
  document.body.append(modal);
  const form = modal.querySelector("form");
  const errorBox = modal.querySelector("[data-error]");
  const send = modal.querySelector('[type="submit"]');
  modal.addEventListener("close", () => modal.remove(), {once:true});
  modal.oncancel = event => { if (send.disabled) event.preventDefault(); };
  modal.onclick = event => {
    if (send.disabled) return;
    const box = modal.getBoundingClientRect();
    const outside = event.target === modal && (event.clientX < box.left || event.clientX > box.right ||
      event.clientY < box.top || event.clientY > box.bottom);
    if (event.target.closest("[data-close]") || outside) modal.close();
  };
  form.onsubmit = async event => {
    event.preventDefault();
    if (send.disabled) return;
    send.disabled = true;
    showFieldErrors(form,{});
    errorBox.hidden = true;
    try {
      const values = Object.fromEntries(new FormData(form));
      const destination = await save(values);
      modal.close();
      if (typeof destination === "string") location.replace(destination);
      else location.reload();
    } catch (error) {
      if (error.status === 401) return location.replace("/login");
      send.disabled = false;
      const errors = error.fields || {};
      showFieldErrors(form, errors);
      if (!form.querySelector('[aria-invalid="true"]')) {
        errorBox.textContent = Object.values(errors).join(" ") || error.message;
        errorBox.hidden = false;
        errorBox.scrollIntoView({block:"nearest"});
      }
    }
  };
  setup?.(form);
  modal.showModal();
  modal.querySelector("input:not(:disabled), textarea, select")?.focus({preventScroll:true});
}

export function confirmAction(title, text, submit, save, options = {}) {
  dialog({title, fields:html`<p>${text}</p>`, compact:true, cancel:"Назад", submit, save, ...options});
}
