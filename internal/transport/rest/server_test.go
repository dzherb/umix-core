package rest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"umix/internal/transport/rest"
)

func TestDynamicHandler_InFlightRequestCompletes(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	unblock := make(chan struct{})
	done := make(chan struct{})

	oldHandler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			close(started)

			<-unblock

			w.WriteHeader(http.StatusTeapot)

			close(done)
		},
	)

	newHandler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("new handler must not handle in-flight request")
		},
	)

	d := rest.NewDynamicHandler(oldHandler)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	go d.ServeHTTP(w, r)

	<-started

	d.Swap(newHandler)

	close(unblock)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("in-flight request did not finish")
	}

	assert.Equal(t, http.StatusTeapot, w.Code)
}
