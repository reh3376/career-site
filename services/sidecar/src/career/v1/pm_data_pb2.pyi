import datetime

from buf.validate import validate_pb2 as _validate_pb2
from career.v1 import options_pb2 as _options_pb2
from google.protobuf import struct_pb2 as _struct_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class GetPmDataManifestRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetPmDataManifestResponse(_message.Message):
    __slots__ = ("token", "current_form_version", "current_consent_version", "form_versions", "consent_versions", "datasets", "counts", "max_updated_at", "limits", "codebook_version", "summaries_only")
    TOKEN_FIELD_NUMBER: _ClassVar[int]
    CURRENT_FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    CURRENT_CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSIONS_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSIONS_FIELD_NUMBER: _ClassVar[int]
    DATASETS_FIELD_NUMBER: _ClassVar[int]
    COUNTS_FIELD_NUMBER: _ClassVar[int]
    MAX_UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    LIMITS_FIELD_NUMBER: _ClassVar[int]
    CODEBOOK_VERSION_FIELD_NUMBER: _ClassVar[int]
    SUMMARIES_ONLY_FIELD_NUMBER: _ClassVar[int]
    token: PmDataToken
    current_form_version: str
    current_consent_version: str
    form_versions: _containers.RepeatedScalarFieldContainer[str]
    consent_versions: _containers.RepeatedScalarFieldContainer[str]
    datasets: _containers.RepeatedCompositeFieldContainer[PmDataDataset]
    counts: _containers.RepeatedCompositeFieldContainer[PmDataCount]
    max_updated_at: _timestamp_pb2.Timestamp
    limits: PmDataLimits
    codebook_version: str
    summaries_only: bool
    def __init__(self, token: _Optional[_Union[PmDataToken, _Mapping]] = ..., current_form_version: _Optional[str] = ..., current_consent_version: _Optional[str] = ..., form_versions: _Optional[_Iterable[str]] = ..., consent_versions: _Optional[_Iterable[str]] = ..., datasets: _Optional[_Iterable[_Union[PmDataDataset, _Mapping]]] = ..., counts: _Optional[_Iterable[_Union[PmDataCount, _Mapping]]] = ..., max_updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., limits: _Optional[_Union[PmDataLimits, _Mapping]] = ..., codebook_version: _Optional[str] = ..., summaries_only: _Optional[bool] = ...) -> None: ...

class PmDataToken(_message.Message):
    __slots__ = ("id", "name", "scopes", "expires_at")
    ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    SCOPES_FIELD_NUMBER: _ClassVar[int]
    EXPIRES_AT_FIELD_NUMBER: _ClassVar[int]
    id: str
    name: str
    scopes: _containers.RepeatedScalarFieldContainer[str]
    expires_at: _timestamp_pb2.Timestamp
    def __init__(self, id: _Optional[str] = ..., name: _Optional[str] = ..., scopes: _Optional[_Iterable[str]] = ..., expires_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class PmDataDataset(_message.Message):
    __slots__ = ("name", "columns")
    NAME_FIELD_NUMBER: _ClassVar[int]
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    name: str
    columns: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, name: _Optional[str] = ..., columns: _Optional[_Iterable[str]] = ...) -> None: ...

class PmDataCount(_message.Message):
    __slots__ = ("scope", "status", "respondents")
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    RESPONDENTS_FIELD_NUMBER: _ClassVar[int]
    scope: str
    status: str
    respondents: int
    def __init__(self, scope: _Optional[str] = ..., status: _Optional[str] = ..., respondents: _Optional[int] = ...) -> None: ...

