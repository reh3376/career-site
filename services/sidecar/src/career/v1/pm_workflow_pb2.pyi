import datetime

from buf.validate import validate_pb2 as _validate_pb2
from career.v1 import options_pb2 as _options_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class GetPmWorkflowFormRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetPmWorkflowFormResponse(_message.Message):
    __slots__ = ("form_version", "consent_version", "consent_paragraphs", "sections", "tools", "time_splits", "questions", "profile_options", "collect_contact", "company_question")
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    CONSENT_PARAGRAPHS_FIELD_NUMBER: _ClassVar[int]
    SECTIONS_FIELD_NUMBER: _ClassVar[int]
    TOOLS_FIELD_NUMBER: _ClassVar[int]
    TIME_SPLITS_FIELD_NUMBER: _ClassVar[int]
    QUESTIONS_FIELD_NUMBER: _ClassVar[int]
    PROFILE_OPTIONS_FIELD_NUMBER: _ClassVar[int]
    COLLECT_CONTACT_FIELD_NUMBER: _ClassVar[int]
    COMPANY_QUESTION_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    consent_version: str
    consent_paragraphs: _containers.RepeatedScalarFieldContainer[str]
    sections: _containers.RepeatedCompositeFieldContainer[PmwSection]
    tools: _containers.RepeatedCompositeFieldContainer[PmwTool]
    time_splits: _containers.RepeatedCompositeFieldContainer[PmwTimeSplitRow]
    questions: _containers.RepeatedCompositeFieldContainer[PmwQuestion]
    profile_options: PmwProfileOptions
    collect_contact: bool
    company_question: PmwCompanyQuestion
    def __init__(self, form_version: _Optional[str] = ..., consent_version: _Optional[str] = ..., consent_paragraphs: _Optional[_Iterable[str]] = ..., sections: _Optional[_Iterable[_Union[PmwSection, _Mapping]]] = ..., tools: _Optional[_Iterable[_Union[PmwTool, _Mapping]]] = ..., time_splits: _Optional[_Iterable[_Union[PmwTimeSplitRow, _Mapping]]] = ..., questions: _Optional[_Iterable[_Union[PmwQuestion, _Mapping]]] = ..., profile_options: _Optional[_Union[PmwProfileOptions, _Mapping]] = ..., collect_contact: _Optional[bool] = ..., company_question: _Optional[_Union[PmwCompanyQuestion, _Mapping]] = ...) -> None: ...

class PmwCompanyQuestion(_message.Message):
    __slots__ = ("label", "help", "min_length", "max_length")
    LABEL_FIELD_NUMBER: _ClassVar[int]
    HELP_FIELD_NUMBER: _ClassVar[int]
    MIN_LENGTH_FIELD_NUMBER: _ClassVar[int]
    MAX_LENGTH_FIELD_NUMBER: _ClassVar[int]
    label: str
    help: str
    min_length: int
    max_length: int
    def __init__(self, label: _Optional[str] = ..., help: _Optional[str] = ..., min_length: _Optional[int] = ..., max_length: _Optional[int] = ...) -> None: ...

class PmwSection(_message.Message):
    __slots__ = ("id", "title", "intro", "hours_unit", "groups", "added_task_slots")
    ID_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    INTRO_FIELD_NUMBER: _ClassVar[int]
    HOURS_UNIT_FIELD_NUMBER: _ClassVar[int]
    GROUPS_FIELD_NUMBER: _ClassVar[int]
    ADDED_TASK_SLOTS_FIELD_NUMBER: _ClassVar[int]
    id: str
    title: str
    intro: str
    hours_unit: str
    groups: _containers.RepeatedCompositeFieldContainer[PmwTaskGroup]
    added_task_slots: int
    def __init__(self, id: _Optional[str] = ..., title: _Optional[str] = ..., intro: _Optional[str] = ..., hours_unit: _Optional[str] = ..., groups: _Optional[_Iterable[_Union[PmwTaskGroup, _Mapping]]] = ..., added_task_slots: _Optional[int] = ...) -> None: ...

