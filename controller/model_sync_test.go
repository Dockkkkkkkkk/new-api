package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFetchJSONRejectsExplicitFailureAndPreservesCachedSnapshot(t *testing.T) {
	cacheMutex.Lock()
	origEtag := etagCache
	origBody := bodyCache
	etagCache = make(map[string]string)
	bodyCache = make(map[string][]byte)
	cacheMutex.Unlock()
	t.Cleanup(func() {
		cacheMutex.Lock()
		etagCache = origEtag
		bodyCache = origBody
		cacheMutex.Unlock()
	})

	var step atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch step.Add(1) {
		case 1:
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success":true,"data":[{"name":"OpenAI","status":1}]}`))
		case 2:
			// Explicit failure payload with omitted ETag must NOT overwrite cached v1 or coerce to success:true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success":false,"data":[]}`))
		case 3:
			// Empty object {} missing success flag must also fail closed
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case 4:
			// Subsequent 304 for v1 still resolves the last valid cached v1 snapshot
			require.Equal(t, `"v1"`, r.Header.Get("If-None-Match"))
			w.WriteHeader(http.StatusNotModified)
		case 5:
			// Valid 200 response without ETag clears stale ETag from cache
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[{"name":"Anthropic","status":1}]`))
		default:
			require.Empty(t, r.Header.Get("If-None-Match"))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
		}
	}))
	defer srv.Close()

	var env upstreamEnvelope[upstreamVendor]
	require.NoError(t, fetchJSON(context.Background(), srv.URL, &env))
	require.True(t, env.Success)
	require.Len(t, env.Data, 1)
	require.Equal(t, "OpenAI", env.Data[0].Name)

	// Step 2: explicit failure returns error immediately without retrying permanent failure
	var badEnv upstreamEnvelope[upstreamVendor]
	err := fetchJSON(context.Background(), srv.URL, &badEnv)
	require.Error(t, err)
	require.Equal(t, int32(2), step.Load(), "permanent explicit failure must not burn retry sleeps")

	// Step 3: {} returns error immediately
	err = fetchJSON(context.Background(), srv.URL, &badEnv)
	require.Error(t, err)
	require.Equal(t, int32(3), step.Load())

	// Step 4: 304 still returns intact v1 snapshot
	var cachedEnv upstreamEnvelope[upstreamVendor]
	require.NoError(t, fetchJSON(context.Background(), srv.URL, &cachedEnv))
	require.True(t, cachedEnv.Success)
	require.Len(t, cachedEnv.Data, 1)
	require.Equal(t, "OpenAI", cachedEnv.Data[0].Name)

	// Step 5: valid pure-array 200 without ETag clears old ETag
	var arrayEnv upstreamEnvelope[upstreamVendor]
	require.NoError(t, fetchJSON(context.Background(), srv.URL, &arrayEnv))
	require.True(t, arrayEnv.Success)
	require.Len(t, arrayEnv.Data, 1)
	require.Equal(t, "Anthropic", arrayEnv.Data[0].Name)

	// Step 6: legitimate {"success":true,"data":[]} accepted with no stale If-None-Match
	var emptyEnv upstreamEnvelope[upstreamVendor]
	require.NoError(t, fetchJSON(context.Background(), srv.URL, &emptyEnv))
	require.True(t, emptyEnv.Success)
	require.Empty(t, emptyEnv.Data)
}

func TestFetchJSONRespectsContextCancellationDuringRetry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	start := time.Now()
	var env upstreamEnvelope[upstreamVendor]
	err := fetchJSON(ctx, srv.URL, &env)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 250*time.Millisecond)
}
