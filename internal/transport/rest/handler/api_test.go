package handler_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
	"openapi.tanna.dev/go/validator/openapi3"

	"umix/internal/logger"
	"umix/internal/service/auth"
	"umix/internal/transport/rest/api"
)

type APITestSuite struct {
	suite.Suite

	spec          *openapi3.T
	respValidator validator.Validator

	AuthToken *auth.TokenParsed
}

func (suite *APITestSuite) SetupSuite() {
	spec, err := api.GetSwagger()
	if err != nil {
		panic("parsing swagger spec: " + err.Error())
	}

	suite.spec = spec
	suite.respValidator = validator.NewValidator(spec)
}

func (suite *APITestSuite) PreparedRecorderAndRequest(
	method, path string,
	body map[string]any,
) (*httptest.ResponseRecorder, *http.Request) {
	t := suite.T()
	t.Helper()

	bodyBytes, err := json.Marshal(body)
	suite.Require().NoError(err)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, bytes.NewReader(bodyBytes))

	suite.AuthToken = &auth.TokenParsed{
		UserID:    uuid.New(),
		SessionID: uuid.New(),
	}

	r = r.WithContext(
		auth.ContextWithToken(r.Context(), suite.AuthToken),
	)

	// setup response validation against the schema
	_ = suite.respValidator.ForTest(t, w, r)

	return w, r
}

func (suite *APITestSuite) ServeAPI(
	w http.ResponseWriter,
	r *http.Request,
	hi api.HandlerInterface,
) {
	h := api.NewHTTPHandler(
		logger.Noop,
		hi,
	)

	h.ServeHTTP(w, r)
}

func TestAPISuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, new(APITestSuite))
}