class PmwTaskGroup(_message.Message):
    __slots__ = ("label", "tasks")
    LABEL_FIELD_NUMBER: _ClassVar[int]
    TASKS_FIELD_NUMBER: _ClassVar[int]
    label: str
    tasks: _containers.RepeatedCompositeFieldContainer[PmwTask]
    def __init__(self, label: _Optional[str] = ..., tasks: _Optional[_Iterable[_Union[PmwTask, _Mapping]]] = ...) -> None: ...

class PmwTask(_message.Message):
    __slots__ = ("id", "text")
    ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    id: str
    text: str
    def __init__(self, id: _Optional[str] = ..., text: _Optional[str] = ...) -> None: ...

class PmwTool(_message.Message):
    __slots__ = ("id", "name", "asks_product")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    ASKS_PRODUCT_FIELD_NUMBER: _ClassVar[int]
    id: str
    name: str
    asks_product: bool
    def __init__(self, id: _Optional[str] = ..., name: _Optional[str] = ..., asks_product: _Optional[bool] = ...) -> None: ...

class PmwTimeSplitRow(_message.Message):
    __slots__ = ("id", "name")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    id: str
    name: str
    def __init__(self, id: _Optional[str] = ..., name: _Optional[str] = ...) -> None: ...

class PmwQuestion(_message.Message):
    __slots__ = ("id", "text")
    ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    id: str
    text: str
    def __init__(self, id: _Optional[str] = ..., text: _Optional[str] = ...) -> None: ...

class PmwProfileOptions(_message.Message):
    __slots__ = ("roles", "firm_sizes", "years_pm", "job_sizes")
    ROLES_FIELD_NUMBER: _ClassVar[int]
    FIRM_SIZES_FIELD_NUMBER: _ClassVar[int]
    YEARS_PM_FIELD_NUMBER: _ClassVar[int]
    JOB_SIZES_FIELD_NUMBER: _ClassVar[int]
    roles: _containers.RepeatedScalarFieldContainer[str]
    firm_sizes: _containers.RepeatedScalarFieldContainer[str]
    years_pm: _containers.RepeatedScalarFieldContainer[str]
    job_sizes: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, roles: _Optional[_Iterable[str]] = ..., firm_sizes: _Optional[_Iterable[str]] = ..., years_pm: _Optional[_Iterable[str]] = ..., job_sizes: _Optional[_Iterable[str]] = ...) -> None: ...

class PmwProfile(_message.Message):
    __slots__ = ("role", "role_other", "firm_size", "years_pm", "active_jobs", "job_size", "job_types", "support", "company")
    ROLE_FIELD_NUMBER: _ClassVar[int]
    ROLE_OTHER_FIELD_NUMBER: _ClassVar[int]
    FIRM_SIZE_FIELD_NUMBER: _ClassVar[int]
    YEARS_PM_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_JOBS_FIELD_NUMBER: _ClassVar[int]
    JOB_SIZE_FIELD_NUMBER: _ClassVar[int]
    JOB_TYPES_FIELD_NUMBER: _ClassVar[int]
    SUPPORT_FIELD_NUMBER: _ClassVar[int]
    COMPANY_FIELD_NUMBER: _ClassVar[int]
    role: str
    role_other: str
    firm_size: str
    years_pm: str
    active_jobs: int
    job_size: str
    job_types: str
    support: str
    company: str
    def __init__(self, role: _Optional[str] = ..., role_other: _Optional[str] = ..., firm_size: _Optional[str] = ..., years_pm: _Optional[str] = ..., active_jobs: _Optional[int] = ..., job_size: _Optional[str] = ..., job_types: _Optional[str] = ..., support: _Optional[str] = ..., company: _Optional[str] = ...) -> None: ...

