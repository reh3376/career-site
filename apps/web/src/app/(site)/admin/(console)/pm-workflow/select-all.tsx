"use client";

// Ticks or unticks every response on the list page at once, for "Export
// selected". The row boxes are plain form inputs, so the list stays a
// server page; this is the one control that needs the browser.
export function SelectAll({ form }: { form: string }) {
  return (
    <input
      type="checkbox"
      aria-label="Select every response listed"
      onChange={(e) => {
        const on = e.currentTarget.checked;
        document
          .getElementById(form)
          ?.querySelectorAll<HTMLInputElement>('input[name="ids"]:not(:disabled)')
          .forEach((box) => {
            box.checked = on;
          });
      }}
    />
  );
}
