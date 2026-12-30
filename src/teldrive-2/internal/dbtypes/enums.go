// Code copied from the PostgreSQL sqlc models; handwritten enum types shared by the SQLite models.

package dbtypes

import (
	"database/sql/driver"
	"fmt"
)

type ChannelHealth string

const (
	ChannelHealthUnknown     ChannelHealth = "unknown"
	ChannelHealthHealthy     ChannelHealth = "healthy"
	ChannelHealthDegraded    ChannelHealth = "degraded"
	ChannelHealthUnavailable ChannelHealth = "unavailable"
)

func (e *ChannelHealth) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = ChannelHealth(s)
	case string:
		*e = ChannelHealth(s)
	default:
		return fmt.Errorf("unsupported scan type for ChannelHealth: %T", src)
	}
	return nil
}

type NullChannelHealth struct {
	ChannelHealth ChannelHealth `json:"channel_health"`
	Valid         bool          `json:"valid"` // Valid is true if ChannelHealth is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullChannelHealth) Scan(value interface{}) error {
	if value == nil {
		ns.ChannelHealth, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.ChannelHealth.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullChannelHealth) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.ChannelHealth), nil
}

type FileKind string

const (
	FileKindFile   FileKind = "file"
	FileKindFolder FileKind = "folder"
)

func (e *FileKind) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = FileKind(s)
	case string:
		*e = FileKind(s)
	default:
		return fmt.Errorf("unsupported scan type for FileKind: %T", src)
	}
	return nil
}

type NullFileKind struct {
	FileKind FileKind `json:"file_kind"`
	Valid    bool     `json:"valid"` // Valid is true if FileKind is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullFileKind) Scan(value interface{}) error {
	if value == nil {
		ns.FileKind, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.FileKind.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullFileKind) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.FileKind), nil
}

type FileStatus string

const (
	FileStatusActive          FileStatus = "active"
	FileStatusTrashed         FileStatus = "trashed"
	FileStatusDeletionPending FileStatus = "deletion_pending"
)

func (e *FileStatus) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = FileStatus(s)
	case string:
		*e = FileStatus(s)
	default:
		return fmt.Errorf("unsupported scan type for FileStatus: %T", src)
	}
	return nil
}

type NullFileStatus struct {
	FileStatus FileStatus `json:"file_status"`
	Valid      bool       `json:"valid"` // Valid is true if FileStatus is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullFileStatus) Scan(value interface{}) error {
	if value == nil {
		ns.FileStatus, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.FileStatus.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullFileStatus) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.FileStatus), nil
}

type NameConflictPolicy string

const (
	NameConflictPolicyFail    NameConflictPolicy = "fail"
	NameConflictPolicyReplace NameConflictPolicy = "replace"
	NameConflictPolicyRename  NameConflictPolicy = "rename"
)

func (e *NameConflictPolicy) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = NameConflictPolicy(s)
	case string:
		*e = NameConflictPolicy(s)
	default:
		return fmt.Errorf("unsupported scan type for NameConflictPolicy: %T", src)
	}
	return nil
}

type NullNameConflictPolicy struct {
	NameConflictPolicy NameConflictPolicy `json:"name_conflict_policy"`
	Valid              bool               `json:"valid"` // Valid is true if NameConflictPolicy is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullNameConflictPolicy) Scan(value interface{}) error {
	if value == nil {
		ns.NameConflictPolicy, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.NameConflictPolicy.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullNameConflictPolicy) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.NameConflictPolicy), nil
}

type SharePermission string

const (
	SharePermissionRead SharePermission = "read"
	SharePermissionEdit SharePermission = "edit"
)

func (e *SharePermission) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = SharePermission(s)
	case string:
		*e = SharePermission(s)
	default:
		return fmt.Errorf("unsupported scan type for SharePermission: %T", src)
	}
	return nil
}

