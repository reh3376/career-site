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
};

export const STATUS_LABEL: Record<string, string> = {
  "": "Not reviewed",
  accepted: "Accepted",
  hold: "Hold",
  excluded: "Excluded",
};

export const minutes = (s?: number) => (s ? `${Math.round(s / 60)} min` : "");