class PmDataLimits(_message.Message):
    __slots__ = ("default_page_size", "max_page_size", "requests_per_minute", "exports_per_minute", "max_respondent_ids", "max_response_bytes", "max_select_columns", "max_conditions", "max_condition_depth", "max_in_values", "max_order_keys", "max_query_millis", "page_token_seconds", "min_group_size", "max_group_keys", "max_measures", "max_limit_per_group", "max_bin_edges", "max_partition_keys")
    DEFAULT_PAGE_SIZE_FIELD_NUMBER: _ClassVar[int]
    MAX_PAGE_SIZE_FIELD_NUMBER: _ClassVar[int]
    REQUESTS_PER_MINUTE_FIELD_NUMBER: _ClassVar[int]
    EXPORTS_PER_MINUTE_FIELD_NUMBER: _ClassVar[int]
    MAX_RESPONDENT_IDS_FIELD_NUMBER: _ClassVar[int]
    MAX_RESPONSE_BYTES_FIELD_NUMBER: _ClassVar[int]
    MAX_SELECT_COLUMNS_FIELD_NUMBER: _ClassVar[int]
    MAX_CONDITIONS_FIELD_NUMBER: _ClassVar[int]
    MAX_CONDITION_DEPTH_FIELD_NUMBER: _ClassVar[int]
    MAX_IN_VALUES_FIELD_NUMBER: _ClassVar[int]
    MAX_ORDER_KEYS_FIELD_NUMBER: _ClassVar[int]
    MAX_QUERY_MILLIS_FIELD_NUMBER: _ClassVar[int]
    PAGE_TOKEN_SECONDS_FIELD_NUMBER: _ClassVar[int]
    MIN_GROUP_SIZE_FIELD_NUMBER: _ClassVar[int]
    MAX_GROUP_KEYS_FIELD_NUMBER: _ClassVar[int]
    MAX_MEASURES_FIELD_NUMBER: _ClassVar[int]
    MAX_LIMIT_PER_GROUP_FIELD_NUMBER: _ClassVar[int]
    MAX_BIN_EDGES_FIELD_NUMBER: _ClassVar[int]
    MAX_PARTITION_KEYS_FIELD_NUMBER: _ClassVar[int]
    default_page_size: int
    max_page_size: int
    requests_per_minute: int
    exports_per_minute: int
    max_respondent_ids: int
    max_response_bytes: int
    max_select_columns: int
    max_conditions: int
    max_condition_depth: int
    max_in_values: int
    max_order_keys: int
    max_query_millis: int
    page_token_seconds: int
    min_group_size: int
    max_group_keys: int
    max_measures: int
    max_limit_per_group: int
    max_bin_edges: int
    max_partition_keys: int
    def __init__(self, default_page_size: _Optional[int] = ..., max_page_size: _Optional[int] = ..., requests_per_minute: _Optional[int] = ..., exports_per_minute: _Optional[int] = ..., max_respondent_ids: _Optional[int] = ..., max_response_bytes: _Optional[int] = ..., max_select_columns: _Optional[int] = ..., max_conditions: _Optional[int] = ..., max_condition_depth: _Optional[int] = ..., max_in_values: _Optional[int] = ..., max_order_keys: _Optional[int] = ..., max_query_millis: _Optional[int] = ..., page_token_seconds: _Optional[int] = ..., min_group_size: _Optional[int] = ..., max_group_keys: _Optional[int] = ..., max_measures: _Optional[int] = ..., max_limit_per_group: _Optional[int] = ..., max_bin_edges: _Optional[int] = ..., max_partition_keys: _Optional[int] = ...) -> None: ...

class ListPmRespondentsRequest(_message.Message):
    __slots__ = ("scope", "updated_since", "form_version", "page_size", "page_token")
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    UPDATED_SINCE_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    PAGE_SIZE_FIELD_NUMBER: _ClassVar[int]
    PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    scope: str
    updated_since: _timestamp_pb2.Timestamp
    form_version: str
    page_size: int
    page_token: str
    def __init__(self, scope: _Optional[str] = ..., updated_since: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., form_version: _Optional[str] = ..., page_size: _Optional[int] = ..., page_token: _Optional[str] = ...) -> None: ...

class ListPmRespondentsResponse(_message.Message):
    __slots__ = ("rows", "next_page_token", "row_count")
    ROWS_FIELD_NUMBER: _ClassVar[int]
    NEXT_PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    rows: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    next_page_token: str
    row_count: int
    def __init__(self, rows: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ..., next_page_token: _Optional[str] = ..., row_count: _Optional[int] = ...) -> None: ...

