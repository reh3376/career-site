export type PmwSummary = {
  respondentId: string;
  submittedAt?: string;
  formVersion?: string;
  role?: string;
  firmSize?: string;
  reviewStatus?: string;
  reviewReason?: string;
  answeredTasks?: number;
  secondsToComplete?: number;
  hasContact?: boolean;
  synthetic?: boolean;
  // The company as given (or as corrected here), and the key it groups
  // under. Both empty for a response from before the question existed.
  company?: string;
  companyKey?: string;
};

// One company among the responses of a lane.
export type PmwCompany = { companyKey?: string; company?: string; count?: number };

// A company's grouping key: lower-case words joined by hyphens. Checked
// before one is put in an address or a filter.
export const COMPANY_KEY = /^[a-z0-9]+(-[a-z0-9]+)*$/;

export const STATUS_LABEL: Record<string, string> = {
  "": "Not reviewed",
  accepted: "Accepted",
  hold: "Hold",
  excluded: "Excluded",
};

export const minutes = (s?: number) => (s ? `${Math.round(s / 60)} min` : "");
