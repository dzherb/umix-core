package handler_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/service/drive"
	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/handler"
)

func (suite *APITestSuite) TestMedia_InitMediaUpload_OK() {
	w, r := suite.PreparedRecorderAndRequest(
		http.MethodPost,
		"/media/uploads",
		map[string]any{
			"mime_type":  "image/png",
			"size_bytes": 123,
			"md5":        "pKlh1eo1ZAH9haFcxRo5+A==",
		},
	)

	uploadID := uuid.New()

	driveService := newMockDriveService(suite.T())
	driveService.EXPECT().
		InitMediaUpload(mock.Anything, drive.InitMediaUploadParams{
			UserID:    suite.AuthToken.UserID,
			MimeType:  "image/png",
			SizeBytes: 123,
			MD5:       "pKlh1eo1ZAH9haFcxRo5+A==",
		}).
		Return(
			&model.MediaFileUpload{
				UploadID: uploadID,
				Upload: struct {
					URL       string
					Method    string
					Headers   map[string]string
					ExpiresAt time.Time
				}{
					URL:       "http://example.com",
					Method:    http.MethodPut,
					Headers:   map[string]string{},
					ExpiresAt: time.Now().Add(time.Hour),
				},
			},
			nil,
		)

	h := handler.APIHandler{
		MediaHandler: handler.NewMediaHandler(logger.Noop, driveService),
	}

	suite.ServeAPI(w, r, h)

	suite.Require().Equal(http.StatusOK, w.Code)

	response := make(map[string]any)
	err := json.Unmarshal(w.Body.Bytes(), &response)

	suite.Require().NoError(err)

	suite.Require().Contains(response, "upload_id")
	suite.Equal(response["upload_id"], uploadID.String())
}

func (suite *APITestSuite) TestMedia_InitMediaUpload_DriveFailure() {
	w, r := suite.PreparedRecorderAndRequest(
		http.MethodPost,
		"/media/uploads",
		map[string]any{
			"mime_type":  "image/png",
			"size_bytes": 123,
			"md5":        "pKlh1eo1ZAH9haFcxRo5+A==",
		},
	)

	driveService := newMockDriveService(suite.T())
	driveService.EXPECT().
		InitMediaUpload(mock.Anything, drive.InitMediaUploadParams{
			UserID:    suite.AuthToken.UserID,
			MimeType:  "image/png",
			SizeBytes: 123,
			MD5:       "pKlh1eo1ZAH9haFcxRo5+A==",
		}).
		Return(nil, errors.New("unexpected"))

	h := handler.APIHandler{
		MediaHandler: handler.NewMediaHandler(logger.Noop, driveService),
	}

	suite.ServeAPI(w, r, h)

	suite.Require().Equal(http.StatusInternalServerError, w.Code)
}

func (suite *APITestSuite) TestMedia_FinalizeMediaUpload_OK() {
	uploadID := uuid.New()

	w, r := suite.PreparedRecorderAndRequest(
		http.MethodPost,
		fmt.Sprintf("/media/uploads/%s/finalize", uploadID),
		nil,
	)

	driveService := newMockDriveService(suite.T())
	driveService.EXPECT().
		FinalizeMediaUpload(mock.Anything, drive.FinalizeMediaUploadParams{
			UploadID: uploadID,
			UserID:   suite.AuthToken.UserID,
		}).
		Return(
			&model.MediaFile{
				ID:        uploadID,
				CreatedAt: time.Now(),
				UserID:    suite.AuthToken.UserID,
				MimeType:  "image/png",
				SizeBytes: 123,
			},
			nil,
		)

	h := handler.APIHandler{
		MediaHandler: handler.NewMediaHandler(logger.Noop, driveService),
	}

	suite.ServeAPI(w, r, h)

	suite.Require().Equal(http.StatusOK, w.Code)

	response := make(map[string]any)
	err := json.Unmarshal(w.Body.Bytes(), &response)

	suite.Require().NoError(err)

	suite.Require().Contains(response, "media_id")
	suite.Equal(response["media_id"], uploadID.String())
}

func (suite *APITestSuite) TestMedia_FinalizeMediaUpload_Errors() {
	caces := []struct {
		driveErr        error
		expectedStatus  int
		expectedErrType api.ErrorType
	}{
		{
			drive.ErrUploadNotFound,
			http.StatusNotFound,
			api.EntityNotFoundErrorType,
		},
		{
			drive.ErrFileNotUploaded,
			http.StatusConflict,
			api.FileNotUploadedErrorType,
		},
		{
			drive.ErrUploadContractBroken,
			http.StatusConflict,
			api.FileUploadContractBrokenErrorType,
		},
		{
			fmt.Errorf("unexpected"),
			http.StatusInternalServerError,
			api.InternalErrorType,
		},
	}

	for _, c := range caces {
		suite.Run(c.driveErr.Error(), func() {
			uploadID := uuid.New()

			w, r := suite.PreparedRecorderAndRequest(
				http.MethodPost,
				fmt.Sprintf("/media/uploads/%s/finalize", uploadID),
				nil,
			)

			driveService := newMockDriveService(suite.T())
			driveService.EXPECT().
				FinalizeMediaUpload(mock.Anything, drive.FinalizeMediaUploadParams{
					UploadID: uploadID,
					UserID:   suite.AuthToken.UserID,
				}).
				Return(nil, c.driveErr)

			h := handler.APIHandler{
				MediaHandler: handler.NewMediaHandler(
					logger.Noop,
					driveService,
				),
			}

			suite.ServeAPI(w, r, h)

			suite.Require().EqualValues(c.expectedStatus, w.Code)

			response := make(map[string]any)
			err := json.Unmarshal(w.Body.Bytes(), &response)

			suite.Require().NoError(err)

			suite.Require().Contains(response, "error")
			suite.Equal(
				response["error"].(map[string]any)["type"],
				string(c.expectedErrType),
			)
		})
	}
}
