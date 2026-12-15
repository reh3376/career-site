// How a text field looks in the survey and on its contact page: every
// text input, text box and drop-down.
//
// On a phone the text is 16px. Safari on an iPhone zooms the page in
// when someone taps a field whose text is smaller than that, and does
// not zoom back out, so each answer would leave the respondent panning
// sideways. Most of the survey's visitors come from a LinkedIn post,
// which is mostly read on phones. From the sm breakpoint up the text is
// 14px, as it was. field-style.test.ts holds the phone size.
//
// Full class names only: Tailwind finds classes by reading the source,
// so a name assembled at run time would never be generated.

export const FIELD =
  "w-full rounded-md border border-line bg-canvas px-3 py-2 text-base text-ink placeholder:text-ink-4 focus:border-accent focus:outline-none sm:text-sm";
