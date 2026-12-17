// The instrument as the page receives it: GetPmWorkflowForm's JSON.
// Plain types rather than the generated message class, because the
// server component passes it to the client component as props and
// props must be plain data.

export type PmwTask = { id: string; text: string };
export type PmwGroup = { label?: string; tasks?: PmwTask[] };
export type PmwSection = {
  id: string;
  title: string;
  intro?: string;
  hoursUnit?: string;
  groups?: PmwGroup[];
  addedTaskSlots?: number;
};
export type PmwForm = {
  formVersion: string;
  consentVersion: string;
  consentParagraphs?: string[];
  sections?: PmwSection[];
  tools?: { id: string; name: string; asksProduct?: boolean }[];
  timeSplits?: { id: string; name: string }[];
  questions?: { id: string; text: string }[];
  profileOptions?: { roles?: string[]; firmSizes?: string[]; yearsPm?: string[]; jobSizes?: string[] };
  collectContact?: boolean;
  // The one required question (FSD FR-PMW-20). The rule a name is held
  // to is in company.ts.
  companyQuestion?: { label?: string; help?: string; minLength?: number; maxLength?: number };
};

export type TaskState = {
  kcr: "" | "keep" | "change" | "remove";
  frequency: string;
  hours: string;
  tools: string;
  pain: number;
  note: string;
};

export type ToolState = {
  uses: "" | "yes" | "no";
  product: string;
  usedFor: string;
  hours: string;
  frustration: string;
};

export type Draft = {
  consent: boolean;
  profile: {
    company: string;
    role: string;
    roleOther: string;
    firmSize: string;
    yearsPm: string;
    activeJobs: string;
    jobSize: string;
    jobTypes: string;
    support: string;
  };
  tasks: Record<string, TaskState>;
  added: Record<string, ({ text: string } & TaskState)[]>;
  tools: Record<string, ToolState>;
  addedTools: ({ name: string } & ToolState)[];
  split: Record<string, string>;
  splitOther: string;
  open: Record<string, string>;
  notes: string;
  email: string;
  followup: boolean;
};

export const emptyTask = (): TaskState => ({
  kcr: "",
  frequency: "",
  hours: "",
  tools: "",
  pain: 0,
  note: "",
});

export const emptyTool = (): ToolState => ({
  uses: "",
  product: "",
  usedFor: "",
  hours: "",
  frustration: "",
});

export const emptyDraft = (): Draft => ({
  consent: false,
  profile: {
    company: "",
    role: "",
    roleOther: "",
    firmSize: "",
    yearsPm: "",
    activeJobs: "",
    jobSize: "",
    jobTypes: "",
    support: "",
  },
  tasks: {},
  added: {},
  tools: {},
  addedTools: [],
  split: {},
  splitOther: "",
  open: {},
  notes: "",
  email: "",
  followup: false,
});
