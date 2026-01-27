package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/service/drive"
	"umix/internal/transport/rest/api"
)

type driveService interface {
	InitMediaUpload(
		ctx context.Context,
		params drive.InitMediaUploadParams,
	) (*model.MediaFileUpload, error)
	FinalizeMediaUpload(
		ctx context.Context,
		params drive.FinalizeMediaUploadParams,
	) (*model.MediaFile, error)
}

type MediaHandler struct {
	log          *slog.Logger
	driveService driveService
}

func NewMediaHandler(
	log *slog.Logger,
	driveService driveService,
) *MediaHandler {
	return &MediaHandler{
		log:          log,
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
		h.log.ErrorContext(
			r.Context(),
			"error calling drive service on InitMediaUpload request",
			logger.ErrorAttr(err),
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
			h.log.WarnContext(
				r.Context(),
				"client's broken the media upload contract",
				logger.ErrorAttr(err),
				slog.String("user_id", userID.String()),
				slog.String("upload_id", request.UploadID.String()),
			)

			return nil, api.NewErrorResponse(
				http.StatusBadRequest,
				api.FileUploadContractBrokenErrorType,
				"File's real mime type is different from the provided in the init step",
			)
		}

		h.log.ErrorContext(
			r.Context(),
			"unexpected error calling drive service on FinalizeMediaUpload request",
			logger.ErrorAttr(err),
		)

		return nil, api.DefaultInternalError
	}

	return api.FinalizeMediaUploadResponse{
		MediaID: media.ID,
	}, nil
}