class PmwTaskAnswer(_message.Message):
    __slots__ = ("task_id", "kcr", "frequency", "hours", "tools", "pain", "note")
    TASK_ID_FIELD_NUMBER: _ClassVar[int]
    KCR_FIELD_NUMBER: _ClassVar[int]
    FREQUENCY_FIELD_NUMBER: _ClassVar[int]
    HOURS_FIELD_NUMBER: _ClassVar[int]
    TOOLS_FIELD_NUMBER: _ClassVar[int]
    PAIN_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    task_id: str
    kcr: str
    frequency: str
    hours: float
    tools: str
    pain: int
    note: str
    def __init__(self, task_id: _Optional[str] = ..., kcr: _Optional[str] = ..., frequency: _Optional[str] = ..., hours: _Optional[float] = ..., tools: _Optional[str] = ..., pain: _Optional[int] = ..., note: _Optional[str] = ...) -> None: ...

class PmwAddedTask(_message.Message):
    __slots__ = ("section_id", "text", "answer")
    SECTION_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    ANSWER_FIELD_NUMBER: _ClassVar[int]
    section_id: str
    text: str
    answer: PmwTaskAnswer
    def __init__(self, section_id: _Optional[str] = ..., text: _Optional[str] = ..., answer: _Optional[_Union[PmwTaskAnswer, _Mapping]] = ...) -> None: ...

class PmwToolAnswer(_message.Message):
    __slots__ = ("tool_id", "name", "uses", "product", "used_for", "hours", "frustration")
    TOOL_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    USES_FIELD_NUMBER: _ClassVar[int]
    PRODUCT_FIELD_NUMBER: _ClassVar[int]
    USED_FOR_FIELD_NUMBER: _ClassVar[int]
    HOURS_FIELD_NUMBER: _ClassVar[int]
    FRUSTRATION_FIELD_NUMBER: _ClassVar[int]
    tool_id: str
    name: str
    uses: str
    product: str
    used_for: str
    hours: float
    frustration: str
    def __init__(self, tool_id: _Optional[str] = ..., name: _Optional[str] = ..., uses: _Optional[str] = ..., product: _Optional[str] = ..., used_for: _Optional[str] = ..., hours: _Optional[float] = ..., frustration: _Optional[str] = ...) -> None: ...

class PmwTimeSplitAnswer(_message.Message):
    __slots__ = ("split_id", "percent")
    SPLIT_ID_FIELD_NUMBER: _ClassVar[int]
    PERCENT_FIELD_NUMBER: _ClassVar[int]
    split_id: str
    percent: int
    def __init__(self, split_id: _Optional[str] = ..., percent: _Optional[int] = ...) -> None: ...

class PmwOpenAnswer(_message.Message):
    __slots__ = ("question_id", "text")
    QUESTION_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    question_id: str
    text: str
    def __init__(self, question_id: _Optional[str] = ..., text: _Optional[str] = ...) -> None: ...

