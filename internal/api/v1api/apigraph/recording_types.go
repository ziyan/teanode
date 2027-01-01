package apigraph

import (
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
)

func (self *graph) initializeRecordings() {
	self.RecordingResolver = &recordingapi.RecordingResolver{
		Database:            self.database,
		Config:              self.config,
		Storage:             self.storage,
		AgentWorker:         self.agentWorker,
		RequireAccount:      self.requireAccount,
		AuditPrincipal:      self.auditPrincipal,
		ImpersonatorOf:      self.impersonatorOf,
		TellAboutShare:      self.tellAboutShare,
		AgentOfPerson:       self.agentOfPerson,
		UsernameOfToken:     self.usernameOfToken,
		HelloWait:           helloWait,
		VoiceSessionLongest: turnsapi.VoiceSessionLongest,
		VoiceSilenceLongest: turnsapi.VoiceSilenceLongest,
		VoiceBudgetRecheck:  turnsapi.VoiceBudgetRecheck,
		WriteJSON:           writeJson,
		ReadableAsJSON:      readableAsJson,
	}
}

type CorrectRecordingSpeakerArguments = recordingapi.CorrectRecordingSpeakerArguments
type CorrectRecordingTranscriptTextArguments = recordingapi.CorrectRecordingTranscriptTextArguments
type CreateRecordingArguments = recordingapi.CreateRecordingArguments
type CreateRecordingMediaArguments = recordingapi.CreateRecordingMediaArguments
type DeleteRecordingVoiceReferenceArguments = recordingapi.DeleteRecordingVoiceReferenceArguments
type ImportRecordingAttachmentArguments = recordingapi.ImportRecordingAttachmentArguments
type ListRecordingSharesArguments = recordingapi.ListRecordingSharesArguments
type ListRecordingsArguments = recordingapi.ListRecordingsArguments
type ListSharedRecordingsArguments = recordingapi.ListSharedRecordingsArguments
type NameRecordingTemporarySpeakerArguments = recordingapi.NameRecordingTemporarySpeakerArguments
type ReadRecordingTranscriptArguments = recordingapi.ReadRecordingTranscriptArguments
type ReadRecordingTranscriptPassageOffsetArguments = recordingapi.ReadRecordingTranscriptPassageOffsetArguments
type ReadRecordingTranscriptTimelineArguments = recordingapi.ReadRecordingTranscriptTimelineArguments
type ReadSharedRecordingArguments = recordingapi.ReadSharedRecordingArguments
type RecordingArguments = recordingapi.RecordingArguments
type RecordingAttachmentMutation = recordingapi.RecordingAttachmentMutation
type RecordingLimitsView = recordingapi.RecordingLimitsView
type RecordingMetadataMutation = recordingapi.RecordingMetadataMutation
type RecordingMutation = recordingapi.RecordingMutation
type RecordingPlaybackArguments = recordingapi.RecordingPlaybackArguments
type RecordingPlaybackMutation = recordingapi.RecordingPlaybackMutation
type RecordingPlaybackQuery = recordingapi.RecordingPlaybackQuery
type RecordingQuery = recordingapi.RecordingQuery
type RecordingShareMutation = recordingapi.RecordingShareMutation
type RecordingShareQuery = recordingapi.RecordingShareQuery
type RecordingShareView = recordingapi.RecordingShareView
type RecordingSpeakerMutation = recordingapi.RecordingSpeakerMutation
type RecordingSpeakerNameSuggestion = recordingapi.RecordingSpeakerNameSuggestion
type RecordingSpeakerQuery = recordingapi.RecordingSpeakerQuery
type RecordingSpeakersView = recordingapi.RecordingSpeakersView
type RecordingTextCorrectionMutation = recordingapi.RecordingTextCorrectionMutation
type RecordingTextCorrectionQuery = recordingapi.RecordingTextCorrectionQuery
type RecordingTranscriptArguments = recordingapi.RecordingTranscriptArguments
type RecordingTranscriptMutation = recordingapi.RecordingTranscriptMutation
type RecordingTranscriptQuery = recordingapi.RecordingTranscriptQuery
type RecordingTranscriptTimelineView = recordingapi.RecordingTranscriptTimelineView
type RecordingTranscriptView = recordingapi.RecordingTranscriptView
type RecordingView = recordingapi.RecordingView
type RemoveRecordingSpeakerCorrectionArguments = recordingapi.RemoveRecordingSpeakerCorrectionArguments
type RemoveRecordingTranscriptTextCorrectionArguments = recordingapi.RemoveRecordingTranscriptTextCorrectionArguments
type RenameRecordingSpeakerArguments = recordingapi.RenameRecordingSpeakerArguments
type RequestRecordingTranscriptionArguments = recordingapi.RequestRecordingTranscriptionArguments
type ResumeRecordingLearningArguments = recordingapi.ResumeRecordingLearningArguments
type SeparateRecordingTemporarySpeakerArguments = recordingapi.SeparateRecordingTemporarySpeakerArguments
type SetRecordingSpeakerContactArguments = recordingapi.SetRecordingSpeakerContactArguments
type ShareRecordingArguments = recordingapi.ShareRecordingArguments
type SuggestRecordingSpeakerNamesArguments = recordingapi.SuggestRecordingSpeakerNamesArguments
type UnshareRecordingArguments = recordingapi.UnshareRecordingArguments
type UpdateRecordingCaptureArguments = recordingapi.UpdateRecordingCaptureArguments
type UpdateRecordingMetadataArguments = recordingapi.UpdateRecordingMetadataArguments
