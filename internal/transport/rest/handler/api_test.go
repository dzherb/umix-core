package handler_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/suite"
	"openapi.tanna.dev/go/validator/openapi3"

	"umix/internal/logger"
	"umix/internal/transport/rest/api"
	"umix/internal/transport/rest/handler"
)

type APITestSuite struct {
	suite.Suite

	respValidator validator.Validator
}

func (suite *APITestSuite) SetupSuite() {
	spec, err := api.GetSwagger()
	if err != nil {
		panic("parsing swagger spec: " + err.Error())
	}

	suite.respValidator = validator.NewValidator(spec)
}

func (suite *APITestSuite) RecorderAndRequest(
	method, path string,
	body io.Reader,
) (*httptest.ResponseRecorder, *http.Request) {
	t := suite.T()
	t.Helper()

	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, body)

	// setup response validation against the schema
	_ = suite.respValidator.ForTest(t, w, r)

	return w, r
}

type appInstanceProvider struct{}

func (a *appInstanceProvider) Get() string {
	return "test"
}

func (suite *APITestSuite) TestPing() {
	ping := handler.NewPingHandler(logger.Noop, &appInstanceProvider{})

	w, r := suite.RecorderAndRequest(http.MethodGet, "/ping", nil)

	ping.Ping(w, r)

	suite.Equal(http.StatusOK, w.Code)
}

func TestAPISuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, new(APITestSuite))
}
