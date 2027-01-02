package app

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
)

// fakeAttachment is an attachment the fake server keeps: its record and its sealed chunks.
type fakeAttachment struct {
	record apitypes.Attachment
	vault  string
	chunks map[int64][]byte
}

// addAttachmentRoutes plays the server's attachment routes (docs/docs/security/server.md#api), without roles or budgets.
func (server *fakeAPIServer) addAttachmentRoutes(mux *http.ServeMux) {
	find := func(writer http.ResponseWriter, request *http.Request) *fakeAttachment {
		attachment := server.attachmentsByID[request.PathValue("attachmentID")]
		if attachment == nil || attachment.vault != request.PathValue("vaultID") {
			writeJSON(writer, http.StatusNotFound, apitypes.Error{Error: "not found"})
			return nil
		}
		return attachment
	}
	mux.HandleFunc("PUT /api/v1/vaults/{vaultID}/attachments/{attachmentID}", func(writer http.ResponseWriter, request *http.Request) {
		var body apitypes.CreateAttachmentRequest
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, apitypes.Error{Error: "invalid attachment"})
			return
		}
		server.mutex.Lock()
		defer server.mutex.Unlock()
		if body.Size > apitypes.MaxAttachmentSize {
			writeJSON(writer, http.StatusBadRequest, apitypes.Error{Error: "a file can be at most 100 MB"})
			return
		}
		if server.attachmentsByID == nil {
			server.attachmentsByID = map[string]*fakeAttachment{}
		}
		attachment := &fakeAttachment{
			record: apitypes.Attachment{ID: request.PathValue("attachmentID"), ItemID: body.ItemID, Size: body.Size, ChunkCount: crypt.CountAttachmentChunks(body.Size)},
			vault:  request.PathValue("vaultID"), chunks: map[int64][]byte{},
		}
		server.attachmentsByID[attachment.record.ID] = attachment
		writeJSON(writer, http.StatusOK, attachment.record)
	})
	mux.HandleFunc("GET /api/v1/vaults/{vaultID}/attachments/{attachmentID}", func(writer http.ResponseWriter, request *http.Request) {
		server.mutex.Lock()
		defer server.mutex.Unlock()
		if attachment := find(writer, request); attachment != nil {
			writeJSON(writer, http.StatusOK, attachment.record)
		}
	})
	mux.HandleFunc("DELETE /api/v1/vaults/{vaultID}/attachments/{attachmentID}", func(writer http.ResponseWriter, request *http.Request) {
		server.mutex.Lock()
		defer server.mutex.Unlock()
		if attachment := find(writer, request); attachment != nil {
			delete(server.attachmentsByID, attachment.record.ID)
			writer.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /api/v1/vaults/{vaultID}/attachments/{attachmentID}/chunks/{index}", func(writer http.ResponseWriter, request *http.Request) {
		var chunk apitypes.AttachmentChunk
		if err := json.NewDecoder(request.Body).Decode(&chunk); err != nil {
			writeJSON(writer, http.StatusBadRequest, apitypes.Error{Error: "invalid attachment chunk"})
			return
		}
		index, _ := strconv.ParseInt(request.PathValue("index"), 10, 64)
		server.mutex.Lock()
		defer server.mutex.Unlock()
		if attachment := find(writer, request); attachment != nil {
			attachment.chunks[index] = chunk.Ciphertext
			attachment.record.IsComplete = int64(len(attachment.chunks)) == attachment.record.ChunkCount
			writer.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/vaults/{vaultID}/attachments/{attachmentID}/chunks/{index}", func(writer http.ResponseWriter, request *http.Request) {
		index, _ := strconv.ParseInt(request.PathValue("index"), 10, 64)
		server.mutex.Lock()
		defer server.mutex.Unlock()
		if attachment := find(writer, request); attachment != nil {
			writeJSON(writer, http.StatusOK, apitypes.AttachmentChunk{Ciphertext: attachment.chunks[index]})
		}
	})
}
