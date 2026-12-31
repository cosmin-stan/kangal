// Unless explicitly stated otherwise all files in this repository are licensed under the Apache-2.0 License.
// This product includes software developed at Datadog (https://www.datadoghq.com/) Copyright 2025-Present Datadog, Inc.

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DataDog/kangal/internal/collection"
	"github.com/DataDog/kangal/internal/registry"
	"github.com/DataDog/kangal/internal/types"

	"github.com/spf13/cobra"
)

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("offset", 60*60))
	for _, tt := range []struct {
		in, want, wantErr string
	}{
		{in: "90m", want: "2026-12-31T09:30:00Z"},
		{in: "12h", want: "2026-12-30T23:00:00Z"},
		{in: "7d", want: "2026-12-24T11:00:00Z"},
		{in: " 7d ", want: "2026-12-24T11:00:00Z"},
		{in: "2026-12-01", want: "2026-12-01T00:00:00Z"},
		{in: "2026-12-01T08:00:00+02:00", want: "2026-12-01T06:00:00Z"},
		{in: "2026-12-31T12:00:00+01:00", want: "2026-12-31T11:00:00Z"},
		{in: "", wantErr: "use an age"},
		{in: "7", wantErr: "use an age"},
		{in: "d", wantErr: "use an age"},
		{in: "-7d", wantErr: "use an age"},
		{in: "1.5d", wantErr: "use an age"},
		{in: "7D", wantErr: "use an age"},
		{in: "2w", wantErr: "use an age"},
		{in: "7 d", wantErr: "use an age"},
		{in: "01.12.2026", wantErr: "use an age"},
		{in: "0d", wantErr: "greater than 0"},
		{in: "200000d", wantErr: "too large"},
		{in: "21000d", wantErr: "before 1970"},
		{in: "1969-12-31", wantErr: "before 1970"},
		{in: "2027-01-01", wantErr: "in the future"},
	} {
		t.Run(tt.in, func(t *testing.T) {
			got, err := parseSince(tt.in, now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseSince(%q) = %v, %v, want error %q", tt.in, got, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSince(%q) error = %v", tt.in, err)
			}
			if got.Format(time.RFC3339Nano) != tt.want {
				t.Errorf("parseSince(%q) = %s, want %s", tt.in, got.Format(time.RFC3339Nano), tt.want)
			}
		})
	}
}

func newSinceCommand(t *testing.T) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{Use: "collect"}
	cmd.Flags().String("since", "", "")
	cmd.SetContext(t.Context())
	isolateLogging(t)
	return cmd
}

func TestCollectOptionsSince(t *testing.T) {
	cmd := newSinceCommand(t)
	if err := rootCmd.PersistentPreRunE(cmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE() error = %v", err)
	}
	if since := FromContext(cmd.Context()).Since; !since.IsZero() {
		t.Errorf("Since = %v without the flag, want the zero time", since)
	}

	cmd = newSinceCommand(t)
	if err := cmd.Flags().Set("since", "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if err := rootCmd.PersistentPreRunE(cmd, nil); err != nil {
		t.Fatalf("PersistentPreRunE() error = %v", err)
	}
	if since, want := FromContext(cmd.Context()).Since, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !since.Equal(want) {
		t.Errorf("Since = %v, want %v", since, want)
	}

	// An unset shell variable gives an empty value.
	for _, value := range []string{"", "yesterday"} {
		cmd = newSinceCommand(t)
		if err := cmd.Flags().Set("since", value); err != nil {
			t.Fatal(err)
		}
		if err := rootCmd.PersistentPreRunE(cmd, nil); err == nil || !strings.Contains(err.Error(), "--since") {
			t.Errorf("--since %q: PersistentPreRunE() error = %v, want a --since error", value, err)
		}
	}
}

func TestCollectRejectsSinceWithoutWindowedModule(t *testing.T) {
	const moduleName = "test_since_unaffected"
	registry.Register(collectTestModule{name: moduleName})
	outPath := filepath.Join(t.TempDir(), "out.json")
	cmd := *collectCmd
	cmd.SetContext(context.WithValue(t.Context(), keyOpts, Opts{
		OutPath: outPath,
		Modules: []string{moduleName},
		Since:   time.Unix(1, 0),
	}))
	err := cmd.RunE(&cmd, nil)
	if err == nil || !strings.Contains(err.Error(), "--since applies only to fsevents, unifiedlogs, filesystem_timeline") {
		t.Fatalf("collect RunE error = %v, want the --since module error", err)
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf("output path exists after validation failure; stat error = %v", statErr)
	}
}

// The modules read the window from the run snapshot. The test uses a stand-in
// for a large-output module.
func TestCollectGivesModulesTheWindow(t *testing.T) {
	const moduleName = "test_since_window"
	previous := largeOutputModules
	largeOutputModules = append([]string{moduleName}, previous...)
	t.Cleanup(func() { largeOutputModules = previous })

	want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var got time.Time
	registry.Register(collectTestModule{
		name: moduleName,
		stream: func(_ context.Context, run *collection.Run, _ func(types.Record) error) error {
			got = run.Snapshot().Since()
			return nil
		},
	})
	cmd := *collectCmd
	cmd.SetContext(context.WithValue(t.Context(), keyOpts, Opts{
		OutPath: filepath.Join(t.TempDir(), "out.json"),
		Modules: []string{moduleName},
		Since:   want,
	}))
	if err := cmd.RunE(&cmd, nil); err != nil {
		t.Fatalf("collect RunE error = %v", err)
	}
	if !got.Equal(want) {
		t.Errorf("module window = %v, want %v", got, want)
	}
}
