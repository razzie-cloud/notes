package web

import "encoding/json"

var browserMessages = map[string]string{
	"noteConfirmDelete":          "Delete this note? Attachments remain stored when a note is deleted.",
	"diagramRemoteChange":        "This diagram changed elsewhere. Your draft is still here. Open the current diagram in another tab and compare before saving.",
	"diagramSessionUnverified":   "Your session could not be verified. Sign in in another tab, then retry. Your diagram draft is still here.",
	"diagramReadOnly":            "This notebook or its connection is read-only, or access is no longer available. Your diagram draft is still here.",
	"diagramSaveFailed":          "The diagram could not be saved. Your draft is still here. Check your connection and retry.",
	"saveDiagram":                "Save diagram",
	"explicitSaveDiagram":        "Explicit save",
	"diagramSaved":               "Diagram saved. Search updates in the background.",
	"diagramPreviewUnavailable":  "Preview unavailable; your source is kept.",
	"diagramRenderer":            "Isolated diagram renderer",
	"diagramRendering":           "Rendering diagram…",
	"diagramInvalidPreview":      "Preview could not update. The last valid image is kept.",
	"diagramNode":                "Node",
	"diagramDecision":            "Decision",
	"diagramConnection":          "Connection",
	"diagramGroup":               "Group",
	"diagramParticipant":         "Participant",
	"diagramMessage":             "Message",
	"diagramReply":               "Reply",
	"diagramAlternative":         "Alternative",
	"diagramClass":               "Class",
	"diagramInheritance":         "Inheritance",
	"diagramRelationship":        "Relationship",
	"diagramState":               "State",
	"diagramTransition":          "Transition",
	"diagramFinal":               "Final state",
	"diagramPerson":              "Person",
	"diagramSystem":              "System",
	"diagramContainer":           "Container",
	"diagramComponent":           "Component",
	"diagramBoundary":            "Boundary",
	"diagramDeploymentNode":      "Deployment node",
	"diagramIndexedRelationship": "Numbered relationship",
	"diagramEntity":              "Entity",
	"diagramReplaceSource":       "Replace the current source with this starter template?",
	"diagramExportInvalid":       "Wait for a valid preview of the current source before exporting SVG. You can still export the Mermaid source.",
	"diagramExported":            "Download started.",
	"diagramConfirmDelete":       "Permanently delete this diagram from your notebook?",

	"accessUnavailable":             "This notebook or its connection is read-only, or access is no longer available. Your draft and files are still here.",
	"appTitle":                      "Notes · Razzie Cloud",
	"attachmentConfirmationFailed":  "The confirmation could not be loaded. Your files were kept. Try again.",
	"attachmentDeleted":             "Attachment deleted. Refreshing the list…",
	"attachmentDeletionUnconfirmed": "Deletion could not be confirmed. Refresh the list to check the file before trying again.",
	"attachmentExists":              "This attachment already exists. Remove it from the pending list or rename the file before adding it again.",
	"attachmentTooLarge":            "This attachment exceeds the allowed size.",
	"connectionSaveFailed":          "Connection could not be saved. Your entries are still here; check your connection and retry.",
	"connectionTakesPrecedence":     "A read-only connection always takes precedence.",
	"createNote":                    "Create note",
	"defaultUnconfirmed":            "The default change could not be confirmed. Reload the page to check it, or try again.",
	"discardDraft":                  "Discard your unsaved note changes?",
	"editNote":                      "Edit note",
	"explicitSave":                  "Explicit save · Markdown stays portable.",
	"fileAdded":                     "{added} file added. {count} in the upload list.",
	"fileAlreadyQueued":             "{name}: already attached or queued",
	"fileTooLarge":                  "{name}: exceeds {size}",
	"filesAdded":                    "{added} files added. {count} in the upload list.",
	"finishingSave":                 "Finishing save…",
	"inheritsReadOnly":              "This connection is read-only. The notebook stays read-only even when this switch is off.",
	"invalidFilename":               "{name}: invalid filename",
	"livePreview":                   "Live preview",
	"navigationFailed":              "Navigation failed or sign-in is required. Your current page and any draft are still here.",
	"navigationTimedOut":            "Navigation timed out. Your current page and any draft are still here.",
	"noteTitle":                     "{title} · Notes · Razzie Cloud",
	"noteTooLarge":                  "This note exceeds the allowed size. Your draft and files are still here.",
	"notebookSaveFailed":            "Notebook could not be saved. Your entries are still here; check your connection and retry.",
	"pageUnavailable":               "This page could not be opened. Your current page and any draft are still here.",
	"partialSave":                   "The note was saved, but an attachment upload failed. {message} Files marked Uploaded will be kept; Save retries the remaining files.",
	"pending":                       "Pending",
	"pendingUpload":                 "Pending upload",
	"previewDraftKept":              "Preview unavailable · draft kept",
	"previewUnavailable":            "Preview unavailable",
	"reload":                        "Reload page",
	"remoteChange":                  "This note changed elsewhere. Your draft and pending files are still here. Open the current note in another tab and compare before saving.",
	"remove":                        "Remove",
	"removeFailed":                  "The attachment could not be removed. Your draft, attached file and pending files are still here. Try Remove again.",
	"removeFile":                    "Remove {name}",
	"removedAttached":               "{name} removed from attached files.",
	"removedPending":                "{name} removed from pending uploads.",
	"removing":                      "Removing attachment…",
	"restoreFailed":                 "This page could not be restored. Your current page and any draft are still here.",
	"retry":                         "Retry needed",
	"saveChanges":                   "Save changes",
	"saveFailed":                    "The save could not be completed. Your draft and files are still here.",
	"saved":                         "Saved. Your note and attachments are up to date.",
	"saving":                        "Saving…",
	"savingNote":                    "Saving note…",
	"sessionDraftUnverified":        "Your session could not be verified. Sign in in another tab, then retry. Your draft and files are still here.",
	"sessionUnverified":             "Your session could not be verified. Your current page and any draft are still here.",
	"sharedPath":                    "Other users mapping this location access the same objects.",
	"storagePath":                   "Storage path: {path}",
	"totalSize":                     "{size} total",
	"unsavedChanges":                "Unsaved changes",
	"unsavedFile":                   "Unsaved changes · {count} file pending",
	"unsavedFiles":                  "Unsaved changes · {count} files pending",
	"uploadFailed":                  "The attachment could not be uploaded. Your file list is still here.",
	"uploadInterrupted":             "Upload interrupted. Your file list is still here. Retrying never overwrites existing attachments.",
	"uploadList":                    "Upload list",
	"uploaded":                      "Uploaded",
	"uploading":                     "Uploading",
	"uploadingAttachments":          "Uploading attachments…",
	"uploadingPosition":             "Uploading {position} of {count}",
}

// BrowserMessagesJSON contains the localized UI copy for the embedded scripts.
func BrowserMessagesJSON(locale Language) string {
	if messages, ok := browserMessageCatalogs[locale]; ok {
		return messages
	}
	return browserMessageCatalogs[English]
}

var browserMessageCatalogs = func() map[Language]string {
	messages := make(map[Language]string)
	for _, locale := range Supported() {
		messages[locale] = encodeBrowserMessages(locale)
	}
	return messages
}()

func encodeBrowserMessages(locale Language) string {
	messages := make(map[string]string, len(browserMessages))
	for key, message := range browserMessages {
		messages[key] = locale.T(message)
	}
	data, _ := json.Marshal(messages)
	return string(data)
}