class SubmitPmWorkflowRequest(_message.Message):
    __slots__ = ("consent", "form_version", "consent_version", "profile", "task_answers", "added_tasks", "tool_answers", "time_splits", "time_split_other", "open_answers", "notes", "contact_email", "wants_followup", "turnstile_token", "started_at_ms", "website", "synthetic")
    CONSENT_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    PROFILE_FIELD_NUMBER: _ClassVar[int]
    TASK_ANSWERS_FIELD_NUMBER: _ClassVar[int]
    ADDED_TASKS_FIELD_NUMBER: _ClassVar[int]
    TOOL_ANSWERS_FIELD_NUMBER: _ClassVar[int]
    TIME_SPLITS_FIELD_NUMBER: _ClassVar[int]
    TIME_SPLIT_OTHER_FIELD_NUMBER: _ClassVar[int]
    OPEN_ANSWERS_FIELD_NUMBER: _ClassVar[int]
    NOTES_FIELD_NUMBER: _ClassVar[int]
    CONTACT_EMAIL_FIELD_NUMBER: _ClassVar[int]
    WANTS_FOLLOWUP_FIELD_NUMBER: _ClassVar[int]
    TURNSTILE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_MS_FIELD_NUMBER: _ClassVar[int]
    WEBSITE_FIELD_NUMBER: _ClassVar[int]
    SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    consent: bool
    form_version: str
    consent_version: str
    profile: PmwProfile
    task_answers: _containers.RepeatedCompositeFieldContainer[PmwTaskAnswer]
    added_tasks: _containers.RepeatedCompositeFieldContainer[PmwAddedTask]
    tool_answers: _containers.RepeatedCompositeFieldContainer[PmwToolAnswer]
    time_splits: _containers.RepeatedCompositeFieldContainer[PmwTimeSplitAnswer]
    time_split_other: str
    open_answers: _containers.RepeatedCompositeFieldContainer[PmwOpenAnswer]
    notes: str
    contact_email: str
    wants_followup: bool
    turnstile_token: str
    started_at_ms: int
    website: str
    synthetic: bool
    def __init__(self, consent: _Optional[bool] = ..., form_version: _Optional[str] = ..., consent_version: _Optional[str] = ..., profile: _Optional[_Union[PmwProfile, _Mapping]] = ..., task_answers: _Optional[_Iterable[_Union[PmwTaskAnswer, _Mapping]]] = ..., added_tasks: _Optional[_Iterable[_Union[PmwAddedTask, _Mapping]]] = ..., tool_answers: _Optional[_Iterable[_Union[PmwToolAnswer, _Mapping]]] = ..., time_splits: _Optional[_Iterable[_Union[PmwTimeSplitAnswer, _Mapping]]] = ..., time_split_other: _Optional[str] = ..., open_answers: _Optional[_Iterable[_Union[PmwOpenAnswer, _Mapping]]] = ..., notes: _Optional[str] = ..., contact_email: _Optional[str] = ..., wants_followup: _Optional[bool] = ..., turnstile_token: _Optional[str] = ..., started_at_ms: _Optional[int] = ..., website: _Optional[str] = ..., synthetic: _Optional[bool] = ...) -> None: ...

class SubmitPmWorkflowResponse(_message.Message):
    __slots__ = ("respondent_id",)
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    def __init__(self, respondent_id: _Optional[str] = ...) -> None: ...

class PmwResponseSummary(_message.Message):
    __slots__ = ("respondent_id", "submitted_at", "form_version", "role", "firm_size", "review_status", "review_reason", "answered_tasks", "seconds_to_complete", "has_contact", "synthetic", "company", "company_key")
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    SUBMITTED_AT_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    ROLE_FIELD_NUMBER: _ClassVar[int]
    FIRM_SIZE_FIELD_NUMBER: _ClassVar[int]
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    REVIEW_REASON_FIELD_NUMBER: _ClassVar[int]
    ANSWERED_TASKS_FIELD_NUMBER: _ClassVar[int]
    SECONDS_TO_COMPLETE_FIELD_NUMBER: _ClassVar[int]
    HAS_CONTACT_FIELD_NUMBER: _ClassVar[int]
    SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    COMPANY_FIELD_NUMBER: _ClassVar[int]
    COMPANY_KEY_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    submitted_at: _timestamp_pb2.Timestamp
    form_version: str
    role: str
    firm_size: str
    review_status: str
    review_reason: str
    answered_tasks: int
    seconds_to_complete: int
    has_contact: bool
    synthetic: bool
    company: str
    company_key: str
    def __init__(self, respondent_id: _Optional[str] = ..., submitted_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., form_version: _Optional[str] = ..., role: _Optional[str] = ..., firm_size: _Optional[str] = ..., review_status: _Optional[str] = ..., review_reason: _Optional[str] = ..., answered_tasks: _Optional[int] = ..., seconds_to_complete: _Optional[int] = ..., has_contact: _Optional[bool] = ..., synthetic: _Optional[bool] = ..., company: _Optional[str] = ..., company_key: _Optional[str] = ...) -> None: ...