class GetPmRespondentRequest(_message.Message):
    __slots__ = ("respondent_id",)
    RESPONDENT_ID_FIELD_NUMBER: _ClassVar[int]
    respondent_id: str
    def __init__(self, respondent_id: _Optional[str] = ...) -> None: ...

class GetPmRespondentResponse(_message.Message):
    __slots__ = ("respondent",)
    RESPONDENT_FIELD_NUMBER: _ClassVar[int]
    respondent: _struct_pb2.Struct
    def __init__(self, respondent: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class ExportPmDatasetRequest(_message.Message):
    __slots__ = ("dataset", "scope", "respondent_ids", "format")
    DATASET_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    RESPONDENT_IDS_FIELD_NUMBER: _ClassVar[int]
    FORMAT_FIELD_NUMBER: _ClassVar[int]
    dataset: str
    scope: str
    respondent_ids: _containers.RepeatedScalarFieldContainer[str]
    format: str
    def __init__(self, dataset: _Optional[str] = ..., scope: _Optional[str] = ..., respondent_ids: _Optional[_Iterable[str]] = ..., format: _Optional[str] = ...) -> None: ...

class ExportPmDatasetResponse(_message.Message):
    __slots__ = ("content_type", "filename", "data", "row_count")
    CONTENT_TYPE_FIELD_NUMBER: _ClassVar[int]
    FILENAME_FIELD_NUMBER: _ClassVar[int]
    DATA_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    content_type: str
    filename: str
    data: bytes
    row_count: int
    def __init__(self, content_type: _Optional[str] = ..., filename: _Optional[str] = ..., data: _Optional[bytes] = ..., row_count: _Optional[int] = ...) -> None: ...

class GetPmInstrumentRequest(_message.Message):
    __slots__ = ("form_version",)
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    def __init__(self, form_version: _Optional[str] = ...) -> None: ...

class GetPmInstrumentResponse(_message.Message):
    __slots__ = ("form_version", "consent_version", "definition", "first_served_at")
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    DEFINITION_FIELD_NUMBER: _ClassVar[int]
    FIRST_SERVED_AT_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    consent_version: str
    definition: _struct_pb2.Struct
    first_served_at: _timestamp_pb2.Timestamp
    def __init__(self, form_version: _Optional[str] = ..., consent_version: _Optional[str] = ..., definition: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ..., first_served_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ListPmRemovalsRequest(_message.Message):
    __slots__ = ("scope", "since", "page_size", "page_token")
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    SINCE_FIELD_NUMBER: _ClassVar[int]
    PAGE_SIZE_FIELD_NUMBER: _ClassVar[int]
    PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    scope: str
    since: _timestamp_pb2.Timestamp
    page_size: int
    page_token: str
    def __init__(self, scope: _Optional[str] = ..., since: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., page_size: _Optional[int] = ..., page_token: _Optional[str] = ...) -> None: ...

class ListPmRemovalsResponse(_message.Message):
    __slots__ = ("rows", "next_page_token", "row_count")
    ROWS_FIELD_NUMBER: _ClassVar[int]
    NEXT_PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    rows: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    next_page_token: str
    row_count: int
    def __init__(self, rows: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ..., next_page_token: _Optional[str] = ..., row_count: _Optional[int] = ...) -> None: ...

class GetPmCodebookRequest(_message.Message):
    __slots__ = ("form_version", "dataset", "scope")
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    DATASET_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    dataset: str
    scope: str
    def __init__(self, form_version: _Optional[str] = ..., dataset: _Optional[str] = ..., scope: _Optional[str] = ...) -> None: ...

class GetPmCodebookResponse(_message.Message):
    __slots__ = ("codebook_version", "form_version", "form_versions", "min_group_size", "datasets", "items")
    CODEBOOK_VERSION_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSIONS_FIELD_NUMBER: _ClassVar[int]
    MIN_GROUP_SIZE_FIELD_NUMBER: _ClassVar[int]
    DATASETS_FIELD_NUMBER: _ClassVar[int]
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    codebook_version: str
    form_version: str
    form_versions: _containers.RepeatedCompositeFieldContainer[PmCodebookFormVersion]
    min_group_size: int
    datasets: _containers.RepeatedCompositeFieldContainer[PmCodebookDataset]
    items: _containers.RepeatedCompositeFieldContainer[PmCodebookItem]
    def __init__(self, codebook_version: _Optional[str] = ..., form_version: _Optional[str] = ..., form_versions: _Optional[_Iterable[_Union[PmCodebookFormVersion, _Mapping]]] = ..., min_group_size: _Optional[int] = ..., datasets: _Optional[_Iterable[_Union[PmCodebookDataset, _Mapping]]] = ..., items: _Optional[_Iterable[_Union[PmCodebookItem, _Mapping]]] = ...) -> None: ...

class PmCodebookFormVersion(_message.Message):
    __slots__ = ("form_version", "consent_version", "first_served_at", "last_submitted_at", "respondents", "current")
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    CONSENT_VERSION_FIELD_NUMBER: _ClassVar[int]
    FIRST_SERVED_AT_FIELD_NUMBER: _ClassVar[int]
    LAST_SUBMITTED_AT_FIELD_NUMBER: _ClassVar[int]
    RESPONDENTS_FIELD_NUMBER: _ClassVar[int]
    CURRENT_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    consent_version: str
    first_served_at: _timestamp_pb2.Timestamp
    last_submitted_at: _timestamp_pb2.Timestamp
    respondents: int
    current: bool
    def __init__(self, form_version: _Optional[str] = ..., consent_version: _Optional[str] = ..., first_served_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., last_submitted_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., respondents: _Optional[int] = ..., current: _Optional[bool] = ...) -> None: ...

class PmCodebookDataset(_message.Message):
    __slots__ = ("name", "description", "columns")
    NAME_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    name: str
    description: str
    columns: _containers.RepeatedCompositeFieldContainer[PmCodebookColumn]
    def __init__(self, name: _Optional[str] = ..., description: _Optional[str] = ..., columns: _Optional[_Iterable[_Union[PmCodebookColumn, _Mapping]]] = ...) -> None: ...

class PmCodebookColumn(_message.Message):
    __slots__ = ("name", "type", "nullable", "description", "allowed_values", "ordered", "sortable", "filterable", "groupable", "operators", "free_text", "identifying", "scope", "measures")
    NAME_FIELD_NUMBER: _ClassVar[int]
    TYPE_FIELD_NUMBER: _ClassVar[int]
    NULLABLE_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    ALLOWED_VALUES_FIELD_NUMBER: _ClassVar[int]
    ORDERED_FIELD_NUMBER: _ClassVar[int]
    SORTABLE_FIELD_NUMBER: _ClassVar[int]
    FILTERABLE_FIELD_NUMBER: _ClassVar[int]
    GROUPABLE_FIELD_NUMBER: _ClassVar[int]
    OPERATORS_FIELD_NUMBER: _ClassVar[int]
    FREE_TEXT_FIELD_NUMBER: _ClassVar[int]
    IDENTIFYING_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    MEASURES_FIELD_NUMBER: _ClassVar[int]
    name: str
    type: str
    nullable: bool
    description: str
    allowed_values: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Value]
    ordered: bool
    sortable: bool
    filterable: bool
    groupable: bool
    operators: _containers.RepeatedScalarFieldContainer[str]
    free_text: bool
    identifying: bool
    scope: str
    measures: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, name: _Optional[str] = ..., type: _Optional[str] = ..., nullable: _Optional[bool] = ..., description: _Optional[str] = ..., allowed_values: _Optional[_Iterable[_Union[_struct_pb2.Value, _Mapping]]] = ..., ordered: _Optional[bool] = ..., sortable: _Optional[bool] = ..., filterable: _Optional[bool] = ..., groupable: _Optional[bool] = ..., operators: _Optional[_Iterable[str]] = ..., free_text: _Optional[bool] = ..., identifying: _Optional[bool] = ..., scope: _Optional[str] = ..., measures: _Optional[_Iterable[str]] = ...) -> None: ...

