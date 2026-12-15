import type { ReactNode } from "react";

import { CHOICE, CHOICE_OFF, CHOICE_ON } from "./choice-style";

// One pill of a radio group: the survey's Keep / Change / Remove and
// pain scale, and the contact page's choice of what a message is about.
// The input is visually hidden but stays in the label, so the group is
// a real radio group for keyboards and screen readers, and focus shows
// as a ring on the pill (focus-within in CHOICE).
export function Choice({
  name,
  checked,
  onChange,
  children,
}: {
  name: string;
  checked: boolean;
  onChange: () => void;
  children: ReactNode;
}) {
  return (
    <label className={`${CHOICE} ${checked ? CHOICE_ON : CHOICE_OFF} cursor-pointer`}>
      <input type="radio" name={name} className="sr-only" checked={checked} onChange={onChange} />
      {children}
    </label>
  );
}
