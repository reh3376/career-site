import datetime

from buf.validate import validate_pb2 as _validate_pb2
from career.v1 import chat_pb2 as _chat_pb2
from career.v1 import common_pb2 as _common_pb2
from career.v1 import contact_pb2 as _contact_pb2
from career.v1 import jd_pb2 as _jd_pb2
from career.v1 import options_pb2 as _options_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class ReviewKind(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    REVIEW_KIND_UNSPECIFIED: _ClassVar[ReviewKind]
    REVIEW_KIND_NEGATIVE_FEEDBACK: _ClassVar[ReviewKind]
    REVIEW_KIND_NO_SUPPORT: _ClassVar[ReviewKind]
    REVIEW_KIND_ESCALATION: _ClassVar[ReviewKind]
    REVIEW_KIND_OUT_OF_SCOPE: _ClassVar[ReviewKind]

class ReviewStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    REVIEW_STATUS_UNSPECIFIED: _ClassVar[ReviewStatus]
    REVIEW_STATUS_OPEN: _ClassVar[ReviewStatus]
    REVIEW_STATUS_RESOLVED: _ClassVar[ReviewStatus]
    REVIEW_STATUS_CONVERTED_TO_QA: _ClassVar[ReviewStatus]
    REVIEW_STATUS_REPLIED: _ClassVar[ReviewStatus]

class JobKind(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    JOB_KIND_UNSPECIFIED: _ClassVar[JobKind]
    JOB_KIND_CONTENT_VALIDATE: _ClassVar[JobKind]
    JOB_KIND_CONTENT_INDEX: _ClassVar[JobKind]
    JOB_KIND_INGEST_CHANGED: _ClassVar[JobKind]
    JOB_KIND_INGEST_FULL: _ClassVar[JobKind]
    JOB_KIND_RESUME_BUILD: _ClassVar[JobKind]
    JOB_KIND_EVAL_QUICK: _ClassVar[JobKind]
    JOB_KIND_GITHUB_SYNC: _ClassVar[JobKind]
    JOB_KIND_CORPUS_REINDEX_PUBLIC: _ClassVar[JobKind]
    JOB_KIND_CORPUS_REINDEX_PRIVATE: _ClassVar[JobKind]
    JOB_KIND_EMBED_SWEEP: _ClassVar[JobKind]

class JobStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    JOB_STATUS_UNSPECIFIED: _ClassVar[JobStatus]
    JOB_STATUS_QUEUED: _ClassVar[JobStatus]
    JOB_STATUS_RUNNING: _ClassVar[JobStatus]
    JOB_STATUS_SUCCEEDED: _ClassVar[JobStatus]
    JOB_STATUS_FAILED: _ClassVar[JobStatus]

class SupportStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    SUPPORT_STATUS_UNSPECIFIED: _ClassVar[SupportStatus]
    SUPPORT_STATUS_OPEN: _ClassVar[SupportStatus]
    SUPPORT_STATUS_RESOLVED: _ClassVar[SupportStatus]

class GrantTTL(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    GRANT_TTL_UNSPECIFIED: _ClassVar[GrantTTL]
    GRANT_TTL_1D: _ClassVar[GrantTTL]
    GRANT_TTL_3D: _ClassVar[GrantTTL]
    GRANT_TTL_7D: _ClassVar[GrantTTL]
    GRANT_TTL_30D: _ClassVar[GrantTTL]
    GRANT_TTL_PERMANENT: _ClassVar[GrantTTL]

class ActivitySort(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    ACTIVITY_SORT_UNSPECIFIED: _ClassVar[ActivitySort]
    ACTIVITY_SORT_LAST_EVENT_DESC: _ClassVar[ActivitySort]
    ACTIVITY_SORT_SESSIONS_DESC: _ClassVar[ActivitySort]
    ACTIVITY_SORT_ACTIVE_TIME_DESC: _ClassVar[ActivitySort]
    ACTIVITY_SORT_ASK_ROGER_DESC: _ClassVar[ActivitySort]

class DecisionTestReportCopy(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    DECISION_TEST_REPORT_COPY_UNSPECIFIED: _ClassVar[DecisionTestReportCopy]
    DECISION_TEST_REPORT_COPY_PARTICIPANT: _ClassVar[DecisionTestReportCopy]
    DECISION_TEST_REPORT_COPY_OWNER: _ClassVar[DecisionTestReportCopy]
REVIEW_KIND_UNSPECIFIED: ReviewKind
REVIEW_KIND_NEGATIVE_FEEDBACK: ReviewKind
REVIEW_KIND_NO_SUPPORT: ReviewKind
REVIEW_KIND_ESCALATION: ReviewKind
REVIEW_KIND_OUT_OF_SCOPE: ReviewKind
REVIEW_STATUS_UNSPECIFIED: ReviewStatus
REVIEW_STATUS_OPEN: ReviewStatus
REVIEW_STATUS_RESOLVED: ReviewStatus
REVIEW_STATUS_CONVERTED_TO_QA: ReviewStatus
REVIEW_STATUS_REPLIED: ReviewStatus
JOB_KIND_UNSPECIFIED: JobKind
JOB_KIND_CONTENT_VALIDATE: JobKind
JOB_KIND_CONTENT_INDEX: JobKind
JOB_KIND_INGEST_CHANGED: JobKind
JOB_KIND_INGEST_FULL: JobKind
JOB_KIND_RESUME_BUILD: JobKind
JOB_KIND_EVAL_QUICK: JobKind
JOB_KIND_GITHUB_SYNC: JobKind
JOB_KIND_CORPUS_REINDEX_PUBLIC: JobKind
JOB_KIND_CORPUS_REINDEX_PRIVATE: JobKind
JOB_KIND_EMBED_SWEEP: JobKind
JOB_STATUS_UNSPECIFIED: JobStatus
JOB_STATUS_QUEUED: JobStatus
JOB_STATUS_RUNNING: JobStatus
JOB_STATUS_SUCCEEDED: JobStatus
JOB_STATUS_FAILED: JobStatus
SUPPORT_STATUS_UNSPECIFIED: SupportStatus
SUPPORT_STATUS_OPEN: SupportStatus
SUPPORT_STATUS_RESOLVED: SupportStatus
GRANT_TTL_UNSPECIFIED: GrantTTL
GRANT_TTL_1D: GrantTTL
GRANT_TTL_3D: GrantTTL
GRANT_TTL_7D: GrantTTL
GRANT_TTL_30D: GrantTTL
GRANT_TTL_PERMANENT: GrantTTL
ACTIVITY_SORT_UNSPECIFIED: ActivitySort
ACTIVITY_SORT_LAST_EVENT_DESC: ActivitySort
ACTIVITY_SORT_SESSIONS_DESC: ActivitySort
ACTIVITY_SORT_ACTIVE_TIME_DESC: ActivitySort
ACTIVITY_SORT_ASK_ROGER_DESC: ActivitySort
DECISION_TEST_REPORT_COPY_UNSPECIFIED: DecisionTestReportCopy
DECISION_TEST_REPORT_COPY_PARTICIPANT: DecisionTestReportCopy
DECISION_TEST_REPORT_COPY_OWNER: DecisionTestReportCopy

class MemberCounts(_message.Message):
    __slots__ = ("views", "downloads", "chat_messages", "escalations", "saved")
    VIEWS_FIELD_NUMBER: _ClassVar[int]
    DOWNLOADS_FIELD_NUMBER: _ClassVar[int]
    CHAT_MESSAGES_FIELD_NUMBER: _ClassVar[int]
    ESCALATIONS_FIELD_NUMBER: _ClassVar[int]
    SAVED_FIELD_NUMBER: _ClassVar[int]
    views: int
    downloads: int
    chat_messages: int
    escalations: int
    saved: int
    def __init__(self, views: _Optional[int] = ..., downloads: _Optional[int] = ..., chat_messages: _Optional[int] = ..., escalations: _Optional[int] = ..., saved: _Optional[int] = ...) -> None: ...

class MemberRecord(_message.Message):
    __slots__ = ("me", "counts", "first_seen_at", "note_count")
    ME_FIELD_NUMBER: _ClassVar[int]
    COUNTS_FIELD_NUMBER: _ClassVar[int]
    FIRST_SEEN_AT_FIELD_NUMBER: _ClassVar[int]
    NOTE_COUNT_FIELD_NUMBER: _ClassVar[int]
    me: _common_pb2.Me
    counts: MemberCounts
    first_seen_at: _timestamp_pb2.Timestamp
    note_count: int
    def __init__(self, me: _Optional[_Union[_common_pb2.Me, _Mapping]] = ..., counts: _Optional[_Union[MemberCounts, _Mapping]] = ..., first_seen_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., note_count: _Optional[int] = ...) -> None: ...

class ListMembersRequest(_message.Message):
    __slots__ = ("query", "status", "track_id", "sort", "page")
    class Sort(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
        __slots__ = ()
        SORT_UNSPECIFIED: _ClassVar[ListMembersRequest.Sort]
        SORT_NEWEST: _ClassVar[ListMembersRequest.Sort]
        SORT_MOST_ACTIVE: _ClassVar[ListMembersRequest.Sort]
        SORT_NAME: _ClassVar[ListMembersRequest.Sort]
    SORT_UNSPECIFIED: ListMembersRequest.Sort
    SORT_NEWEST: ListMembersRequest.Sort
    SORT_MOST_ACTIVE: ListMembersRequest.Sort
    SORT_NAME: ListMembersRequest.Sort
    QUERY_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    TRACK_ID_FIELD_NUMBER: _ClassVar[int]
    SORT_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    query: str
    status: _common_pb2.MemberStatus
    track_id: str
    sort: ListMembersRequest.Sort
    page: _common_pb2.PageRequest
    def __init__(self, query: _Optional[str] = ..., status: _Optional[_Union[_common_pb2.MemberStatus, str]] = ..., track_id: _Optional[str] = ..., sort: _Optional[_Union[ListMembersRequest.Sort, str]] = ..., page: _Optional[_Union[_common_pb2.PageRequest, _Mapping]] = ...) -> None: ...

class ListMembersResponse(_message.Message):
    __slots__ = ("members", "page")
    MEMBERS_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    members: _containers.RepeatedCompositeFieldContainer[MemberRecord]
    page: _common_pb2.PageResponse
    def __init__(self, members: _Optional[_Iterable[_Union[MemberRecord, _Mapping]]] = ..., page: _Optional[_Union[_common_pb2.PageResponse, _Mapping]] = ...) -> None: ...

class GetMemberRequest(_message.Message):
    __slots__ = ("member_id",)
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    def __init__(self, member_id: _Optional[str] = ...) -> None: ...

class AdminNote(_message.Message):
    __slots__ = ("id", "text", "created_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    text: str
    created_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., text: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class NotificationDelivery(_message.Message):
    __slots__ = ("id", "kind", "recipient", "provider", "triggered_by", "duration_ms", "ok", "error", "sent_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    RECIPIENT_FIELD_NUMBER: _ClassVar[int]
    PROVIDER_FIELD_NUMBER: _ClassVar[int]
    TRIGGERED_BY_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    OK_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    SENT_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    kind: str
    recipient: str
    provider: str
    triggered_by: str
    duration_ms: int
    ok: bool
    error: str
    sent_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., kind: _Optional[str] = ..., recipient: _Optional[str] = ..., provider: _Optional[str] = ..., triggered_by: _Optional[str] = ..., duration_ms: _Optional[int] = ..., ok: _Optional[bool] = ..., error: _Optional[str] = ..., sent_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class GetMemberResponse(_message.Message):
    __slots__ = ("member", "recent_activity", "conversations", "notes", "deliveries")
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    RECENT_ACTIVITY_FIELD_NUMBER: _ClassVar[int]
    CONVERSATIONS_FIELD_NUMBER: _ClassVar[int]
    NOTES_FIELD_NUMBER: _ClassVar[int]
    DELIVERIES_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    recent_activity: _containers.RepeatedCompositeFieldContainer[_common_pb2.ActivityEvent]
    conversations: _containers.RepeatedCompositeFieldContainer[_chat_pb2.Conversation]
    notes: _containers.RepeatedCompositeFieldContainer[AdminNote]
    deliveries: _containers.RepeatedCompositeFieldContainer[NotificationDelivery]
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ..., recent_activity: _Optional[_Iterable[_Union[_common_pb2.ActivityEvent, _Mapping]]] = ..., conversations: _Optional[_Iterable[_Union[_chat_pb2.Conversation, _Mapping]]] = ..., notes: _Optional[_Iterable[_Union[AdminNote, _Mapping]]] = ..., deliveries: _Optional[_Iterable[_Union[NotificationDelivery, _Mapping]]] = ...) -> None: ...

class ResendNotificationRequest(_message.Message):
    __slots__ = ("member_id", "kind")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    kind: str
    def __init__(self, member_id: _Optional[str] = ..., kind: _Optional[str] = ...) -> None: ...

class ResendNotificationResponse(_message.Message):
    __slots__ = ("delivery",)
    DELIVERY_FIELD_NUMBER: _ClassVar[int]
    delivery: NotificationDelivery
    def __init__(self, delivery: _Optional[_Union[NotificationDelivery, _Mapping]] = ...) -> None: ...

class AddMemberNoteRequest(_message.Message):
    __slots__ = ("member_id", "text")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    text: str
    def __init__(self, member_id: _Optional[str] = ..., text: _Optional[str] = ...) -> None: ...

class AddMemberNoteResponse(_message.Message):
    __slots__ = ("note",)
    NOTE_FIELD_NUMBER: _ClassVar[int]
    note: AdminNote
    def __init__(self, note: _Optional[_Union[AdminNote, _Mapping]] = ...) -> None: ...

class SetMemberStatusRequest(_message.Message):
    __slots__ = ("member_id", "status", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    status: _common_pb2.MemberStatus
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., status: _Optional[_Union[_common_pb2.MemberStatus, str]] = ..., reason: _Optional[str] = ...) -> None: ...

class SetMemberStatusResponse(_message.Message):
    __slots__ = ("member",)
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ...) -> None: ...

class GetReviewQueueRequest(_message.Message):
    __slots__ = ("kind", "status", "page")
    KIND_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    kind: ReviewKind
    status: ReviewStatus
    page: _common_pb2.PageRequest
    def __init__(self, kind: _Optional[_Union[ReviewKind, str]] = ..., status: _Optional[_Union[ReviewStatus, str]] = ..., page: _Optional[_Union[_common_pb2.PageRequest, _Mapping]] = ...) -> None: ...

class ReviewItem(_message.Message):
    __slots__ = ("id", "kind", "status", "member", "conversation_id", "message_id", "question", "answer_excerpt", "comment", "escalation_id", "created_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_ID_FIELD_NUMBER: _ClassVar[int]
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    ANSWER_EXCERPT_FIELD_NUMBER: _ClassVar[int]
    COMMENT_FIELD_NUMBER: _ClassVar[int]
    ESCALATION_ID_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    kind: ReviewKind
    status: ReviewStatus
    member: _common_pb2.Me
    conversation_id: str
    message_id: str
    question: str
    answer_excerpt: str
    comment: str
    escalation_id: str
    created_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., kind: _Optional[_Union[ReviewKind, str]] = ..., status: _Optional[_Union[ReviewStatus, str]] = ..., member: _Optional[_Union[_common_pb2.Me, _Mapping]] = ..., conversation_id: _Optional[str] = ..., message_id: _Optional[str] = ..., question: _Optional[str] = ..., answer_excerpt: _Optional[str] = ..., comment: _Optional[str] = ..., escalation_id: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class GetReviewQueueResponse(_message.Message):
    __slots__ = ("items", "page", "open_count")
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    OPEN_COUNT_FIELD_NUMBER: _ClassVar[int]
    items: _containers.RepeatedCompositeFieldContainer[ReviewItem]
    page: _common_pb2.PageResponse
    open_count: int
    def __init__(self, items: _Optional[_Iterable[_Union[ReviewItem, _Mapping]]] = ..., page: _Optional[_Union[_common_pb2.PageResponse, _Mapping]] = ..., open_count: _Optional[int] = ...) -> None: ...

class ResolveReviewItemRequest(_message.Message):
    __slots__ = ("review_item_id", "resolution", "note")
    REVIEW_ITEM_ID_FIELD_NUMBER: _ClassVar[int]
    RESOLUTION_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    review_item_id: str
    resolution: ReviewStatus
    note: str
    def __init__(self, review_item_id: _Optional[str] = ..., resolution: _Optional[_Union[ReviewStatus, str]] = ..., note: _Optional[str] = ...) -> None: ...

class ResolveReviewItemResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ReplyEscalationRequest(_message.Message):
    __slots__ = ("escalation_id", "text", "notify_member")
    ESCALATION_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    NOTIFY_MEMBER_FIELD_NUMBER: _ClassVar[int]
    escalation_id: str
    text: str
    notify_member: bool
    def __init__(self, escalation_id: _Optional[str] = ..., text: _Optional[str] = ..., notify_member: _Optional[bool] = ...) -> None: ...

class ReplyEscalationResponse(_message.Message):
    __slots__ = ("message",)
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    message: _chat_pb2.Message
    def __init__(self, message: _Optional[_Union[_chat_pb2.Message, _Mapping]] = ...) -> None: ...

class GetMemberConversationRequest(_message.Message):
    __slots__ = ("conversation_id",)
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    conversation_id: str
    def __init__(self, conversation_id: _Optional[str] = ...) -> None: ...

class GetMemberConversationResponse(_message.Message):
    __slots__ = ("member", "conversation", "messages")
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    CONVERSATION_FIELD_NUMBER: _ClassVar[int]
    MESSAGES_FIELD_NUMBER: _ClassVar[int]
    member: _common_pb2.Me
    conversation: _chat_pb2.Conversation
    messages: _containers.RepeatedCompositeFieldContainer[_chat_pb2.Message]
    def __init__(self, member: _Optional[_Union[_common_pb2.Me, _Mapping]] = ..., conversation: _Optional[_Union[_chat_pb2.Conversation, _Mapping]] = ..., messages: _Optional[_Iterable[_Union[_chat_pb2.Message, _Mapping]]] = ...) -> None: ...

class GetCorpusStatusRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetCorpusStatusResponse(_message.Message):
    __slots__ = ("documents", "chunks", "qa_entries", "documents_by_type", "private_documents", "last_ingest_at", "embedding_model", "embedding_dimensions", "persona_version")
    class DocumentsByTypeEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: int
        def __init__(self, key: _Optional[str] = ..., value: _Optional[int] = ...) -> None: ...
    DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_FIELD_NUMBER: _ClassVar[int]
    QA_ENTRIES_FIELD_NUMBER: _ClassVar[int]
    DOCUMENTS_BY_TYPE_FIELD_NUMBER: _ClassVar[int]
    PRIVATE_DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    LAST_INGEST_AT_FIELD_NUMBER: _ClassVar[int]
    EMBEDDING_MODEL_FIELD_NUMBER: _ClassVar[int]
    EMBEDDING_DIMENSIONS_FIELD_NUMBER: _ClassVar[int]
    PERSONA_VERSION_FIELD_NUMBER: _ClassVar[int]
    documents: int
    chunks: int
    qa_entries: int
    documents_by_type: _containers.ScalarMap[str, int]
    private_documents: int
    last_ingest_at: _timestamp_pb2.Timestamp
    embedding_model: str
    embedding_dimensions: int
    persona_version: str
    def __init__(self, documents: _Optional[int] = ..., chunks: _Optional[int] = ..., qa_entries: _Optional[int] = ..., documents_by_type: _Optional[_Mapping[str, int]] = ..., private_documents: _Optional[int] = ..., last_ingest_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., embedding_model: _Optional[str] = ..., embedding_dimensions: _Optional[int] = ..., persona_version: _Optional[str] = ...) -> None: ...

class TestRetrievalRequest(_message.Message):
    __slots__ = ("query", "top_k", "rerank")
    QUERY_FIELD_NUMBER: _ClassVar[int]
    TOP_K_FIELD_NUMBER: _ClassVar[int]
    RERANK_FIELD_NUMBER: _ClassVar[int]
    query: str
    top_k: int
    rerank: bool
    def __init__(self, query: _Optional[str] = ..., top_k: _Optional[int] = ..., rerank: _Optional[bool] = ...) -> None: ...

class RetrievalHit(_message.Message):
    __slots__ = ("chunk_id", "content_id", "title", "heading", "score", "text", "pre_rerank_rank")
    CHUNK_ID_FIELD_NUMBER: _ClassVar[int]
    CONTENT_ID_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    HEADING_FIELD_NUMBER: _ClassVar[int]
    SCORE_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    PRE_RERANK_RANK_FIELD_NUMBER: _ClassVar[int]
    chunk_id: str
    content_id: str
    title: str
    heading: str
    score: float
    text: str
    pre_rerank_rank: int
    def __init__(self, chunk_id: _Optional[str] = ..., content_id: _Optional[str] = ..., title: _Optional[str] = ..., heading: _Optional[str] = ..., score: _Optional[float] = ..., text: _Optional[str] = ..., pre_rerank_rank: _Optional[int] = ...) -> None: ...

class TestRetrievalResponse(_message.Message):
    __slots__ = ("hits", "qa_match", "qa_similarity", "latency_ms")
    HITS_FIELD_NUMBER: _ClassVar[int]
    QA_MATCH_FIELD_NUMBER: _ClassVar[int]
    QA_SIMILARITY_FIELD_NUMBER: _ClassVar[int]
    LATENCY_MS_FIELD_NUMBER: _ClassVar[int]
    hits: _containers.RepeatedCompositeFieldContainer[RetrievalHit]
    qa_match: _common_pb2.ContentSummary
    qa_similarity: float
    latency_ms: int
    def __init__(self, hits: _Optional[_Iterable[_Union[RetrievalHit, _Mapping]]] = ..., qa_match: _Optional[_Union[_common_pb2.ContentSummary, _Mapping]] = ..., qa_similarity: _Optional[float] = ..., latency_ms: _Optional[int] = ...) -> None: ...

class RunJobRequest(_message.Message):
    __slots__ = ("kind", "source_kind")
    KIND_FIELD_NUMBER: _ClassVar[int]
    SOURCE_KIND_FIELD_NUMBER: _ClassVar[int]
    kind: JobKind
    source_kind: str
    def __init__(self, kind: _Optional[_Union[JobKind, str]] = ..., source_kind: _Optional[str] = ...) -> None: ...

class RunJobResponse(_message.Message):
    __slots__ = ("job_id",)
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    def __init__(self, job_id: _Optional[str] = ...) -> None: ...

class GetJobRequest(_message.Message):
    __slots__ = ("job_id",)
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    def __init__(self, job_id: _Optional[str] = ...) -> None: ...

class GetJobResponse(_message.Message):
    __slots__ = ("job_id", "kind", "status", "progress_pct", "started_at", "finished_at", "summary")
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    PROGRESS_PCT_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    kind: JobKind
    status: JobStatus
    progress_pct: int
    started_at: _timestamp_pb2.Timestamp
    finished_at: _timestamp_pb2.Timestamp
    summary: str
    def __init__(self, job_id: _Optional[str] = ..., kind: _Optional[_Union[JobKind, str]] = ..., status: _Optional[_Union[JobStatus, str]] = ..., progress_pct: _Optional[int] = ..., started_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., finished_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., summary: _Optional[str] = ...) -> None: ...

class GetPersonaRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class PersonaVersion(_message.Message):
    __slots__ = ("version", "prompt_sha256", "style_notes", "active", "activated_at", "eval_pass_rate")
    VERSION_FIELD_NUMBER: _ClassVar[int]
    PROMPT_SHA256_FIELD_NUMBER: _ClassVar[int]
    STYLE_NOTES_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_FIELD_NUMBER: _ClassVar[int]
    ACTIVATED_AT_FIELD_NUMBER: _ClassVar[int]
    EVAL_PASS_RATE_FIELD_NUMBER: _ClassVar[int]
    version: str
    prompt_sha256: str
    style_notes: str
    active: bool
    activated_at: _timestamp_pb2.Timestamp
    eval_pass_rate: float
    def __init__(self, version: _Optional[str] = ..., prompt_sha256: _Optional[str] = ..., style_notes: _Optional[str] = ..., active: _Optional[bool] = ..., activated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., eval_pass_rate: _Optional[float] = ...) -> None: ...

class GetPersonaResponse(_message.Message):
    __slots__ = ("active", "history")
    ACTIVE_FIELD_NUMBER: _ClassVar[int]
    HISTORY_FIELD_NUMBER: _ClassVar[int]
    active: PersonaVersion
    history: _containers.RepeatedCompositeFieldContainer[PersonaVersion]
    def __init__(self, active: _Optional[_Union[PersonaVersion, _Mapping]] = ..., history: _Optional[_Iterable[_Union[PersonaVersion, _Mapping]]] = ...) -> None: ...

class GetAnalyticsRequest(_message.Message):
    __slots__ = ("to",)
    FROM_FIELD_NUMBER: _ClassVar[int]
    TO_FIELD_NUMBER: _ClassVar[int]
    to: _timestamp_pb2.Timestamp
    def __init__(self, to: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., **kwargs) -> None: ...

class DailyCount(_message.Message):
    __slots__ = ("day", "count")
    DAY_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    day: _timestamp_pb2.Timestamp
    count: int
    def __init__(self, day: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., count: _Optional[int] = ...) -> None: ...

class RankedContent(_message.Message):
    __slots__ = ("item", "count")
    ITEM_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    item: _common_pb2.ContentSummary
    count: int
    def __init__(self, item: _Optional[_Union[_common_pb2.ContentSummary, _Mapping]] = ..., count: _Optional[int] = ...) -> None: ...

class RankedQuestion(_message.Message):
    __slots__ = ("question", "count", "no_support_pct")
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    NO_SUPPORT_PCT_FIELD_NUMBER: _ClassVar[int]
    question: str
    count: int
    no_support_pct: float
    def __init__(self, question: _Optional[str] = ..., count: _Optional[int] = ..., no_support_pct: _Optional[float] = ...) -> None: ...

class AssistantUsage(_message.Message):
    __slots__ = ("messages", "conversations", "input_tokens", "output_tokens", "cost_usd", "budget_used_pct", "ratings_up", "ratings_down")
    MESSAGES_FIELD_NUMBER: _ClassVar[int]
    CONVERSATIONS_FIELD_NUMBER: _ClassVar[int]
    INPUT_TOKENS_FIELD_NUMBER: _ClassVar[int]
    OUTPUT_TOKENS_FIELD_NUMBER: _ClassVar[int]
    COST_USD_FIELD_NUMBER: _ClassVar[int]
    BUDGET_USED_PCT_FIELD_NUMBER: _ClassVar[int]
    RATINGS_UP_FIELD_NUMBER: _ClassVar[int]
    RATINGS_DOWN_FIELD_NUMBER: _ClassVar[int]
    messages: int
    conversations: int
    input_tokens: int
    output_tokens: int
    cost_usd: float
    budget_used_pct: float
    ratings_up: int
    ratings_down: int
    def __init__(self, messages: _Optional[int] = ..., conversations: _Optional[int] = ..., input_tokens: _Optional[int] = ..., output_tokens: _Optional[int] = ..., cost_usd: _Optional[float] = ..., budget_used_pct: _Optional[float] = ..., ratings_up: _Optional[int] = ..., ratings_down: _Optional[int] = ...) -> None: ...

class GetAnalyticsResponse(_message.Message):
    __slots__ = ("registrations", "verifications", "active_members", "questionnaires_completed", "top_content", "top_downloads", "top_questions", "assistant", "members_by_track")
    class MembersByTrackEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: int
        def __init__(self, key: _Optional[str] = ..., value: _Optional[int] = ...) -> None: ...
    REGISTRATIONS_FIELD_NUMBER: _ClassVar[int]
    VERIFICATIONS_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_MEMBERS_FIELD_NUMBER: _ClassVar[int]
    QUESTIONNAIRES_COMPLETED_FIELD_NUMBER: _ClassVar[int]
    TOP_CONTENT_FIELD_NUMBER: _ClassVar[int]
    TOP_DOWNLOADS_FIELD_NUMBER: _ClassVar[int]
    TOP_QUESTIONS_FIELD_NUMBER: _ClassVar[int]
    ASSISTANT_FIELD_NUMBER: _ClassVar[int]
    MEMBERS_BY_TRACK_FIELD_NUMBER: _ClassVar[int]
    registrations: _containers.RepeatedCompositeFieldContainer[DailyCount]
    verifications: _containers.RepeatedCompositeFieldContainer[DailyCount]
    active_members: _containers.RepeatedCompositeFieldContainer[DailyCount]
    questionnaires_completed: _containers.RepeatedCompositeFieldContainer[DailyCount]
    top_content: _containers.RepeatedCompositeFieldContainer[RankedContent]
    top_downloads: _containers.RepeatedCompositeFieldContainer[RankedContent]
    top_questions: _containers.RepeatedCompositeFieldContainer[RankedQuestion]
    assistant: AssistantUsage
    members_by_track: _containers.ScalarMap[str, int]
    def __init__(self, registrations: _Optional[_Iterable[_Union[DailyCount, _Mapping]]] = ..., verifications: _Optional[_Iterable[_Union[DailyCount, _Mapping]]] = ..., active_members: _Optional[_Iterable[_Union[DailyCount, _Mapping]]] = ..., questionnaires_completed: _Optional[_Iterable[_Union[DailyCount, _Mapping]]] = ..., top_content: _Optional[_Iterable[_Union[RankedContent, _Mapping]]] = ..., top_downloads: _Optional[_Iterable[_Union[RankedContent, _Mapping]]] = ..., top_questions: _Optional[_Iterable[_Union[RankedQuestion, _Mapping]]] = ..., assistant: _Optional[_Union[AssistantUsage, _Mapping]] = ..., members_by_track: _Optional[_Mapping[str, int]] = ...) -> None: ...

class GetAuditRequest(_message.Message):
    __slots__ = ("actor_id", "action_prefix", "to", "page", "service_token_id")
    ACTOR_ID_FIELD_NUMBER: _ClassVar[int]
    ACTION_PREFIX_FIELD_NUMBER: _ClassVar[int]
    FROM_FIELD_NUMBER: _ClassVar[int]
    TO_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    SERVICE_TOKEN_ID_FIELD_NUMBER: _ClassVar[int]
    actor_id: str
    action_prefix: str
    to: _timestamp_pb2.Timestamp
    page: _common_pb2.PageRequest
    service_token_id: str
    def __init__(self, actor_id: _Optional[str] = ..., action_prefix: _Optional[str] = ..., to: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., page: _Optional[_Union[_common_pb2.PageRequest, _Mapping]] = ..., service_token_id: _Optional[str] = ..., **kwargs) -> None: ...

class AuditEntry(_message.Message):
    __slots__ = ("id", "actor_id", "action", "target_type", "target_id", "payload_json", "occurred_at", "actor_name", "outcome", "actor_service_token", "actor_token_name")
    ID_FIELD_NUMBER: _ClassVar[int]
    ACTOR_ID_FIELD_NUMBER: _ClassVar[int]
    ACTION_FIELD_NUMBER: _ClassVar[int]
    TARGET_TYPE_FIELD_NUMBER: _ClassVar[int]
    TARGET_ID_FIELD_NUMBER: _ClassVar[int]
    PAYLOAD_JSON_FIELD_NUMBER: _ClassVar[int]
    OCCURRED_AT_FIELD_NUMBER: _ClassVar[int]
    ACTOR_NAME_FIELD_NUMBER: _ClassVar[int]
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    ACTOR_SERVICE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    ACTOR_TOKEN_NAME_FIELD_NUMBER: _ClassVar[int]
    id: str
    actor_id: str
    action: str
    target_type: str
    target_id: str
    payload_json: str
    occurred_at: _timestamp_pb2.Timestamp
    actor_name: str
    outcome: str
    actor_service_token: str
    actor_token_name: str
    def __init__(self, id: _Optional[str] = ..., actor_id: _Optional[str] = ..., action: _Optional[str] = ..., target_type: _Optional[str] = ..., target_id: _Optional[str] = ..., payload_json: _Optional[str] = ..., occurred_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., actor_name: _Optional[str] = ..., outcome: _Optional[str] = ..., actor_service_token: _Optional[str] = ..., actor_token_name: _Optional[str] = ...) -> None: ...

class GetAuditResponse(_message.Message):
    __slots__ = ("entries", "page")
    ENTRIES_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    entries: _containers.RepeatedCompositeFieldContainer[AuditEntry]
    page: _common_pb2.PageResponse
    def __init__(self, entries: _Optional[_Iterable[_Union[AuditEntry, _Mapping]]] = ..., page: _Optional[_Union[_common_pb2.PageResponse, _Mapping]] = ...) -> None: ...

class SupportMessage(_message.Message):
    __slots__ = ("id", "ticket_id", "category", "status", "subject", "body", "sender_name", "sender_email", "user_id", "created_at", "updated_at", "resolved_at", "hiring_role", "hiring_jd_url", "hiring_target_start", "dt_session_public_id", "pmw_respondent_id")
    ID_FIELD_NUMBER: _ClassVar[int]
    TICKET_ID_FIELD_NUMBER: _ClassVar[int]
    CATEGORY_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    SUBJECT_FIELD_NUMBER: _ClassVar[int]
    BODY_FIELD_NUMBER: _ClassVar[int]
    SENDER_NAME_FIELD_NUMBER: _ClassVar[int]
    SENDER_EMAIL_FIELD_NUMBER: _ClassVar[int]
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    RESOLVED_AT_FIELD_NUMBER: _ClassVar[int]
    HIRING_ROLE_FIELD_NUMBER: _ClassVar[int]
    HIRING_JD_URL_FIELD_NUMBER: _ClassVar[int]
    HIRING_TARGET_START_FIELD_NUMBER: _ClassVar[int]
    DT_SESSION_PUBLIC_ID_FIELD_NUMBER: _ClassVar[int]
    PMW_RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    ticket_id: str
    category: _contact_pb2.SupportCategory
    status: SupportStatus
    subject: str
    body: str
    sender_name: str
    sender_email: str
    user_id: str
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    resolved_at: _timestamp_pb2.Timestamp
    hiring_role: str
    hiring_jd_url: str
    hiring_target_start: str
    dt_session_public_id: str
    pmw_respondent_id: str
    def __init__(self, id: _Optional[str] = ..., ticket_id: _Optional[str] = ..., category: _Optional[_Union[_contact_pb2.SupportCategory, str]] = ..., status: _Optional[_Union[SupportStatus, str]] = ..., subject: _Optional[str] = ..., body: _Optional[str] = ..., sender_name: _Optional[str] = ..., sender_email: _Optional[str] = ..., user_id: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., resolved_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., hiring_role: _Optional[str] = ..., hiring_jd_url: _Optional[str] = ..., hiring_target_start: _Optional[str] = ..., dt_session_public_id: _Optional[str] = ..., pmw_respondent_id: _Optional[str] = ...) -> None: ...

class ListContactMessagesRequest(_message.Message):
    __slots__ = ("query", "status", "category", "page")
    QUERY_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    CATEGORY_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    query: str
    status: SupportStatus
    category: _contact_pb2.SupportCategory
    page: _common_pb2.PageRequest
    def __init__(self, query: _Optional[str] = ..., status: _Optional[_Union[SupportStatus, str]] = ..., category: _Optional[_Union[_contact_pb2.SupportCategory, str]] = ..., page: _Optional[_Union[_common_pb2.PageRequest, _Mapping]] = ...) -> None: ...

class ListContactMessagesResponse(_message.Message):
    __slots__ = ("messages", "page", "open_count", "resolved_count")
    MESSAGES_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    OPEN_COUNT_FIELD_NUMBER: _ClassVar[int]
    RESOLVED_COUNT_FIELD_NUMBER: _ClassVar[int]
    messages: _containers.RepeatedCompositeFieldContainer[SupportMessage]
    page: _common_pb2.PageResponse
    open_count: int
    resolved_count: int
    def __init__(self, messages: _Optional[_Iterable[_Union[SupportMessage, _Mapping]]] = ..., page: _Optional[_Union[_common_pb2.PageResponse, _Mapping]] = ..., open_count: _Optional[int] = ..., resolved_count: _Optional[int] = ...) -> None: ...

class ResolveContactMessageRequest(_message.Message):
    __slots__ = ("id", "status")
    ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    id: str
    status: SupportStatus
    def __init__(self, id: _Optional[str] = ..., status: _Optional[_Union[SupportStatus, str]] = ...) -> None: ...

class ResolveContactMessageResponse(_message.Message):
    __slots__ = ("message",)
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    message: SupportMessage
    def __init__(self, message: _Optional[_Union[SupportMessage, _Mapping]] = ...) -> None: ...

class ApproveRegistrationRequest(_message.Message):
    __slots__ = ("member_id", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., reason: _Optional[str] = ...) -> None: ...

class ApproveRegistrationResponse(_message.Message):
    __slots__ = ("member",)
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ...) -> None: ...

class DeclineRegistrationRequest(_message.Message):
    __slots__ = ("member_id", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., reason: _Optional[str] = ...) -> None: ...

class DeclineRegistrationResponse(_message.Message):
    __slots__ = ("member",)
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ...) -> None: ...

class ExtendAccessRequest(_message.Message):
    __slots__ = ("member_id", "extend_days", "new_expires_at", "permanent", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    EXTEND_DAYS_FIELD_NUMBER: _ClassVar[int]
    NEW_EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    PERMANENT_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    extend_days: int
    new_expires_at: _timestamp_pb2.Timestamp
    permanent: bool
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., extend_days: _Optional[int] = ..., new_expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., permanent: _Optional[bool] = ..., reason: _Optional[str] = ...) -> None: ...

class ExtendAccessResponse(_message.Message):
    __slots__ = ("member",)
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ...) -> None: ...

class DbColumn(_message.Message):
    __slots__ = ("name", "data_type", "nullable")
    NAME_FIELD_NUMBER: _ClassVar[int]
    DATA_TYPE_FIELD_NUMBER: _ClassVar[int]
    NULLABLE_FIELD_NUMBER: _ClassVar[int]
    name: str
    data_type: str
    nullable: bool
    def __init__(self, name: _Optional[str] = ..., data_type: _Optional[str] = ..., nullable: _Optional[bool] = ...) -> None: ...

class DbTable(_message.Message):
    __slots__ = ("name", "columns", "approx_row_count")
    NAME_FIELD_NUMBER: _ClassVar[int]
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    APPROX_ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    name: str
    columns: _containers.RepeatedCompositeFieldContainer[DbColumn]
    approx_row_count: int
    def __init__(self, name: _Optional[str] = ..., columns: _Optional[_Iterable[_Union[DbColumn, _Mapping]]] = ..., approx_row_count: _Optional[int] = ...) -> None: ...

class ListDbTablesRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListDbTablesResponse(_message.Message):
    __slots__ = ("tables",)
    TABLES_FIELD_NUMBER: _ClassVar[int]
    tables: _containers.RepeatedCompositeFieldContainer[DbTable]
    def __init__(self, tables: _Optional[_Iterable[_Union[DbTable, _Mapping]]] = ...) -> None: ...

class RunDbQueryRequest(_message.Message):
    __slots__ = ("sql", "timeout_ms", "sort")
    SQL_FIELD_NUMBER: _ClassVar[int]
    TIMEOUT_MS_FIELD_NUMBER: _ClassVar[int]
    SORT_FIELD_NUMBER: _ClassVar[int]
    sql: str
    timeout_ms: int
    sort: str
    def __init__(self, sql: _Optional[str] = ..., timeout_ms: _Optional[int] = ..., sort: _Optional[str] = ...) -> None: ...

class DbRow(_message.Message):
    __slots__ = ("cells", "null_mask")
    CELLS_FIELD_NUMBER: _ClassVar[int]
    NULL_MASK_FIELD_NUMBER: _ClassVar[int]
    cells: _containers.RepeatedScalarFieldContainer[str]
    null_mask: int
    def __init__(self, cells: _Optional[_Iterable[str]] = ..., null_mask: _Optional[int] = ...) -> None: ...

class RunDbQueryResponse(_message.Message):
    __slots__ = ("columns", "column_types", "rows", "truncated", "row_count", "elapsed_ms")
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    COLUMN_TYPES_FIELD_NUMBER: _ClassVar[int]
    ROWS_FIELD_NUMBER: _ClassVar[int]
    TRUNCATED_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    ELAPSED_MS_FIELD_NUMBER: _ClassVar[int]
    columns: _containers.RepeatedScalarFieldContainer[str]
    column_types: _containers.RepeatedScalarFieldContainer[str]
    rows: _containers.RepeatedCompositeFieldContainer[DbRow]
    truncated: bool
    row_count: int
    elapsed_ms: int
    def __init__(self, columns: _Optional[_Iterable[str]] = ..., column_types: _Optional[_Iterable[str]] = ..., rows: _Optional[_Iterable[_Union[DbRow, _Mapping]]] = ..., truncated: _Optional[bool] = ..., row_count: _Optional[int] = ..., elapsed_ms: _Optional[int] = ...) -> None: ...

class AccessGrant(_message.Message):
    __slots__ = ("id", "email", "default_ttl", "notes", "entry_expires_at", "created_by", "created_at", "updated_at", "pilot")
    ID_FIELD_NUMBER: _ClassVar[int]
    EMAIL_FIELD_NUMBER: _ClassVar[int]
    DEFAULT_TTL_FIELD_NUMBER: _ClassVar[int]
    NOTES_FIELD_NUMBER: _ClassVar[int]
    ENTRY_EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    CREATED_BY_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    PILOT_FIELD_NUMBER: _ClassVar[int]
    id: str
    email: str
    default_ttl: GrantTTL
    notes: str
    entry_expires_at: _timestamp_pb2.Timestamp
    created_by: str
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    pilot: bool
    def __init__(self, id: _Optional[str] = ..., email: _Optional[str] = ..., default_ttl: _Optional[_Union[GrantTTL, str]] = ..., notes: _Optional[str] = ..., entry_expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., created_by: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., pilot: _Optional[bool] = ...) -> None: ...

class ListAccessGrantsRequest(_message.Message):
    __slots__ = ("query",)
    QUERY_FIELD_NUMBER: _ClassVar[int]
    query: str
    def __init__(self, query: _Optional[str] = ...) -> None: ...

class ListAccessGrantsResponse(_message.Message):
    __slots__ = ("grants", "active_count", "expired_count")
    GRANTS_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_COUNT_FIELD_NUMBER: _ClassVar[int]
    EXPIRED_COUNT_FIELD_NUMBER: _ClassVar[int]
    grants: _containers.RepeatedCompositeFieldContainer[AccessGrant]
    active_count: int
    expired_count: int
    def __init__(self, grants: _Optional[_Iterable[_Union[AccessGrant, _Mapping]]] = ..., active_count: _Optional[int] = ..., expired_count: _Optional[int] = ...) -> None: ...

class UpsertAccessGrantRequest(_message.Message):
    __slots__ = ("email", "default_ttl", "notes", "entry_expires_at", "pilot")
    EMAIL_FIELD_NUMBER: _ClassVar[int]
    DEFAULT_TTL_FIELD_NUMBER: _ClassVar[int]
    NOTES_FIELD_NUMBER: _ClassVar[int]
    ENTRY_EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    PILOT_FIELD_NUMBER: _ClassVar[int]
    email: str
    default_ttl: GrantTTL
    notes: str
    entry_expires_at: _timestamp_pb2.Timestamp
    pilot: bool
    def __init__(self, email: _Optional[str] = ..., default_ttl: _Optional[_Union[GrantTTL, str]] = ..., notes: _Optional[str] = ..., entry_expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., pilot: _Optional[bool] = ...) -> None: ...

class UpsertAccessGrantResponse(_message.Message):
    __slots__ = ("grant", "created")
    GRANT_FIELD_NUMBER: _ClassVar[int]
    CREATED_FIELD_NUMBER: _ClassVar[int]
    grant: AccessGrant
    created: bool
    def __init__(self, grant: _Optional[_Union[AccessGrant, _Mapping]] = ..., created: _Optional[bool] = ...) -> None: ...

class DeleteAccessGrantRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class DeleteAccessGrantResponse(_message.Message):
    __slots__ = ("pilot_closed_member_id",)
    PILOT_CLOSED_MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    pilot_closed_member_id: str
    def __init__(self, pilot_closed_member_id: _Optional[str] = ...) -> None: ...

class SavedQuery(_message.Message):
    __slots__ = ("id", "name", "sql", "created_at", "updated_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    SQL_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    name: str
    sql: str
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., name: _Optional[str] = ..., sql: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ListSavedQueriesRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListSavedQueriesResponse(_message.Message):
    __slots__ = ("queries",)
    QUERIES_FIELD_NUMBER: _ClassVar[int]
    queries: _containers.RepeatedCompositeFieldContainer[SavedQuery]
    def __init__(self, queries: _Optional[_Iterable[_Union[SavedQuery, _Mapping]]] = ...) -> None: ...

class UpsertSavedQueryRequest(_message.Message):
    __slots__ = ("name", "sql")
    NAME_FIELD_NUMBER: _ClassVar[int]
    SQL_FIELD_NUMBER: _ClassVar[int]
    name: str
    sql: str
    def __init__(self, name: _Optional[str] = ..., sql: _Optional[str] = ...) -> None: ...

class UpsertSavedQueryResponse(_message.Message):
    __slots__ = ("query", "created")
    QUERY_FIELD_NUMBER: _ClassVar[int]
    CREATED_FIELD_NUMBER: _ClassVar[int]
    query: SavedQuery
    created: bool
    def __init__(self, query: _Optional[_Union[SavedQuery, _Mapping]] = ..., created: _Optional[bool] = ...) -> None: ...

class DeleteSavedQueryRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class DeleteSavedQueryResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class MemberActivitySummary(_message.Message):
    __slots__ = ("user_id", "name", "email", "status", "total_sessions", "total_active_secs", "ask_roger_count", "total_events", "last_kind", "last_event_at")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    EMAIL_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_SESSIONS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_ACTIVE_SECS_FIELD_NUMBER: _ClassVar[int]
    ASK_ROGER_COUNT_FIELD_NUMBER: _ClassVar[int]
    TOTAL_EVENTS_FIELD_NUMBER: _ClassVar[int]
    LAST_KIND_FIELD_NUMBER: _ClassVar[int]
    LAST_EVENT_AT_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    name: str
    email: str
    status: _common_pb2.MemberStatus
    total_sessions: int
    total_active_secs: int
    ask_roger_count: int
    total_events: int
    last_kind: str
    last_event_at: _timestamp_pb2.Timestamp
    def __init__(self, user_id: _Optional[str] = ..., name: _Optional[str] = ..., email: _Optional[str] = ..., status: _Optional[_Union[_common_pb2.MemberStatus, str]] = ..., total_sessions: _Optional[int] = ..., total_active_secs: _Optional[int] = ..., ask_roger_count: _Optional[int] = ..., total_events: _Optional[int] = ..., last_kind: _Optional[str] = ..., last_event_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ListMemberActivityRequest(_message.Message):
    __slots__ = ("sort",)
    SORT_FIELD_NUMBER: _ClassVar[int]
    sort: ActivitySort
    def __init__(self, sort: _Optional[_Union[ActivitySort, str]] = ...) -> None: ...

class ListMemberActivityResponse(_message.Message):
    __slots__ = ("members",)
    MEMBERS_FIELD_NUMBER: _ClassVar[int]
    members: _containers.RepeatedCompositeFieldContainer[MemberActivitySummary]
    def __init__(self, members: _Optional[_Iterable[_Union[MemberActivitySummary, _Mapping]]] = ...) -> None: ...

class IngestCorpusTextRequest(_message.Message):
    __slots__ = ("source_kind", "source_path", "title", "body", "visibility")
    SOURCE_KIND_FIELD_NUMBER: _ClassVar[int]
    SOURCE_PATH_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    BODY_FIELD_NUMBER: _ClassVar[int]
    VISIBILITY_FIELD_NUMBER: _ClassVar[int]
    source_kind: str
    source_path: str
    title: str
    body: str
    visibility: str
    def __init__(self, source_kind: _Optional[str] = ..., source_path: _Optional[str] = ..., title: _Optional[str] = ..., body: _Optional[str] = ..., visibility: _Optional[str] = ...) -> None: ...

class IngestCorpusTextResponse(_message.Message):
    __slots__ = ("document_id", "chunks_inserted", "chunks_embedded", "skipped", "chunker_name", "embedder_model")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_INSERTED_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_EMBEDDED_FIELD_NUMBER: _ClassVar[int]
    SKIPPED_FIELD_NUMBER: _ClassVar[int]
    CHUNKER_NAME_FIELD_NUMBER: _ClassVar[int]
    EMBEDDER_MODEL_FIELD_NUMBER: _ClassVar[int]
    document_id: str
    chunks_inserted: int
    chunks_embedded: int
    skipped: bool
    chunker_name: str
    embedder_model: str
    def __init__(self, document_id: _Optional[str] = ..., chunks_inserted: _Optional[int] = ..., chunks_embedded: _Optional[int] = ..., skipped: _Optional[bool] = ..., chunker_name: _Optional[str] = ..., embedder_model: _Optional[str] = ...) -> None: ...

class ListCorpusDocumentsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class CorpusDocumentRow(_message.Message):
    __slots__ = ("id", "source_kind", "source_path", "title", "chunk_count", "embedded_count", "ingested_at", "updated_at", "visibility")
    ID_FIELD_NUMBER: _ClassVar[int]
    SOURCE_KIND_FIELD_NUMBER: _ClassVar[int]
    SOURCE_PATH_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    CHUNK_COUNT_FIELD_NUMBER: _ClassVar[int]
    EMBEDDED_COUNT_FIELD_NUMBER: _ClassVar[int]
    INGESTED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    VISIBILITY_FIELD_NUMBER: _ClassVar[int]
    id: str
    source_kind: str
    source_path: str
    title: str
    chunk_count: int
    embedded_count: int
    ingested_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    visibility: str
    def __init__(self, id: _Optional[str] = ..., source_kind: _Optional[str] = ..., source_path: _Optional[str] = ..., title: _Optional[str] = ..., chunk_count: _Optional[int] = ..., embedded_count: _Optional[int] = ..., ingested_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., visibility: _Optional[str] = ...) -> None: ...

class ListCorpusDocumentsResponse(_message.Message):
    __slots__ = ("documents", "total_documents", "total_chunks", "total_embedded", "total_public", "total_corpus_only", "embedder_counts")
    DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_EMBEDDED_FIELD_NUMBER: _ClassVar[int]
    TOTAL_PUBLIC_FIELD_NUMBER: _ClassVar[int]
    TOTAL_CORPUS_ONLY_FIELD_NUMBER: _ClassVar[int]
    EMBEDDER_COUNTS_FIELD_NUMBER: _ClassVar[int]
    documents: _containers.RepeatedCompositeFieldContainer[CorpusDocumentRow]
    total_documents: int
    total_chunks: int
    total_embedded: int
    total_public: int
    total_corpus_only: int
    embedder_counts: _containers.RepeatedCompositeFieldContainer[EmbedderCount]
    def __init__(self, documents: _Optional[_Iterable[_Union[CorpusDocumentRow, _Mapping]]] = ..., total_documents: _Optional[int] = ..., total_chunks: _Optional[int] = ..., total_embedded: _Optional[int] = ..., total_public: _Optional[int] = ..., total_corpus_only: _Optional[int] = ..., embedder_counts: _Optional[_Iterable[_Union[EmbedderCount, _Mapping]]] = ...) -> None: ...

class EmbedderCount(_message.Message):
    __slots__ = ("model", "count")
    MODEL_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    model: str
    count: int
    def __init__(self, model: _Optional[str] = ..., count: _Optional[int] = ...) -> None: ...

class SweepCorpusEmbeddingsRequest(_message.Message):
    __slots__ = ("max_chunks",)
    MAX_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    max_chunks: int
    def __init__(self, max_chunks: _Optional[int] = ...) -> None: ...

class SweepCorpusEmbeddingsResponse(_message.Message):
    __slots__ = ("model", "considered", "embedded", "failed", "remaining")
    MODEL_FIELD_NUMBER: _ClassVar[int]
    CONSIDERED_FIELD_NUMBER: _ClassVar[int]
    EMBEDDED_FIELD_NUMBER: _ClassVar[int]
    FAILED_FIELD_NUMBER: _ClassVar[int]
    REMAINING_FIELD_NUMBER: _ClassVar[int]
    model: str
    considered: int
    embedded: int
    failed: int
    remaining: int
    def __init__(self, model: _Optional[str] = ..., considered: _Optional[int] = ..., embedded: _Optional[int] = ..., failed: _Optional[int] = ..., remaining: _Optional[int] = ...) -> None: ...

class GetJdSubmissionRequest(_message.Message):
    __slots__ = ("submission_id",)
    SUBMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    submission_id: str
    def __init__(self, submission_id: _Optional[str] = ...) -> None: ...

class GetJdSubmissionResponse(_message.Message):
    __slots__ = ("row", "jd_text", "assessment_json", "resume_markdown", "llm_model", "prompt_id", "prompt_version", "download_url", "runs", "outcome", "feedback")
    ROW_FIELD_NUMBER: _ClassVar[int]
    JD_TEXT_FIELD_NUMBER: _ClassVar[int]
    ASSESSMENT_JSON_FIELD_NUMBER: _ClassVar[int]
    RESUME_MARKDOWN_FIELD_NUMBER: _ClassVar[int]
    LLM_MODEL_FIELD_NUMBER: _ClassVar[int]
    PROMPT_ID_FIELD_NUMBER: _ClassVar[int]
    PROMPT_VERSION_FIELD_NUMBER: _ClassVar[int]
    DOWNLOAD_URL_FIELD_NUMBER: _ClassVar[int]
    RUNS_FIELD_NUMBER: _ClassVar[int]
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    FEEDBACK_FIELD_NUMBER: _ClassVar[int]
    row: JdSubmissionRow
    jd_text: str
    assessment_json: str
    resume_markdown: str
    llm_model: str
    prompt_id: str
    prompt_version: int
    download_url: str
    runs: _containers.RepeatedCompositeFieldContainer[JdRun]
    outcome: JdOutcome
    feedback: _containers.RepeatedCompositeFieldContainer[JdFeedback]
    def __init__(self, row: _Optional[_Union[JdSubmissionRow, _Mapping]] = ..., jd_text: _Optional[str] = ..., assessment_json: _Optional[str] = ..., resume_markdown: _Optional[str] = ..., llm_model: _Optional[str] = ..., prompt_id: _Optional[str] = ..., prompt_version: _Optional[int] = ..., download_url: _Optional[str] = ..., runs: _Optional[_Iterable[_Union[JdRun, _Mapping]]] = ..., outcome: _Optional[_Union[JdOutcome, _Mapping]] = ..., feedback: _Optional[_Iterable[_Union[JdFeedback, _Mapping]]] = ...) -> None: ...

class JdOutcome(_message.Message):
    __slots__ = ("status", "decided_on", "note", "updated_at")
    STATUS_FIELD_NUMBER: _ClassVar[int]
    DECIDED_ON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    status: str
    decided_on: str
    note: str
    updated_at: _timestamp_pb2.Timestamp
    def __init__(self, status: _Optional[str] = ..., decided_on: _Optional[str] = ..., note: _Optional[str] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class JdFeedback(_message.Message):
    __slots__ = ("run_id", "source", "target", "rating", "note", "created_at")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    SOURCE_FIELD_NUMBER: _ClassVar[int]
    TARGET_FIELD_NUMBER: _ClassVar[int]
    RATING_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    source: str
    target: str
    rating: str
    note: str
    created_at: _timestamp_pb2.Timestamp
    def __init__(self, run_id: _Optional[str] = ..., source: _Optional[str] = ..., target: _Optional[str] = ..., rating: _Optional[str] = ..., note: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class SetJdOutcomeRequest(_message.Message):
    __slots__ = ("submission_id", "status", "decided_on", "note")
    SUBMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    DECIDED_ON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    submission_id: str
    status: str
    decided_on: str
    note: str
    def __init__(self, submission_id: _Optional[str] = ..., status: _Optional[str] = ..., decided_on: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class SetJdOutcomeResponse(_message.Message):
    __slots__ = ("outcome",)
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    outcome: JdOutcome
    def __init__(self, outcome: _Optional[_Union[JdOutcome, _Mapping]] = ...) -> None: ...

class RecordJdFeedbackRequest(_message.Message):
    __slots__ = ("submission_id", "run_id", "target", "rating", "note")
    SUBMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    TARGET_FIELD_NUMBER: _ClassVar[int]
    RATING_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    submission_id: str
    run_id: str
    target: str
    rating: str
    note: str
    def __init__(self, submission_id: _Optional[str] = ..., run_id: _Optional[str] = ..., target: _Optional[str] = ..., rating: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class RecordJdFeedbackResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GoldenPosting(_message.Message):
    __slots__ = ("id", "name", "jd_text", "role_hint", "employer_hint", "expected_gate", "expected_band", "note", "active", "selection", "source", "last_score", "last_passed", "last_eval_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    JD_TEXT_FIELD_NUMBER: _ClassVar[int]
    ROLE_HINT_FIELD_NUMBER: _ClassVar[int]
    EMPLOYER_HINT_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_GATE_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_BAND_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_FIELD_NUMBER: _ClassVar[int]
    SELECTION_FIELD_NUMBER: _ClassVar[int]
    SOURCE_FIELD_NUMBER: _ClassVar[int]
    LAST_SCORE_FIELD_NUMBER: _ClassVar[int]
    LAST_PASSED_FIELD_NUMBER: _ClassVar[int]
    LAST_EVAL_AT_FIELD_NUMBER: _ClassVar[int]
    id: int
    name: str
    jd_text: str
    role_hint: str
    employer_hint: str
    expected_gate: str
    expected_band: str
    note: str
    active: bool
    selection: str
    source: str
    last_score: float
    last_passed: bool
    last_eval_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[int] = ..., name: _Optional[str] = ..., jd_text: _Optional[str] = ..., role_hint: _Optional[str] = ..., employer_hint: _Optional[str] = ..., expected_gate: _Optional[str] = ..., expected_band: _Optional[str] = ..., note: _Optional[str] = ..., active: _Optional[bool] = ..., selection: _Optional[str] = ..., source: _Optional[str] = ..., last_score: _Optional[float] = ..., last_passed: _Optional[bool] = ..., last_eval_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ListGoldenPostingsRequest(_message.Message):
    __slots__ = ("active_only",)
    ACTIVE_ONLY_FIELD_NUMBER: _ClassVar[int]
    active_only: bool
    def __init__(self, active_only: _Optional[bool] = ...) -> None: ...

class ListGoldenPostingsResponse(_message.Message):
    __slots__ = ("postings",)
    POSTINGS_FIELD_NUMBER: _ClassVar[int]
    postings: _containers.RepeatedCompositeFieldContainer[GoldenPosting]
    def __init__(self, postings: _Optional[_Iterable[_Union[GoldenPosting, _Mapping]]] = ...) -> None: ...

class UpsertGoldenPostingRequest(_message.Message):
    __slots__ = ("name", "jd_text", "role_hint", "employer_hint", "expected_gate", "selection", "source", "expected_band", "note")
    NAME_FIELD_NUMBER: _ClassVar[int]
    JD_TEXT_FIELD_NUMBER: _ClassVar[int]
    ROLE_HINT_FIELD_NUMBER: _ClassVar[int]
    EMPLOYER_HINT_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_GATE_FIELD_NUMBER: _ClassVar[int]
    SELECTION_FIELD_NUMBER: _ClassVar[int]
    SOURCE_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_BAND_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    name: str
    jd_text: str
    role_hint: str
    employer_hint: str
    expected_gate: str
    selection: str
    source: str
    expected_band: str
    note: str
    def __init__(self, name: _Optional[str] = ..., jd_text: _Optional[str] = ..., role_hint: _Optional[str] = ..., employer_hint: _Optional[str] = ..., expected_gate: _Optional[str] = ..., selection: _Optional[str] = ..., source: _Optional[str] = ..., expected_band: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class UpsertGoldenPostingResponse(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: int
    def __init__(self, id: _Optional[int] = ...) -> None: ...

class SetGoldenActiveRequest(_message.Message):
    __slots__ = ("id", "active")
    ID_FIELD_NUMBER: _ClassVar[int]
    ACTIVE_FIELD_NUMBER: _ClassVar[int]
    id: int
    active: bool
    def __init__(self, id: _Optional[int] = ..., active: _Optional[bool] = ...) -> None: ...

class SetGoldenActiveResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class LabelGoldenPostingRequest(_message.Message):
    __slots__ = ("id", "expected_gate", "note")
    ID_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_GATE_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    id: int
    expected_gate: str
    note: str
    def __init__(self, id: _Optional[int] = ..., expected_gate: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class LabelGoldenPostingResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class EvalRun(_message.Message):
    __slots__ = ("id", "eval_id", "status", "note", "app_commit", "host", "model", "num_ctx", "embedder_model", "prompts_json", "corpus_fingerprint", "threshold", "total", "scored", "gate_correct", "order_violations", "margin", "errors", "started_at", "finished_at", "items", "corpus_documents")
    ID_FIELD_NUMBER: _ClassVar[int]
    EVAL_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    APP_COMMIT_FIELD_NUMBER: _ClassVar[int]
    HOST_FIELD_NUMBER: _ClassVar[int]
    MODEL_FIELD_NUMBER: _ClassVar[int]
    NUM_CTX_FIELD_NUMBER: _ClassVar[int]
    EMBEDDER_MODEL_FIELD_NUMBER: _ClassVar[int]
    PROMPTS_JSON_FIELD_NUMBER: _ClassVar[int]
    CORPUS_FINGERPRINT_FIELD_NUMBER: _ClassVar[int]
    THRESHOLD_FIELD_NUMBER: _ClassVar[int]
    TOTAL_FIELD_NUMBER: _ClassVar[int]
    SCORED_FIELD_NUMBER: _ClassVar[int]
    GATE_CORRECT_FIELD_NUMBER: _ClassVar[int]
    ORDER_VIOLATIONS_FIELD_NUMBER: _ClassVar[int]
    MARGIN_FIELD_NUMBER: _ClassVar[int]
    ERRORS_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    CORPUS_DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    id: int
    eval_id: str
    status: str
    note: str
    app_commit: str
    host: str
    model: str
    num_ctx: int
    embedder_model: str
    prompts_json: str
    corpus_fingerprint: str
    threshold: float
    total: int
    scored: int
    gate_correct: int
    order_violations: int
    margin: float
    errors: int
    started_at: _timestamp_pb2.Timestamp
    finished_at: _timestamp_pb2.Timestamp
    items: _containers.RepeatedCompositeFieldContainer[EvalItem]
    corpus_documents: _containers.RepeatedCompositeFieldContainer[EvalCorpusDoc]
    def __init__(self, id: _Optional[int] = ..., eval_id: _Optional[str] = ..., status: _Optional[str] = ..., note: _Optional[str] = ..., app_commit: _Optional[str] = ..., host: _Optional[str] = ..., model: _Optional[str] = ..., num_ctx: _Optional[int] = ..., embedder_model: _Optional[str] = ..., prompts_json: _Optional[str] = ..., corpus_fingerprint: _Optional[str] = ..., threshold: _Optional[float] = ..., total: _Optional[int] = ..., scored: _Optional[int] = ..., gate_correct: _Optional[int] = ..., order_violations: _Optional[int] = ..., margin: _Optional[float] = ..., errors: _Optional[int] = ..., started_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., finished_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., items: _Optional[_Iterable[_Union[EvalItem, _Mapping]]] = ..., corpus_documents: _Optional[_Iterable[_Union[EvalCorpusDoc, _Mapping]]] = ...) -> None: ...

class EvalCorpusDoc(_message.Message):
    __slots__ = ("document_id", "title", "source_kind", "visibility", "chunk_count", "content_hash")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    SOURCE_KIND_FIELD_NUMBER: _ClassVar[int]
    VISIBILITY_FIELD_NUMBER: _ClassVar[int]
    CHUNK_COUNT_FIELD_NUMBER: _ClassVar[int]
    CONTENT_HASH_FIELD_NUMBER: _ClassVar[int]
    document_id: int
    title: str
    source_kind: str
    visibility: str
    chunk_count: int
    content_hash: str
    def __init__(self, document_id: _Optional[int] = ..., title: _Optional[str] = ..., source_kind: _Optional[str] = ..., visibility: _Optional[str] = ..., chunk_count: _Optional[int] = ..., content_hash: _Optional[str] = ...) -> None: ...

class EvalItem(_message.Message):
    __slots__ = ("golden_id", "golden_name", "expected_gate", "run_id", "submission_id", "match_score", "fit", "gate_side", "passed", "error")
    GOLDEN_ID_FIELD_NUMBER: _ClassVar[int]
    GOLDEN_NAME_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_GATE_FIELD_NUMBER: _ClassVar[int]
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    SUBMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    MATCH_SCORE_FIELD_NUMBER: _ClassVar[int]
    FIT_FIELD_NUMBER: _ClassVar[int]
    GATE_SIDE_FIELD_NUMBER: _ClassVar[int]
    PASSED_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    golden_id: int
    golden_name: str
    expected_gate: str
    run_id: str
    submission_id: int
    match_score: float
    fit: str
    gate_side: str
    passed: bool
    error: str
    def __init__(self, golden_id: _Optional[int] = ..., golden_name: _Optional[str] = ..., expected_gate: _Optional[str] = ..., run_id: _Optional[str] = ..., submission_id: _Optional[int] = ..., match_score: _Optional[float] = ..., fit: _Optional[str] = ..., gate_side: _Optional[str] = ..., passed: _Optional[bool] = ..., error: _Optional[str] = ...) -> None: ...

class ListEvalRunsRequest(_message.Message):
    __slots__ = ("limit",)
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    limit: int
    def __init__(self, limit: _Optional[int] = ...) -> None: ...

class ListEvalRunsResponse(_message.Message):
    __slots__ = ("runs",)
    RUNS_FIELD_NUMBER: _ClassVar[int]
    runs: _containers.RepeatedCompositeFieldContainer[EvalRun]
    def __init__(self, runs: _Optional[_Iterable[_Union[EvalRun, _Mapping]]] = ...) -> None: ...

class GetEvalRunRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: int
    def __init__(self, id: _Optional[int] = ...) -> None: ...

class GetEvalRunResponse(_message.Message):
    __slots__ = ("run",)
    RUN_FIELD_NUMBER: _ClassVar[int]
    run: EvalRun
    def __init__(self, run: _Optional[_Union[EvalRun, _Mapping]] = ...) -> None: ...

class GetMetricsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetGateRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetGateResponse(_message.Message):
    __slots__ = ("rows",)
    ROWS_FIELD_NUMBER: _ClassVar[int]
    rows: _containers.RepeatedCompositeFieldContainer[GateRow]
    def __init__(self, rows: _Optional[_Iterable[_Union[GateRow, _Mapping]]] = ...) -> None: ...

class GateRow(_message.Message):
    __slots__ = ("criterion", "value", "target", "as_of", "detail", "gated")
    CRITERION_FIELD_NUMBER: _ClassVar[int]
    PASS_FIELD_NUMBER: _ClassVar[int]
    VALUE_FIELD_NUMBER: _ClassVar[int]
    TARGET_FIELD_NUMBER: _ClassVar[int]
    AS_OF_FIELD_NUMBER: _ClassVar[int]
    DETAIL_FIELD_NUMBER: _ClassVar[int]
    GATED_FIELD_NUMBER: _ClassVar[int]
    criterion: str
    value: str
    target: str
    as_of: _timestamp_pb2.Timestamp
    detail: str
    gated: bool
    def __init__(self, criterion: _Optional[str] = ..., value: _Optional[str] = ..., target: _Optional[str] = ..., as_of: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., detail: _Optional[str] = ..., gated: _Optional[bool] = ..., **kwargs) -> None: ...

class OutcomeByFit(_message.Message):
    __slots__ = ("fit", "outcome", "submissions")
    FIT_FIELD_NUMBER: _ClassVar[int]
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    SUBMISSIONS_FIELD_NUMBER: _ClassVar[int]
    fit: str
    outcome: str
    submissions: int
    def __init__(self, fit: _Optional[str] = ..., outcome: _Optional[str] = ..., submissions: _Optional[int] = ...) -> None: ...

class GetMetricsResponse(_message.Message):
    __slots__ = ("recent_runs", "recent_completed", "recent_failed", "recent_stuck", "reviewed", "agreed", "agreement_pct", "soft_disagreements", "hard_disagreements", "gradeable", "ungradeable", "too_harsh", "too_generous", "finished_runs", "median_minutes", "p95_minutes", "median_queued_minutes", "landed", "read_writing", "clicked", "registered", "verified", "signed_in", "submitted", "calls", "call_failures", "prompt_tokens", "completion_tokens", "latest_eval", "outcomes")
    RECENT_RUNS_FIELD_NUMBER: _ClassVar[int]
    RECENT_COMPLETED_FIELD_NUMBER: _ClassVar[int]
    RECENT_FAILED_FIELD_NUMBER: _ClassVar[int]
    RECENT_STUCK_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_FIELD_NUMBER: _ClassVar[int]
    AGREED_FIELD_NUMBER: _ClassVar[int]
    AGREEMENT_PCT_FIELD_NUMBER: _ClassVar[int]
    SOFT_DISAGREEMENTS_FIELD_NUMBER: _ClassVar[int]
    HARD_DISAGREEMENTS_FIELD_NUMBER: _ClassVar[int]
    GRADEABLE_FIELD_NUMBER: _ClassVar[int]
    UNGRADEABLE_FIELD_NUMBER: _ClassVar[int]
    TOO_HARSH_FIELD_NUMBER: _ClassVar[int]
    TOO_GENEROUS_FIELD_NUMBER: _ClassVar[int]
    FINISHED_RUNS_FIELD_NUMBER: _ClassVar[int]
    MEDIAN_MINUTES_FIELD_NUMBER: _ClassVar[int]
    P95_MINUTES_FIELD_NUMBER: _ClassVar[int]
    MEDIAN_QUEUED_MINUTES_FIELD_NUMBER: _ClassVar[int]
    LANDED_FIELD_NUMBER: _ClassVar[int]
    READ_WRITING_FIELD_NUMBER: _ClassVar[int]
    CLICKED_FIELD_NUMBER: _ClassVar[int]
    REGISTERED_FIELD_NUMBER: _ClassVar[int]
    VERIFIED_FIELD_NUMBER: _ClassVar[int]
    SIGNED_IN_FIELD_NUMBER: _ClassVar[int]
    SUBMITTED_FIELD_NUMBER: _ClassVar[int]
    CALLS_FIELD_NUMBER: _ClassVar[int]
    CALL_FAILURES_FIELD_NUMBER: _ClassVar[int]
    PROMPT_TOKENS_FIELD_NUMBER: _ClassVar[int]
    COMPLETION_TOKENS_FIELD_NUMBER: _ClassVar[int]
    LATEST_EVAL_FIELD_NUMBER: _ClassVar[int]
    OUTCOMES_FIELD_NUMBER: _ClassVar[int]
    recent_runs: int
    recent_completed: int
    recent_failed: int
    recent_stuck: int
    reviewed: int
    agreed: int
    agreement_pct: float
    soft_disagreements: int
    hard_disagreements: int
    gradeable: int
    ungradeable: int
    too_harsh: int
    too_generous: int
    finished_runs: int
    median_minutes: float
    p95_minutes: float
    median_queued_minutes: float
    landed: int
    read_writing: int
    clicked: int
    registered: int
    verified: int
    signed_in: int
    submitted: int
    calls: int
    call_failures: int
    prompt_tokens: int
    completion_tokens: int
    latest_eval: EvalRun
    outcomes: _containers.RepeatedCompositeFieldContainer[OutcomeByFit]
    def __init__(self, recent_runs: _Optional[int] = ..., recent_completed: _Optional[int] = ..., recent_failed: _Optional[int] = ..., recent_stuck: _Optional[int] = ..., reviewed: _Optional[int] = ..., agreed: _Optional[int] = ..., agreement_pct: _Optional[float] = ..., soft_disagreements: _Optional[int] = ..., hard_disagreements: _Optional[int] = ..., gradeable: _Optional[int] = ..., ungradeable: _Optional[int] = ..., too_harsh: _Optional[int] = ..., too_generous: _Optional[int] = ..., finished_runs: _Optional[int] = ..., median_minutes: _Optional[float] = ..., p95_minutes: _Optional[float] = ..., median_queued_minutes: _Optional[float] = ..., landed: _Optional[int] = ..., read_writing: _Optional[int] = ..., clicked: _Optional[int] = ..., registered: _Optional[int] = ..., verified: _Optional[int] = ..., signed_in: _Optional[int] = ..., submitted: _Optional[int] = ..., calls: _Optional[int] = ..., call_failures: _Optional[int] = ..., prompt_tokens: _Optional[int] = ..., completion_tokens: _Optional[int] = ..., latest_eval: _Optional[_Union[EvalRun, _Mapping]] = ..., outcomes: _Optional[_Iterable[_Union[OutcomeByFit, _Mapping]]] = ...) -> None: ...

class JdRun(_message.Message):
    __slots__ = ("run_id", "attempt", "trigger", "triggered_by", "status", "error", "app_commit", "host", "model", "num_ctx", "embedder_model", "prompts_json", "corpus_fingerprint", "corpus_documents", "corpus_chunks", "score_formula", "retrieval_score", "match_score", "threshold", "fit", "requirement_count", "met_count", "partial_count", "unmet_count", "resume_generated", "queued_ms", "duration_ms", "started_at", "finished_at")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_FIELD_NUMBER: _ClassVar[int]
    TRIGGER_FIELD_NUMBER: _ClassVar[int]
    TRIGGERED_BY_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    APP_COMMIT_FIELD_NUMBER: _ClassVar[int]
    HOST_FIELD_NUMBER: _ClassVar[int]
    MODEL_FIELD_NUMBER: _ClassVar[int]
    NUM_CTX_FIELD_NUMBER: _ClassVar[int]
    EMBEDDER_MODEL_FIELD_NUMBER: _ClassVar[int]
    PROMPTS_JSON_FIELD_NUMBER: _ClassVar[int]
    CORPUS_FINGERPRINT_FIELD_NUMBER: _ClassVar[int]
    CORPUS_DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    CORPUS_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    SCORE_FORMULA_FIELD_NUMBER: _ClassVar[int]
    RETRIEVAL_SCORE_FIELD_NUMBER: _ClassVar[int]
    MATCH_SCORE_FIELD_NUMBER: _ClassVar[int]
    THRESHOLD_FIELD_NUMBER: _ClassVar[int]
    FIT_FIELD_NUMBER: _ClassVar[int]
    REQUIREMENT_COUNT_FIELD_NUMBER: _ClassVar[int]
    MET_COUNT_FIELD_NUMBER: _ClassVar[int]
    PARTIAL_COUNT_FIELD_NUMBER: _ClassVar[int]
    UNMET_COUNT_FIELD_NUMBER: _ClassVar[int]
    RESUME_GENERATED_FIELD_NUMBER: _ClassVar[int]
    QUEUED_MS_FIELD_NUMBER: _ClassVar[int]
    DURATION_MS_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    attempt: int
    trigger: str
    triggered_by: int
    status: str
    error: str
    app_commit: str
    host: str
    model: str
    num_ctx: int
    embedder_model: str
    prompts_json: str
    corpus_fingerprint: str
    corpus_documents: int
    corpus_chunks: int
    score_formula: str
    retrieval_score: float
    match_score: float
    threshold: float
    fit: str
    requirement_count: int
    met_count: int
    partial_count: int
    unmet_count: int
    resume_generated: bool
    queued_ms: int
    duration_ms: int
    started_at: _timestamp_pb2.Timestamp
    finished_at: _timestamp_pb2.Timestamp
    def __init__(self, run_id: _Optional[str] = ..., attempt: _Optional[int] = ..., trigger: _Optional[str] = ..., triggered_by: _Optional[int] = ..., status: _Optional[str] = ..., error: _Optional[str] = ..., app_commit: _Optional[str] = ..., host: _Optional[str] = ..., model: _Optional[str] = ..., num_ctx: _Optional[int] = ..., embedder_model: _Optional[str] = ..., prompts_json: _Optional[str] = ..., corpus_fingerprint: _Optional[str] = ..., corpus_documents: _Optional[int] = ..., corpus_chunks: _Optional[int] = ..., score_formula: _Optional[str] = ..., retrieval_score: _Optional[float] = ..., match_score: _Optional[float] = ..., threshold: _Optional[float] = ..., fit: _Optional[str] = ..., requirement_count: _Optional[int] = ..., met_count: _Optional[int] = ..., partial_count: _Optional[int] = ..., unmet_count: _Optional[int] = ..., resume_generated: _Optional[bool] = ..., queued_ms: _Optional[int] = ..., duration_ms: _Optional[int] = ..., started_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., finished_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class RescoreJdRequest(_message.Message):
    __slots__ = ("submission_id",)
    SUBMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    submission_id: str
    def __init__(self, submission_id: _Optional[str] = ...) -> None: ...

class RescoreJdResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: _jd_pb2.JdStatus
    def __init__(self, status: _Optional[_Union[_jd_pb2.JdStatus, str]] = ...) -> None: ...

class ReindexCorpusRequest(_message.Message):
    __slots__ = ("source_kind", "scope")
    SOURCE_KIND_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    source_kind: str
    scope: str
    def __init__(self, source_kind: _Optional[str] = ..., scope: _Optional[str] = ...) -> None: ...

class ReindexCorpusResponse(_message.Message):
    __slots__ = ("root", "visibility", "kinds_walked", "files_scanned", "docs_ingested", "docs_skipped", "chunks_inserted", "chunks_embedded", "errors")
    ROOT_FIELD_NUMBER: _ClassVar[int]
    VISIBILITY_FIELD_NUMBER: _ClassVar[int]
    KINDS_WALKED_FIELD_NUMBER: _ClassVar[int]
    FILES_SCANNED_FIELD_NUMBER: _ClassVar[int]
    DOCS_INGESTED_FIELD_NUMBER: _ClassVar[int]
    DOCS_SKIPPED_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_INSERTED_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_EMBEDDED_FIELD_NUMBER: _ClassVar[int]
    ERRORS_FIELD_NUMBER: _ClassVar[int]
    root: str
    visibility: str
    kinds_walked: _containers.RepeatedScalarFieldContainer[str]
    files_scanned: int
    docs_ingested: int
    docs_skipped: int
    chunks_inserted: int
    chunks_embedded: int
    errors: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, root: _Optional[str] = ..., visibility: _Optional[str] = ..., kinds_walked: _Optional[_Iterable[str]] = ..., files_scanned: _Optional[int] = ..., docs_ingested: _Optional[int] = ..., docs_skipped: _Optional[int] = ..., chunks_inserted: _Optional[int] = ..., chunks_embedded: _Optional[int] = ..., errors: _Optional[_Iterable[str]] = ...) -> None: ...

class ListJdSubmissionsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class JdSubmissionRow(_message.Message):
    __slots__ = ("id", "status", "match_score", "text_head", "role_hint", "employer_hint", "contact_email", "source", "error_message", "generated_resume_url", "created_at", "completed_at", "retrieval_score", "submitter_email", "apply_url")
    ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    MATCH_SCORE_FIELD_NUMBER: _ClassVar[int]
    TEXT_HEAD_FIELD_NUMBER: _ClassVar[int]
    ROLE_HINT_FIELD_NUMBER: _ClassVar[int]
    EMPLOYER_HINT_FIELD_NUMBER: _ClassVar[int]
    CONTACT_EMAIL_FIELD_NUMBER: _ClassVar[int]
    SOURCE_FIELD_NUMBER: _ClassVar[int]
    ERROR_MESSAGE_FIELD_NUMBER: _ClassVar[int]
    GENERATED_RESUME_URL_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    COMPLETED_AT_FIELD_NUMBER: _ClassVar[int]
    RETRIEVAL_SCORE_FIELD_NUMBER: _ClassVar[int]
    SUBMITTER_EMAIL_FIELD_NUMBER: _ClassVar[int]
    APPLY_URL_FIELD_NUMBER: _ClassVar[int]
    id: str
    status: _jd_pb2.JdStatus
    match_score: float
    text_head: str
    role_hint: str
    employer_hint: str
    contact_email: str
    source: _jd_pb2.JdSource
    error_message: str
    generated_resume_url: str
    created_at: _timestamp_pb2.Timestamp
    completed_at: _timestamp_pb2.Timestamp
    retrieval_score: float
    submitter_email: str
    apply_url: str
    def __init__(self, id: _Optional[str] = ..., status: _Optional[_Union[_jd_pb2.JdStatus, str]] = ..., match_score: _Optional[float] = ..., text_head: _Optional[str] = ..., role_hint: _Optional[str] = ..., employer_hint: _Optional[str] = ..., contact_email: _Optional[str] = ..., source: _Optional[_Union[_jd_pb2.JdSource, str]] = ..., error_message: _Optional[str] = ..., generated_resume_url: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., completed_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., retrieval_score: _Optional[float] = ..., submitter_email: _Optional[str] = ..., apply_url: _Optional[str] = ...) -> None: ...

class ListJdSubmissionsResponse(_message.Message):
    __slots__ = ("submissions", "ready_count", "below_threshold_count", "failed_count", "in_flight_count")
    SUBMISSIONS_FIELD_NUMBER: _ClassVar[int]
    READY_COUNT_FIELD_NUMBER: _ClassVar[int]
    BELOW_THRESHOLD_COUNT_FIELD_NUMBER: _ClassVar[int]
    FAILED_COUNT_FIELD_NUMBER: _ClassVar[int]
    IN_FLIGHT_COUNT_FIELD_NUMBER: _ClassVar[int]
    submissions: _containers.RepeatedCompositeFieldContainer[JdSubmissionRow]
    ready_count: int
    below_threshold_count: int
    failed_count: int
    in_flight_count: int
    def __init__(self, submissions: _Optional[_Iterable[_Union[JdSubmissionRow, _Mapping]]] = ..., ready_count: _Optional[int] = ..., below_threshold_count: _Optional[int] = ..., failed_count: _Optional[int] = ..., in_flight_count: _Optional[int] = ...) -> None: ...

class DecisionLogRow(_message.Message):
    __slots__ = ("id", "kind", "ref_kind", "ref_id", "key", "model", "prompt_id", "prompt_version", "num_ctx", "input_json", "output_json", "prompt_text", "response_text", "prompt_tokens", "completion_tokens", "latency_ms", "created_at", "human_verdict", "human_note", "reviewed_by", "reviewed_at", "error", "human_answer", "human_dimensions", "first_token_ms", "rating_up", "rating_comment")
    class HumanDimensionsEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: str
        def __init__(self, key: _Optional[str] = ..., value: _Optional[str] = ...) -> None: ...
    ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    REF_KIND_FIELD_NUMBER: _ClassVar[int]
    REF_ID_FIELD_NUMBER: _ClassVar[int]
    KEY_FIELD_NUMBER: _ClassVar[int]
    MODEL_FIELD_NUMBER: _ClassVar[int]
    PROMPT_ID_FIELD_NUMBER: _ClassVar[int]
    PROMPT_VERSION_FIELD_NUMBER: _ClassVar[int]
    NUM_CTX_FIELD_NUMBER: _ClassVar[int]
    INPUT_JSON_FIELD_NUMBER: _ClassVar[int]
    OUTPUT_JSON_FIELD_NUMBER: _ClassVar[int]
    PROMPT_TEXT_FIELD_NUMBER: _ClassVar[int]
    RESPONSE_TEXT_FIELD_NUMBER: _ClassVar[int]
    PROMPT_TOKENS_FIELD_NUMBER: _ClassVar[int]
    COMPLETION_TOKENS_FIELD_NUMBER: _ClassVar[int]
    LATENCY_MS_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    HUMAN_VERDICT_FIELD_NUMBER: _ClassVar[int]
    HUMAN_NOTE_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_BY_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_AT_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    HUMAN_ANSWER_FIELD_NUMBER: _ClassVar[int]
    HUMAN_DIMENSIONS_FIELD_NUMBER: _ClassVar[int]
    FIRST_TOKEN_MS_FIELD_NUMBER: _ClassVar[int]
    RATING_UP_FIELD_NUMBER: _ClassVar[int]
    RATING_COMMENT_FIELD_NUMBER: _ClassVar[int]
    id: str
    kind: str
    ref_kind: str
    ref_id: str
    key: str
    model: str
    prompt_id: str
    prompt_version: int
    num_ctx: int
    input_json: str
    output_json: str
    prompt_text: str
    response_text: str
    prompt_tokens: int
    completion_tokens: int
    latency_ms: int
    created_at: _timestamp_pb2.Timestamp
    human_verdict: str
    human_note: str
    reviewed_by: str
    reviewed_at: _timestamp_pb2.Timestamp
    error: str
    human_answer: str
    human_dimensions: _containers.ScalarMap[str, str]
    first_token_ms: int
    rating_up: bool
    rating_comment: str
    def __init__(self, id: _Optional[str] = ..., kind: _Optional[str] = ..., ref_kind: _Optional[str] = ..., ref_id: _Optional[str] = ..., key: _Optional[str] = ..., model: _Optional[str] = ..., prompt_id: _Optional[str] = ..., prompt_version: _Optional[int] = ..., num_ctx: _Optional[int] = ..., input_json: _Optional[str] = ..., output_json: _Optional[str] = ..., prompt_text: _Optional[str] = ..., response_text: _Optional[str] = ..., prompt_tokens: _Optional[int] = ..., completion_tokens: _Optional[int] = ..., latency_ms: _Optional[int] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., human_verdict: _Optional[str] = ..., human_note: _Optional[str] = ..., reviewed_by: _Optional[str] = ..., reviewed_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., error: _Optional[str] = ..., human_answer: _Optional[str] = ..., human_dimensions: _Optional[_Mapping[str, str]] = ..., first_token_ms: _Optional[int] = ..., rating_up: _Optional[bool] = ..., rating_comment: _Optional[str] = ...) -> None: ...

class ListDecisionLogRequest(_message.Message):
    __slots__ = ("kind", "ref_id", "unreviewed_only", "limit", "failed_only", "needs_attention")
    KIND_FIELD_NUMBER: _ClassVar[int]
    REF_ID_FIELD_NUMBER: _ClassVar[int]
    UNREVIEWED_ONLY_FIELD_NUMBER: _ClassVar[int]
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    FAILED_ONLY_FIELD_NUMBER: _ClassVar[int]
    NEEDS_ATTENTION_FIELD_NUMBER: _ClassVar[int]
    kind: str
    ref_id: str
    unreviewed_only: bool
    limit: int
    failed_only: bool
    needs_attention: bool
    def __init__(self, kind: _Optional[str] = ..., ref_id: _Optional[str] = ..., unreviewed_only: _Optional[bool] = ..., limit: _Optional[int] = ..., failed_only: _Optional[bool] = ..., needs_attention: _Optional[bool] = ...) -> None: ...

class ListDecisionLogResponse(_message.Message):
    __slots__ = ("decisions", "total_count", "reviewed_count")
    DECISIONS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_COUNT_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_COUNT_FIELD_NUMBER: _ClassVar[int]
    decisions: _containers.RepeatedCompositeFieldContainer[DecisionLogRow]
    total_count: int
    reviewed_count: int
    def __init__(self, decisions: _Optional[_Iterable[_Union[DecisionLogRow, _Mapping]]] = ..., total_count: _Optional[int] = ..., reviewed_count: _Optional[int] = ...) -> None: ...

class ReviewDecisionRequest(_message.Message):
    __slots__ = ("id", "human_verdict", "human_note", "human_answer", "human_dimensions")
    class HumanDimensionsEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: str
        def __init__(self, key: _Optional[str] = ..., value: _Optional[str] = ...) -> None: ...
    ID_FIELD_NUMBER: _ClassVar[int]
    HUMAN_VERDICT_FIELD_NUMBER: _ClassVar[int]
    HUMAN_NOTE_FIELD_NUMBER: _ClassVar[int]
    HUMAN_ANSWER_FIELD_NUMBER: _ClassVar[int]
    HUMAN_DIMENSIONS_FIELD_NUMBER: _ClassVar[int]
    id: str
    human_verdict: str
    human_note: str
    human_answer: str
    human_dimensions: _containers.ScalarMap[str, str]
    def __init__(self, id: _Optional[str] = ..., human_verdict: _Optional[str] = ..., human_note: _Optional[str] = ..., human_answer: _Optional[str] = ..., human_dimensions: _Optional[_Mapping[str, str]] = ...) -> None: ...

class ReviewDecisionResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class QaSource(_message.Message):
    __slots__ = ("title", "path")
    TITLE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    title: str
    path: str
    def __init__(self, title: _Optional[str] = ..., path: _Optional[str] = ...) -> None: ...

class QaPhrasing(_message.Message):
    __slots__ = ("id", "text", "canonical", "embedded")
    ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    CANONICAL_FIELD_NUMBER: _ClassVar[int]
    EMBEDDED_FIELD_NUMBER: _ClassVar[int]
    id: str
    text: str
    canonical: bool
    embedded: bool
    def __init__(self, id: _Optional[str] = ..., text: _Optional[str] = ..., canonical: _Optional[bool] = ..., embedded: _Optional[bool] = ...) -> None: ...

class QaEntry(_message.Message):
    __slots__ = ("id", "question", "answer", "sources", "tags", "covers_restricted", "enabled", "created_at", "updated_at", "phrasings")
    ID_FIELD_NUMBER: _ClassVar[int]
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    ANSWER_FIELD_NUMBER: _ClassVar[int]
    SOURCES_FIELD_NUMBER: _ClassVar[int]
    TAGS_FIELD_NUMBER: _ClassVar[int]
    COVERS_RESTRICTED_FIELD_NUMBER: _ClassVar[int]
    ENABLED_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    PHRASINGS_FIELD_NUMBER: _ClassVar[int]
    id: str
    question: str
    answer: str
    sources: _containers.RepeatedCompositeFieldContainer[QaSource]
    tags: _containers.RepeatedScalarFieldContainer[str]
    covers_restricted: bool
    enabled: bool
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    phrasings: _containers.RepeatedCompositeFieldContainer[QaPhrasing]
    def __init__(self, id: _Optional[str] = ..., question: _Optional[str] = ..., answer: _Optional[str] = ..., sources: _Optional[_Iterable[_Union[QaSource, _Mapping]]] = ..., tags: _Optional[_Iterable[str]] = ..., covers_restricted: _Optional[bool] = ..., enabled: _Optional[bool] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., phrasings: _Optional[_Iterable[_Union[QaPhrasing, _Mapping]]] = ...) -> None: ...

class ListQaEntriesRequest(_message.Message):
    __slots__ = ("include_disabled",)
    INCLUDE_DISABLED_FIELD_NUMBER: _ClassVar[int]
    include_disabled: bool
    def __init__(self, include_disabled: _Optional[bool] = ...) -> None: ...

class ListQaEntriesResponse(_message.Message):
    __slots__ = ("entries", "awaiting_embedding")
    ENTRIES_FIELD_NUMBER: _ClassVar[int]
    AWAITING_EMBEDDING_FIELD_NUMBER: _ClassVar[int]
    entries: _containers.RepeatedCompositeFieldContainer[QaEntry]
    awaiting_embedding: int
    def __init__(self, entries: _Optional[_Iterable[_Union[QaEntry, _Mapping]]] = ..., awaiting_embedding: _Optional[int] = ...) -> None: ...

class CreateQaEntryRequest(_message.Message):
    __slots__ = ("question", "answer", "sources", "tags", "covers_restricted", "enabled", "phrasings")
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    ANSWER_FIELD_NUMBER: _ClassVar[int]
    SOURCES_FIELD_NUMBER: _ClassVar[int]
    TAGS_FIELD_NUMBER: _ClassVar[int]
    COVERS_RESTRICTED_FIELD_NUMBER: _ClassVar[int]
    ENABLED_FIELD_NUMBER: _ClassVar[int]
    PHRASINGS_FIELD_NUMBER: _ClassVar[int]
    question: str
    answer: str
    sources: _containers.RepeatedCompositeFieldContainer[QaSource]
    tags: _containers.RepeatedScalarFieldContainer[str]
    covers_restricted: bool
    enabled: bool
    phrasings: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, question: _Optional[str] = ..., answer: _Optional[str] = ..., sources: _Optional[_Iterable[_Union[QaSource, _Mapping]]] = ..., tags: _Optional[_Iterable[str]] = ..., covers_restricted: _Optional[bool] = ..., enabled: _Optional[bool] = ..., phrasings: _Optional[_Iterable[str]] = ...) -> None: ...

class CreateQaEntryResponse(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class UpdateQaEntryRequest(_message.Message):
    __slots__ = ("id", "question", "answer", "sources", "tags", "covers_restricted", "enabled")
    ID_FIELD_NUMBER: _ClassVar[int]
    QUESTION_FIELD_NUMBER: _ClassVar[int]
    ANSWER_FIELD_NUMBER: _ClassVar[int]
    SOURCES_FIELD_NUMBER: _ClassVar[int]
    TAGS_FIELD_NUMBER: _ClassVar[int]
    COVERS_RESTRICTED_FIELD_NUMBER: _ClassVar[int]
    ENABLED_FIELD_NUMBER: _ClassVar[int]
    id: str
    question: str
    answer: str
    sources: _containers.RepeatedCompositeFieldContainer[QaSource]
    tags: _containers.RepeatedScalarFieldContainer[str]
    covers_restricted: bool
    enabled: bool
    def __init__(self, id: _Optional[str] = ..., question: _Optional[str] = ..., answer: _Optional[str] = ..., sources: _Optional[_Iterable[_Union[QaSource, _Mapping]]] = ..., tags: _Optional[_Iterable[str]] = ..., covers_restricted: _Optional[bool] = ..., enabled: _Optional[bool] = ...) -> None: ...

class UpdateQaEntryResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class SetQaEntryEnabledRequest(_message.Message):
    __slots__ = ("id", "enabled")
    ID_FIELD_NUMBER: _ClassVar[int]
    ENABLED_FIELD_NUMBER: _ClassVar[int]
    id: str
    enabled: bool
    def __init__(self, id: _Optional[str] = ..., enabled: _Optional[bool] = ...) -> None: ...

class SetQaEntryEnabledResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class DeleteQaEntryRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class DeleteQaEntryResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class AddQaPhrasingRequest(_message.Message):
    __slots__ = ("entry_id", "text")
    ENTRY_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    entry_id: str
    text: str
    def __init__(self, entry_id: _Optional[str] = ..., text: _Optional[str] = ...) -> None: ...

class AddQaPhrasingResponse(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: str
    def __init__(self, id: _Optional[str] = ...) -> None: ...

class DeleteQaPhrasingRequest(_message.Message):
    __slots__ = ("entry_id", "phrasing_id")
    ENTRY_ID_FIELD_NUMBER: _ClassVar[int]
    PHRASING_ID_FIELD_NUMBER: _ClassVar[int]
    entry_id: str
    phrasing_id: str
    def __init__(self, entry_id: _Optional[str] = ..., phrasing_id: _Optional[str] = ...) -> None: ...

class DeleteQaPhrasingResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ExportDecisionLogRequest(_message.Message):
    __slots__ = ("reviewed_only",)
    REVIEWED_ONLY_FIELD_NUMBER: _ClassVar[int]
    reviewed_only: bool
    def __init__(self, reviewed_only: _Optional[bool] = ...) -> None: ...

class ExportDecisionLogResponse(_message.Message):
    __slots__ = ("jsonl", "row_count")
    JSONL_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    jsonl: str
    row_count: int
    def __init__(self, jsonl: _Optional[str] = ..., row_count: _Optional[int] = ...) -> None: ...

class GetJdFitBandsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetJdFitBandsResponse(_message.Message):
    __slots__ = ("bands",)
    BANDS_FIELD_NUMBER: _ClassVar[int]
    bands: _jd_pb2.JdFitBands
    def __init__(self, bands: _Optional[_Union[_jd_pb2.JdFitBands, _Mapping]] = ...) -> None: ...

class SetJdFitBandsRequest(_message.Message):
    __slots__ = ("bands",)
    BANDS_FIELD_NUMBER: _ClassVar[int]
    bands: _jd_pb2.JdFitBands
    def __init__(self, bands: _Optional[_Union[_jd_pb2.JdFitBands, _Mapping]] = ...) -> None: ...

class SetJdFitBandsResponse(_message.Message):
    __slots__ = ("bands",)
    BANDS_FIELD_NUMBER: _ClassVar[int]
    bands: _jd_pb2.JdFitBands
    def __init__(self, bands: _Optional[_Union[_jd_pb2.JdFitBands, _Mapping]] = ...) -> None: ...

class SchedulerWindow(_message.Message):
    __slots__ = ("weekday", "start_minutes", "end_minutes")
    WEEKDAY_FIELD_NUMBER: _ClassVar[int]
    START_MINUTES_FIELD_NUMBER: _ClassVar[int]
    END_MINUTES_FIELD_NUMBER: _ClassVar[int]
    weekday: int
    start_minutes: int
    end_minutes: int
    def __init__(self, weekday: _Optional[int] = ..., start_minutes: _Optional[int] = ..., end_minutes: _Optional[int] = ...) -> None: ...

class SchedulerSettings(_message.Message):
    __slots__ = ("zone", "duration_minutes", "gap_minutes", "step_minutes", "max_per_day", "lead_hours", "horizon_days", "windows")
    ZONE_FIELD_NUMBER: _ClassVar[int]
    DURATION_MINUTES_FIELD_NUMBER: _ClassVar[int]
    GAP_MINUTES_FIELD_NUMBER: _ClassVar[int]
    STEP_MINUTES_FIELD_NUMBER: _ClassVar[int]
    MAX_PER_DAY_FIELD_NUMBER: _ClassVar[int]
    LEAD_HOURS_FIELD_NUMBER: _ClassVar[int]
    HORIZON_DAYS_FIELD_NUMBER: _ClassVar[int]
    WINDOWS_FIELD_NUMBER: _ClassVar[int]
    zone: str
    duration_minutes: _containers.RepeatedScalarFieldContainer[int]
    gap_minutes: int
    step_minutes: int
    max_per_day: int
    lead_hours: int
    horizon_days: int
    windows: _containers.RepeatedCompositeFieldContainer[SchedulerWindow]
    def __init__(self, zone: _Optional[str] = ..., duration_minutes: _Optional[_Iterable[int]] = ..., gap_minutes: _Optional[int] = ..., step_minutes: _Optional[int] = ..., max_per_day: _Optional[int] = ..., lead_hours: _Optional[int] = ..., horizon_days: _Optional[int] = ..., windows: _Optional[_Iterable[_Union[SchedulerWindow, _Mapping]]] = ...) -> None: ...

class GetSchedulerSettingsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetSchedulerSettingsResponse(_message.Message):
    __slots__ = ("settings", "calendar_connected", "calendar_status")
    SETTINGS_FIELD_NUMBER: _ClassVar[int]
    CALENDAR_CONNECTED_FIELD_NUMBER: _ClassVar[int]
    CALENDAR_STATUS_FIELD_NUMBER: _ClassVar[int]
    settings: SchedulerSettings
    calendar_connected: bool
    calendar_status: str
    def __init__(self, settings: _Optional[_Union[SchedulerSettings, _Mapping]] = ..., calendar_connected: _Optional[bool] = ..., calendar_status: _Optional[str] = ...) -> None: ...

class SetSchedulerSettingsRequest(_message.Message):
    __slots__ = ("settings",)
    SETTINGS_FIELD_NUMBER: _ClassVar[int]
    settings: SchedulerSettings
    def __init__(self, settings: _Optional[_Union[SchedulerSettings, _Mapping]] = ...) -> None: ...

class SetSchedulerSettingsResponse(_message.Message):
    __slots__ = ("settings",)
    SETTINGS_FIELD_NUMBER: _ClassVar[int]
    settings: SchedulerSettings
    def __init__(self, settings: _Optional[_Union[SchedulerSettings, _Mapping]] = ...) -> None: ...

class GetCalendarConnectURLRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetCalendarConnectURLResponse(_message.Message):
    __slots__ = ("url",)
    URL_FIELD_NUMBER: _ClassVar[int]
    url: str
    def __init__(self, url: _Optional[str] = ...) -> None: ...

class ConnectCalendarRequest(_message.Message):
    __slots__ = ("code", "state")
    CODE_FIELD_NUMBER: _ClassVar[int]
    STATE_FIELD_NUMBER: _ClassVar[int]
    code: str
    state: str
    def __init__(self, code: _Optional[str] = ..., state: _Optional[str] = ...) -> None: ...

class ConnectCalendarResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: CalendarStatus
    def __init__(self, status: _Optional[_Union[CalendarStatus, _Mapping]] = ...) -> None: ...

class GetCalendarStatusRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class CalendarStatus(_message.Message):
    __slots__ = ("configured", "connected", "account_email", "calendar_id", "scopes", "connected_at", "last_ok_at", "last_error")
    CONFIGURED_FIELD_NUMBER: _ClassVar[int]
    CONNECTED_FIELD_NUMBER: _ClassVar[int]
    ACCOUNT_EMAIL_FIELD_NUMBER: _ClassVar[int]
    CALENDAR_ID_FIELD_NUMBER: _ClassVar[int]
    SCOPES_FIELD_NUMBER: _ClassVar[int]
    CONNECTED_AT_FIELD_NUMBER: _ClassVar[int]
    LAST_OK_AT_FIELD_NUMBER: _ClassVar[int]
    LAST_ERROR_FIELD_NUMBER: _ClassVar[int]
    configured: bool
    connected: bool
    account_email: str
    calendar_id: str
    scopes: str
    connected_at: _timestamp_pb2.Timestamp
    last_ok_at: _timestamp_pb2.Timestamp
    last_error: str
    def __init__(self, configured: _Optional[bool] = ..., connected: _Optional[bool] = ..., account_email: _Optional[str] = ..., calendar_id: _Optional[str] = ..., scopes: _Optional[str] = ..., connected_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., last_ok_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., last_error: _Optional[str] = ...) -> None: ...

class GetCalendarStatusResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: CalendarStatus
    def __init__(self, status: _Optional[_Union[CalendarStatus, _Mapping]] = ...) -> None: ...

class DisconnectCalendarRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class DisconnectCalendarResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: CalendarStatus
    def __init__(self, status: _Optional[_Union[CalendarStatus, _Mapping]] = ...) -> None: ...

class AdminMeeting(_message.Message):
    __slots__ = ("id", "start", "end", "duration_minutes", "topic", "member_name", "member_email", "member_id", "event_id", "created_at", "cancelled_at", "meeting_type", "video_provider", "phone_number")
    ID_FIELD_NUMBER: _ClassVar[int]
    START_FIELD_NUMBER: _ClassVar[int]
    END_FIELD_NUMBER: _ClassVar[int]
    DURATION_MINUTES_FIELD_NUMBER: _ClassVar[int]
    TOPIC_FIELD_NUMBER: _ClassVar[int]
    MEMBER_NAME_FIELD_NUMBER: _ClassVar[int]
    MEMBER_EMAIL_FIELD_NUMBER: _ClassVar[int]
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    EVENT_ID_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    CANCELLED_AT_FIELD_NUMBER: _ClassVar[int]
    MEETING_TYPE_FIELD_NUMBER: _ClassVar[int]
    VIDEO_PROVIDER_FIELD_NUMBER: _ClassVar[int]
    PHONE_NUMBER_FIELD_NUMBER: _ClassVar[int]
    id: int
    start: _timestamp_pb2.Timestamp
    end: _timestamp_pb2.Timestamp
    duration_minutes: int
    topic: str
    member_name: str
    member_email: str
    member_id: int
    event_id: str
    created_at: _timestamp_pb2.Timestamp
    cancelled_at: _timestamp_pb2.Timestamp
    meeting_type: str
    video_provider: str
    phone_number: str
    def __init__(self, id: _Optional[int] = ..., start: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., end: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., duration_minutes: _Optional[int] = ..., topic: _Optional[str] = ..., member_name: _Optional[str] = ..., member_email: _Optional[str] = ..., member_id: _Optional[int] = ..., event_id: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., cancelled_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., meeting_type: _Optional[str] = ..., video_provider: _Optional[str] = ..., phone_number: _Optional[str] = ...) -> None: ...

class ListMeetingsRequest(_message.Message):
    __slots__ = ("include_past",)
    INCLUDE_PAST_FIELD_NUMBER: _ClassVar[int]
    include_past: bool
    def __init__(self, include_past: _Optional[bool] = ...) -> None: ...

class ListMeetingsResponse(_message.Message):
    __slots__ = ("meetings", "zone")
    MEETINGS_FIELD_NUMBER: _ClassVar[int]
    ZONE_FIELD_NUMBER: _ClassVar[int]
    meetings: _containers.RepeatedCompositeFieldContainer[AdminMeeting]
    zone: str
    def __init__(self, meetings: _Optional[_Iterable[_Union[AdminMeeting, _Mapping]]] = ..., zone: _Optional[str] = ...) -> None: ...

class CancelMeetingAsAdminRequest(_message.Message):
    __slots__ = ("id",)
    ID_FIELD_NUMBER: _ClassVar[int]
    id: int
    def __init__(self, id: _Optional[int] = ...) -> None: ...

class CancelMeetingAsAdminResponse(_message.Message):
    __slots__ = ("meeting",)
    MEETING_FIELD_NUMBER: _ClassVar[int]
    meeting: AdminMeeting
    def __init__(self, meeting: _Optional[_Union[AdminMeeting, _Mapping]] = ...) -> None: ...

class GetJdSubmissionLimitRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetJdSubmissionLimitResponse(_message.Message):
    __slots__ = ("limit", "window_hours")
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    WINDOW_HOURS_FIELD_NUMBER: _ClassVar[int]
    limit: int
    window_hours: int
    def __init__(self, limit: _Optional[int] = ..., window_hours: _Optional[int] = ...) -> None: ...

class SetJdSubmissionLimitRequest(_message.Message):
    __slots__ = ("limit",)
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    limit: int
    def __init__(self, limit: _Optional[int] = ...) -> None: ...

class SetJdSubmissionLimitResponse(_message.Message):
    __slots__ = ("limit", "window_hours")
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    WINDOW_HOURS_FIELD_NUMBER: _ClassVar[int]
    limit: int
    window_hours: int
    def __init__(self, limit: _Optional[int] = ..., window_hours: _Optional[int] = ...) -> None: ...

class GetOpsStatusRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetJobDetailRequest(_message.Message):
    __slots__ = ("job_id",)
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    def __init__(self, job_id: _Optional[str] = ...) -> None: ...

class GetJobDetailResponse(_message.Message):
    __slots__ = ("job", "events", "truncated")
    JOB_FIELD_NUMBER: _ClassVar[int]
    EVENTS_FIELD_NUMBER: _ClassVar[int]
    TRUNCATED_FIELD_NUMBER: _ClassVar[int]
    job: JobRow
    events: _containers.RepeatedCompositeFieldContainer[JobEvent]
    truncated: bool
    def __init__(self, job: _Optional[_Union[JobRow, _Mapping]] = ..., events: _Optional[_Iterable[_Union[JobEvent, _Mapping]]] = ..., truncated: _Optional[bool] = ...) -> None: ...

class JobEvent(_message.Message):
    __slots__ = ("at", "progress", "summary", "ref")
    AT_FIELD_NUMBER: _ClassVar[int]
    PROGRESS_FIELD_NUMBER: _ClassVar[int]
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    REF_FIELD_NUMBER: _ClassVar[int]
    at: _timestamp_pb2.Timestamp
    progress: int
    summary: str
    ref: str
    def __init__(self, at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., progress: _Optional[int] = ..., summary: _Optional[str] = ..., ref: _Optional[str] = ...) -> None: ...

class GetOpsStatusResponse(_message.Message):
    __slots__ = ("jobs", "busy", "pipeline", "latest_eval", "calls_last_hour", "call_failures_last_hour", "avg_call_seconds", "load_1", "load_5", "mem_total_mb", "mem_available_mb", "disk_free_gb", "disk_total_gb", "warnings")
    JOBS_FIELD_NUMBER: _ClassVar[int]
    BUSY_FIELD_NUMBER: _ClassVar[int]
    PIPELINE_FIELD_NUMBER: _ClassVar[int]
    LATEST_EVAL_FIELD_NUMBER: _ClassVar[int]
    CALLS_LAST_HOUR_FIELD_NUMBER: _ClassVar[int]
    CALL_FAILURES_LAST_HOUR_FIELD_NUMBER: _ClassVar[int]
    AVG_CALL_SECONDS_FIELD_NUMBER: _ClassVar[int]
    LOAD_1_FIELD_NUMBER: _ClassVar[int]
    LOAD_5_FIELD_NUMBER: _ClassVar[int]
    MEM_TOTAL_MB_FIELD_NUMBER: _ClassVar[int]
    MEM_AVAILABLE_MB_FIELD_NUMBER: _ClassVar[int]
    DISK_FREE_GB_FIELD_NUMBER: _ClassVar[int]
    DISK_TOTAL_GB_FIELD_NUMBER: _ClassVar[int]
    WARNINGS_FIELD_NUMBER: _ClassVar[int]
    jobs: _containers.RepeatedCompositeFieldContainer[JobRow]
    busy: bool
    pipeline: _containers.RepeatedCompositeFieldContainer[PipelineCount]
    latest_eval: EvalRun
    calls_last_hour: int
    call_failures_last_hour: int
    avg_call_seconds: float
    load_1: float
    load_5: float
    mem_total_mb: int
    mem_available_mb: int
    disk_free_gb: int
    disk_total_gb: int
    warnings: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, jobs: _Optional[_Iterable[_Union[JobRow, _Mapping]]] = ..., busy: _Optional[bool] = ..., pipeline: _Optional[_Iterable[_Union[PipelineCount, _Mapping]]] = ..., latest_eval: _Optional[_Union[EvalRun, _Mapping]] = ..., calls_last_hour: _Optional[int] = ..., call_failures_last_hour: _Optional[int] = ..., avg_call_seconds: _Optional[float] = ..., load_1: _Optional[float] = ..., load_5: _Optional[float] = ..., mem_total_mb: _Optional[int] = ..., mem_available_mb: _Optional[int] = ..., disk_free_gb: _Optional[int] = ..., disk_total_gb: _Optional[int] = ..., warnings: _Optional[_Iterable[str]] = ...) -> None: ...

class JobRow(_message.Message):
    __slots__ = ("id", "kind", "status", "progress", "summary", "started_at", "finished_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    PROGRESS_FIELD_NUMBER: _ClassVar[int]
    SUMMARY_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    kind: str
    status: str
    progress: int
    summary: str
    started_at: _timestamp_pb2.Timestamp
    finished_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., kind: _Optional[str] = ..., status: _Optional[str] = ..., progress: _Optional[int] = ..., summary: _Optional[str] = ..., started_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., finished_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class PipelineCount(_message.Message):
    __slots__ = ("status", "count", "oldest")
    STATUS_FIELD_NUMBER: _ClassVar[int]
    COUNT_FIELD_NUMBER: _ClassVar[int]
    OLDEST_FIELD_NUMBER: _ClassVar[int]
    status: str
    count: int
    oldest: _timestamp_pb2.Timestamp
    def __init__(self, status: _Optional[str] = ..., count: _Optional[int] = ..., oldest: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class GetDecisionTestSettingsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetDecisionTestSettingsResponse(_message.Message):
    __slots__ = ("memorise_ms", "question_ms", "recall_ms", "instrument_version", "sessions_on_this_version")
    MEMORISE_MS_FIELD_NUMBER: _ClassVar[int]
    QUESTION_MS_FIELD_NUMBER: _ClassVar[int]
    RECALL_MS_FIELD_NUMBER: _ClassVar[int]
    INSTRUMENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_ON_THIS_VERSION_FIELD_NUMBER: _ClassVar[int]
    memorise_ms: int
    question_ms: int
    recall_ms: int
    instrument_version: str
    sessions_on_this_version: int
    def __init__(self, memorise_ms: _Optional[int] = ..., question_ms: _Optional[int] = ..., recall_ms: _Optional[int] = ..., instrument_version: _Optional[str] = ..., sessions_on_this_version: _Optional[int] = ...) -> None: ...

class SetDecisionTestSettingsRequest(_message.Message):
    __slots__ = ("memorise_ms", "question_ms", "recall_ms")
    MEMORISE_MS_FIELD_NUMBER: _ClassVar[int]
    QUESTION_MS_FIELD_NUMBER: _ClassVar[int]
    RECALL_MS_FIELD_NUMBER: _ClassVar[int]
    memorise_ms: int
    question_ms: int
    recall_ms: int
    def __init__(self, memorise_ms: _Optional[int] = ..., question_ms: _Optional[int] = ..., recall_ms: _Optional[int] = ...) -> None: ...

class SetDecisionTestSettingsResponse(_message.Message):
    __slots__ = ("instrument_version",)
    INSTRUMENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    instrument_version: str
    def __init__(self, instrument_version: _Optional[str] = ...) -> None: ...

class ListDecisionTestRunsRequest(_message.Message):
    __slots__ = ("include_synthetic", "review_status")
    INCLUDE_SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    include_synthetic: bool
    review_status: str
    def __init__(self, include_synthetic: _Optional[bool] = ..., review_status: _Optional[str] = ...) -> None: ...

class ListDecisionTestRunsResponse(_message.Message):
    __slots__ = ("counts", "runs", "item_pools")
    COUNTS_FIELD_NUMBER: _ClassVar[int]
    RUNS_FIELD_NUMBER: _ClassVar[int]
    ITEM_POOLS_FIELD_NUMBER: _ClassVar[int]
    counts: DecisionTestReviewCounts
    runs: _containers.RepeatedCompositeFieldContainer[DecisionTestRun]
    item_pools: _containers.RepeatedCompositeFieldContainer[DecisionTestItemPool]
    def __init__(self, counts: _Optional[_Union[DecisionTestReviewCounts, _Mapping]] = ..., runs: _Optional[_Iterable[_Union[DecisionTestRun, _Mapping]]] = ..., item_pools: _Optional[_Iterable[_Union[DecisionTestItemPool, _Mapping]]] = ...) -> None: ...

class DecisionTestRun(_message.Message):
    __slots__ = ("session_key", "status", "display_name", "age_range", "education", "occupation", "gave_email", "audio_mode", "device_class", "timer_visible", "tap_check_passed", "baseline_rt_ms", "is_repeat", "is_synthetic", "instrument_version", "item_set_version", "correct", "answered", "expired", "mean_confidence", "duration_s", "started_at", "review_status", "review_reason", "review_note", "reviewed_at", "blocks_excluded", "recall_strategy", "baseline_rt_sd_ms", "repeat_matched_by", "attempt_no", "attempt_no_strongest", "attempt_source", "attempt_sources_disagree", "prior_by_account", "prior_by_email", "prior_by_cookie", "key_version", "wants_results", "finished_at", "reviewed_by_name", "prior_sittings", "participant_email")
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    DISPLAY_NAME_FIELD_NUMBER: _ClassVar[int]
    AGE_RANGE_FIELD_NUMBER: _ClassVar[int]
    EDUCATION_FIELD_NUMBER: _ClassVar[int]
    OCCUPATION_FIELD_NUMBER: _ClassVar[int]
    GAVE_EMAIL_FIELD_NUMBER: _ClassVar[int]
    AUDIO_MODE_FIELD_NUMBER: _ClassVar[int]
    DEVICE_CLASS_FIELD_NUMBER: _ClassVar[int]
    TIMER_VISIBLE_FIELD_NUMBER: _ClassVar[int]
    TAP_CHECK_PASSED_FIELD_NUMBER: _ClassVar[int]
    BASELINE_RT_MS_FIELD_NUMBER: _ClassVar[int]
    IS_REPEAT_FIELD_NUMBER: _ClassVar[int]
    IS_SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    INSTRUMENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    ITEM_SET_VERSION_FIELD_NUMBER: _ClassVar[int]
    CORRECT_FIELD_NUMBER: _ClassVar[int]
    ANSWERED_FIELD_NUMBER: _ClassVar[int]
    EXPIRED_FIELD_NUMBER: _ClassVar[int]
    MEAN_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    DURATION_S_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    REVIEW_REASON_FIELD_NUMBER: _ClassVar[int]
    REVIEW_NOTE_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_AT_FIELD_NUMBER: _ClassVar[int]
    BLOCKS_EXCLUDED_FIELD_NUMBER: _ClassVar[int]
    RECALL_STRATEGY_FIELD_NUMBER: _ClassVar[int]
    BASELINE_RT_SD_MS_FIELD_NUMBER: _ClassVar[int]
    REPEAT_MATCHED_BY_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_NO_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_NO_STRONGEST_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_SOURCE_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_SOURCES_DISAGREE_FIELD_NUMBER: _ClassVar[int]
    PRIOR_BY_ACCOUNT_FIELD_NUMBER: _ClassVar[int]
    PRIOR_BY_EMAIL_FIELD_NUMBER: _ClassVar[int]
    PRIOR_BY_COOKIE_FIELD_NUMBER: _ClassVar[int]
    KEY_VERSION_FIELD_NUMBER: _ClassVar[int]
    WANTS_RESULTS_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_BY_NAME_FIELD_NUMBER: _ClassVar[int]
    PRIOR_SITTINGS_FIELD_NUMBER: _ClassVar[int]
    PARTICIPANT_EMAIL_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    status: str
    display_name: str
    age_range: str
    education: str
    occupation: str
    gave_email: bool
    audio_mode: str
    device_class: str
    timer_visible: bool
    tap_check_passed: bool
    baseline_rt_ms: int
    is_repeat: bool
    is_synthetic: bool
    instrument_version: str
    item_set_version: str
    correct: int
    answered: int
    expired: int
    mean_confidence: int
    duration_s: int
    started_at: str
    review_status: str
    review_reason: str
    review_note: str
    reviewed_at: str
    blocks_excluded: int
    recall_strategy: str
    baseline_rt_sd_ms: int
    repeat_matched_by: str
    attempt_no: int
    attempt_no_strongest: int
    attempt_source: str
    attempt_sources_disagree: bool
    prior_by_account: int
    prior_by_email: int
    prior_by_cookie: int
    key_version: str
    wants_results: bool
    finished_at: str
    reviewed_by_name: str
    prior_sittings: DecisionTestPriorSittings
    participant_email: str
    def __init__(self, session_key: _Optional[str] = ..., status: _Optional[str] = ..., display_name: _Optional[str] = ..., age_range: _Optional[str] = ..., education: _Optional[str] = ..., occupation: _Optional[str] = ..., gave_email: _Optional[bool] = ..., audio_mode: _Optional[str] = ..., device_class: _Optional[str] = ..., timer_visible: _Optional[bool] = ..., tap_check_passed: _Optional[bool] = ..., baseline_rt_ms: _Optional[int] = ..., is_repeat: _Optional[bool] = ..., is_synthetic: _Optional[bool] = ..., instrument_version: _Optional[str] = ..., item_set_version: _Optional[str] = ..., correct: _Optional[int] = ..., answered: _Optional[int] = ..., expired: _Optional[int] = ..., mean_confidence: _Optional[int] = ..., duration_s: _Optional[int] = ..., started_at: _Optional[str] = ..., review_status: _Optional[str] = ..., review_reason: _Optional[str] = ..., review_note: _Optional[str] = ..., reviewed_at: _Optional[str] = ..., blocks_excluded: _Optional[int] = ..., recall_strategy: _Optional[str] = ..., baseline_rt_sd_ms: _Optional[int] = ..., repeat_matched_by: _Optional[str] = ..., attempt_no: _Optional[int] = ..., attempt_no_strongest: _Optional[int] = ..., attempt_source: _Optional[str] = ..., attempt_sources_disagree: _Optional[bool] = ..., prior_by_account: _Optional[int] = ..., prior_by_email: _Optional[int] = ..., prior_by_cookie: _Optional[int] = ..., key_version: _Optional[str] = ..., wants_results: _Optional[bool] = ..., finished_at: _Optional[str] = ..., reviewed_by_name: _Optional[str] = ..., prior_sittings: _Optional[_Union[DecisionTestPriorSittings, _Mapping]] = ..., participant_email: _Optional[str] = ...) -> None: ...

class DecisionTestPriorSittings(_message.Message):
    __slots__ = ("by_account", "by_email", "by_cookie")
    BY_ACCOUNT_FIELD_NUMBER: _ClassVar[int]
    BY_EMAIL_FIELD_NUMBER: _ClassVar[int]
    BY_COOKIE_FIELD_NUMBER: _ClassVar[int]
    by_account: int
    by_email: int
    by_cookie: int
    def __init__(self, by_account: _Optional[int] = ..., by_email: _Optional[int] = ..., by_cookie: _Optional[int] = ...) -> None: ...

class DecisionTestDrawnItem(_message.Message):
    __slots__ = ("position", "block_no", "item_code", "family", "answered", "fixture")
    POSITION_FIELD_NUMBER: _ClassVar[int]
    BLOCK_NO_FIELD_NUMBER: _ClassVar[int]
    ITEM_CODE_FIELD_NUMBER: _ClassVar[int]
    FAMILY_FIELD_NUMBER: _ClassVar[int]
    ANSWERED_FIELD_NUMBER: _ClassVar[int]
    FIXTURE_FIELD_NUMBER: _ClassVar[int]
    position: int
    block_no: int
    item_code: str
    family: str
    answered: bool
    fixture: bool
    def __init__(self, position: _Optional[int] = ..., block_no: _Optional[int] = ..., item_code: _Optional[str] = ..., family: _Optional[str] = ..., answered: _Optional[bool] = ..., fixture: _Optional[bool] = ...) -> None: ...

class DecisionTestItemPool(_message.Message):
    __slots__ = ("category", "real_items", "fixtures", "per_test", "spare", "can_vary")
    CATEGORY_FIELD_NUMBER: _ClassVar[int]
    REAL_ITEMS_FIELD_NUMBER: _ClassVar[int]
    FIXTURES_FIELD_NUMBER: _ClassVar[int]
    PER_TEST_FIELD_NUMBER: _ClassVar[int]
    SPARE_FIELD_NUMBER: _ClassVar[int]
    CAN_VARY_FIELD_NUMBER: _ClassVar[int]
    category: str
    real_items: int
    fixtures: int
    per_test: int
    spare: int
    can_vary: bool
    def __init__(self, category: _Optional[str] = ..., real_items: _Optional[int] = ..., fixtures: _Optional[int] = ..., per_test: _Optional[int] = ..., spare: _Optional[int] = ..., can_vary: _Optional[bool] = ...) -> None: ...

class GetDecisionTestAnalysisRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetDecisionTestAnalysisResponse(_message.Message):
    __slots__ = ("load_curve", "calibration", "thresholds")
    LOAD_CURVE_FIELD_NUMBER: _ClassVar[int]
    CALIBRATION_FIELD_NUMBER: _ClassVar[int]
    THRESHOLDS_FIELD_NUMBER: _ClassVar[int]
    load_curve: _containers.RepeatedCompositeFieldContainer[DecisionTestLoadPoint]
    calibration: _containers.RepeatedCompositeFieldContainer[DecisionTestCalibrationPoint]
    thresholds: _containers.RepeatedCompositeFieldContainer[DecisionTestThreshold]
    def __init__(self, load_curve: _Optional[_Iterable[_Union[DecisionTestLoadPoint, _Mapping]]] = ..., calibration: _Optional[_Iterable[_Union[DecisionTestCalibrationPoint, _Mapping]]] = ..., thresholds: _Optional[_Iterable[_Union[DecisionTestThreshold, _Mapping]]] = ...) -> None: ...

class DecisionTestLoadPoint(_message.Message):
    __slots__ = ("item_set_version", "instrument_version", "load", "load_rank", "sessions", "sessions_unreviewed", "sessions_first_attempt", "sessions_repeat", "answers", "accuracy_pct", "lure_pct", "expiry_pct", "mean_confidence", "gap_pct", "confidently_wrong_pct", "mean_brier", "families")
    ITEM_SET_VERSION_FIELD_NUMBER: _ClassVar[int]
    INSTRUMENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    LOAD_FIELD_NUMBER: _ClassVar[int]
    LOAD_RANK_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_UNREVIEWED_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_FIRST_ATTEMPT_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_REPEAT_FIELD_NUMBER: _ClassVar[int]
    ANSWERS_FIELD_NUMBER: _ClassVar[int]
    ACCURACY_PCT_FIELD_NUMBER: _ClassVar[int]
    LURE_PCT_FIELD_NUMBER: _ClassVar[int]
    EXPIRY_PCT_FIELD_NUMBER: _ClassVar[int]
    MEAN_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    GAP_PCT_FIELD_NUMBER: _ClassVar[int]
    CONFIDENTLY_WRONG_PCT_FIELD_NUMBER: _ClassVar[int]
    MEAN_BRIER_FIELD_NUMBER: _ClassVar[int]
    FAMILIES_FIELD_NUMBER: _ClassVar[int]
    item_set_version: str
    instrument_version: str
    load: str
    load_rank: int
    sessions: int
    sessions_unreviewed: int
    sessions_first_attempt: int
    sessions_repeat: int
    answers: int
    accuracy_pct: int
    lure_pct: int
    expiry_pct: int
    mean_confidence: int
    gap_pct: int
    confidently_wrong_pct: int
    mean_brier: float
    families: str
    def __init__(self, item_set_version: _Optional[str] = ..., instrument_version: _Optional[str] = ..., load: _Optional[str] = ..., load_rank: _Optional[int] = ..., sessions: _Optional[int] = ..., sessions_unreviewed: _Optional[int] = ..., sessions_first_attempt: _Optional[int] = ..., sessions_repeat: _Optional[int] = ..., answers: _Optional[int] = ..., accuracy_pct: _Optional[int] = ..., lure_pct: _Optional[int] = ..., expiry_pct: _Optional[int] = ..., mean_confidence: _Optional[int] = ..., gap_pct: _Optional[int] = ..., confidently_wrong_pct: _Optional[int] = ..., mean_brier: _Optional[float] = ..., families: _Optional[str] = ...) -> None: ...

class DecisionTestCalibrationPoint(_message.Message):
    __slots__ = ("item_set_version", "instrument_version", "load", "load_rank", "confidence_band", "answers", "accuracy_pct", "overclaim_pct", "mean_brier")
    ITEM_SET_VERSION_FIELD_NUMBER: _ClassVar[int]
    INSTRUMENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    LOAD_FIELD_NUMBER: _ClassVar[int]
    LOAD_RANK_FIELD_NUMBER: _ClassVar[int]
    CONFIDENCE_BAND_FIELD_NUMBER: _ClassVar[int]
    ANSWERS_FIELD_NUMBER: _ClassVar[int]
    ACCURACY_PCT_FIELD_NUMBER: _ClassVar[int]
    OVERCLAIM_PCT_FIELD_NUMBER: _ClassVar[int]
    MEAN_BRIER_FIELD_NUMBER: _ClassVar[int]
    item_set_version: str
    instrument_version: str
    load: str
    load_rank: int
    confidence_band: int
    answers: int
    accuracy_pct: int
    overclaim_pct: int
    mean_brier: float
    def __init__(self, item_set_version: _Optional[str] = ..., instrument_version: _Optional[str] = ..., load: _Optional[str] = ..., load_rank: _Optional[int] = ..., confidence_band: _Optional[int] = ..., answers: _Optional[int] = ..., accuracy_pct: _Optional[int] = ..., overclaim_pct: _Optional[int] = ..., mean_brier: _Optional[float] = ...) -> None: ...

class DecisionTestThreshold(_message.Message):
    __slots__ = ("session_key", "attempt_no", "review_status", "accuracy_pct", "gap_pct", "fatigue_delta_pct", "lured_at_rank", "lured_at_load", "lured_in_control", "confidently_wrong")
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    ATTEMPT_NO_FIELD_NUMBER: _ClassVar[int]
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    ACCURACY_PCT_FIELD_NUMBER: _ClassVar[int]
    GAP_PCT_FIELD_NUMBER: _ClassVar[int]
    FATIGUE_DELTA_PCT_FIELD_NUMBER: _ClassVar[int]
    LURED_AT_RANK_FIELD_NUMBER: _ClassVar[int]
    LURED_AT_LOAD_FIELD_NUMBER: _ClassVar[int]
    LURED_IN_CONTROL_FIELD_NUMBER: _ClassVar[int]
    CONFIDENTLY_WRONG_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    attempt_no: int
    review_status: str
    accuracy_pct: int
    gap_pct: int
    fatigue_delta_pct: int
    lured_at_rank: int
    lured_at_load: str
    lured_in_control: bool
    confidently_wrong: int
    def __init__(self, session_key: _Optional[str] = ..., attempt_no: _Optional[int] = ..., review_status: _Optional[str] = ..., accuracy_pct: _Optional[int] = ..., gap_pct: _Optional[int] = ..., fatigue_delta_pct: _Optional[int] = ..., lured_at_rank: _Optional[int] = ..., lured_at_load: _Optional[str] = ..., lured_in_control: _Optional[bool] = ..., confidently_wrong: _Optional[int] = ...) -> None: ...

class ExportDecisionTestRunRequest(_message.Message):
    __slots__ = ("session_key", "include_key")
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    INCLUDE_KEY_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    include_key: bool
    def __init__(self, session_key: _Optional[str] = ..., include_key: _Optional[bool] = ...) -> None: ...

class ExportDecisionTestRunResponse(_message.Message):
    __slots__ = ("filename_stem", "blocks_csv", "answers_csv", "block_rows", "answer_rows")
    FILENAME_STEM_FIELD_NUMBER: _ClassVar[int]
    BLOCKS_CSV_FIELD_NUMBER: _ClassVar[int]
    ANSWERS_CSV_FIELD_NUMBER: _ClassVar[int]
    BLOCK_ROWS_FIELD_NUMBER: _ClassVar[int]
    ANSWER_ROWS_FIELD_NUMBER: _ClassVar[int]
    filename_stem: str
    blocks_csv: str
    answers_csv: str
    block_rows: int
    answer_rows: int
    def __init__(self, filename_stem: _Optional[str] = ..., blocks_csv: _Optional[str] = ..., answers_csv: _Optional[str] = ..., block_rows: _Optional[int] = ..., answer_rows: _Optional[int] = ...) -> None: ...

class GetDecisionTestRunRequest(_message.Message):
    __slots__ = ("session_key",)
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    def __init__(self, session_key: _Optional[str] = ...) -> None: ...

class GetDecisionTestRunResponse(_message.Message):
    __slots__ = ("run", "blocks", "answers", "review_history", "drawn_items", "report")
    RUN_FIELD_NUMBER: _ClassVar[int]
    BLOCKS_FIELD_NUMBER: _ClassVar[int]
    ANSWERS_FIELD_NUMBER: _ClassVar[int]
    REVIEW_HISTORY_FIELD_NUMBER: _ClassVar[int]
    DRAWN_ITEMS_FIELD_NUMBER: _ClassVar[int]
    REPORT_FIELD_NUMBER: _ClassVar[int]
    run: DecisionTestRun
    blocks: _containers.RepeatedCompositeFieldContainer[DecisionTestBlock]
    answers: _containers.RepeatedCompositeFieldContainer[DecisionTestAnswer]
    review_history: _containers.RepeatedCompositeFieldContainer[DecisionTestReviewEvent]
    drawn_items: _containers.RepeatedCompositeFieldContainer[DecisionTestDrawnItem]
    report: DecisionTestReport
    def __init__(self, run: _Optional[_Union[DecisionTestRun, _Mapping]] = ..., blocks: _Optional[_Iterable[_Union[DecisionTestBlock, _Mapping]]] = ..., answers: _Optional[_Iterable[_Union[DecisionTestAnswer, _Mapping]]] = ..., review_history: _Optional[_Iterable[_Union[DecisionTestReviewEvent, _Mapping]]] = ..., drawn_items: _Optional[_Iterable[_Union[DecisionTestDrawnItem, _Mapping]]] = ..., report: _Optional[_Union[DecisionTestReport, _Mapping]] = ...) -> None: ...

class DecisionTestReport(_message.Message):
    __slots__ = ("state", "version", "generated_at", "compared", "no_ranking_reason", "others", "score", "total", "rank", "group_size", "percentile", "participant_pages", "owner_pages", "template", "error", "emailed_at", "emailed_by", "can_send", "participant_filename", "owner_filename", "engine")
    STATE_FIELD_NUMBER: _ClassVar[int]
    VERSION_FIELD_NUMBER: _ClassVar[int]
    GENERATED_AT_FIELD_NUMBER: _ClassVar[int]
    COMPARED_FIELD_NUMBER: _ClassVar[int]
    NO_RANKING_REASON_FIELD_NUMBER: _ClassVar[int]
    OTHERS_FIELD_NUMBER: _ClassVar[int]
    SCORE_FIELD_NUMBER: _ClassVar[int]
    TOTAL_FIELD_NUMBER: _ClassVar[int]
    RANK_FIELD_NUMBER: _ClassVar[int]
    GROUP_SIZE_FIELD_NUMBER: _ClassVar[int]
    PERCENTILE_FIELD_NUMBER: _ClassVar[int]
    PARTICIPANT_PAGES_FIELD_NUMBER: _ClassVar[int]
    OWNER_PAGES_FIELD_NUMBER: _ClassVar[int]
    TEMPLATE_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    EMAILED_AT_FIELD_NUMBER: _ClassVar[int]
    EMAILED_BY_FIELD_NUMBER: _ClassVar[int]
    CAN_SEND_FIELD_NUMBER: _ClassVar[int]
    PARTICIPANT_FILENAME_FIELD_NUMBER: _ClassVar[int]
    OWNER_FILENAME_FIELD_NUMBER: _ClassVar[int]
    ENGINE_FIELD_NUMBER: _ClassVar[int]
    state: str
    version: int
    generated_at: str
    compared: bool
    no_ranking_reason: str
    others: int
    score: int
    total: int
    rank: int
    group_size: int
    percentile: float
    participant_pages: int
    owner_pages: int
    template: str
    error: str
    emailed_at: str
    emailed_by: str
    can_send: bool
    participant_filename: str
    owner_filename: str
    engine: str
    def __init__(self, state: _Optional[str] = ..., version: _Optional[int] = ..., generated_at: _Optional[str] = ..., compared: _Optional[bool] = ..., no_ranking_reason: _Optional[str] = ..., others: _Optional[int] = ..., score: _Optional[int] = ..., total: _Optional[int] = ..., rank: _Optional[int] = ..., group_size: _Optional[int] = ..., percentile: _Optional[float] = ..., participant_pages: _Optional[int] = ..., owner_pages: _Optional[int] = ..., template: _Optional[str] = ..., error: _Optional[str] = ..., emailed_at: _Optional[str] = ..., emailed_by: _Optional[str] = ..., can_send: _Optional[bool] = ..., participant_filename: _Optional[str] = ..., owner_filename: _Optional[str] = ..., engine: _Optional[str] = ...) -> None: ...

class DownloadDecisionTestReportRequest(_message.Message):
    __slots__ = ("session_key", "copy")
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    COPY_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    copy: DecisionTestReportCopy
    def __init__(self, session_key: _Optional[str] = ..., copy: _Optional[_Union[DecisionTestReportCopy, str]] = ...) -> None: ...

class DownloadDecisionTestReportResponse(_message.Message):
    __slots__ = ("filename", "pdf", "version")
    FILENAME_FIELD_NUMBER: _ClassVar[int]
    PDF_FIELD_NUMBER: _ClassVar[int]
    VERSION_FIELD_NUMBER: _ClassVar[int]
    filename: str
    pdf: bytes
    version: int
    def __init__(self, filename: _Optional[str] = ..., pdf: _Optional[bytes] = ..., version: _Optional[int] = ...) -> None: ...

class GenerateDecisionTestReportRequest(_message.Message):
    __slots__ = ("session_key",)
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    def __init__(self, session_key: _Optional[str] = ...) -> None: ...

class GenerateDecisionTestReportResponse(_message.Message):
    __slots__ = ("report",)
    REPORT_FIELD_NUMBER: _ClassVar[int]
    report: DecisionTestReport
    def __init__(self, report: _Optional[_Union[DecisionTestReport, _Mapping]] = ...) -> None: ...

class SendDecisionTestReportRequest(_message.Message):
    __slots__ = ("session_key",)
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    def __init__(self, session_key: _Optional[str] = ...) -> None: ...

class SendDecisionTestReportResponse(_message.Message):
    __slots__ = ("report",)
    REPORT_FIELD_NUMBER: _ClassVar[int]
    report: DecisionTestReport
    def __init__(self, report: _Optional[_Union[DecisionTestReport, _Mapping]] = ...) -> None: ...

class ExportDecisionTestDataRequest(_message.Message):
    __slots__ = ("include_synthetic", "include_excluded")
    INCLUDE_SYNTHETIC_FIELD_NUMBER: _ClassVar[int]
    INCLUDE_EXCLUDED_FIELD_NUMBER: _ClassVar[int]
    include_synthetic: bool
    include_excluded: bool
    def __init__(self, include_synthetic: _Optional[bool] = ..., include_excluded: _Optional[bool] = ...) -> None: ...

class ReviewDecisionTestRunRequest(_message.Message):
    __slots__ = ("session_key", "block_no", "status", "reason", "note")
    SESSION_KEY_FIELD_NUMBER: _ClassVar[int]
    BLOCK_NO_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    session_key: str
    block_no: int
    status: str
    reason: str
    note: str
    def __init__(self, session_key: _Optional[str] = ..., block_no: _Optional[int] = ..., status: _Optional[str] = ..., reason: _Optional[str] = ..., note: _Optional[str] = ...) -> None: ...

class ReviewDecisionTestRunResponse(_message.Message):
    __slots__ = ("run",)
    RUN_FIELD_NUMBER: _ClassVar[int]
    run: DecisionTestRun
    def __init__(self, run: _Optional[_Union[DecisionTestRun, _Mapping]] = ...) -> None: ...

class ExportDecisionTestDataResponse(_message.Message):
    __slots__ = ("csv", "filename", "rows", "sessions")
    CSV_FIELD_NUMBER: _ClassVar[int]
    FILENAME_FIELD_NUMBER: _ClassVar[int]
    ROWS_FIELD_NUMBER: _ClassVar[int]
    SESSIONS_FIELD_NUMBER: _ClassVar[int]
    csv: str
    filename: str
    rows: int
    sessions: int
    def __init__(self, csv: _Optional[str] = ..., filename: _Optional[str] = ..., rows: _Optional[int] = ..., sessions: _Optional[int] = ...) -> None: ...

class DecisionTestReviewCounts(_message.Message):
    __slots__ = ("total", "unreviewed", "good", "incomplete", "hold", "do_not_use")
    TOTAL_FIELD_NUMBER: _ClassVar[int]
    UNREVIEWED_FIELD_NUMBER: _ClassVar[int]
    GOOD_FIELD_NUMBER: _ClassVar[int]
    INCOMPLETE_FIELD_NUMBER: _ClassVar[int]
    HOLD_FIELD_NUMBER: _ClassVar[int]
    DO_NOT_USE_FIELD_NUMBER: _ClassVar[int]
    total: int
    unreviewed: int
    good: int
    incomplete: int
    hold: int
    do_not_use: int
    def __init__(self, total: _Optional[int] = ..., unreviewed: _Optional[int] = ..., good: _Optional[int] = ..., incomplete: _Optional[int] = ..., hold: _Optional[int] = ..., do_not_use: _Optional[int] = ...) -> None: ...

class DecisionTestBlock(_message.Message):
    __slots__ = ("block_no", "load", "correct", "total", "lure", "expired", "mean_confidence", "mean_latency_ms", "presented_digits", "expected_digits", "response_digits", "recall_outcome", "memory_failure_pct", "review_status", "review_note", "digits_correct", "digits_held", "recall_latency_ms", "mean_latency_vs_baseline")
    BLOCK_NO_FIELD_NUMBER: _ClassVar[int]
    LOAD_FIELD_NUMBER: _ClassVar[int]
    CORRECT_FIELD_NUMBER: _ClassVar[int]
    TOTAL_FIELD_NUMBER: _ClassVar[int]
    LURE_FIELD_NUMBER: _ClassVar[int]
    EXPIRED_FIELD_NUMBER: _ClassVar[int]
    MEAN_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    MEAN_LATENCY_MS_FIELD_NUMBER: _ClassVar[int]
    PRESENTED_DIGITS_FIELD_NUMBER: _ClassVar[int]
    EXPECTED_DIGITS_FIELD_NUMBER: _ClassVar[int]
    RESPONSE_DIGITS_FIELD_NUMBER: _ClassVar[int]
    RECALL_OUTCOME_FIELD_NUMBER: _ClassVar[int]
    MEMORY_FAILURE_PCT_FIELD_NUMBER: _ClassVar[int]
    REVIEW_STATUS_FIELD_NUMBER: _ClassVar[int]
    REVIEW_NOTE_FIELD_NUMBER: _ClassVar[int]
    DIGITS_CORRECT_FIELD_NUMBER: _ClassVar[int]
    DIGITS_HELD_FIELD_NUMBER: _ClassVar[int]
    RECALL_LATENCY_MS_FIELD_NUMBER: _ClassVar[int]
    MEAN_LATENCY_VS_BASELINE_FIELD_NUMBER: _ClassVar[int]
    block_no: int
    load: str
    correct: int
    total: int
    lure: int
    expired: int
    mean_confidence: int
    mean_latency_ms: int
    presented_digits: str
    expected_digits: str
    response_digits: str
    recall_outcome: str
    memory_failure_pct: int
    review_status: str
    review_note: str
    digits_correct: int
    digits_held: int
    recall_latency_ms: int
    mean_latency_vs_baseline: float
    def __init__(self, block_no: _Optional[int] = ..., load: _Optional[str] = ..., correct: _Optional[int] = ..., total: _Optional[int] = ..., lure: _Optional[int] = ..., expired: _Optional[int] = ..., mean_confidence: _Optional[int] = ..., mean_latency_ms: _Optional[int] = ..., presented_digits: _Optional[str] = ..., expected_digits: _Optional[str] = ..., response_digits: _Optional[str] = ..., recall_outcome: _Optional[str] = ..., memory_failure_pct: _Optional[int] = ..., review_status: _Optional[str] = ..., review_note: _Optional[str] = ..., digits_correct: _Optional[int] = ..., digits_held: _Optional[int] = ..., recall_latency_ms: _Optional[int] = ..., mean_latency_vs_baseline: _Optional[float] = ...) -> None: ...

class DecisionTestAnswer(_message.Message):
    __slots__ = ("position", "block_no", "item_code", "item_family", "outcome", "confidence", "latency_ms", "prompt", "chosen_text", "correct_text", "chosen_index", "position_in_block", "item_version", "is_lure", "confidently_wrong", "confidently_lured", "latency_vs_baseline", "brier")
    POSITION_FIELD_NUMBER: _ClassVar[int]
    BLOCK_NO_FIELD_NUMBER: _ClassVar[int]
    ITEM_CODE_FIELD_NUMBER: _ClassVar[int]
    ITEM_FAMILY_FIELD_NUMBER: _ClassVar[int]
    OUTCOME_FIELD_NUMBER: _ClassVar[int]
    CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    LATENCY_MS_FIELD_NUMBER: _ClassVar[int]
    PROMPT_FIELD_NUMBER: _ClassVar[int]
    CHOSEN_TEXT_FIELD_NUMBER: _ClassVar[int]
    CORRECT_TEXT_FIELD_NUMBER: _ClassVar[int]
    CHOSEN_INDEX_FIELD_NUMBER: _ClassVar[int]
    POSITION_IN_BLOCK_FIELD_NUMBER: _ClassVar[int]
    ITEM_VERSION_FIELD_NUMBER: _ClassVar[int]
    IS_LURE_FIELD_NUMBER: _ClassVar[int]
    CONFIDENTLY_WRONG_FIELD_NUMBER: _ClassVar[int]
    CONFIDENTLY_LURED_FIELD_NUMBER: _ClassVar[int]
    LATENCY_VS_BASELINE_FIELD_NUMBER: _ClassVar[int]
    BRIER_FIELD_NUMBER: _ClassVar[int]
    position: int
    block_no: int
    item_code: str
    item_family: str
    outcome: str
    confidence: int
    latency_ms: int
    prompt: str
    chosen_text: str
    correct_text: str
    chosen_index: int
    position_in_block: int
    item_version: int
    is_lure: bool
    confidently_wrong: bool
    confidently_lured: bool
    latency_vs_baseline: float
    brier: float
    def __init__(self, position: _Optional[int] = ..., block_no: _Optional[int] = ..., item_code: _Optional[str] = ..., item_family: _Optional[str] = ..., outcome: _Optional[str] = ..., confidence: _Optional[int] = ..., latency_ms: _Optional[int] = ..., prompt: _Optional[str] = ..., chosen_text: _Optional[str] = ..., correct_text: _Optional[str] = ..., chosen_index: _Optional[int] = ..., position_in_block: _Optional[int] = ..., item_version: _Optional[int] = ..., is_lure: _Optional[bool] = ..., confidently_wrong: _Optional[bool] = ..., confidently_lured: _Optional[bool] = ..., latency_vs_baseline: _Optional[float] = ..., brier: _Optional[float] = ...) -> None: ...

class DecisionTestReviewEvent(_message.Message):
    __slots__ = ("block_no", "status", "reason", "note", "reviewed_by", "created_at")
    BLOCK_NO_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    NOTE_FIELD_NUMBER: _ClassVar[int]
    REVIEWED_BY_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    block_no: int
    status: str
    reason: str
    note: str
    reviewed_by: str
    created_at: str
    def __init__(self, block_no: _Optional[int] = ..., status: _Optional[str] = ..., reason: _Optional[str] = ..., note: _Optional[str] = ..., reviewed_by: _Optional[str] = ..., created_at: _Optional[str] = ...) -> None: ...

class SetMemberPilotApprovedRequest(_message.Message):
    __slots__ = ("member_id", "approved", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    APPROVED_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    approved: bool
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., approved: _Optional[bool] = ..., reason: _Optional[str] = ...) -> None: ...

class SetMemberPilotApprovedResponse(_message.Message):
    __slots__ = ("member",)
    MEMBER_FIELD_NUMBER: _ClassVar[int]
    member: MemberRecord
    def __init__(self, member: _Optional[_Union[MemberRecord, _Mapping]] = ...) -> None: ...

class AgentPassword(_message.Message):
    __slots__ = ("id", "created_at", "expires_at", "used_at", "revoked_at", "created_by", "reason", "state", "session_live")
    ID_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    USED_AT_FIELD_NUMBER: _ClassVar[int]
    REVOKED_AT_FIELD_NUMBER: _ClassVar[int]
    CREATED_BY_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    STATE_FIELD_NUMBER: _ClassVar[int]
    SESSION_LIVE_FIELD_NUMBER: _ClassVar[int]
    id: str
    created_at: _timestamp_pb2.Timestamp
    expires_at: _timestamp_pb2.Timestamp
    used_at: _timestamp_pb2.Timestamp
    revoked_at: _timestamp_pb2.Timestamp
    created_by: str
    reason: str
    state: str
    session_live: bool
    def __init__(self, id: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., used_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., revoked_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., created_by: _Optional[str] = ..., reason: _Optional[str] = ..., state: _Optional[str] = ..., session_live: _Optional[bool] = ...) -> None: ...

class CreateAgentPasswordRequest(_message.Message):
    __slots__ = ("reason",)
    REASON_FIELD_NUMBER: _ClassVar[int]
    reason: str
    def __init__(self, reason: _Optional[str] = ...) -> None: ...

class CreateAgentPasswordResponse(_message.Message):
    __slots__ = ("password", "plaintext", "username")
    PASSWORD_FIELD_NUMBER: _ClassVar[int]
    PLAINTEXT_FIELD_NUMBER: _ClassVar[int]
    USERNAME_FIELD_NUMBER: _ClassVar[int]
    password: AgentPassword
    plaintext: str
    username: str
    def __init__(self, password: _Optional[_Union[AgentPassword, _Mapping]] = ..., plaintext: _Optional[str] = ..., username: _Optional[str] = ...) -> None: ...

class ListAgentPasswordsRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListAgentPasswordsResponse(_message.Message):
    __slots__ = ("passwords", "live_sessions", "username")
    PASSWORDS_FIELD_NUMBER: _ClassVar[int]
    LIVE_SESSIONS_FIELD_NUMBER: _ClassVar[int]
    USERNAME_FIELD_NUMBER: _ClassVar[int]
    passwords: _containers.RepeatedCompositeFieldContainer[AgentPassword]
    live_sessions: int
    username: str
    def __init__(self, passwords: _Optional[_Iterable[_Union[AgentPassword, _Mapping]]] = ..., live_sessions: _Optional[int] = ..., username: _Optional[str] = ...) -> None: ...

class RevokeAgentPasswordRequest(_message.Message):
    __slots__ = ("id", "reason")
    ID_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    id: str
    reason: str
    def __init__(self, id: _Optional[str] = ..., reason: _Optional[str] = ...) -> None: ...

class RevokeAgentPasswordResponse(_message.Message):
    __slots__ = ("password",)
    PASSWORD_FIELD_NUMBER: _ClassVar[int]
    password: AgentPassword
    def __init__(self, password: _Optional[_Union[AgentPassword, _Mapping]] = ...) -> None: ...

class RevokeAgentSessionsRequest(_message.Message):
    __slots__ = ("reason",)
    REASON_FIELD_NUMBER: _ClassVar[int]
    reason: str
    def __init__(self, reason: _Optional[str] = ...) -> None: ...

class RevokeAgentSessionsResponse(_message.Message):
    __slots__ = ("revoked",)
    REVOKED_FIELD_NUMBER: _ClassVar[int]
    revoked: int
    def __init__(self, revoked: _Optional[int] = ...) -> None: ...

class ServiceToken(_message.Message):
    __slots__ = ("id", "name", "scopes", "state", "created_at", "created_by", "create_reason", "expires_at", "last_used_at", "use_count", "revoked_at", "revoked_by", "revoke_reason", "days_to_expiry")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    SCOPES_FIELD_NUMBER: _ClassVar[int]
    STATE_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    CREATED_BY_FIELD_NUMBER: _ClassVar[int]
    CREATE_REASON_FIELD_NUMBER: _ClassVar[int]
    EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    LAST_USED_AT_FIELD_NUMBER: _ClassVar[int]
    USE_COUNT_FIELD_NUMBER: _ClassVar[int]
    REVOKED_AT_FIELD_NUMBER: _ClassVar[int]
    REVOKED_BY_FIELD_NUMBER: _ClassVar[int]
    REVOKE_REASON_FIELD_NUMBER: _ClassVar[int]
    DAYS_TO_EXPIRY_FIELD_NUMBER: _ClassVar[int]
    id: str
    name: str
    scopes: _containers.RepeatedScalarFieldContainer[str]
    state: str
    created_at: _timestamp_pb2.Timestamp
    created_by: str
    create_reason: str
    expires_at: _timestamp_pb2.Timestamp
    last_used_at: _timestamp_pb2.Timestamp
    use_count: int
    revoked_at: _timestamp_pb2.Timestamp
    revoked_by: str
    revoke_reason: str
    days_to_expiry: int
    def __init__(self, id: _Optional[str] = ..., name: _Optional[str] = ..., scopes: _Optional[_Iterable[str]] = ..., state: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., created_by: _Optional[str] = ..., create_reason: _Optional[str] = ..., expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., last_used_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., use_count: _Optional[int] = ..., revoked_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., revoked_by: _Optional[str] = ..., revoke_reason: _Optional[str] = ..., days_to_expiry: _Optional[int] = ...) -> None: ...

class CreateServiceTokenRequest(_message.Message):
    __slots__ = ("name", "scopes", "expires_in_days", "reason")
    NAME_FIELD_NUMBER: _ClassVar[int]
    SCOPES_FIELD_NUMBER: _ClassVar[int]
    EXPIRES_IN_DAYS_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    name: str
    scopes: _containers.RepeatedScalarFieldContainer[str]
    expires_in_days: int
    reason: str
    def __init__(self, name: _Optional[str] = ..., scopes: _Optional[_Iterable[str]] = ..., expires_in_days: _Optional[int] = ..., reason: _Optional[str] = ...) -> None: ...

class CreateServiceTokenResponse(_message.Message):
    __slots__ = ("token", "plaintext")
    TOKEN_FIELD_NUMBER: _ClassVar[int]
    PLAINTEXT_FIELD_NUMBER: _ClassVar[int]
    token: ServiceToken
    plaintext: str
    def __init__(self, token: _Optional[_Union[ServiceToken, _Mapping]] = ..., plaintext: _Optional[str] = ...) -> None: ...

class ListServiceTokensRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListServiceTokensResponse(_message.Message):
    __slots__ = ("tokens", "api_enabled")
    TOKENS_FIELD_NUMBER: _ClassVar[int]
    API_ENABLED_FIELD_NUMBER: _ClassVar[int]
    tokens: _containers.RepeatedCompositeFieldContainer[ServiceToken]
    api_enabled: bool
    def __init__(self, tokens: _Optional[_Iterable[_Union[ServiceToken, _Mapping]]] = ..., api_enabled: _Optional[bool] = ...) -> None: ...

class RevokeServiceTokenRequest(_message.Message):
    __slots__ = ("token_id", "reason")
    TOKEN_ID_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    token_id: str
    reason: str
    def __init__(self, token_id: _Optional[str] = ..., reason: _Optional[str] = ...) -> None: ...

class RevokeServiceTokenResponse(_message.Message):
    __slots__ = ("token",)
    TOKEN_FIELD_NUMBER: _ClassVar[int]
    token: ServiceToken
    def __init__(self, token: _Optional[_Union[ServiceToken, _Mapping]] = ...) -> None: ...

class GetServiceTokenUsageRequest(_message.Message):
    __slots__ = ("token_id",)
    TOKEN_ID_FIELD_NUMBER: _ClassVar[int]
    token_id: str
    def __init__(self, token_id: _Optional[str] = ...) -> None: ...

class GetServiceTokenUsageResponse(_message.Message):
    __slots__ = ("token", "entries")
    TOKEN_FIELD_NUMBER: _ClassVar[int]
    ENTRIES_FIELD_NUMBER: _ClassVar[int]
    token: ServiceToken
    entries: _containers.RepeatedCompositeFieldContainer[AuditEntry]
    def __init__(self, token: _Optional[_Union[ServiceToken, _Mapping]] = ..., entries: _Optional[_Iterable[_Union[AuditEntry, _Mapping]]] = ...) -> None: ...

class DeleteMemberRequest(_message.Message):
    __slots__ = ("member_id", "reason")
    MEMBER_ID_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    member_id: str
    reason: str
    def __init__(self, member_id: _Optional[str] = ..., reason: _Optional[str] = ...) -> None: ...

class DeleteMemberResponse(_message.Message):
    __slots__ = ("email",)
    EMAIL_FIELD_NUMBER: _ClassVar[int]
    email: str
    def __init__(self, email: _Optional[str] = ...) -> None: ...