class PmwCompanyCount(_message.Message):
    __slots__ = ("company_key", "company", "count")
    COMPANY_KEY_FIELD_NUMBER: _ClassVar[int]
    COMPANY_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    company_key: str
    company: str
    count: int
    def __init__(self, company_key: _Optional[str] = ..., company: _Optional[str] = ..., count: _Optional[int] = ...) -> None: ...

class PmwStatusCount(_message.Message):
    __slots__ = ("status", "count")
    STATUS_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    status: str
    count: int
    def __init__(self, status: _Optional[str] = ..., count: _Optional[int] = ...) -> None: ...

class ListPmWorkflowResponsesRequest(_message.Message):
    __slots__ = ("review_status", "include_synthetic", "test_runs", "company_key")
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    INCLUDE_SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    TEST_RUNS_FIELD_NUMBER: _ClassVar[int]
    COMPANY_KEY_FIELD_NUMBER: _ClassVar[int]
    review_status: str
    include_synthetic: bool
    test_runs: bool
    company_key: str
    def __init__(self, review_status: _Optional[str] = ..., include_synthetic: _Optional[bool] = ..., test_runs: _Optional[bool] = ..., company_key: _Optional[str] = ...) -> None: ...

class ListPmWorkflowResponsesResponse(_message.Message):
    __slots__ = ("responses", "counts", "statuses", "reasons", "companies")
    RESPONSES_FIELD_NUMBER: _ClassVar[int]
    COUNTS_FIELD_NUMBER: _ClassVar[int]
    STATUSES_FIELD_NUMBER: _ClassVar[int]
    REASONS_FIELD_NUMBER: _ClassVar[int]
    COMPANIES_FIELD_NUMBER: _ClassVar[int]
    responses: _containers.RepeatedCompositeFieldContainer[PmwResponseSummary]
    counts: _containers.RepeatedCompositeFieldContainer[PmwStatusCount]
    statuses: _containers.RepeatedScalarFieldContainer[str]
    reasons: _containers.RepeatedScalarFieldContainer[str]
    companies: _containers.RepeatedCompositeFieldContainer[PmwCompanyCount]
    def __init__(self, responses: _Optional[_Iterable[_Union[PmwResponseSummary, _Mapping]]] = ..., counts: _Optional[_Iterable[_Union[PmwStatusCount, _Mapping]]] = ..., statuses: _Optional[_Iterable[str]] = ..., reasons: _Optional[_Iterable[str]] = ..., companies: _Optional[_Iterable[_Union[PmwCompanyCount, _Mapping]]] = ...) -> None: ...

class GetPmWorkflowResponseRequest(_message.Message):
    __slots__ = ("respondent_id",)
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    def __init__(self, respondent_id: _Optional[str] = ...) -> None: ...

class PmwStoredTaskAnswer(_message.Message):
    __slots__ = ("task_id", "section_id", "task_text", "added", "answer")
    TASK_ID_FIELD_NUMBER: _ClassVar[int]
    SECTION_ID_FIELD_NUMBER: _ClassVar[int]
    TASK_TEXT_FIELD_NUMBER: _ClassVar[int]
    ADDED_FIELD_NUMBER: _ClassVar[int]
    ANSWER_FIELD_NUMBER: _ClassVar[int]
    task_id: str
    section_id: str
    task_text: str
    added: bool
    answer: PmwTaskAnswer
    def __init__(self, task_id: _Optional[str] = ..., section_id: _Optional[str] = ..., task_text: _Optional[str] = ..., added: _Optional[bool] = ..., answer: _Optional[_Union[PmwTaskAnswer, _Mapping]] = ...) -> None: ...