class PmCodebookItem(_message.Message):
    __slots__ = ("canonical_id", "kind", "versions")
    CANONICAL_ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    VERSIONS_FIELD_NUMBER: _ClassVar[int]
    canonical_id: str
    kind: str
    versions: _containers.RepeatedCompositeFieldContainer[PmCodebookItemVersion]
    def __init__(self, canonical_id: _Optional[str] = ..., kind: _Optional[str] = ..., versions: _Optional[_Iterable[_Union[PmCodebookItemVersion, _Mapping]]] = ...) -> None: ...

class PmCodebookItemVersion(_message.Message):
    __slots__ = ("form_version", "item_id", "text", "change", "section_id", "group", "hours_unit", "options", "asks_product")
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    ITEM_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    CHANGE_FIELD_NUMBER: _ClassVar[int]
    SECTION_ID_FIELD_NUMBER: _ClassVar[int]
    GROUP_FIELD_NUMBER: _ClassVar[int]
    HOURS_UNIT_FIELD_NUMBER: _ClassVar[int]
    OPTIONS_FIELD_NUMBER: _ClassVar[int]
    ASKS_PRODUCT_FIELD_NUMBER: _ClassVar[int]
    form_version: str
    item_id: str
    text: str
    change: str
    section_id: str
    group: str
    hours_unit: str
    options: _containers.RepeatedScalarFieldContainer[str]
    asks_product: bool
    def __init__(self, form_version: _Optional[str] = ..., item_id: _Optional[str] = ..., text: _Optional[str] = ..., change: _Optional[str] = ..., section_id: _Optional[str] = ..., group: _Optional[str] = ..., hours_unit: _Optional[str] = ..., options: _Optional[_Iterable[str]] = ..., asks_product: _Optional[bool] = ...) -> None: ...

