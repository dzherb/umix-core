package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"umix/internal/logger"
	"umix/internal/service/drive"
	"umix/internal/transport/rest/api"
)

type MediaHandler struct {
	driveService *drive.Drive
}

func NewMediaHandler(driveService *drive.Drive) *MediaHandler {
	return &MediaHandler{
		driveService: driveService,
	}
}

func (h *MediaHandler) InitMediaUpload(
	_ http.ResponseWriter,
	r *http.Request,
	request api.InitMediaUploadRequestObject,
) (api.InitMediaUploadResponseObject, error) {
	userID := uuid.Nil // todo set after auth implementation

	upload, err := h.driveService.InitMediaUpload(
		r.Context(),
		drive.InitMediaUploadParams{
			UserID:    userID,
			MimeType:  request.Body.MimeType,
			SizeBytes: request.Body.SizeBytes,
			MD5:       request.Body.MD5,
		},
	)
	if err != nil {
		logger.FromContext(r.Context(), logger.Noop).Error(
			"error calling drive service on InitMediaUpload request",
			slog.String("error", err.Error()),
		)

		return nil, api.DefaultInternalError
	}

	return api.InitMediaUploadResponse{
		UploadID: upload.UploadID,
		Upload: struct {
			ExpiresAt time.Time         `json:"expires_at"`
			Headers   map[string]string `json:"headers"`
			Method    string            `json:"method"`
			URL       string            `json:"url"`
		}{
			URL:       upload.Upload.URL,
			Method:    upload.Upload.Method,
			Headers:   upload.Upload.Headers,
			ExpiresAt: upload.Upload.ExpiresAt.UTC(),
		},
	}, nil
}

func (h *MediaHandler) FinalizeMediaUpload(
	_ http.ResponseWriter,
	r *http.Request,
	request api.FinalizeMediaUploadRequestObject,
) (api.FinalizeMediaUploadResponseObject, error) {
	userID := uuid.Nil // todo set after auth implementation

	media, err := h.driveService.
		FinalizeMediaUpload(
			r.Context(),
			drive.FinalizeMediaUploadParams{
				UploadID: request.UploadID,
				UserID:   userID,
			},
		)
	if err != nil {
		if errors.Is(err, drive.ErrUploadNotFound) {
			return nil, api.NewErrorResponse(
				http.StatusNotFound,
				api.EntityNotFoundErrorType,
				"Upload not found: either it's already finalized or not initiated",
			)
		}

		if errors.Is(err, drive.ErrFileNotUploaded) {
			return nil, api.NewErrorResponse(
				http.StatusBadRequest,
				api.FileNotUploadedErrorType,
				"File must be uploaded before calling finalize",
			)
		}

		if errors.Is(err, drive.ErrUploadContractBroken) {
			logger.FromContext(r.Context(), logger.Noop).Warn(
				"client's broken the media upload contract",
				slog.String("error", err.Error()),
				slog.String("user_id", userID.String()),
				slog.String("upload_id", request.UploadID.String()),
			)

			return nil, api.NewErrorResponse(
				http.StatusBadRequest,
				api.FileUploadContractBrokenErrorType,
				"File's real mime type is different from the provided in the init step",
			)
		}

		logger.FromContext(r.Context(), logger.Noop).Error(
			"unexpected error calling drive service on FinalizeMediaUpload request",
			slog.String("error", err.Error()),
		)

		return nil, api.DefaultInternalError
	}

	return api.FinalizeMediaUploadResponse{
		MediaID: media.ID,
	}, nil
}