class PmwReviewEvent(_message.Message):
    __slots__ = ("status", "reason", "note", "created_at", "reviewer_email", "kind")
    STATUS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    REVIEWER_EMAIL_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    status: str
    reason: str
    note: str
    created_at: _timestamp_pb2.Timestamp
    reviewer_email: str
    kind: str
    def __init__(self, status: _Optional[str] = ..., reason: _Optional[str] = ..., note: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., reviewer_email: _Optional[str] = ..., kind: _Optional[str] = ...) -> None: ...

class GetPmWorkflowResponseResponse(_message.Message):
    __slots__ = ("summary", "profile", "tasks", "tools", "time_splits", "time_split_other", "open_answers", "notes", "review_note", "history", "contact_email", "wants_followup", "consent_version")
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    PROFILE_FIELD_NUMBER: _ClassVar[int]
    TASKS_FIELD_NUMBER: _ClassVar[int]
    TOOLS_FIELD_NUMBER: _ClassVar[int]
    TIME_SPLITS_FIELD_NUMBER: _ClassVar[int]
    TIME_SPLIT_OTHER_FIELD_NUMBER: _ClassVar[int]
    OPEN_ANSWERS_FIELD_NUMBER: _ClassVar[int]
    NOTES_FIELD_NUMBER: _ClassVar[int]
    REVIEW_NOTE_FIELD_NUMBER: _ClassVar[int]
    HISTORY_FIELD_NUMBER: _ClassVar[int]
    CONTACT_EMAIL_FIELD_NUMBER: _ClassVar[int]
    WANTS_FOLLOWUP_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    summary: PmwResponseSummary
    profile: PmwProfile
    tasks: _containers.RepeatedCompositeFieldContainer[PmwStoredTaskAnswer]
    tools: _containers.RepeatedCompositeFieldContainer[PmwToolAnswer]
    time_splits: _containers.RepeatedCompositeFieldContainer[PmwTimeSplitAnswer]
    time_split_other: str
    open_answers: _containers.RepeatedCompositeFieldContainer[PmwOpenAnswer]
    notes: str
    review_note: str
    history: _containers.RepeatedCompositeFieldContainer[PmwReviewEvent]
    contact_email: str
    wants_followup: bool
    consent_version: str
    def __init__(self, summary: _Optional[_Union[PmwResponseSummary, _Mapping]] = ..., profile: _Optional[_Union[PmwProfile, _Mapping]] = ..., tasks: _Optional[_Iterable[_Union[PmwStoredTaskAnswer, _Mapping]]] = ..., tools: _Optional[_Iterable[_Union[PmwToolAnswer, _Mapping]]] = ..., time_splits: _Optional[_Iterable[_Union[PmwTimeSplitAnswer, _Mapping]]] = ..., time_split_other: _Optional[str] = ..., open_answers: _Optional[_Iterable[_Union[PmwOpenAnswer, _Mapping]]] = ..., notes: _Optional[str] = ..., review_note: _Optional[str] = ..., history: _Optional[_Iterable[_Union[PmwReviewEvent, _Mapping]]] = ..., contact_email: _Optional[str] = ..., wants_followup: _Optional[bool] = ..., consent_version: _Optional[str] = ...) -> None: ...