class QueryPmRequest(_message.Message):
    __slots__ = ("dataset", "scope", "select", "where", "order_by", "limit", "page_token", "include_total", "form_version", "group_by", "measures", "having", "limit_per_group", "partition_by")
    DATASET_FIELD_NUMBER: _ClassVar[int]
    SCOPE_FIELD_NUMBER: _ClassVar[int]
    SELECT_FIELD_NUMBER: _ClassVar[int]
    WHERE_FIELD_NUMBER: _ClassVar[int]
    ORDER_BY_FIELD_NUMBER: _ClassVar[int]
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    INCLUDE_TOTAL_FIELD_NUMBER: _ClassVar[int]
    FORM_VERSION_FIELD_NUMBER: _ClassVar[int]
    GROUP_BY_FIELD_NUMBER: _ClassVar[int]
    MEASURES_FIELD_NUMBER: _ClassVar[int]
    HAVING_FIELD_NUMBER: _ClassVar[int]
    LIMIT_PER_GROUP_FIELD_NUMBER: _ClassVar[int]
    PARTITION_BY_FIELD_NUMBER: _ClassVar[int]
    dataset: str
    scope: str
    select: _containers.RepeatedScalarFieldContainer[str]
    where: PmCondition
    order_by: _containers.RepeatedCompositeFieldContainer[PmOrderKey]
    limit: int
    page_token: str
    include_total: bool
    form_version: str
    group_by: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Value]
    measures: _containers.RepeatedCompositeFieldContainer[PmMeasure]
    having: PmCondition
    limit_per_group: int
    partition_by: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, dataset: _Optional[str] = ..., scope: _Optional[str] = ..., select: _Optional[_Iterable[str]] = ..., where: _Optional[_Union[PmCondition, _Mapping]] = ..., order_by: _Optional[_Iterable[_Union[PmOrderKey, _Mapping]]] = ..., limit: _Optional[int] = ..., page_token: _Optional[str] = ..., include_total: _Optional[bool] = ..., form_version: _Optional[str] = ..., group_by: _Optional[_Iterable[_Union[_struct_pb2.Value, _Mapping]]] = ..., measures: _Optional[_Iterable[_Union[PmMeasure, _Mapping]]] = ..., having: _Optional[_Union[PmCondition, _Mapping]] = ..., limit_per_group: _Optional[int] = ..., partition_by: _Optional[_Iterable[str]] = ...) -> None: ...