type NullSharePermission struct {
	SharePermission SharePermission `json:"share_permission"`
	Valid           bool            `json:"valid"` // Valid is true if SharePermission is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullSharePermission) Scan(value interface{}) error {
	if value == nil {
		ns.SharePermission, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.SharePermission.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullSharePermission) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.SharePermission), nil
}

type TelegramLoginMethod string

const (
	TelegramLoginMethodPhone TelegramLoginMethod = "phone"
	TelegramLoginMethodQr    TelegramLoginMethod = "qr"
)

func (e *TelegramLoginMethod) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = TelegramLoginMethod(s)
	case string:
		*e = TelegramLoginMethod(s)
	default:
		return fmt.Errorf("unsupported scan type for TelegramLoginMethod: %T", src)
	}
	return nil
}

type NullTelegramLoginMethod struct {
	TelegramLoginMethod TelegramLoginMethod `json:"telegram_login_method"`
	Valid               bool                `json:"valid"` // Valid is true if TelegramLoginMethod is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullTelegramLoginMethod) Scan(value interface{}) error {
	if value == nil {
		ns.TelegramLoginMethod, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.TelegramLoginMethod.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullTelegramLoginMethod) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.TelegramLoginMethod), nil
}

type UploadPartState string

const (
	UploadPartStateReserved  UploadPartState = "reserved"
	UploadPartStateUploading UploadPartState = "uploading"
	UploadPartStateStored    UploadPartState = "stored"
	UploadPartStateFailed    UploadPartState = "failed"
)

func (e *UploadPartState) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = UploadPartState(s)
	case string:
		*e = UploadPartState(s)
	default:
		return fmt.Errorf("unsupported scan type for UploadPartState: %T", src)
	}
	return nil
}

type NullUploadPartState struct {
	UploadPartState UploadPartState `json:"upload_part_state"`
	Valid           bool            `json:"valid"` // Valid is true if UploadPartState is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullUploadPartState) Scan(value interface{}) error {
	if value == nil {
		ns.UploadPartState, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.UploadPartState.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullUploadPartState) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.UploadPartState), nil
}

type UploadState string

const (
	UploadStateOpen       UploadState = "open"
	UploadStateCompleting UploadState = "completing"
	UploadStateCompleted  UploadState = "completed"
	UploadStateAborted    UploadState = "aborted"
	UploadStateExpired    UploadState = "expired"
)

func (e *UploadState) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = UploadState(s)
	case string:
		*e = UploadState(s)
	default:
		return fmt.Errorf("unsupported scan type for UploadState: %T", src)
	}
	return nil
}

type NullUploadState struct {
	UploadState UploadState `json:"upload_state"`
	Valid       bool        `json:"valid"` // Valid is true if UploadState is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullUploadState) Scan(value interface{}) error {
	if value == nil {
		ns.UploadState, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.UploadState.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullUploadState) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.UploadState), nil
}

type UserRole string

const (
	UserRoleOwner UserRole = "owner"
	UserRoleAdmin UserRole = "admin"
	UserRoleUser  UserRole = "user"
)

func (e *UserRole) Scan(src interface{}) error {
	switch s := src.(type) {
	case []byte:
		*e = UserRole(s)
	case string:
		*e = UserRole(s)
	default:
		return fmt.Errorf("unsupported scan type for UserRole: %T", src)
	}
	return nil
}

type NullUserRole struct {
	UserRole UserRole `json:"user_role"`
	Valid    bool     `json:"valid"` // Valid is true if UserRole is not NULL
}

// Scan implements the Scanner interface.
func (ns *NullUserRole) Scan(value interface{}) error {
	if value == nil {
		ns.UserRole, ns.Valid = "", false
		return nil
	}
	ns.Valid = true
	return ns.UserRole.Scan(value)
}

// Value implements the driver Valuer interface.
func (ns NullUserRole) Value() (driver.Value, error) {
	if !ns.Valid {
		return nil, nil
	}
	return string(ns.UserRole), nil
}