class SetPmWorkflowReviewRequest(_message.Message):
    __slots__ = ("respondent_id", "status", "reason", "note")
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    status: str
    reason: str
    note: str
    def __init__(self, respondent_id: _Optional[str] = ..., status: _Optional[str] = ..., reason: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class SetPmWorkflowReviewResponse(_message.Message):
    __slots__ = ("summary",)
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    summary: PmwResponseSummary
    def __init__(self, summary: _Optional[_Union[PmwResponseSummary, _Mapping]] = ...) -> None: ...

class ExportPmWorkflowDatasetRequest(_message.Message):
    __slots__ = ("dataset", "scope", "respondent_ids")
    DATASET_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    RESPONDENT_IDS_FIELD_NUMBER: _ClassVar[int]
    dataset: str
    scope: str
    respondent_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, dataset: _Optional[str] = ..., scope: _Optional[str] = ..., respondent_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class ExportPmWorkflowDatasetResponse(_message.Message):
    __slots__ = ("filename", "content_type", "content", "rows", "respondents")
    FILENAME_FIELD_NUMBER: _ClassVar[int]
    CONTENT_TYPE_FIELD_NUMBER: _ClassVar[int]
    CONTENT_FIELD_NUMBER: _ClassVar[int]
    ROWS_FIELD_NUMBER: _ClassVar[int]
    RESPONDENTS_FIELD_NUMBER: _ClassVar[int]
    filename: str
    content_type: str
    content: str
    rows: int
    respondents: int
    def __init__(self, filename: _Optional[str] = ..., content_type: _Optional[str] = ..., content: _Optional[str] = ..., rows: _Optional[int] = ..., respondents: _Optional[int] = ...) -> None: ...

class GetPmWorkflowDatasetRequest(_message.Message):
    __slots__ = ("dataset", "scope", "respondent_ids")
    DATASET_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    RESPONDENT_IDS_FIELD_NUMBER: _ClassVar[int]
    dataset: str
    scope: str
    respondent_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, dataset: _Optional[str] = ..., scope: _Optional[str] = ..., respondent_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class GetPmWorkflowDatasetResponse(_message.Message):
    __slots__ = ("columns", "rows", "respondents")
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    ROWS_FIELD_NUMBER: _ClassVar[int]
    RESPONDENTS_FIELD_NUMBER: _ClassVar[int]
    columns: _containers.RepeatedScalarFieldContainer[str]
    rows: _containers.RepeatedCompositeFieldContainer[PmwDatasetRow]
    respondents: int
    def __init__(self, columns: _Optional[_Iterable[str]] = ..., rows: _Optional[_Iterable[_Union[PmwDatasetRow, _Mapping]]] = ..., respondents: _Optional[int] = ...) -> None: ...

class PmwDatasetRow(_message.Message):
    __slots__ = ("cells",)
    CELLS_FIELD_NUMBER: _ClassVar[int]
    cells: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, cells: _Optional[_Iterable[str]] = ...) -> None: ...

class WithdrawPmWorkflowResponseRequest(_message.Message):
    __slots__ = ("respondent_id", "note")
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    note: str
    def __init__(self, respondent_id: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class WithdrawPmWorkflowResponseResponse(_message.Message):
    __slots__ = ("deleted",)
    DELETED_FIELD_NUMBER: _ClassVar[int]
    deleted: bool
    def __init__(self, deleted: _Optional[bool] = ...) -> None: ...

class SetPmWorkflowTestRequest(_message.Message):
    __slots__ = ("respondent_id", "test", "note")
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    TEST_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    test: bool
    note: str
    def __init__(self, respondent_id: _Optional[str] = ..., test: _Optional[bool] = ..., note: _Optional[str] = ...) -> None: ...

class SetPmWorkflowTestResponse(_message.Message):
    __slots__ = ("summary",)
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    summary: PmwResponseSummary
    def __init__(self, summary: _Optional[_Union[PmwResponseSummary, _Mapping]] = ...) -> None: ...

class SetPmWorkflowCompanyRequest(_message.Message):
    __slots__ = ("respondent_id", "company", "note")
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    COMPANY_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    company: str
    note: str
    def __init__(self, respondent_id: _Optional[str] = ..., company: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class SetPmWorkflowCompanyResponse(_message.Message):
    __slots__ = ("summary",)
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    summary: PmwResponseSummary
    def __init__(self, summary: _Optional[_Union[PmwResponseSummary, _Mapping]] = ...) -> None: ...
