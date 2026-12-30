// Handwritten compatibility aliases: callers keep using sqlcgen.FileKindFile and friends.

package sqlcgen

import "github.com/tgdrive/teldrive/v2/internal/dbtypes"

type ChannelHealth = dbtypes.ChannelHealth

const ChannelHealthUnknown = dbtypes.ChannelHealthUnknown
const ChannelHealthHealthy = dbtypes.ChannelHealthHealthy
const ChannelHealthDegraded = dbtypes.ChannelHealthDegraded
const ChannelHealthUnavailable = dbtypes.ChannelHealthUnavailable

type NullChannelHealth = dbtypes.NullChannelHealth

type FileKind = dbtypes.FileKind

const FileKindFile = dbtypes.FileKindFile
const FileKindFolder = dbtypes.FileKindFolder

type NullFileKind = dbtypes.NullFileKind

type FileStatus = dbtypes.FileStatus

const FileStatusActive = dbtypes.FileStatusActive
const FileStatusTrashed = dbtypes.FileStatusTrashed
const FileStatusDeletionPending = dbtypes.FileStatusDeletionPending

type NullFileStatus = dbtypes.NullFileStatus

type NameConflictPolicy = dbtypes.NameConflictPolicy

const NameConflictPolicyFail = dbtypes.NameConflictPolicyFail
const NameConflictPolicyReplace = dbtypes.NameConflictPolicyReplace
const NameConflictPolicyRename = dbtypes.NameConflictPolicyRename

type NullNameConflictPolicy = dbtypes.NullNameConflictPolicy

type SharePermission = dbtypes.SharePermission

const SharePermissionRead = dbtypes.SharePermissionRead
const SharePermissionEdit = dbtypes.SharePermissionEdit

type NullSharePermission = dbtypes.NullSharePermission

type TelegramLoginMethod = dbtypes.TelegramLoginMethod

const TelegramLoginMethodPhone = dbtypes.TelegramLoginMethodPhone
const TelegramLoginMethodQr = dbtypes.TelegramLoginMethodQr

type NullTelegramLoginMethod = dbtypes.NullTelegramLoginMethod

type UploadPartState = dbtypes.UploadPartState

const UploadPartStateReserved = dbtypes.UploadPartStateReserved
const UploadPartStateUploading = dbtypes.UploadPartStateUploading
const UploadPartStateStored = dbtypes.UploadPartStateStored
const UploadPartStateFailed = dbtypes.UploadPartStateFailed

type NullUploadPartState = dbtypes.NullUploadPartState

type UploadState = dbtypes.UploadState

const UploadStateOpen = dbtypes.UploadStateOpen
const UploadStateCompleting = dbtypes.UploadStateCompleting
const UploadStateCompleted = dbtypes.UploadStateCompleted
const UploadStateAborted = dbtypes.UploadStateAborted
const UploadStateExpired = dbtypes.UploadStateExpired

type NullUploadState = dbtypes.NullUploadState

type UserRole = dbtypes.UserRole

const UserRoleOwner = dbtypes.UserRoleOwner
const UserRoleAdmin = dbtypes.UserRoleAdmin
const UserRoleUser = dbtypes.UserRoleUser

type NullUserRole = dbtypes.NullUserRole
