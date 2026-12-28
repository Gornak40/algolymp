package wooda_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Gornak40/algolymp/polygon"
	"github.com/Gornak40/algolymp/polygon/wooda"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSolutionModes(t *testing.T) {
	t.Parallel()

	for mode, tag := range map[string]string{
		"main": "MA", "ok": "OK", "incor": "RJ",
		"wa": "WA", "tl": "TL", "tlok": "TO", "tlml": "TM",
		"ml": "ML", "pe": "PE", "skip": "NR",
	} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			tags := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/api/problem.saveSolution", r.URL.Path)

				part, _, err := r.FormFile("tag")
				if assert.NoError(t, err) {
					value, err := io.ReadAll(part)
					assert.NoError(t, err)
					assert.NoError(t, part.Close())
					tags <- string(value)
				}

				_, _ = io.WriteString(w, `{"status":"OK"}`)
			}))
			t.Cleanup(server.Close)

			path := filepath.Join(t.TempDir(), "solution.cpp")
			require.NoError(t, os.WriteFile(path, []byte("int main() {}"), 0o600))
			client := polygon.NewPolygon(&polygon.Config{URL: server.URL})
			require.NoError(t, wooda.NewWooda(client, 123, mode).Resolve(path))
			select {
			case got := <-tags:
				require.Equal(t, tag, got)
			default:
				t.Fatal("no solution tag received")
			}
		})
	}
}