class PmMeasure(_message.Message):
    __slots__ = ("fn", "col", "alias")
    FN_FIELD_NUMBER: _ClassVar[int]
    COL_FIELD_NUMBER: _ClassVar[int]
    ALIAS_FIELD_NUMBER: _ClassVar[int]
    fn: str
    col: str
    alias: str
    def __init__(self, fn: _Optional[str] = ..., col: _Optional[str] = ..., alias: _Optional[str] = ...) -> None: ...

class PmCondition(_message.Message):
    __slots__ = ("col", "op", "value")
    AND_FIELD_NUMBER: _ClassVar[int]
    OR_FIELD_NUMBER: _ClassVar[int]
    NOT_FIELD_NUMBER: _ClassVar[int]
    COL_FIELD_NUMBER: _ClassVar[int]
    OP_FIELD_NUMBER: _ClassVar[int]
    VALUE_FIELD_NUMBER: _ClassVar[int]
    col: str
    op: str
    value: _struct_pb2.Value
    def __init__(self, col: _Optional[str] = ..., op: _Optional[str] = ..., value: _Optional[_Union[_struct_pb2.Value, _Mapping]] = ..., **kwargs) -> None: ...

class PmOrderKey(_message.Message):
    __slots__ = ("col", "dir", "nulls")
    COL_FIELD_NUMBER: _ClassVar[int]
    DIR_FIELD_NUMBER: _ClassVar[int]
    NULLS_FIELD_NUMBER: _ClassVar[int]
    col: str
    dir: str
    nulls: str
    def __init__(self, col: _Optional[str] = ..., dir: _Optional[str] = ..., nulls: _Optional[str] = ...) -> None: ...

class QueryPmResponse(_message.Message):
    __slots__ = ("columns", "rows", "row_count", "total_count", "next_page_token", "as_of", "snapshot_hash", "warnings", "suppression")
    COLUMNS_FIELD_NUMBER: _ClassVar[int]
    ROWS_FIELD_NUMBER: _ClassVar[int]
    ROW_COUNT_FIELD_NUMBER: _ClassVar[int]
    TOTAL_COUNT_FIELD_NUMBER: _ClassVar[int]
    NEXT_PAGE_TOKEN_FIELD_NUMBER: _ClassVar[int]
    AS_OF_FIELD_NUMBER: _ClassVar[int]
    SNAPSHOT_HASH_FIELD_NUMBER: _ClassVar[int]
    WARNINGS_FIELD_NUMBER: _ClassVar[int]
    SUPPRESSION_FIELD_NUMBER: _ClassVar[int]
    columns: _containers.RepeatedCompositeFieldContainer[PmQueryColumn]
    rows: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    row_count: int
    total_count: int
    next_page_token: str
    as_of: _timestamp_pb2.Timestamp
    snapshot_hash: str
    warnings: _containers.RepeatedScalarFieldContainer[str]
    suppression: PmSuppression
    def __init__(self, columns: _Optional[_Iterable[_Union[PmQueryColumn, _Mapping]]] = ..., rows: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ..., row_count: _Optional[int] = ..., total_count: _Optional[int] = ..., next_page_token: _Optional[str] = ..., as_of: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., snapshot_hash: _Optional[str] = ..., warnings: _Optional[_Iterable[str]] = ..., suppression: _Optional[_Union[PmSuppression, _Mapping]] = ...) -> None: ...

class PmSuppression(_message.Message):
    __slots__ = ("k", "suppressed_groups", "too_few")
    K_FIELD_NUMBER: _ClassVar[int]
    SUPPRESSED_GROUPS_FIELD_NUMBER: _ClassVar[int]
    TOO_FEW_FIELD_NUMBER: _ClassVar[int]
    k: int
    suppressed_groups: int
    too_few: bool
    def __init__(self, k: _Optional[int] = ..., suppressed_groups: _Optional[int] = ..., too_few: _Optional[bool] = ...) -> None: ...

class PmQueryColumn(_message.Message):
    __slots__ = ("name", "type")
    NAME_FIELD_NUMBER: _ClassVar[int]
    TYPE_FIELD_NUMBER: _ClassVar[int]
    name: str
    type: str
    def __init__(self, name: _Optional[str] = ..., type: _Optional[str] = ...) -> None: ...
