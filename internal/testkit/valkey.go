package testkit

import (
	"testing"

	valkeyMock "github.com/valkey-io/valkey-go/mock"
	"go.uber.org/mock/gomock"
)

func NewMockValkeyClient(t *testing.T) *valkeyMock.Client {
	t.Helper()

	// Unfortunately, valkey mock client is based on gomock,
	// meanwhile we use testify-style mocks throughout the project.
	// So at least do not expose the gomock stuff...
	ctrl := gomock.NewController(t)

	return valkeyMock.NewClient(ctrl)
}
